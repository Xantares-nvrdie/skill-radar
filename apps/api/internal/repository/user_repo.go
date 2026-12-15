package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/api/internal/model"
)

type UserRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

func (r *UserRepo) CreateUser(ctx context.Context, email, passwordHash, fullName string) (model.User, error) {
	var u model.User
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, full_name)
		VALUES ($1, $2, $3)
		RETURNING id, email, password_hash, full_name, password_changed_at, created_at, updated_at
	`, email, passwordHash, fullName).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.PasswordChangedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.User{}, model.ErrEmailTaken
		}
		return model.User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

func (r *UserRepo) GetUserByEmail(ctx context.Context, email string) (model.User, error) {
	var u model.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, full_name, password_changed_at, created_at, updated_at
		  FROM users
		 WHERE email = $1
	`, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.PasswordChangedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("get user by email: %w", err)
	}
	return u, nil
}

func (r *UserRepo) GetUserByID(ctx context.Context, userID string) (model.User, error) {
	var u model.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, full_name, password_changed_at, created_at, updated_at
		  FROM users
		 WHERE id = $1
	`, userID).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.PasswordChangedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}

func (r *UserRepo) UpdateFullName(ctx context.Context, userID, fullName string) (model.User, error) {
	var u model.User
	err := r.pool.QueryRow(ctx, `
		UPDATE users
		   SET full_name = $1
		 WHERE id = $2
		RETURNING id, email, password_hash, full_name, password_changed_at, created_at, updated_at
	`, fullName, userID).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.PasswordChangedAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("update full_name: %w", err)
	}
	return u, nil
}

func (r *UserRepo) UpdatePassword(ctx context.Context, userID, newPasswordHash string, changedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE users
		   SET password_hash = $1,
		       password_changed_at = $2
		 WHERE id = $3
	`, newPasswordHash, changedAt, userID)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (r *UserRepo) DeleteUser(ctx context.Context, userID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (r *UserRepo) ListUserSkills(ctx context.Context, userID string) ([]model.Skill, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT s.id, s.slug, s.name, s.category
		  FROM user_skills us
		  JOIN skills s ON s.id = us.skill_id AND s.is_active = TRUE
		 WHERE us.user_id = $1
		 ORDER BY s.name ASC, s.slug ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list user skills: %w", err)
	}
	defer rows.Close()
	return scanSkills(rows)
}

func (r *UserRepo) ReplaceUserSkills(ctx context.Context, userID string, skillIDs []int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin replace user skills tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM user_skills WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("clear user skills: %w", err)
	}
	for _, sid := range skillIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_skills (user_id, skill_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, userID, sid); err != nil {
			return fmt.Errorf("insert user skill %d: %w", sid, err)
		}
	}
	return tx.Commit(ctx)
}

func (r *UserRepo) ListBookmarks(ctx context.Context, userID string) ([]model.Bookmark, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT r.slug,
		       r.name,
		       COALESCE(SUM(s.job_count), 0)::INT          AS total_jobs,
		       COALESCE(SUM(s.analyzed_job_count), 0)::INT AS total_jobs_analyzed,
		       ub.created_at
		  FROM user_bookmarks ub
		  JOIN roles r ON r.id = ub.role_id AND r.is_active = TRUE
		  LEFT JOIN mv_job_stats s ON s.role_id = r.id
		 WHERE ub.user_id = $1
		 GROUP BY r.id, r.slug, r.name, ub.created_at
		 ORDER BY ub.created_at DESC, r.slug ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list bookmarks: %w", err)
	}
	defer rows.Close()

	out := make([]model.Bookmark, 0)
	for rows.Next() {
		var b model.Bookmark
		if err := rows.Scan(&b.RoleSlug, &b.RoleName, &b.TotalJobs, &b.TotalJobsAnalyzed, &b.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan bookmark: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *UserRepo) AddBookmark(ctx context.Context, userID string, roleID int) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO user_bookmarks (user_id, role_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id, role_id) DO NOTHING
	`, userID, roleID)
	if err != nil {
		return fmt.Errorf("add bookmark: %w", err)
	}
	return nil
}

func (r *UserRepo) RemoveBookmark(ctx context.Context, userID, roleSlug string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM user_bookmarks ub
		 USING roles r
		 WHERE ub.role_id = r.id
		   AND ub.user_id = $1
		   AND r.slug = $2
	`, userID, roleSlug)
	if err != nil {
		return fmt.Errorf("remove bookmark: %w", err)
	}
	return nil
}

