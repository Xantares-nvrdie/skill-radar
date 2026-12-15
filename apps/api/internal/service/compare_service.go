package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"skillradar/api/internal/api"
	"skillradar/api/internal/cache"
	"skillradar/api/internal/model"
)

const CompareTopN = 20

type CompareService struct {
	refRepo            ReferenceRepository
	analyticsRepo      AnalyticsRepository
	cache              *cache.LRU[any]
	lowSampleThreshold int
	staleAfter         time.Duration
	now                func() time.Time
}

func NewCompareService(
	refRepo ReferenceRepository,
	analyticsRepo AnalyticsRepository,
	responseCache *cache.LRU[any],
	lowSampleThreshold int,
	staleAfter time.Duration,
) *CompareService {
	return &CompareService{
		refRepo:            refRepo,
		analyticsRepo:      analyticsRepo,
		cache:              responseCache,
		lowSampleThreshold: lowSampleThreshold,
		staleAfter:         staleAfter,
		now:                time.Now,
	}
}

func (s *CompareService) Compare(ctx context.Context, rawRoleA, rawRoleB string, rawLevels []string) (api.CompareResponse, error) {
	slugA := strings.ToLower(strings.TrimSpace(rawRoleA))
	slugB := strings.ToLower(strings.TrimSpace(rawRoleB))

	var fieldErrs []model.FieldError
	if !ValidSlug(slugA) {
		fieldErrs = append(fieldErrs, model.FieldError{Field: "role_a", Message: "must be a valid role slug"})
	}
	if !ValidSlug(slugB) {
		fieldErrs = append(fieldErrs, model.FieldError{Field: "role_b", Message: "must be a valid role slug"})
	}
	if len(fieldErrs) > 0 {
		return api.CompareResponse{}, model.NewValidationError(fieldErrs...)
	}
	if slugA == slugB {
		return api.CompareResponse{}, model.ErrSameRole
	}

	_, levels, err := ParseLevels(rawLevels, "level")
	if err != nil {
		return api.CompareResponse{}, err
	}

	roleA, err := s.refRepo.GetRoleBySlug(ctx, slugA)
	if err != nil {
		return api.CompareResponse{}, err
	}
	roleB, err := s.refRepo.GetRoleBySlug(ctx, slugB)
	if err != nil {
		return api.CompareResponse{}, err
	}

	window, err := s.refRepo.GetWindow(ctx)
	if err != nil {
		return api.CompareResponse{}, err
	}

	cacheKey := fmt.Sprintf("compare|%s|%s|%s|%d", roleA.Slug, roleB.Slug, strings.Join(levels, ","), window.WindowEnd.Unix())
	if s.cache != nil {
		if cached, ok := s.cache.Get(cacheKey); ok {
			if resp, ok := cached.(api.CompareResponse); ok {
				return resp, nil
			}
		}
	}

	totalsA, err := s.analyticsRepo.GetScopeTotals(ctx, roleA.ID, levels, nil, nil)
	if err != nil {
		return api.CompareResponse{}, err
	}
	totalsB, err := s.analyticsRepo.GetScopeTotals(ctx, roleB.ID, levels, nil, nil)
	if err != nil {
		return api.CompareResponse{}, err
	}

	demandsA, err := s.analyticsRepo.GetSkillDemands(ctx, window, roleA.ID, levels, nil, nil, 0)
	if err != nil {
		return api.CompareResponse{}, err
	}
	demandsB, err := s.analyticsRepo.GetSkillDemands(ctx, window, roleB.ID, levels, nil, nil, 0)
	if err != nil {
		return api.CompareResponse{}, err
	}

	sortDemands(demandsA)
	sortDemands(demandsB)

	pctA := make(map[string]float64, len(demandsA))
	for _, d := range demandsA {
		pctA[d.SkillSlug] = Pct(d.DemandCount, totalsA.TotalJobsAnalyzed)
	}
	pctB := make(map[string]float64, len(demandsB))
	for _, d := range demandsB {
		pctB[d.SkillSlug] = Pct(d.DemandCount, totalsB.TotalJobsAnalyzed)
	}

	topA := demandsA[:min(CompareTopN, len(demandsA))]
	topB := demandsB[:min(CompareTopN, len(demandsB))]

	inTopA := make(map[string]model.SkillCount, len(topA))
	for _, d := range topA {
		inTopA[d.SkillSlug] = d
	}
	inTopB := make(map[string]model.SkillCount, len(topB))
	for _, d := range topB {
		inTopB[d.SkillSlug] = d
	}

	shared := make([]api.ComparedSkill, 0)
	uniqueA := make([]api.ComparedSkill, 0)
	uniqueB := make([]api.ComparedSkill, 0)

	for _, d := range topA {
		item := api.ComparedSkill{
			SkillSlug:         d.SkillSlug,
			SkillName:         d.SkillName,
			Category:          api.SkillCategory(d.Category),
			DemandPercentageA: pctA[d.SkillSlug],
			DemandPercentageB: pctB[d.SkillSlug],
		}
		if _, ok := inTopB[d.SkillSlug]; ok {
			shared = append(shared, item)
		} else {
			uniqueA = append(uniqueA, item)
		}
	}

	for _, d := range topB {
		if _, ok := inTopA[d.SkillSlug]; ok {
			continue
		}
		uniqueB = append(uniqueB, api.ComparedSkill{
			SkillSlug:         d.SkillSlug,
			SkillName:         d.SkillName,
			Category:          api.SkillCategory(d.Category),
			DemandPercentageA: pctA[d.SkillSlug],
			DemandPercentageB: pctB[d.SkillSlug],
		})
	}

	// Ordering rules (FR-14):
	// shared: (pct_a + pct_b) DESC, skill_slug ASC
	// unique_a: pct_a DESC, skill_slug ASC
	// unique_b: pct_b DESC, skill_slug ASC
	sort.Slice(shared, func(i, j int) bool {
		sumI := shared[i].DemandPercentageA + shared[i].DemandPercentageB
		sumJ := shared[j].DemandPercentageA + shared[j].DemandPercentageB
		if sumI != sumJ {
			return sumI > sumJ
		}
		return shared[i].SkillSlug < shared[j].SkillSlug
	})
	sort.Slice(uniqueA, func(i, j int) bool {
		if uniqueA[i].DemandPercentageA != uniqueA[j].DemandPercentageA {
			return uniqueA[i].DemandPercentageA > uniqueA[j].DemandPercentageA
		}
		return uniqueA[i].SkillSlug < uniqueA[j].SkillSlug
	})
	sort.Slice(uniqueB, func(i, j int) bool {
		if uniqueB[i].DemandPercentageB != uniqueB[j].DemandPercentageB {
			return uniqueB[i].DemandPercentageB > uniqueB[j].DemandPercentageB
		}
		return uniqueB[i].SkillSlug < uniqueB[j].SkillSlug
	})

	resp := api.CompareResponse{
		Success: true,
		Data: api.CompareData{
			TopN: CompareTopN,
			RoleA: api.CompareRoleInfo{
				Slug:              roleA.Slug,
				Name:              roleA.Name,
				TotalJobsAnalyzed: totalsA.TotalJobsAnalyzed,
				LowSampleWarning:  totalsA.TotalJobsAnalyzed < s.lowSampleThreshold,
			},
			RoleB: api.CompareRoleInfo{
				Slug:              roleB.Slug,
				Name:              roleB.Name,
				TotalJobsAnalyzed: totalsB.TotalJobsAnalyzed,
				LowSampleWarning:  totalsB.TotalJobsAnalyzed < s.lowSampleThreshold,
			},
			SharedSkills:  shared,
			UniqueToRoleA: uniqueA,
			UniqueToRoleB: uniqueB,
		},
		Meta: buildFreshnessMeta(window, s.staleAfter, s.now()),
	}

	if s.cache != nil {
		s.cache.Set(cacheKey, resp)
	}
	return resp, nil
}

func sortDemands(items []model.SkillCount) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].DemandCount != items[j].DemandCount {
			return items[i].DemandCount > items[j].DemandCount
		}
		return items[i].SkillSlug < items[j].SkillSlug
	})
}
