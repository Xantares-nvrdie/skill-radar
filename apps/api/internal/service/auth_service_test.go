package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"skillradar/api/internal/model"
	"skillradar/api/internal/repository"
)

type fakeUserAuthRepo struct {
	usersByID    map[string]model.User
	usersByEmail map[string]model.User
}

func newFakeUserAuthRepo() *fakeUserAuthRepo {
	return &fakeUserAuthRepo{
		usersByID:    make(map[string]model.User),
		usersByEmail: make(map[string]model.User),
	}
}

func (r *fakeUserAuthRepo) CreateUser(_ context.Context, email, passwordHash, fullName string) (model.User, error) {
	if _, exists := r.usersByEmail[email]; exists {
		return model.User{}, model.ErrEmailTaken
	}
	now := time.Now().UTC()
	u := model.User{
		ID:                uuid.NewString(),
		Email:             email,
		PasswordHash:      passwordHash,
		FullName:          fullName,
		PasswordChangedAt: now,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	r.usersByID[u.ID] = u
	r.usersByEmail[u.Email] = u
	return u, nil
}

func (r *fakeUserAuthRepo) GetUserByEmail(_ context.Context, email string) (model.User, error) {
	u, ok := r.usersByEmail[email]
	if !ok {
		return model.User{}, model.ErrNotFound
	}
	return u, nil
}

func (r *fakeUserAuthRepo) GetUserByID(_ context.Context, userID string) (model.User, error) {
	u, ok := r.usersByID[userID]
	if !ok {
		return model.User{}, model.ErrNotFound
	}
	return u, nil
}

func (r *fakeUserAuthRepo) UpdatePassword(_ context.Context, userID, newPasswordHash string, changedAt time.Time) error {
	u, ok := r.usersByID[userID]
	if !ok {
		return model.ErrNotFound
	}
	u.PasswordHash = newPasswordHash
	u.PasswordChangedAt = changedAt
	r.usersByID[userID] = u
	r.usersByEmail[u.Email] = u
	return nil
}

func (r *fakeUserAuthRepo) DeleteUser(_ context.Context, userID string) error {
	u, ok := r.usersByID[userID]
	if !ok {
		return model.ErrNotFound
	}
	delete(r.usersByID, userID)
	delete(r.usersByEmail, u.Email)
	return nil
}

type fakeTokenRepo struct {
	byHash map[string]*model.RefreshToken
}

func newFakeTokenRepo() *fakeTokenRepo {
	return &fakeTokenRepo{byHash: make(map[string]*model.RefreshToken)}
}

func (r *fakeTokenRepo) Create(_ context.Context, tok model.RefreshToken, now time.Time) error {
	cp := tok
	cp.CreatedAt = now
	r.byHash[tok.TokenHash] = &cp
	return nil
}

func (r *fakeTokenRepo) Rotate(
	_ context.Context,
	oldHash, newID, newHash string,
	refreshTTL time.Duration,
	now time.Time,
) (repository.RotateOutcome, error) {
	old, ok := r.byHash[oldHash]
	if !ok || old.RevokedAt != nil || !old.ExpiresAt.After(now) || !old.FamilyExpiresAt.After(now) {
		return repository.RotateOutcome{Rotated: false}, nil
	}
	reason := "rotated"
	old.RevokedAt = &now
	old.RevokedReason = &reason
	old.ReplacedBy = &newID

	newExp := now.Add(refreshTTL)
	if newExp.After(old.FamilyExpiresAt) {
		newExp = old.FamilyExpiresAt
	}
	r.byHash[newHash] = &model.RefreshToken{
		ID:              newID,
		UserID:          old.UserID,
		FamilyID:        old.FamilyID,
		TokenHash:       newHash,
		ExpiresAt:       newExp,
		FamilyExpiresAt: old.FamilyExpiresAt,
		CreatedAt:       now,
	}
	return repository.RotateOutcome{
		Rotated:         true,
		UserID:          old.UserID,
		FamilyID:        old.FamilyID,
		FamilyExpiresAt: old.FamilyExpiresAt,
		NewExpiresAt:    newExp,
	}, nil
}

func (r *fakeTokenRepo) FindByHash(_ context.Context, hash string) (model.RefreshToken, error) {
	tok, ok := r.byHash[hash]
	if !ok {
		return model.RefreshToken{}, model.ErrNotFound
	}
	return *tok, nil
}

func (r *fakeTokenRepo) RevokeFamily(_ context.Context, familyID, reason string, now time.Time) error {
	for _, tok := range r.byHash {
		if tok.FamilyID == familyID && tok.RevokedAt == nil {
			t := now
			rs := reason
			tok.RevokedAt = &t
			tok.RevokedReason = &rs
		}
	}
	return nil
}

func (r *fakeTokenRepo) RevokeAllForUser(_ context.Context, userID, reason string, now time.Time) error {
	for _, tok := range r.byHash {
		if tok.UserID == userID && tok.RevokedAt == nil {
			t := now
			rs := reason
			tok.RevokedAt = &t
			tok.RevokedReason = &rs
		}
	}
	return nil
}

func makeAuthTestHarness() (*AuthService, *fakeUserAuthRepo, *fakeTokenRepo, *time.Time) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	uRepo := newFakeUserAuthRepo()
	tRepo := newFakeTokenRepo()
	svc := NewAuthService(uRepo, tRepo, AuthConfig{
		JWTSecret:       "test-secret-key-at-least-32-bytes-long!!",
		JWTIssuer:       "skillradar-api",
		JWTAudience:     "skillradar-web",
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 7 * 24 * time.Hour,
		SessionMaxAge:   30 * 24 * time.Hour,
		BcryptCost:      10,
	})
	svc.now = func() time.Time { return now }
	return svc, uRepo, tRepo, &now
}

