package model

import "time"

type AnalyticsWindow struct {
	WindowStart time.Time
	WindowEnd   time.Time
}

type Role struct {
	ID           int
	Slug         string
	Name         string
	DisplayOrder int
}

type RoleSummary struct {
	Slug              string
	Name              string
	DisplayOrder      int
	TotalJobs         int
	TotalJobsAnalyzed int
}

type Skill struct {
	ID       int
	Slug     string
	Name     string
	Category string
}

type LocationCount struct {
	Location string
	JobCount int
}

type WorkModeCount struct {
	WorkMode string
	JobCount int
}

type ScopeTotals struct {
	TotalJobs         int
	TotalJobsAnalyzed int
}

type SkillCount struct {
	SkillSlug   string
	SkillName   string
	Category    string
	DemandCount int
}
