package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"skillradar/api/internal/model"
)

func TestCompareRejectsSameRole(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	ref := &fakeRefRepo{
		window: model.AnalyticsWindow{WindowStart: now.Add(-90 * 24 * time.Hour), WindowEnd: now},
		roles:  map[string]model.Role{"swe": {ID: 1, Slug: "swe", Name: "Software Engineer"}},
	}
	svc := NewCompareService(ref, &fakeAnalyticsRepo{}, nil, 10, 240*time.Hour)

	_, err := svc.Compare(context.Background(), "swe", "SWE", nil)
	if !errors.Is(err, model.ErrSameRole) {
		t.Fatalf("expected ErrSameRole, got %v", err)
	}
}

func TestCompareTop20SetMathCrossRolePercentagesAndOrder(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

	// Role A has 21 skills: python (80), sql (60), tableau (50), plus a-01..a-18 (40..23).
	// Role B has 21 skills: python (90), sql (40), pytorch (70), b-01..b-17 (35..19), and tableau at rank #21 (5).
	demandsA := []model.SkillCount{
		{SkillSlug: "python", SkillName: "Python", Category: "language", DemandCount: 80},
		{SkillSlug: "sql", SkillName: "SQL", Category: "language", DemandCount: 60},
		{SkillSlug: "tableau", SkillName: "Tableau", Category: "data", DemandCount: 50},
	}
	for i := 1; i <= 18; i++ {
		demandsA = append(demandsA, model.SkillCount{
			SkillSlug:   fmt.Sprintf("a-%02d", i),
			SkillName:   fmt.Sprintf("A %02d", i),
			Category:    "tool",
			DemandCount: 41 - i,
		})
	}

	demandsB := []model.SkillCount{
		{SkillSlug: "python", SkillName: "Python", Category: "language", DemandCount: 9},
		{SkillSlug: "pytorch", SkillName: "PyTorch", Category: "ml", DemandCount: 7},
		{SkillSlug: "sql", SkillName: "SQL", Category: "language", DemandCount: 4},
	}
	for i := 1; i <= 17; i++ {
		demandsB = append(demandsB, model.SkillCount{
			SkillSlug:   fmt.Sprintf("b-%02d", i),
			SkillName:   fmt.Sprintf("B %02d", i),
			Category:    "tool",
			DemandCount: 3,
		})
	}
	// tableau is #21 in role B (outside Top 20) with count 1 out of 9 analyzed jobs = 11.11%.
	demandsB = append(demandsB, model.SkillCount{
		SkillSlug:   "tableau",
		SkillName:   "Tableau",
		Category:    "data",
		DemandCount: 1,
	})

	ref := &fakeRefRepo{
		window: model.AnalyticsWindow{
			WindowStart: now.Add(-105 * 24 * time.Hour),
			WindowEnd:   now.Add(-15 * 24 * time.Hour), // > 10 days -> data_stale = true
		},
		roles: map[string]model.Role{
			"data-analyst":   {ID: 1, Slug: "data-analyst", Name: "Data Analyst"},
			"data-scientist": {ID: 2, Slug: "data-scientist", Name: "Data Scientist"},
		},
	}
	ar := &fakeAnalyticsRepo{
		totalsByKey: map[string]model.ScopeTotals{
			"1": {TotalJobs: 100, TotalJobsAnalyzed: 100},
			"2": {TotalJobs: 9, TotalJobsAnalyzed: 9},
		},
		demandsByKey: map[string][]model.SkillCount{
			"1": demandsA,
			"2": demandsB,
		},
	}

	svc := NewCompareService(ref, ar, nil, 10, 240*time.Hour)
	svc.now = func() time.Time { return now }

	resp, err := svc.Compare(context.Background(), "data-analyst", "data-scientist", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.Data.TopN != 20 {
		t.Fatalf("expected top_n=20, got %d", resp.Data.TopN)
	}
	if resp.Data.RoleA.LowSampleWarning {
		t.Fatal("expected role_a low_sample_warning=false")
	}
	if !resp.Data.RoleB.LowSampleWarning {
		t.Fatal("expected role_b low_sample_warning=true for 9 jobs")
	}
	if !resp.Meta.DataStale {
		t.Fatal("expected data_stale=true when window_end is 15 days old")
	}

	// Shared: python (80 + 100 = 180) before sql (60 + 44.44 = 104.44)
	if len(resp.Data.SharedSkills) != 2 {
		t.Fatalf("expected 2 shared skills, got %d", len(resp.Data.SharedSkills))
	}
	if resp.Data.SharedSkills[0].SkillSlug != "python" || resp.Data.SharedSkills[1].SkillSlug != "sql" {
		t.Fatalf("unexpected shared order: %+v", resp.Data.SharedSkills)
	}

	// Unique to A: tableau is first (50%) and still carries real demand_percentage_b = 11.11% even though outside B's Top 20.
	if len(resp.Data.UniqueToRoleA) != 18 {
		t.Fatalf("expected 18 unique_to_role_a skills, got %d", len(resp.Data.UniqueToRoleA))
	}
	if resp.Data.UniqueToRoleA[0].SkillSlug != "tableau" {
		t.Fatalf("expected tableau first in unique_to_role_a, got %s", resp.Data.UniqueToRoleA[0].SkillSlug)
	}
	if resp.Data.UniqueToRoleA[0].DemandPercentageB != 11.11 {
		t.Fatalf("expected tableau demand_percentage_b=11.11, got %v", resp.Data.UniqueToRoleA[0].DemandPercentageB)
	}

	// Unique to B: pytorch first (77.78%), with demand_percentage_a = 0
	if len(resp.Data.UniqueToRoleB) != 18 {
		t.Fatalf("expected 18 unique_to_role_b skills, got %d", len(resp.Data.UniqueToRoleB))
	}
	if resp.Data.UniqueToRoleB[0].SkillSlug != "pytorch" || resp.Data.UniqueToRoleB[0].DemandPercentageA != 0 {
		t.Fatalf("unexpected first unique_to_role_b: %+v", resp.Data.UniqueToRoleB[0])
	}
}