func TestAuthRegisterValidationAndCaseInsensitiveEmail(t *testing.T) {
	svc, _, _, _ := makeAuthTestHarness()
	ctx := context.Background()

	// 73-byte password rejected (bcrypt limit).
	_, err := svc.Register(ctx, "budi@example.com", strings.Repeat("a", 73), "Budi")
	var valErr *model.ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for 73-byte password, got %v", err)
	}

	// Register with mixed-case email.
	sess, err := svc.Register(ctx, "  Budi@Example.COM ", "secret123", "Budi Santoso")
	if err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if string(sess.Response.Data.User.Email) != "budi@example.com" {
		t.Fatalf("expected lowercased email, got %s", sess.Response.Data.User.Email)
	}

	// Duplicate email rejected with ErrEmailTaken.
	_, err = svc.Register(ctx, "budi@example.com", "anotherpass", "Budi 2")
	if !errors.Is(err, model.ErrEmailTaken) {
		t.Fatalf("expected ErrEmailTaken, got %v", err)
	}

	// Login works with different casing.
	if _, err := svc.Login(ctx, "BUDI@example.com", "secret123"); err != nil {
		t.Fatalf("expected case-insensitive login to succeed, got %v", err)
	}
}

func TestAuthLoginDummyPathAndPerEmailThrottle(t *testing.T) {
	svc, _, _, _ := makeAuthTestHarness()
	ctx := context.Background()

	// 5 failed attempts on unknown email -> ErrInvalidCredentials (dummy bcrypt path).
	for i := range 5 {
		_, err := svc.Login(ctx, "ghost@example.com", "wrongpass")
		if !errors.Is(err, model.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: expected ErrInvalidCredentials, got %v", i+1, err)
		}
	}

	// 6th attempt triggers per-email throttle -> ErrTooManyAttempts.
	_, err := svc.Login(ctx, "ghost@example.com", "wrongpass")
	if !errors.Is(err, model.ErrTooManyAttempts) {
		t.Fatalf("expected ErrTooManyAttempts on 6th attempt, got %v", err)
	}
}

