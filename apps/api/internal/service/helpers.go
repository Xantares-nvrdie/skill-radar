package service

import (
	"context"
	"math"
	"regexp"
	"strings"
	"time"

	"skillradar/api/internal/api"
	"skillradar/api/internal/model"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var validLevelOrder = []api.ExperienceLevel{
	api.Intern,
	api.Entry,
	api.Mid,
	api.Senior,
}

var validWorkModes = map[string]api.WorkModeFilter{
	"WFO":    api.WorkModeFilterWFO,
	"Hybrid": api.WorkModeFilterHybrid,
	"Remote": api.WorkModeFilterRemote,
}

var validCategories = map[string]api.SkillCategory{
	"language":    api.Language,
	"framework":   api.Framework,
	"library":     api.Library,
	"database":    api.Database,
	"cloud":       api.Cloud,
	"devops":      api.Devops,
	"data":        api.Data,
	"ml":          api.Ml,
	"design":      api.Design,
	"product":     api.Product,
	"testing":     api.Testing,
	"tool":        api.Tool,
	"methodology": api.Methodology,
}

type ReferenceRepository interface {
	GetWindow(ctx context.Context) (model.AnalyticsWindow, error)
	ListRoles(ctx context.Context) ([]model.RoleSummary, error)
	GetRoleBySlug(ctx context.Context, slug string) (model.Role, error)
	ListSkills(ctx context.Context, q string, category *string) ([]model.Skill, error)
	GetSkillsBySlugs(ctx context.Context, slugs []string) (map[string]model.Skill, error)
	ListLocations(ctx context.Context, roleID *int, levels []string) ([]model.LocationCount, error)
}

type AnalyticsRepository interface {
	GetScopeTotals(ctx context.Context, roleID int, levels []string, workMode *string, location *string) (model.ScopeTotals, error)
	GetWorkModeDistribution(ctx context.Context, roleID int, levels []string, location *string) ([]model.WorkModeCount, error)
	GetTopCities(ctx context.Context, roleID int, levels []string, workMode *string, limit int) ([]model.LocationCount, error)
	GetSkillDemands(ctx context.Context, window model.AnalyticsWindow, roleID int, levels []string, workMode *string, location *string, limit int) ([]model.SkillCount, error)
	GetSourceDistribution(ctx context.Context, window model.AnalyticsWindow, roleID int, levels []string, workMode *string, location *string) ([]model.SourceCount, error)
	GetSampleJobs(ctx context.Context, window model.AnalyticsWindow, roleID int, levels []string, workMode *string, location *string, limit int) ([]model.SampleJob, error)
}

func ValidSlug(s string) bool {
	return len(s) >= 1 && len(s) <= 50 && slugPattern.MatchString(s)
}

func IsValidCategory(s string) bool {
	_, ok := validCategories[s]
	return ok
}

func IsValidWorkMode(s string) bool {
	_, ok := validWorkModes[s]
	return ok
}

// ParseLevels validates, deduplicates, and canonically orders experience levels.
func ParseLevels(raw []string, field string) ([]api.ExperienceLevel, []string, error) {
	if len(raw) == 0 {
		return []api.ExperienceLevel{}, nil, nil
	}
	seen := make(map[api.ExperienceLevel]bool, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(strings.ToLower(item))
		if trimmed == "" {
			continue
		}
		lvl := api.ExperienceLevel(trimmed)
		switch lvl {
		case api.Intern, api.Entry, api.Mid, api.Senior:
			seen[lvl] = true
		default:
			return nil, nil, model.NewValidationError(model.FieldError{
				Field:   field,
				Message: "must be a subset of intern, entry, mid, senior",
			})
		}
	}
	apiOut := make([]api.ExperienceLevel, 0, len(seen))
	strOut := make([]string, 0, len(seen))
	for _, lvl := range validLevelOrder {
		if seen[lvl] {
			apiOut = append(apiOut, lvl)
			strOut = append(strOut, string(lvl))
		}
	}
	return apiOut, strOut, nil
}

// Round2 rounds half away from zero to 2 decimal places (SRS §0.1).
func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func Pct(num, denom int) float64 {
	if denom <= 0 || num <= 0 {
		return 0
	}
	return Round2((float64(num) / float64(denom)) * 100)
}

func buildFreshnessMeta(w model.AnalyticsWindow, staleAfter time.Duration, now time.Time) api.FreshnessMeta {
	endUTC := w.WindowEnd.UTC()
	startUTC := w.WindowStart.UTC()
	return api.FreshnessMeta{
		DataAsOf:    endUTC,
		WindowStart: startUTC,
		WindowEnd:   endUTC,
		DataStale:   now.UTC().Sub(endUTC) > staleAfter,
	}
}

func buildAnalyticsMeta(
	w model.AnalyticsWindow,
	totals model.ScopeTotals,
	lowSampleThreshold int,
	staleAfter time.Duration,
	now time.Time,
) api.AnalyticsMeta {
	f := buildFreshnessMeta(w, staleAfter, now)
	return api.AnalyticsMeta{
		DataAsOf:          f.DataAsOf,
		WindowStart:       f.WindowStart,
		WindowEnd:         f.WindowEnd,
		DataStale:         f.DataStale,
		TotalJobs:         totals.TotalJobs,
		TotalJobsAnalyzed: totals.TotalJobsAnalyzed,
		LowSampleWarning:  totals.TotalJobsAnalyzed < lowSampleThreshold,
	}
}
