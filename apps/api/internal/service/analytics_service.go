package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"skillradar/api/internal/api"
	"skillradar/api/internal/cache"
	"skillradar/api/internal/model"
)

const (
	defaultOverviewLimit = 15
	minOverviewLimit     = 5
	maxOverviewLimit     = 50
	topCitiesLimit       = 5
	topSourcesLimit      = 5
	sampleJobsLimit      = 6
)

var workModeOrder = []api.WorkModeBucket{
	api.WorkModeBucketWFO,
	api.WorkModeBucketHybrid,
	api.WorkModeBucketRemote,
	api.WorkModeBucketUnknown,
}

type AnalyticsService struct {
	refRepo            ReferenceRepository
	analyticsRepo      AnalyticsRepository
	cache              *cache.LRU[any]
	lowSampleThreshold int
	staleAfter         time.Duration
	now                func() time.Time
}

func NewAnalyticsService(
	refRepo ReferenceRepository,
	analyticsRepo AnalyticsRepository,
	responseCache *cache.LRU[any],
	lowSampleThreshold int,
	staleAfter time.Duration,
) *AnalyticsService {
	return &AnalyticsService{
		refRepo:            refRepo,
		analyticsRepo:      analyticsRepo,
		cache:              responseCache,
		lowSampleThreshold: lowSampleThreshold,
		staleAfter:         staleAfter,
		now:                time.Now,
	}
}

func (s *AnalyticsService) ListRoles(ctx context.Context) (api.RolesResponse, error) {
	window, err := s.refRepo.GetWindow(ctx)
	if err != nil {
		return api.RolesResponse{}, err
	}

	cacheKey := fmt.Sprintf("roles|%d", window.WindowEnd.Unix())
	if s.cache != nil {
		if cached, ok := s.cache.Get(cacheKey); ok {
			if resp, ok := cached.(api.RolesResponse); ok {
				return resp, nil
			}
		}
	}

	roles, err := s.refRepo.ListRoles(ctx)
	if err != nil {
		return api.RolesResponse{}, err
	}

	items := make([]api.RoleSummary, 0, len(roles))
	for _, r := range roles {
		items = append(items, api.RoleSummary{
			Slug:              r.Slug,
			Name:              r.Name,
			DisplayOrder:      r.DisplayOrder,
			TotalJobs:         r.TotalJobs,
			TotalJobsAnalyzed: r.TotalJobsAnalyzed,
		})
	}

	resp := api.RolesResponse{
		Success: true,
		Data:    items,
		Meta:    buildFreshnessMeta(window, s.staleAfter, s.now()),
	}
	if s.cache != nil {
		s.cache.Set(cacheKey, resp)
	}
	return resp, nil
}

func (s *AnalyticsService) ListSkills(ctx context.Context, q string, category *string) (api.SkillsResponse, error) {
	trimmedQ := strings.TrimSpace(q)
	if len(trimmedQ) > 50 {
		return api.SkillsResponse{}, model.NewValidationError(model.FieldError{
			Field:   "q",
			Message: "must be at most 50 characters",
		})
	}

	var catArg *string
	catKey := ""
	if category != nil && strings.TrimSpace(*category) != "" {
		c := strings.ToLower(strings.TrimSpace(*category))
		if !IsValidCategory(c) {
			return api.SkillsResponse{}, model.NewValidationError(model.FieldError{
				Field:   "category",
				Message: "invalid skill category",
			})
		}
		catArg = &c
		catKey = c
	}

	window, err := s.refRepo.GetWindow(ctx)
	if err != nil {
		return api.SkillsResponse{}, err
	}

	cacheKey := fmt.Sprintf("skills|%s|%s|%d", strings.ToLower(trimmedQ), catKey, window.WindowEnd.Unix())
	if s.cache != nil {
		if cached, ok := s.cache.Get(cacheKey); ok {
			if resp, ok := cached.(api.SkillsResponse); ok {
				return resp, nil
			}
		}
	}

	skills, err := s.refRepo.ListSkills(ctx, trimmedQ, catArg)
	if err != nil {
		return api.SkillsResponse{}, err
	}

	items := make([]api.SkillItem, 0, len(skills))
	for _, sk := range skills {
		items = append(items, api.SkillItem{
			Slug:     sk.Slug,
			Name:     sk.Name,
			Category: api.SkillCategory(sk.Category),
		})
	}

	resp := api.SkillsResponse{
		Success: true,
		Data:    items,
	}
	if s.cache != nil {
		s.cache.Set(cacheKey, resp)
	}
	return resp, nil
}