func (r *UserRepo) ListHistory(
	ctx context.Context,
	userID string,
	roleID *int,
	limit int,
	offset int,
) ([]model.HistoryRecord, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)::INT
		  FROM user_analysis_history
		 WHERE user_id = $1
		   AND ($2::int IS NULL OR role_id = $2)
	`, userID, roleID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count history: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT h.id,
		       r.slug,
		       r.name,
		       h.levels,
		       h.top_n,
		       h.match_score::FLOAT8,
		       h.input_skill_slugs,
		       h.matched_skills,
		       h.missing_priority_skills,
		       h.data_as_of,
		       h.created_at
		  FROM user_analysis_history h
		  JOIN roles r ON r.id = h.role_id
		 WHERE h.user_id = $1
		   AND ($2::int IS NULL OR h.role_id = $2)
		 ORDER BY h.created_at DESC, h.id DESC
		 LIMIT $3 OFFSET $4
	`, userID, roleID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list history: %w", err)
	}
	defer rows.Close()

	out := make([]model.HistoryRecord, 0)
	for rows.Next() {
		var rec model.HistoryRecord
		var matchedJSON, missingJSON []byte
		if err := rows.Scan(
			&rec.ID,
			&rec.RoleSlug,
			&rec.RoleName,
			&rec.Levels,
			&rec.TopN,
			&rec.MatchScore,
			&rec.InputSkillSlugs,
			&matchedJSON,
			&missingJSON,
			&rec.DataAsOf,
			&rec.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan history: %w", err)
		}
		if err := json.Unmarshal(matchedJSON, &rec.MatchedSkills); err != nil {
			return nil, 0, fmt.Errorf("unmarshal matched_skills: %w", err)
		}
		if err := json.Unmarshal(missingJSON, &rec.MissingPrioritySkills); err != nil {
			return nil, 0, fmt.Errorf("unmarshal missing_priority_skills: %w", err)
		}
		out = append(out, rec)
	}
	return out, total, rows.Err()
}

func (r *UserRepo) CreateHistory(
	ctx context.Context,
	userID string,
	roleID int,
	rec model.HistoryRecord,
	maxPerUser int,
) (model.HistoryRecord, error) {
	matchedJSON, err := json.Marshal(rec.MatchedSkills)
	if err != nil {
		return model.HistoryRecord{}, fmt.Errorf("marshal matched_skills: %w", err)
	}
	missingJSON, err := json.Marshal(rec.MissingPrioritySkills)
	if err != nil {
		return model.HistoryRecord{}, fmt.Errorf("marshal missing_priority_skills: %w", err)
	}

	levels := rec.Levels
	if levels == nil {
		levels = []string{}
	}
	inputs := rec.InputSkillSlugs
	if inputs == nil {
		inputs = []string{}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return model.HistoryRecord{}, fmt.Errorf("begin create history tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, `
		INSERT INTO user_analysis_history (
			user_id, role_id, levels, top_n, match_score,
			input_skill_slugs, matched_skills, missing_priority_skills, data_as_of
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at
	`, userID, roleID, levels, rec.TopN, rec.MatchScore, inputs, matchedJSON, missingJSON, rec.DataAsOf).
		Scan(&rec.ID, &rec.CreatedAt); err != nil {
		return model.HistoryRecord{}, fmt.Errorf("insert history: %w", err)
	}

	// Enforce per-user cap (FR-30: max 100 entries, delete oldest in same tx).
	if maxPerUser > 0 {
		if _, err := tx.Exec(ctx, `
			DELETE FROM user_analysis_history
			 WHERE id IN (
				SELECT id
				  FROM user_analysis_history
				 WHERE user_id = $1
				 ORDER BY created_at DESC, id DESC
				OFFSET $2
			 )
		`, userID, maxPerUser); err != nil {
			return model.HistoryRecord{}, fmt.Errorf("prune history over cap: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return model.HistoryRecord{}, fmt.Errorf("commit create history tx: %w", err)
	}
	return rec, nil
}

func (r *UserRepo) DeleteHistory(ctx context.Context, userID string, historyID int64) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM user_analysis_history
		 WHERE id = $1 AND user_id = $2
	`, historyID, userID)
	if err != nil {
		return fmt.Errorf("delete history: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}
