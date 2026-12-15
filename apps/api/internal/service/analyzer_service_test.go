package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"skillradar/api/internal/model"
)

type fakeRefRepo struct {
	window    model.AnalyticsWindow
	roles     map[string]model.Role
	roleList  []model.RoleSummary
	skills    map[string]model.Skill
	locations []model.LocationCount
}

func (f *fakeRefRepo) GetWindow(context.Context) (model.AnalyticsWindow, error) {
	return f.window, nil
}

func (f *fakeRefRepo) ListRoles(context.Context) ([]model.RoleSummary, error) {
	return f.roleList, nil
}

func (f *fakeRefRepo) GetRoleBySlug(_ context.Context, slug string) (model.Role, error) {
	r, ok := f.roles[slug]
	if !ok {
		return model.Role{}, model.ErrRoleNotFound
	}
	return r, nil
}

func (f *fakeRefRepo) ListSkills(context.Context, string, *string) ([]model.Skill, error) {
	out := make([]model.Skill, 0, len(f.skills))
	for _, s := range f.skills {
		out = append(out, s)
	}
	return out, nil
}

func (f *fakeRefRepo) GetSkillsBySlugs(_ context.Context, slugs []string) (map[string]model.Skill, error) {
	out := make(map[string]model.Skill)
	for _, slug := range slugs {
		if sk, ok := f.skills[slug]; ok {
			out[slug] = sk
		}
	}
	return out, nil
}

func (f *fakeRefRepo) ListLocations(context.Context, *int, []string) ([]model.LocationCount, error) {
	return f.locations, nil
}

type fakeAnalyticsRepo struct {
	totalsByKey   map[string]model.ScopeTotals
	demandsByKey  map[string][]model.SkillCount
	workModeCount []model.WorkModeCount
	topCities     []model.LocationCount
	sourceCounts  []model.SourceCount
	sampleJobs    []model.SampleJob
}

func scopeKey(roleID int, levels []string) string {
	return fmt.Sprintf("%d|%v", roleID, levels)
}

func (f *fakeAnalyticsRepo) GetScopeTotals(_ context.Context, roleID int, levels []string, _ *string, _ *string) (model.ScopeTotals, error) {
	if t, ok := f.totalsByKey[scopeKey(roleID, levels)]; ok {
		return t, nil
	}
	return f.totalsByKey[fmt.Sprintf("%d", roleID)], nil
}

func (f *fakeAnalyticsRepo) GetWorkModeDistribution(context.Context, int, []string, *string) ([]model.WorkModeCount, error) {
	return f.workModeCount, nil
}

func (f *fakeAnalyticsRepo) GetTopCities(context.Context, int, []string, *string, int) ([]model.LocationCount, error) {
	return f.topCities, nil
}

func (f *fakeAnalyticsRepo) GetSkillDemands(_ context.Context, _ model.AnalyticsWindow, roleID int, levels []string, _ *string, _ *string, limit int) ([]model.SkillCount, error) {
	items, ok := f.demandsByKey[scopeKey(roleID, levels)]
	if !ok {
		items = f.demandsByKey[fmt.Sprintf("%d", roleID)]
	}
	if limit > 0 && len(items) > limit {
		return items[:limit], nil
	}
	return items, nil
}

func (f *fakeAnalyticsRepo) GetSourceDistribution(context.Context, model.AnalyticsWindow, int, []string, *string, *string) ([]model.SourceCount, error) {
	return f.sourceCounts, nil
}

func (f *fakeAnalyticsRepo) GetSampleJobs(_ context.Context, _ model.AnalyticsWindow, _ int, _ []string, _ *string, _ *string, limit int) ([]model.SampleJob, error) {
	if limit > 0 && len(f.sampleJobs) > limit {
		return f.sampleJobs[:limit], nil
	}
	return f.sampleJobs, nil
}

