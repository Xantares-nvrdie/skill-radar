package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/api/internal/model"
)

const windowCacheTTL = 60 * time.Second

type ReferenceRepo struct {
	pool *pgxpool.Pool

	windowMu      sync.Mutex
	cachedWindow  model.AnalyticsWindow
	windowExpires time.Time
}

func NewReferenceRepo(pool *pgxpool.Pool) *ReferenceRepo {
	return &ReferenceRepo{pool: pool}
}

func (r *ReferenceRepo) GetWindow(ctx context.Context) (model.AnalyticsWindow, error) {
	r.windowMu.Lock()
	if time.Now().Before(r.windowExpires) && !r.cachedWindow.WindowEnd.IsZero() {
		w := r.cachedWindow
		r.windowMu.Unlock()
		return w, nil
	}
	r.windowMu.Unlock()

	var w model.AnalyticsWindow
	err := r.pool.QueryRow(ctx, `
		SELECT window_start, window_end
		  FROM mv_analytics_window
		 WHERE id = 1
	`).Scan(&w.WindowStart, &w.WindowEnd)
	if err != nil {
		return model.AnalyticsWindow{}, fmt.Errorf("query mv_analytics_window: %w", err)
	}

	r.windowMu.Lock()
	r.cachedWindow = w
	r.windowExpires = time.Now().Add(windowCacheTTL)
	r.windowMu.Unlock()

	return w, nil
}

func (r *ReferenceRepo) ListRoles(ctx context.Context) ([]model.RoleSummary, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT r.slug,
		       r.name,
		       r.display_order,
		       COALESCE(SUM(s.job_count), 0)::INT          AS total_jobs,
		       COALESCE(SUM(s.analyzed_job_count), 0)::INT AS total_jobs_analyzed
		  FROM roles r
		  LEFT JOIN mv_job_stats s ON s.role_id = r.id
		 WHERE r.is_active = TRUE
		 GROUP BY r.id, r.slug, r.name, r.display_order
		 ORDER BY r.display_order ASC, r.slug ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()

	out := make([]model.RoleSummary, 0)
	for rows.Next() {
		var item model.RoleSummary
		if err := rows.Scan(
			&item.Slug,
			&item.Name,
			&item.DisplayOrder,
			&item.TotalJobs,
			&item.TotalJobsAnalyzed,
		); err != nil {
			return nil, fmt.Errorf("scan role summary: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *ReferenceRepo) GetRoleBySlug(ctx context.Context, slug string) (model.Role, error) {
	var role model.Role
	err := r.pool.QueryRow(ctx, `
		SELECT id, slug, name, display_order
		  FROM roles
		 WHERE slug = $1 AND is_active = TRUE
	`, slug).Scan(&role.ID, &role.Slug, &role.Name, &role.DisplayOrder)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Role{}, model.ErrRoleNotFound
	}
	if err != nil {
		return model.Role{}, fmt.Errorf("get role %q: %w", slug, err)
	}
	return role, nil
}

func (r *ReferenceRepo) ListSkills(ctx context.Context, q string, category *string) ([]model.Skill, error) {
	trimmedQ := strings.ToLower(strings.TrimSpace(q))

	if trimmedQ == "" {
		rows, err := r.pool.Query(ctx, `
			SELECT id, slug, name, category
			  FROM skills
			 WHERE is_active = TRUE
			   AND ($1::text IS NULL OR category = $1)
			 ORDER BY name ASC, slug ASC
			 LIMIT 1000
		`, category)
		if err != nil {
			return nil, fmt.Errorf("list skills: %w", err)
		}
		defer rows.Close()
		return scanSkills(rows)
	}

	likePattern := "%" + escapeLike(trimmedQ) + "%"
	prefixPattern := escapeLike(trimmedQ) + "%"
	rows, err := r.pool.Query(ctx, `
		WITH matched AS (
			SELECT s.id,
			       s.slug,
			       s.name,
			       s.category,
			       MIN(
			           CASE
			               WHEN LOWER(s.slug) = $1 OR LOWER(s.name) = $1 OR LOWER(sa.alias) = $1 THEN 0
			               WHEN LOWER(s.slug) LIKE $2 ESCAPE '\' OR LOWER(s.name) LIKE $2 ESCAPE '\' OR LOWER(sa.alias) LIKE $2 ESCAPE '\' THEN 1
			               ELSE 2
			           END
			       ) AS match_rank
			  FROM skills s
			  LEFT JOIN skill_aliases sa ON sa.skill_id = s.id
			 WHERE s.is_active = TRUE
			   AND ($4::text IS NULL OR s.category = $4)
			   AND (
			       LOWER(s.slug) LIKE $3 ESCAPE '\'
			       OR LOWER(s.name) LIKE $3 ESCAPE '\'
			       OR LOWER(sa.alias) LIKE $3 ESCAPE '\'
			   )
			 GROUP BY s.id, s.slug, s.name, s.category
		)
		SELECT id, slug, name, category
		  FROM matched
		 ORDER BY match_rank ASC, name ASC, slug ASC
		 LIMIT 20
	`, trimmedQ, prefixPattern, likePattern, category)
	if err != nil {
		return nil, fmt.Errorf("search skills: %w", err)
	}
	defer rows.Close()
	return scanSkills(rows)
}

func (r *ReferenceRepo) GetSkillsBySlugs(ctx context.Context, slugs []string) (map[string]model.Skill, error) {
	out := make(map[string]model.Skill, len(slugs))
	if len(slugs) == 0 {
		return out, nil
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name, category
		  FROM skills
		 WHERE is_active = TRUE
		   AND slug = ANY($1)
	`, slugs)
	if err != nil {
		return nil, fmt.Errorf("get skills by slugs: %w", err)
	}
	defer rows.Close()

	skills, err := scanSkills(rows)
	if err != nil {
		return nil, err
	}
	for _, s := range skills {
		out[s.Slug] = s
	}
	return out, nil
}

func (r *ReferenceRepo) ListLocations(ctx context.Context, roleID *int, levels []string) ([]model.LocationCount, error) {
	var levelArg []string
	if len(levels) > 0 {
		levelArg = levels
	}

	rows, err := r.pool.Query(ctx, `
		SELECT location, SUM(job_count)::INT AS job_count
		  FROM mv_job_stats
		 WHERE location <> 'Unknown'
		   AND ($1::int    IS NULL OR role_id = $1)
		   AND ($2::text[] IS NULL OR experience_level = ANY($2))
		 GROUP BY location
		HAVING SUM(job_count) > 0
		 ORDER BY job_count DESC, location ASC
	`, roleID, levelArg)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}
	defer rows.Close()

	out := make([]model.LocationCount, 0)
	for rows.Next() {
		var item model.LocationCount
		if err := rows.Scan(&item.Location, &item.JobCount); err != nil {
			return nil, fmt.Errorf("scan location: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanSkills(rows pgx.Rows) ([]model.Skill, error) {
	out := make([]model.Skill, 0)
	for rows.Next() {
		var s model.Skill
		if err := rows.Scan(&s.ID, &s.Slug, &s.Name, &s.Category); err != nil {
			return nil, fmt.Errorf("scan skill: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