func (s *AnalyticsService) ListLocations(ctx context.Context, roleSlug *string, rawLevels []string) (api.LocationsResponse, error) {
	_, levels, err := ParseLevels(rawLevels, "level")
	if err != nil {
		return api.LocationsResponse{}, err
	}

	var roleID *int
	roleKey := ""
	if roleSlug != nil && strings.TrimSpace(*roleSlug) != "" {
		slug := strings.ToLower(strings.TrimSpace(*roleSlug))
		if !ValidSlug(slug) {
			return api.LocationsResponse{}, model.NewValidationError(model.FieldError{
				Field:   "role",
				Message: "must be a valid slug",
			})
		}
		role, err := s.refRepo.GetRoleBySlug(ctx, slug)
		if err != nil {
			return api.LocationsResponse{}, err
		}
		id := role.ID
		roleID = &id
		roleKey = slug
	}

	window, err := s.refRepo.GetWindow(ctx)
	if err != nil {
		return api.LocationsResponse{}, err
	}

	cacheKey := fmt.Sprintf("locations|%s|%s|%d", roleKey, strings.Join(levels, ","), window.WindowEnd.Unix())
	if s.cache != nil {
		if cached, ok := s.cache.Get(cacheKey); ok {
			if resp, ok := cached.(api.LocationsResponse); ok {
				return resp, nil
			}
		}
	}

	locs, err := s.refRepo.ListLocations(ctx, roleID, levels)
	if err != nil {
		return api.LocationsResponse{}, err
	}

	items := make([]api.LocationSummary, 0, len(locs))
	for _, l := range locs {
		items = append(items, api.LocationSummary{
			Location: l.Location,
			JobCount: l.JobCount,
		})
	}

	resp := api.LocationsResponse{
		Success: true,
		Data:    items,
		Meta:    buildFreshnessMeta(window, s.staleAfter, s.now()),
	}
	if s.cache != nil {
		s.cache.Set(cacheKey, resp)
	}
	return resp, nil
}

type OverviewInput struct {
	RoleSlug string
	Levels   []string
	WorkMode *string
	Location *string
	Limit    *int
}