func makeAnalyzerFixture() (*AnalyzerService, *fakeRefRepo, *fakeAnalyticsRepo) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	skills := make(map[string]model.Skill)
	demands := make([]model.SkillCount, 0, 18)

	// 18 skills: ranks 1..14 have counts 100..87; ranks 15..17 tie at count 50 (slug-a, slug-b, slug-c); rank 18 has count 10.
	for i := 1; i <= 14; i++ {
		slug := fmt.Sprintf("skill-%02d", i)
		sk := model.Skill{ID: i, Slug: slug, Name: slug, Category: "language"}
		skills[slug] = sk
		demands = append(demands, model.SkillCount{
			SkillSlug:   slug,
			SkillName:   slug,
			Category:    "language",
			DemandCount: 101 - i, // 100..87
		})
	}
	for i, slug := range []string{"tie-c", "tie-a", "tie-b"} {
		sk := model.Skill{ID: 15 + i, Slug: slug, Name: slug, Category: "tool"}
		skills[slug] = sk
		demands = append(demands, model.SkillCount{
			SkillSlug:   slug,
			SkillName:   slug,
			Category:    "tool",
			DemandCount: 50,
		})
	}
	extra := model.Skill{ID: 20, Slug: "rust", Name: "Rust", Category: "language"}
	skills[extra.Slug] = extra
	demands = append(demands, model.SkillCount{
		SkillSlug:   "rust",
		SkillName:   "Rust",
		Category:    "language",
		DemandCount: 10,
	})

	ref := &fakeRefRepo{
		window: model.AnalyticsWindow{
			WindowStart: now.Add(-90 * 24 * time.Hour),
			WindowEnd:   now.Add(-24 * time.Hour),
		},
		roles: map[string]model.Role{
			"swe":        {ID: 1, Slug: "swe", Name: "Software Engineer"},
			"empty-role": {ID: 2, Slug: "empty-role", Name: "Empty Role"},
			"small-role": {ID: 3, Slug: "small-role", Name: "Small Role"},
		},
		skills: skills,
	}

	ar := &fakeAnalyticsRepo{
		totalsByKey: map[string]model.ScopeTotals{
			"1":                             {TotalJobs: 200, TotalJobsAnalyzed: 200},
			scopeKey(1, []string{"intern"}): {TotalJobs: 30, TotalJobsAnalyzed: 30},
			"2":                             {TotalJobs: 0, TotalJobsAnalyzed: 0},
			"3":                             {TotalJobs: 6, TotalJobsAnalyzed: 6},
		},
		demandsByKey: map[string][]model.SkillCount{
			"1": demands,
			scopeKey(1, []string{"intern"}): {
				{SkillSlug: "skill-02", SkillName: "skill-02", Category: "language", DemandCount: 20},
				{SkillSlug: "skill-01", SkillName: "skill-01", Category: "language", DemandCount: 10},
			},
			"2": nil,
			"3": {
				{SkillSlug: "skill-01", SkillName: "skill-01", Category: "language", DemandCount: 4},
				{SkillSlug: "skill-02", SkillName: "skill-02", Category: "language", DemandCount: 2},
			},
		},
	}

	svc := NewAnalyzerService(ref, ar, nil, 10, 240*time.Hour)
	svc.now = func() time.Time { return now }
	return svc, ref, ar
}

