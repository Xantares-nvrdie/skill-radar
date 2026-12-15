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

const (
	AnalyzerTopN        = 15
	MaxAnalyzerSkillsIn = 100
)

type cachedScopeDemand struct {
	totals  model.ScopeTotals
	demands []model.SkillCount
}

type AnalyzerService struct {
	refRepo            ReferenceRepository
	analyticsRepo      AnalyticsRepository
	cache              *cache.LRU[any]
	lowSampleThreshold int
	staleAfter         time.Duration
	now                func() time.Time
}

func NewAnalyzerService(
	refRepo ReferenceRepository,
	analyticsRepo AnalyticsRepository,
	responseCache *cache.LRU[any],
	lowSampleThreshold int,
	staleAfter time.Duration,
) *AnalyzerService {
	return &AnalyzerService{
		refRepo:            refRepo,
		analyticsRepo:      analyticsRepo,
		cache:              responseCache,
		lowSampleThreshold: lowSampleThreshold,
		staleAfter:         staleAfter,
		now:                time.Now,
	}
}

type AnalyzeInput struct {
	RoleSlug   string
	SkillSlugs []string
	Levels     []string
}

func (s *AnalyzerService) Analyze(ctx context.Context, in AnalyzeInput) (api.SkillGapResponse, error) {
	roleSlug := strings.ToLower(strings.TrimSpace(in.RoleSlug))
	if !ValidSlug(roleSlug) {
		return api.SkillGapResponse{}, model.NewValidationError(model.FieldError{
			Field:   "role_slug",
			Message: "must be a valid role slug",
		})
	}

	if len(in.SkillSlugs) > MaxAnalyzerSkillsIn {
		return api.SkillGapResponse{}, model.NewValidationError(model.FieldError{
			Field:   "skill_slugs",
			Message: "must contain at most 100 items",
		})
	}

	apiLevels, levels, err := ParseLevels(in.Levels, "levels")
	if err != nil {
		return api.SkillGapResponse{}, err
	}

	// Normalize, validate slug syntax, and deduplicate input skill slugs (FR-08).
	deduped := make([]string, 0, len(in.SkillSlugs))
	seen := make(map[string]bool, len(in.SkillSlugs))
	var invalidFields []model.FieldError
	for i, raw := range in.SkillSlugs {
		slug := strings.ToLower(strings.TrimSpace(raw))
		if !ValidSlug(slug) {
			invalidFields = append(invalidFields, model.FieldError{
				Field:   fmt.Sprintf("skill_slugs[%d]", i),
				Message: "must match ^[a-z0-9]+(-[a-z0-9]+)*$ (max 50 chars)",
			})
			continue
		}
		if !seen[slug] {
			seen[slug] = true
			deduped = append(deduped, slug)
		}
	}
	if len(invalidFields) > 0 {
		return api.SkillGapResponse{}, model.NewValidationError(invalidFields...)
	}

	role, err := s.refRepo.GetRoleBySlug(ctx, roleSlug)
	if err != nil {
		return api.SkillGapResponse{}, err
	}

	window, err := s.refRepo.GetWindow(ctx)
	if err != nil {
		return api.SkillGapResponse{}, err
	}

	scope, err := s.getScopeDemand(ctx, window, role.ID, role.Slug, levels)
	if err != nil {
		return api.SkillGapResponse{}, err
	}

	activeOwnedMap, err := s.refRepo.GetSkillsBySlugs(ctx, deduped)
	if err != nil {
		return api.SkillGapResponse{}, err
	}

	ownedSlugs := make(map[string]bool, len(activeOwnedMap))
	ignored := make([]string, 0)
	for _, slug := range deduped {
		if _, ok := activeOwnedMap[slug]; ok {
			ownedSlugs[slug] = true
		} else {
			ignored = append(ignored, slug)
		}
	}

	// Deterministic order: demand_count DESC, skill_slug ASC (SRS §2).
	orderedDemands := make([]model.SkillCount, len(scope.demands))
	copy(orderedDemands, scope.demands)
	sort.Slice(orderedDemands, func(i, j int) bool {
		if orderedDemands[i].DemandCount != orderedDemands[j].DemandCount {
			return orderedDemands[i].DemandCount > orderedDemands[j].DemandCount
		}
		return orderedDemands[i].SkillSlug < orderedDemands[j].SkillSlug
	})

	demandBySlug := make(map[string]int, len(orderedDemands))
	for _, d := range orderedDemands {
		demandBySlug[d.SkillSlug] = d.DemandCount
	}

	topCount := min(AnalyzerTopN, len(orderedDemands))
	topSkills := orderedDemands[:topCount]
	topSet := make(map[string]bool, topCount)

	matched := make([]api.SkillDemand, 0, topCount)
	missing := make([]api.SkillDemand, 0, topCount)
	totalTopDemand := 0
	matchedDemand := 0

	for _, item := range topSkills {
		topSet[item.SkillSlug] = true
		totalTopDemand += item.DemandCount

		dto := api.SkillDemand{
			SkillSlug:        item.SkillSlug,
			SkillName:        item.SkillName,
			Category:         api.SkillCategory(item.Category),
			DemandCount:      item.DemandCount,
			DemandPercentage: Pct(item.DemandCount, scope.totals.TotalJobsAnalyzed),
		}
		if ownedSlugs[item.SkillSlug] {
			matchedDemand += item.DemandCount
			matched = append(matched, dto)
		} else {
			missing = append(missing, dto)
		}
	}

	// Other owned skills (U \ T) shown for context, never contributing to match_score (FR-09, FR-10).
	otherOwned := make([]api.SkillDemand, 0)
	for slug, sk := range activeOwnedMap {
		if topSet[slug] {
			continue
		}
		cnt := demandBySlug[slug]
		otherOwned = append(otherOwned, api.SkillDemand{
			SkillSlug:        sk.Slug,
			SkillName:        sk.Name,
			Category:         api.SkillCategory(sk.Category),
			DemandCount:      cnt,
			DemandPercentage: Pct(cnt, scope.totals.TotalJobsAnalyzed),
		})
	}
	sort.Slice(otherOwned, func(i, j int) bool {
		if otherOwned[i].DemandCount != otherOwned[j].DemandCount {
			return otherOwned[i].DemandCount > otherOwned[j].DemandCount
		}
		return otherOwned[i].SkillSlug < otherOwned[j].SkillSlug
	})

	matchScore := 0.0
	if totalTopDemand > 0 && scope.totals.TotalJobsAnalyzed > 0 {
		matchScore = Round2((float64(matchedDemand) / float64(totalTopDemand)) * 100)
	}

	return api.SkillGapResponse{
		Success: true,
		Data: api.SkillGapData{
			Role: api.RoleRef{
				Slug: role.Slug,
				Name: role.Name,
			},
			Levels:                apiLevels,
			TopN:                  AnalyzerTopN,
			MatchScore:            matchScore,
			MatchedSkills:         matched,
			MissingPrioritySkills: missing,
			OtherOwnedSkills:      otherOwned,
			IgnoredSkillSlugs:     ignored,
		},
		Meta: buildAnalyticsMeta(window, scope.totals, s.lowSampleThreshold, s.staleAfter, s.now()),
	}, nil
}

func (s *AnalyzerService) getScopeDemand(
	ctx context.Context,
	window model.AnalyticsWindow,
	roleID int,
	roleSlug string,
	levels []string,
) (cachedScopeDemand, error) {
	cacheKey := fmt.Sprintf("scope_demand|%s|%s|%d", roleSlug, strings.Join(levels, ","), window.WindowEnd.Unix())
	if s.cache != nil {
		if cached, ok := s.cache.Get(cacheKey); ok {
			if sc, ok := cached.(cachedScopeDemand); ok {
				return sc, nil
			}
		}
	}

	totals, err := s.analyticsRepo.GetScopeTotals(ctx, roleID, levels, nil, nil)
	if err != nil {
		return cachedScopeDemand{}, err
	}
	demands, err := s.analyticsRepo.GetSkillDemands(ctx, window, roleID, levels, nil, nil, 0)
	if err != nil {
		return cachedScopeDemand{}, err
	}

	sc := cachedScopeDemand{totals: totals, demands: demands}
	if s.cache != nil {
		s.cache.Set(cacheKey, sc)
	}
	return sc, nil
}