func (s *AnalyticsService) GetOverview(ctx context.Context, in OverviewInput) (api.OverviewResponse, error) {
	roleSlug := strings.ToLower(strings.TrimSpace(in.RoleSlug))
	if !ValidSlug(roleSlug) {
		return api.OverviewResponse{}, model.NewValidationError(model.FieldError{
			Field:   "role",
			Message: "must be a valid role slug",
		})
	}

	apiLevels, levels, err := ParseLevels(in.Levels, "level")
	if err != nil {
		return api.OverviewResponse{}, err
	}

	var workModeArg *string
	var apiWorkMode *api.WorkModeFilter
	workModeKey := ""
	if in.WorkMode != nil && strings.TrimSpace(*in.WorkMode) != "" {
		wm := strings.TrimSpace(*in.WorkMode)
		if !IsValidWorkMode(wm) {
			return api.OverviewResponse{}, model.NewValidationError(model.FieldError{
				Field:   "work_mode",
				Message: "must be one of WFO, Hybrid, Remote",
			})
		}
		workModeArg = &wm
		typed := api.WorkModeFilter(wm)
		apiWorkMode = &typed
		workModeKey = wm
	}

	var locationArg *string
	locationKey := ""
	if in.Location != nil && strings.TrimSpace(*in.Location) != "" {
		loc := strings.TrimSpace(*in.Location)
		if len(loc) > 100 {
			return api.OverviewResponse{}, model.NewValidationError(model.FieldError{
				Field:   "location",
				Message: "must be at most 100 characters",
			})
		}
		locationArg = &loc
		locationKey = loc
	}

	limit := defaultOverviewLimit
	if in.Limit != nil {
		if *in.Limit < minOverviewLimit || *in.Limit > maxOverviewLimit {
			return api.OverviewResponse{}, model.NewValidationError(model.FieldError{
				Field:   "limit",
				Message: "must be between 5 and 50",
			})
		}
		limit = *in.Limit
	}

	role, err := s.refRepo.GetRoleBySlug(ctx, roleSlug)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	window, err := s.refRepo.GetWindow(ctx)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	cacheKey := fmt.Sprintf(
		"overview|%s|%s|%s|%s|%d|%d",
		role.Slug, strings.Join(levels, ","), workModeKey, locationKey, limit, window.WindowEnd.Unix(),
	)
	if s.cache != nil {
		if cached, ok := s.cache.Get(cacheKey); ok {
			if resp, ok := cached.(api.OverviewResponse); ok {
				return resp, nil
			}
		}
	}

	totals, err := s.analyticsRepo.GetScopeTotals(ctx, role.ID, levels, workModeArg, locationArg)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	topSkillsRaw, err := s.analyticsRepo.GetSkillDemands(ctx, window, role.ID, levels, workModeArg, locationArg, limit)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	wmCounts, err := s.analyticsRepo.GetWorkModeDistribution(ctx, role.ID, levels, locationArg)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	topCitiesRaw, err := s.analyticsRepo.GetTopCities(ctx, role.ID, levels, workModeArg, topCitiesLimit)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	sourcesRaw, err := s.analyticsRepo.GetSourceDistribution(ctx, window, role.ID, levels, workModeArg, locationArg)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	sampleJobsRaw, err := s.analyticsRepo.GetSampleJobs(ctx, window, role.ID, levels, workModeArg, locationArg, sampleJobsLimit)
	if err != nil {
		return api.OverviewResponse{}, err
	}

	topSkills := make([]api.RankedSkillDemand, 0, len(topSkillsRaw))
	for i, item := range topSkillsRaw {
		topSkills = append(topSkills, api.RankedSkillDemand{
			Rank:             i + 1,
			SkillSlug:        item.SkillSlug,
			SkillName:        item.SkillName,
			Category:         api.SkillCategory(item.Category),
			DemandCount:      item.DemandCount,
			DemandPercentage: Pct(item.DemandCount, totals.TotalJobsAnalyzed),
		})
	}

	wmMap := make(map[api.WorkModeBucket]int, len(wmCounts))
	wmTotal := 0
	for _, item := range wmCounts {
		b := api.WorkModeBucket(item.WorkMode)
		wmMap[b] += item.JobCount
		wmTotal += item.JobCount
	}
	wmDist := make([]api.WorkModeStat, 0, len(workModeOrder))
	for _, bucket := range workModeOrder {
		cnt := wmMap[bucket]
		wmDist = append(wmDist, api.WorkModeStat{
			WorkMode:   bucket,
			JobCount:   cnt,
			Percentage: Pct(cnt, wmTotal),
		})
	}

	topCities := make([]api.LocationSummary, 0, len(topCitiesRaw))
	for _, c := range topCitiesRaw {
		topCities = append(topCities, api.LocationSummary{
			Location: c.Location,
			JobCount: c.JobCount,
		})
	}

	sourceDist := buildSourceDistribution(sourcesRaw, topSourcesLimit)

	sampleJobs := make([]api.SampleJob, 0, len(sampleJobsRaw))
	for _, job := range sampleJobsRaw {
		skills := job.Skills
		if skills == nil {
			skills = []string{}
		}
		sampleJobs = append(sampleJobs, api.SampleJob{
			Id:              job.ID,
			Title:           job.Title,
			Company:         job.Company,
			Location:        job.Location,
			WorkMode:        api.WorkModeBucket(job.WorkMode),
			ExperienceLevel: job.ExperienceLevel,
			OriginPlatform:  job.OriginPlatform,
			SourceUrl:       sanitizeExternalURL(job.SourceURL),
			PostedAt:        job.PostedAt,
			Skills:          skills,
		})
	}

	resp := api.OverviewResponse{
		Success: true,
		Data: api.OverviewData{
			Role: api.RoleRef{
				Slug: role.Slug,
				Name: role.Name,
			},
			Filters: api.OverviewFilters{
				Levels:   apiLevels,
				WorkMode: apiWorkMode,
				Location: locationArg,
			},
			TopSkills:            topSkills,
			WorkModeDistribution: wmDist,
			TopCities:            topCities,
			SourceDistribution:   sourceDist,
			SampleJobs:           sampleJobs,
		},
		Meta: buildAnalyticsMeta(window, totals, s.lowSampleThreshold, s.staleAfter, s.now()),
	}

	if s.cache != nil {
		s.cache.Set(cacheKey, resp)
	}
	return resp, nil
}

func buildSourceDistribution(raw []model.SourceCount, maxVisible int) []api.SourceStat {
	total := 0
	for _, item := range raw {
		if item.JobCount > 0 {
			total += item.JobCount
		}
	}
	if total == 0 {
		return []api.SourceStat{}
	}

	out := make([]api.SourceStat, 0, min(len(raw), maxVisible+1))
	otherCount := 0
	for _, item := range raw {
		if item.JobCount <= 0 {
			continue
		}
		name := strings.TrimSpace(item.Source)
		if name == "" || strings.EqualFold(name, "lainnya") {
			otherCount += item.JobCount
			continue
		}
		if len(out) < maxVisible {
			out = append(out, api.SourceStat{
				Source:     name,
				JobCount:   item.JobCount,
				Percentage: Pct(item.JobCount, total),
			})
		} else {
			otherCount += item.JobCount
		}
	}
	if otherCount > 0 {
		out = append(out, api.SourceStat{
			Source:     "Lainnya",
			JobCount:   otherCount,
			Percentage: Pct(otherCount, total),
		})
	}
	return out
}

func sanitizeExternalURL(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		return &trimmed
	}
	return nil
}
