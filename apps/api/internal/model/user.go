package model

import "time"

type User struct {
	ID                string
	Email             string
	PasswordHash      string
	FullName          string
	PasswordChangedAt time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type RefreshToken struct {
	ID              string
	UserID          string
	FamilyID        string
	TokenHash       string
	ExpiresAt       time.Time
	FamilyExpiresAt time.Time
	RevokedAt       *time.Time
	RevokedReason   *string
	ReplacedBy      *string
	CreatedAt       time.Time
}

type Bookmark struct {
	RoleSlug          string
	RoleName          string
	TotalJobs         int
	TotalJobsAnalyzed int
	CreatedAt         time.Time
}

type HistorySkillSnapshot struct {
	SkillSlug        string  `json:"skill_slug"`
	SkillName        string  `json:"skill_name"`
	Category         string  `json:"category"`
	DemandCount      int     `json:"demand_count"`
	DemandPercentage float64 `json:"demand_percentage"`
}

type HistoryRecord struct {
	ID                    int64
	RoleSlug              string
	RoleName              string
	Levels                []string
	TopN                  int
	MatchScore            float64
	InputSkillSlugs       []string
	MatchedSkills         []HistorySkillSnapshot
	MissingPrioritySkills []HistorySkillSnapshot
	DataAsOf              time.Time
	CreatedAt             time.Time
}
