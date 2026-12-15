package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/api/internal/model"
)

type AnalyticsRepo struct {
	pool *pgxpool.Pool
}

func NewAnalyticsRepo(pool *pgxpool.Pool) *AnalyticsRepo {
	return &AnalyticsRepo{pool: pool}
}

func (r *AnalyticsRepo) GetScopeTotals(
	ctx context.Context,
	roleID int,
	levels []string,
	workMode *string,
	location *string,
) (model.ScopeTotals, error) {
	var levelArg []string
	if len(levels) > 0 {
		levelArg = levels
	}

	var totals model.ScopeTotals
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(job_count), 0)::INT,
		       COALESCE(SUM(analyzed_job_count), 0)::INT
		  FROM mv_job_stats
		 WHERE role_id = $1
		   AND ($2::text[] IS NULL OR experience_level = ANY($2))
		   AND ($3::text   IS NULL OR work_mode = $3)
		   AND ($4::text   IS NULL OR location = $4)
	`, roleID, levelArg, workMode, location).Scan(&totals.TotalJobs, &totals.TotalJobsAnalyzed)
	if err != nil {
		return model.ScopeTotals{}, fmt.Errorf("query scope totals: %w", err)
	}
	return totals, nil
}

// GetWorkModeDistribution computes counts across all work_mode buckets using every filter except work_mode (FR-03).
func (r *AnalyticsRepo) GetWorkModeDistribution(
	ctx context.Context,
	roleID int,
	levels []string,
	location *string,
) ([]model.WorkModeCount, error) {
	var levelArg []string
	if len(levels) > 0 {
		levelArg = levels
	}

	rows, err := r.pool.Query(ctx, `
		SELECT work_mode, SUM(job_count)::INT AS job_count
		  FROM mv_job_stats
		 WHERE role_id = $1
		   AND ($2::text[] IS NULL OR experience_level = ANY($2))
		   AND ($3::text   IS NULL OR location = $3)
		 GROUP BY work_mode
	`, roleID, levelArg, location)
	if err != nil {
		return nil, fmt.Errorf("query work mode distribution: %w", err)
	}
	defer rows.Close()

	out := make([]model.WorkModeCount, 0, 4)
	for rows.Next() {
		var item model.WorkModeCount
		if err := rows.Scan(&item.WorkMode, &item.JobCount); err != nil {
			return nil, fmt.Errorf("scan work mode count: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetTopCities returns top cities excluding Unknown/Other using every filter except location (FR-03).
func (r *AnalyticsRepo) GetTopCities(
	ctx context.Context,
	roleID int,
	levels []string,
	workMode *string,
	limit int,
) ([]model.LocationCount, error) {
	var levelArg []string
	if len(levels) > 0 {
		levelArg = levels
	}

	rows, err := r.pool.Query(ctx, `
		SELECT location, SUM(job_count)::INT AS job_count
		  FROM mv_job_stats
		 WHERE role_id = $1
		   AND location NOT IN ('Unknown', 'Other')
		   AND ($2::text[] IS NULL OR experience_level = ANY($2))
		   AND ($3::text   IS NULL OR work_mode = $3)
		 GROUP BY location
		HAVING SUM(job_count) > 0
		 ORDER BY job_count DESC, location ASC
		 LIMIT $4
	`, roleID, levelArg, workMode, limit)
	if err != nil {
		return nil, fmt.Errorf("query top cities: %w", err)
	}
	defer rows.Close()

	out := make([]model.LocationCount, 0, limit)
	for rows.Next() {
		var item model.LocationCount
		if err := rows.Scan(&item.Location, &item.JobCount); err != nil {
			return nil, fmt.Errorf("scan top city: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetSkillDemands routes unfiltered queries to mv_skill_demand and filtered queries to live aggregation (SRS §7.4).
// Pass limit <= 0 to fetch all active skills with non-zero demand in scope.
func (r *AnalyticsRepo) GetSkillDemands(
	ctx context.Context,
	window model.AnalyticsWindow,
	roleID int,
	levels []string,
	workMode *string,
	location *string,
	limit int,
) ([]model.SkillCount, error) {
	var levelArg []string
	if len(levels) > 0 {
		levelArg = levels
	}

	var limitArg *int
	if limit > 0 {
		limitArg = &limit
	}

	if workMode == nil && location == nil {
		rows, err := r.pool.Query(ctx, `
			SELECT s.slug, s.name, s.category, SUM(d.demand_count)::INT AS demand_count
			  FROM mv_skill_demand d
			  JOIN skills s ON s.id = d.skill_id AND s.is_active = TRUE
			 WHERE d.role_id = $1
			   AND ($2::text[] IS NULL OR d.experience_level = ANY($2))
			 GROUP BY s.slug, s.name, s.category
			 ORDER BY demand_count DESC, s.slug ASC
			 LIMIT $3
		`, roleID, levelArg, limitArg)
		if err != nil {
			return nil, fmt.Errorf("query mv_skill_demand: %w", err)
		}
		defer rows.Close()
		return scanSkillCounts(rows)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT s.slug, s.name, s.category, COUNT(*)::INT AS demand_count
		  FROM jobs j
		  JOIN job_skills js ON js.job_id = j.id
		  JOIN skills s      ON s.id = js.skill_id AND s.is_active = TRUE
		 WHERE j.role_id = $1
		   AND j.last_seen_at BETWEEN $2 AND $3
		   AND ($4::text   IS NULL OR j.work_mode = $4)
		   AND ($5::text   IS NULL OR j.location  = $5)
		   AND ($6::text[] IS NULL OR j.experience_level = ANY($6))
		 GROUP BY s.slug, s.name, s.category
		 ORDER BY demand_count DESC, s.slug ASC
		 LIMIT $7
	`, roleID, window.WindowStart, window.WindowEnd, workMode, location, levelArg, limitArg)
	if err != nil {
		return nil, fmt.Errorf("query live skill demand: %w", err)
	}
	defer rows.Close()
	return scanSkillCounts(rows)
}

