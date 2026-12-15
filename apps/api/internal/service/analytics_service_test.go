package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"skillradar/api/internal/api"
	"skillradar/api/internal/model"
)

func TestAnalyticsOverviewAllWorkModeBucketsAndValidation(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	ref := &fakeRefRepo{
		window: model.AnalyticsWindow{
			WindowStart: now.Add(-90 * 24 * time.Hour),
			WindowEnd:   now.Add(-2 * time.Hour),
		},
		roles: map[string]model.Role{
			"swe": {ID: 1, Slug: "swe", Name: "Software Engineer"},
		},
	}
	ar := &fakeAnalyticsRepo{
		totalsByKey: map[string]model.ScopeTotals{
			"1": {TotalJobs: 50, TotalJobsAnalyzed: 40},
		},
		demandsByKey: map[string][]model.SkillCount{
			"1": {
				{SkillSlug: "go", SkillName: "Go", Category: "language", DemandCount: 20},
			},
		},
		workModeCount: []model.WorkModeCount{
			{WorkMode: "Remote", JobCount: 15},
			{WorkMode: "WFO", JobCount: 35},
		},
		topCities: []model.LocationCount{
			{Location: "Jakarta", JobCount: 30},
		},
	}

	svc := NewAnalyticsService(ref, ar, nil, 10, 240*time.Hour)
	svc.now = func() time.Time { return now }

	resp, err := svc.GetOverview(context.Background(), OverviewInput{RoleSlug: "swe"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Data.WorkModeDistribution) != 4 {
		t.Fatalf("expected all 4 work mode buckets, got %d", len(resp.Data.WorkModeDistribution))
	}
	if resp.Data.WorkModeDistribution[0].WorkMode != api.WorkModeBucketWFO || resp.Data.WorkModeDistribution[0].Percentage != 70 {
		t.Fatalf("unexpected WFO bucket: %+v", resp.Data.WorkModeDistribution[0])
	}
	if resp.Data.WorkModeDistribution[1].WorkMode != api.WorkModeBucketHybrid || resp.Data.WorkModeDistribution[1].JobCount != 0 {
		t.Fatalf("expected 0-count Hybrid bucket, got %+v", resp.Data.WorkModeDistribution[1])
	}
	if len(resp.Data.TopSkills) != 1 || resp.Data.TopSkills[0].Rank != 1 || resp.Data.TopSkills[0].DemandPercentage != 50 {
		t.Fatalf("unexpected top skills: %+v", resp.Data.TopSkills)
	}

	// Invalid limit
	badLimit := 3
	_, err = svc.GetOverview(context.Background(), OverviewInput{RoleSlug: "swe", Limit: &badLimit})
	var valErr *model.ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for limit=3, got %v", err)
	}

	// Unknown role
	_, err = svc.GetOverview(context.Background(), OverviewInput{RoleSlug: "unknown"})
	if !errors.Is(err, model.ErrRoleNotFound) {
		t.Fatalf("expected ErrRoleNotFound, got %v", err)
	}
}
