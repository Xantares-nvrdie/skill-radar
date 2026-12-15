package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/api/internal/model"
)

type TokenRepo struct {
	pool *pgxpool.Pool
}

func NewTokenRepo(pool *pgxpool.Pool) *TokenRepo {
	return &TokenRepo{pool: pool}
}

func (r *TokenRepo) Create(ctx context.Context, tok model.RefreshToken, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin create refresh token tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, family_expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, tok.ID, tok.UserID, tok.FamilyID, tok.TokenHash, tok.ExpiresAt, tok.FamilyExpiresAt, now); err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}

	if err := pruneExpiredUserTokens(ctx, tx, tok.UserID, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type RotateOutcome struct {
	Rotated         bool
	UserID          string
	FamilyID        string
	FamilyExpiresAt time.Time
	NewExpiresAt    time.Time
}

// Rotate atomically revokes the active refresh token and inserts its successor in one transaction (SRS §8.4).
func (r *TokenRepo) Rotate(
	ctx context.Context,
	oldHash string,
	newID string,
	newHash string,
	refreshTTL time.Duration,
	now time.Time,
) (RotateOutcome, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return RotateOutcome{}, fmt.Errorf("begin rotate tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldID, userID, familyID string
	var familyExpiresAt time.Time
	err = tx.QueryRow(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = $1,
		       revoked_reason = 'rotated'
		 WHERE token_hash = $2
		   AND revoked_at IS NULL
		   AND expires_at > $1
		   AND family_expires_at > $1
		RETURNING id, user_id, family_id, family_expires_at
	`, now, oldHash).Scan(&oldID, &userID, &familyID, &familyExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return RotateOutcome{Rotated: false}, nil
	}
	if err != nil {
		return RotateOutcome{}, fmt.Errorf("rotate update refresh token: %w", err)
	}

	newExpiresAt := now.Add(refreshTTL)
	if newExpiresAt.After(familyExpiresAt) {
		newExpiresAt = familyExpiresAt
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, family_expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, newID, userID, familyID, newHash, newExpiresAt, familyExpiresAt, now); err != nil {
		return RotateOutcome{}, fmt.Errorf("insert rotated refresh token: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE refresh_tokens SET replaced_by = $1 WHERE id = $2
	`, newID, oldID); err != nil {
		return RotateOutcome{}, fmt.Errorf("link replaced_by: %w", err)
	}

	if err := pruneExpiredUserTokens(ctx, tx, userID, now); err != nil {
		return RotateOutcome{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return RotateOutcome{}, fmt.Errorf("commit rotate tx: %w", err)
	}

	return RotateOutcome{
		Rotated:         true,
		UserID:          userID,
		FamilyID:        familyID,
		FamilyExpiresAt: familyExpiresAt,
		NewExpiresAt:    newExpiresAt,
	}, nil
}

func (r *TokenRepo) FindByHash(ctx context.Context, hash string) (model.RefreshToken, error) {
	var tok model.RefreshToken
	err := r.pool.QueryRow(ctx, `
		SELECT id, user_id, family_id, token_hash, expires_at, family_expires_at,
		       revoked_at, revoked_reason, replaced_by, created_at
		  FROM refresh_tokens
		 WHERE token_hash = $1
	`, hash).Scan(
		&tok.ID,
		&tok.UserID,
		&tok.FamilyID,
		&tok.TokenHash,
		&tok.ExpiresAt,
		&tok.FamilyExpiresAt,
		&tok.RevokedAt,
		&tok.RevokedReason,
		&tok.ReplacedBy,
		&tok.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.RefreshToken{}, model.ErrNotFound
	}
	if err != nil {
		return model.RefreshToken{}, fmt.Errorf("find refresh token: %w", err)
	}
	return tok, nil
}

func (r *TokenRepo) RevokeFamily(ctx context.Context, familyID, reason string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = $1,
		       revoked_reason = $2
		 WHERE family_id = $3
		   AND revoked_at IS NULL
	`, now, reason, familyID)
	if err != nil {
		return fmt.Errorf("revoke token family: %w", err)
	}
	return nil
}

func (r *TokenRepo) RevokeAllForUser(ctx context.Context, userID, reason string, now time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = $1,
		       revoked_reason = $2
		 WHERE user_id = $3
		   AND revoked_at IS NULL
	`, now, reason, userID)
	if err != nil {
		return fmt.Errorf("revoke all user tokens: %w", err)
	}
	return nil
}

func pruneExpiredUserTokens(ctx context.Context, tx pgx.Tx, userID string, now time.Time) error {
	cutoff := now.Add(-24 * time.Hour)
	_, err := tx.Exec(ctx, `
		DELETE FROM refresh_tokens
		 WHERE user_id = $1
		   AND (expires_at < $2 OR (revoked_at IS NOT NULL AND revoked_at < $2))
	`, userID, cutoff)
	if err != nil {
		return fmt.Errorf("prune expired refresh tokens: %w", err)
	}
	return nil
}
