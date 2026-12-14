package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"
)

type rolesFile struct {
	Roles []roleEntry `yaml:"roles"`
}

type roleEntry struct {
	Slug         string `yaml:"slug"`
	Name         string `yaml:"name"`
	DisplayOrder int16  `yaml:"display_order"`
}

type skillsFile struct {
	Skills []skillEntry `yaml:"skills"`
}

type skillEntry struct {
	Slug     string       `yaml:"slug"`
	Name     string       `yaml:"name"`
	Category string       `yaml:"category"`
	Aliases  []aliasEntry `yaml:"aliases"`
	Implies  []string     `yaml:"implies"`
}

type aliasEntry struct {
	Alias         string `yaml:"alias"`
	CaseSensitive bool   `yaml:"case_sensitive"`
}

func main() {
	taxonomyDir := flag.String("taxonomy", "../../data/taxonomy", "path to taxonomy YAML directory")
	withDummyJobs := flag.Bool("with-dummy-jobs", false, "insert synthetic dev jobs and refresh MVs (forbidden in production)")
	flag.Parse()

	if *withDummyJobs && strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production") {
		slog.Error("--with-dummy-jobs is forbidden when APP_ENV=production")
		os.Exit(1)
	}

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}

	roles, skills, err := loadTaxonomy(*taxonomyDir)
	if err != nil {
		slog.Error("failed to load taxonomy", slog.String("error", err.Error()))
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		slog.Error("failed to connect to database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	if err := syncTaxonomy(ctx, pool, roles, skills); err != nil {
		slog.Error("failed to sync taxonomy", slog.String("error", err.Error()))
		os.Exit(1)
	}
	slog.Info("taxonomy synced", slog.Int("roles", len(roles)), slog.Int("skills", len(skills)))

	if *withDummyJobs {
		if err := seedDummyJobs(ctx, pool); err != nil {
			slog.Error("failed to seed dummy jobs", slog.String("error", err.Error()))
			os.Exit(1)
		}
		slog.Info("dummy jobs seeded and materialized views refreshed")
	}
}

func loadTaxonomy(dir string) ([]roleEntry, []skillEntry, error) {
	taxFS := os.DirFS(dir)
	rolesRaw, err := fs.ReadFile(taxFS, "roles.yaml")
	if err != nil {
		return nil, nil, fmt.Errorf("read roles.yaml: %w", err)
	}
	var rf rolesFile
	if err := yaml.Unmarshal(rolesRaw, &rf); err != nil {
		return nil, nil, fmt.Errorf("parse roles.yaml: %w", err)
	}

	skillsRaw, err := fs.ReadFile(taxFS, "skills.yaml")
	if err != nil {
		return nil, nil, fmt.Errorf("read skills.yaml: %w", err)
	}
	var sf skillsFile
	if err := yaml.Unmarshal(skillsRaw, &sf); err != nil {
		return nil, nil, fmt.Errorf("parse skills.yaml: %w", err)
	}

	// Pre-validate globally unique case-insensitive aliases before touching DB.
	seenAliases := make(map[string]string)
	for _, s := range sf.Skills {
		for _, a := range s.Aliases {
			key := strings.ToLower(strings.TrimSpace(a.Alias))
			if key == "" {
				return nil, nil, fmt.Errorf("empty alias in skill %q", s.Slug)
			}
			if prev, exists := seenAliases[key]; exists {
				return nil, nil, fmt.Errorf("alias collision %q between %q and %q", a.Alias, prev, s.Slug)
			}
			seenAliases[key] = s.Slug
		}
	}

	return rf.Roles, sf.Skills, nil
}