func TestAnalyzerAllTop15AndOutsideSkillCapsAt100(t *testing.T) {
	svc, _, _ := makeAnalyzerFixture()

	owned := make([]string, 0, 17)
	for i := 1; i <= 14; i++ {
		owned = append(owned, fmt.Sprintf("skill-%02d", i))
	}
	// tie-a wins rank 15 deterministically over tie-b and tie-c.
	// Also pass duplicate + whitespace + outside-top-15 skill ("rust") + unknown skill ("ghost").
	owned = append(owned, "  TIE-A ", "tie-a", "rust", "ghost")

	resp, err := svc.Analyze(context.Background(), AnalyzeInput{
		RoleSlug:   "swe",
		SkillSlugs: owned,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Data.MatchScore != 100 {
		t.Fatalf("expected match_score=100, got %v", resp.Data.MatchScore)
	}
	if len(resp.Data.MatchedSkills) != 15 {
		t.Fatalf("expected 15 matched skills, got %d", len(resp.Data.MatchedSkills))
	}
	if resp.Data.MatchedSkills[14].SkillSlug != "tie-a" {
		t.Fatalf("expected rank 15 tie-break winner tie-a, got %s", resp.Data.MatchedSkills[14].SkillSlug)
	}
	if len(resp.Data.MissingPrioritySkills) != 0 {
		t.Fatalf("expected 0 missing skills, got %d", len(resp.Data.MissingPrioritySkills))
	}
	if len(resp.Data.OtherOwnedSkills) != 1 || resp.Data.OtherOwnedSkills[0].SkillSlug != "rust" {
		t.Fatalf("expected rust in other_owned_skills, got %+v", resp.Data.OtherOwnedSkills)
	}
	if len(resp.Data.IgnoredSkillSlugs) != 1 || resp.Data.IgnoredSkillSlugs[0] != "ghost" {
		t.Fatalf("expected ghost in ignored_skill_slugs, got %+v", resp.Data.IgnoredSkillSlugs)
	}
}

func TestAnalyzerEmptyAndZeroJobRole(t *testing.T) {
	svc, _, _ := makeAnalyzerFixture()

	// Empty skill list on populated role -> 0.00
	resp, err := svc.Analyze(context.Background(), AnalyzeInput{
		RoleSlug:   "swe",
		SkillSlugs: []string{},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Data.MatchScore != 0 {
		t.Fatalf("expected 0 match score, got %v", resp.Data.MatchScore)
	}
	if len(resp.Data.MissingPrioritySkills) != 15 {
		t.Fatalf("expected 15 missing skills, got %d", len(resp.Data.MissingPrioritySkills))
	}

	// Zero-job role -> 0.00, no panic, low_sample_warning = true
	zeroResp, err := svc.Analyze(context.Background(), AnalyzeInput{
		RoleSlug:   "empty-role",
		SkillSlugs: []string{"skill-01"},
	})
	if err != nil {
		t.Fatalf("unexpected error on zero-job role: %v", err)
	}
	if zeroResp.Data.MatchScore != 0 {
		t.Fatalf("expected 0 match score on zero-job role, got %v", zeroResp.Data.MatchScore)
	}
	if !zeroResp.Meta.LowSampleWarning {
		t.Fatal("expected low_sample_warning=true on zero-job role")
	}
	if len(zeroResp.Data.MissingPrioritySkills) != 0 {
		t.Fatalf("expected empty missing_priority_skills, got %d", len(zeroResp.Data.MissingPrioritySkills))
	}
}

func TestAnalyzerFewerThan15SkillsAndRounding(t *testing.T) {
	svc, _, _ := makeAnalyzerFixture()

	// small-role has 2 skills: skill-01 (4), skill-02 (2) -> total 6. Owning skill-02 = 2/6*100 = 33.33%.
	resp, err := svc.Analyze(context.Background(), AnalyzeInput{
		RoleSlug:   "small-role",
		SkillSlugs: []string{"skill-02"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Data.MatchScore != 33.33 {
		t.Fatalf("expected match_score=33.33, got %v", resp.Data.MatchScore)
	}
	if !resp.Meta.LowSampleWarning {
		t.Fatal("expected low_sample_warning=true for 6 jobs (< 10)")
	}
}

func TestAnalyzerLevelFilterAndMalformedSlug(t *testing.T) {
	svc, _, _ := makeAnalyzerFixture()

	// For intern scope, skill-02 (20) + skill-01 (10) = 30 -> owning skill-02 = 66.67%
	resp, err := svc.Analyze(context.Background(), AnalyzeInput{
		RoleSlug:   "swe",
		SkillSlugs: []string{"skill-02"},
		Levels:     []string{"intern"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Data.MatchScore != 66.67 {
		t.Fatalf("expected match_score=66.67 for intern filter, got %v", resp.Data.MatchScore)
	}

	// Malformed slug -> ValidationError
	_, err = svc.Analyze(context.Background(), AnalyzeInput{
		RoleSlug:   "swe",
		SkillSlugs: []string{"not valid!"},
	})
	var valErr *model.ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for malformed slug, got %v", err)
	}
}