func TestAuthRefreshRotationGracePeriodReuseAndAbsoluteExpiry(t *testing.T) {
	svc, _, _, now := makeAuthTestHarness()
	ctx := context.Background()

	sess1, err := svc.Register(ctx, "ani@example.com", "strongpass", "Ani")
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	// Happy path rotation.
	*now = now.Add(5 * time.Minute)
	sess2, err := svc.Refresh(ctx, sess1.RawRefreshToken)
	if err != nil {
		t.Fatalf("first refresh failed: %v", err)
	}
	if sess2.RawRefreshToken == sess1.RawRefreshToken {
		t.Fatal("expected rotated refresh token to differ")
	}

	// Reuse of sess1 within 30s grace period -> ErrTokenRotated, family stays intact!
	*now = now.Add(10 * time.Second)
	_, err = svc.Refresh(ctx, sess1.RawRefreshToken)
	if !errors.Is(err, model.ErrTokenRotated) {
		t.Fatalf("expected ErrTokenRotated inside grace period, got %v", err)
	}

	// sess2 MUST still work because the family was not revoked.
	*now = now.Add(5 * time.Second)
	sess3, err := svc.Refresh(ctx, sess2.RawRefreshToken)
	if err != nil {
		t.Fatalf("expected sess2 to still work after grace-period race, got %v", err)
	}

	// Reuse of sess1 AFTER 30s grace period -> ErrRefreshTokenReused and revokes whole family!
	*now = now.Add(40 * time.Second)
	_, err = svc.Refresh(ctx, sess1.RawRefreshToken)
	if !errors.Is(err, model.ErrRefreshTokenReused) {
		t.Fatalf("expected ErrRefreshTokenReused after grace period, got %v", err)
	}

	// sess3 is now revoked because its family was revoked on reuse detection.
	_, err = svc.Refresh(ctx, sess3.RawRefreshToken)
	if !errors.Is(err, model.ErrRefreshTokenReused) {
		t.Fatalf("expected sess3 to fail after family revocation, got %v", err)
	}

	// Family past 30 days -> ErrSessionExpired.
	sess4, err := svc.Login(ctx, "ani@example.com", "strongpass")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	*now = now.Add(31 * 24 * time.Hour)
	_, err = svc.Refresh(ctx, sess4.RawRefreshToken)
	if !errors.Is(err, model.ErrSessionExpired) {
		t.Fatalf("expected ErrSessionExpired after 30 days, got %v", err)
	}
}

func TestAuthChangePasswordRevokesAllAndAccessTokenVerification(t *testing.T) {
	svc, _, _, now := makeAuthTestHarness()
	ctx := context.Background()

	sess, err := svc.Register(ctx, "citra@example.com", "oldpassword1", "Citra")
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	userID := sess.Response.Data.User.Id.String()

	// Verify valid access token.
	gotSub, err := svc.VerifyAccessToken(sess.Response.Data.AccessToken)
	if err != nil || gotSub != userID {
		t.Fatalf("expected valid token for %s, got %q err=%v", userID, gotSub, err)
	}

	// Change password revokes old refresh token and returns fresh session.
	newSess, err := svc.ChangePassword(ctx, userID, "oldpassword1", "newpassword2")
	if err != nil {
		t.Fatalf("change password failed: %v", err)
	}
	_, err = svc.Refresh(ctx, sess.RawRefreshToken)
	if !errors.Is(err, model.ErrRefreshTokenReused) {
		t.Fatalf("expected revoked pre-password-change refresh token to fail, got %v", err)
	}
	if _, err := svc.Refresh(ctx, newSess.RawRefreshToken); err != nil {
		t.Fatalf("expected new session refresh token to succeed, got %v", err)
	}

	// Expired access token (> 15m + 30s leeway) -> ErrTokenExpired.
	*now = now.Add(20 * time.Minute)
	_, err = svc.VerifyAccessToken(sess.Response.Data.AccessToken)
	if !errors.Is(err, model.ErrTokenExpired) {
		t.Fatalf("expected ErrTokenExpired, got %v", err)
	}

	// Delete account requires valid password.
	if err := svc.DeleteAccount(ctx, userID, "wrongpass"); !errors.Is(err, model.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials on wrong delete password, got %v", err)
	}
	if err := svc.DeleteAccount(ctx, userID, "newpassword2"); err != nil {
		t.Fatalf("delete account failed: %v", err)
	}
}