func syncTaxonomy(ctx context.Context, pool *pgxpool.Pool, roles []roleEntry, skills []skillEntry) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	roleSlugs := make([]string, 0, len(roles))
	for _, r := range roles {
		roleSlugs = append(roleSlugs, r.Slug)
		_, err := tx.Exec(ctx, `
			INSERT INTO roles (slug, name, display_order, is_active)
			VALUES ($1, $2, $3, TRUE)
			ON CONFLICT (slug) DO UPDATE
			   SET name = EXCLUDED.name,
			       display_order = EXCLUDED.display_order,
			       is_active = TRUE
		`, r.Slug, r.Name, r.DisplayOrder)
		if err != nil {
			return fmt.Errorf("upsert role %q: %w", r.Slug, err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE roles SET is_active = FALSE WHERE NOT (slug = ANY($1))`, roleSlugs); err != nil {
		return fmt.Errorf("deactivate removed roles: %w", err)
	}

	skillIDs := make(map[string]int, len(skills))
	skillSlugs := make([]string, 0, len(skills))
	for _, s := range skills {
		skillSlugs = append(skillSlugs, s.Slug)
		var id int
		err := tx.QueryRow(ctx, `
			INSERT INTO skills (slug, name, category, is_active)
			VALUES ($1, $2, $3, TRUE)
			ON CONFLICT (slug) DO UPDATE
			   SET name = EXCLUDED.name,
			       category = EXCLUDED.category,
			       is_active = TRUE
			RETURNING id
		`, s.Slug, s.Name, s.Category).Scan(&id)
		if err != nil {
			return fmt.Errorf("upsert skill %q: %w", s.Slug, err)
		}
		skillIDs[s.Slug] = id
	}
	if _, err := tx.Exec(ctx, `UPDATE skills SET is_active = FALSE WHERE NOT (slug = ANY($1))`, skillSlugs); err != nil {
		return fmt.Errorf("deactivate removed skills: %w", err)
	}

	// Full sync aliases and implications inside the transaction so edits are reflected cleanly.
	if _, err := tx.Exec(ctx, `DELETE FROM skill_aliases`); err != nil {
		return fmt.Errorf("clear skill_aliases: %w", err)
	}
	for _, s := range skills {
		sid := skillIDs[s.Slug]
		for _, a := range s.Aliases {
			if _, err := tx.Exec(ctx, `
				INSERT INTO skill_aliases (skill_id, alias, case_sensitive)
				VALUES ($1, $2, $3)
			`, sid, strings.TrimSpace(a.Alias), a.CaseSensitive); err != nil {
				return fmt.Errorf("insert alias %q for %q: %w", a.Alias, s.Slug, err)
			}
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM skill_implications`); err != nil {
		return fmt.Errorf("clear skill_implications: %w", err)
	}
	for _, s := range skills {
		sid := skillIDs[s.Slug]
		for _, impSlug := range s.Implies {
			impID, ok := skillIDs[impSlug]
			if !ok {
				return fmt.Errorf("skill %q implies unknown skill %q", s.Slug, impSlug)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO skill_implications (skill_id, implied_skill_id)
				VALUES ($1, $2)
				ON CONFLICT DO NOTHING
			`, sid, impID); err != nil {
				return fmt.Errorf("insert implication %q -> %q: %w", s.Slug, impSlug, err)
			}
		}
	}

	return tx.Commit(ctx)
}

func seedDummyJobs(ctx context.Context, pool *pgxpool.Pool) error {
	roleIDs, err := fetchIDMap(ctx, pool, `SELECT slug, id FROM roles WHERE is_active = TRUE`)
	if err != nil {
		return err
	}
	skillIDs, err := fetchIDMap(ctx, pool, `SELECT slug, id FROM skills WHERE is_active = TRUE`)
	if err != nil {
		return err
	}
	if len(roleIDs) == 0 || len(skillIDs) == 0 {
		return errors.New("taxonomy must be seeded before inserting dummy jobs")
	}

	roleSkillPools := map[string][]string{
		"swe":            {"javascript", "typescript", "react", "nextjs", "nodejs", "go", "python", "sql", "postgresql", "docker", "git", "rest-api"},
		"data-analyst":   {"sql", "python", "excel", "tableau", "power-bi", "looker-studio", "bigquery", "pandas", "postgresql"},
		"data-scientist": {"python", "sql", "pandas", "scikit-learn", "pytorch", "tensorflow", "bigquery", "docker", "git"},
		"pm":             {"jira", "product-roadmap", "prd", "agile-scrum", "sql", "figma", "excel", "user-research"},
		"ui-ux":          {"figma", "wireframing", "prototyping", "design-system", "user-research", "agile-scrum"},
	}

	levels := []string{"intern", "entry", "mid", "senior", "unknown"}
	workModes := []string{"WFO", "Hybrid", "Remote", "Unknown"}
	cities := []string{"Jakarta", "Bandung", "Surabaya", "Yogyakarta", "Tangerang", "Denpasar"}
	companies := []string{"Nusantara Tech", "Garuda Digital", "Merdeka Labs", "Karya Cloud", "Surya Data"}
	roleOrder := []string{"swe", "data-analyst", "data-scientist", "pm", "ui-ux"}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	for i := range 200 {
		roleSlug := roleOrder[i%len(roleOrder)]
		roleID, ok := roleIDs[roleSlug]
		if !ok {
			continue
		}
		level := levels[i%len(levels)]
		mode := workModes[(i/len(roleOrder))%len(workModes)]
		city := cities[(i/2)%len(cities)]
		company := companies[i%len(companies)]
		title := fmt.Sprintf("Synthetic %s #%03d (%s)", strings.ToUpper(roleSlug), i+1, level)
		sum := sha256.Sum256([]byte(fmt.Sprintf("dummy|%s|%s|%s|%d", company, title, city, i)))
		extHash := hex.EncodeToString(sum[:])
		seenAt := now.Add(-time.Duration(i%60) * 24 * time.Hour)

		var jobID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO jobs (
				external_hash, source_platform, origin_platform, title, company,
				role_id, experience_level, location, location_raw, work_mode,
				first_seen_at, last_seen_at
			)
			VALUES ($1, 'seed', 'Synthetic', $2, $3, $4, $5, $6, $6, $7, $8, $8)
			ON CONFLICT (external_hash) DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at
			RETURNING id
		`, extHash, title, company, roleID, level, city, mode, seenAt).Scan(&jobID)
		if err != nil {
			return fmt.Errorf("upsert dummy job %d: %w", i, err)
		}

		poolSlugs := roleSkillPools[roleSlug]
		count := 3 + (i % 4)
		for j := range count {
			sSlug := poolSlugs[(i+j)%len(poolSlugs)]
			if sid, ok := skillIDs[sSlug]; ok {
				if _, err := tx.Exec(ctx, `
					INSERT INTO job_skills (job_id, skill_id) VALUES ($1, $2) ON CONFLICT DO NOTHING
				`, jobID, sid); err != nil {
					return fmt.Errorf("insert dummy job_skill: %w", err)
				}
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Refresh all 3 MVs in one transaction (SRS §7.3).
	mvTx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = mvTx.Rollback(ctx) }()
	for _, stmt := range []string{
		`REFRESH MATERIALIZED VIEW CONCURRENTLY mv_analytics_window`,
		`REFRESH MATERIALIZED VIEW CONCURRENTLY mv_job_stats`,
		`REFRESH MATERIALIZED VIEW CONCURRENTLY mv_skill_demand`,
	} {
		if _, err := mvTx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	return mvTx.Commit(ctx)
}

func fetchIDMap(ctx context.Context, pool *pgxpool.Pool, query string) (map[string]int, error) {
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]int)
	for rows.Next() {
		var slug string
		var id int
		if err := rows.Scan(&slug, &id); err != nil {
			return nil, err
		}
		out[slug] = id
	}
	return out, rows.Err()
}