func scanSkillCounts(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]model.SkillCount, error) {
	out := make([]model.SkillCount, 0)
	for rows.Next() {
		var item model.SkillCount
		if err := rows.Scan(&item.SkillSlug, &item.SkillName, &item.Category, &item.DemandCount); err != nil {
			return nil, fmt.Errorf("scan skill count: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetSourceDistribution returns job counts grouped by origin platform within the active window and filters.
func (r *AnalyticsRepo) GetSourceDistribution(
	ctx context.Context,
	window model.AnalyticsWindow,
	roleID int,
	levels []string,
	workMode *string,
	location *string,
) ([]model.SourceCount, error) {
	var levelArg []string
	if len(levels) > 0 {
		levelArg = levels
	}

	rows, err := r.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(TRIM(j.origin_platform), ''), j.source_platform, 'Lainnya') AS source,
		       COUNT(*)::INT AS job_count
		  FROM jobs j
		 WHERE j.role_id = $1
		   AND j.last_seen_at BETWEEN $2 AND $3
		   AND ($4::text[] IS NULL OR j.experience_level = ANY($4))
		   AND ($5::text   IS NULL OR j.work_mode = $5)
		   AND ($6::text   IS NULL OR j.location  = $6)
		 GROUP BY 1
		 ORDER BY job_count DESC, source ASC
	`, roleID, window.WindowStart, window.WindowEnd, levelArg, workMode, location)
	if err != nil {
		return nil, fmt.Errorf("query source distribution: %w", err)
	}
	defer rows.Close()

	out := make([]model.SourceCount, 0)
	for rows.Next() {
		var item model.SourceCount
		if err := rows.Scan(&item.Source, &item.JobCount); err != nil {
			return nil, fmt.Errorf("scan source count: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetSampleJobs returns the most recent matching job postings with their extracted active skills.
func (r *AnalyticsRepo) GetSampleJobs(
	ctx context.Context,
	window model.AnalyticsWindow,
	roleID int,
	levels []string,
	workMode *string,
	location *string,
	limit int,
) ([]model.SampleJob, error) {
	var levelArg []string
	if len(levels) > 0 {
		levelArg = levels
	}

	rows, err := r.pool.Query(ctx, `
		SELECT j.id,
		       j.title,
		       j.company,
		       j.location,
		       j.work_mode,
		       j.experience_level,
		       COALESCE(NULLIF(TRIM(j.origin_platform), ''), j.source_platform, 'Lainnya') AS origin_platform,
		       j.source_url,
		       COALESCE(j.posted_at, j.first_seen_at) AS posted_at,
		       COALESCE(
		         ARRAY_AGG(s.name ORDER BY s.name) FILTER (WHERE s.id IS NOT NULL),
		         ARRAY[]::text[]
		       ) AS skills
		  FROM jobs j
		  LEFT JOIN job_skills js ON js.job_id = j.id
		  LEFT JOIN skills s      ON s.id = js.skill_id AND s.is_active = TRUE
		 WHERE j.role_id = $1
		   AND j.last_seen_at BETWEEN $2 AND $3
		   AND ($4::text[] IS NULL OR j.experience_level = ANY($4))
		   AND ($5::text   IS NULL OR j.work_mode = $5)
		   AND ($6::text   IS NULL OR j.location  = $6)
		 GROUP BY j.id
		 ORDER BY COALESCE(j.posted_at, j.last_seen_at) DESC, j.id DESC
		 LIMIT $7
	`, roleID, window.WindowStart, window.WindowEnd, levelArg, workMode, location, limit)
	if err != nil {
		return nil, fmt.Errorf("query sample jobs: %w", err)
	}
	defer rows.Close()

	out := make([]model.SampleJob, 0, limit)
	for rows.Next() {
		var item model.SampleJob
		if err := rows.Scan(
			&item.ID,
			&item.Title,
			&item.Company,
			&item.Location,
			&item.WorkMode,
			&item.ExperienceLevel,
			&item.OriginPlatform,
			&item.SourceURL,
			&item.PostedAt,
			&item.Skills,
		); err != nil {
			return nil, fmt.Errorf("scan sample job: %w", err)
		}
		if item.Skills == nil {
			item.Skills = []string{}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
