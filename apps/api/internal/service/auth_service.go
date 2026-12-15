package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"golang.org/x/crypto/bcrypt"

	"skillradar/api/internal/api"
	"skillradar/api/internal/model"
	"skillradar/api/internal/repository"
)

const (
	RefreshGracePeriod    = 30 * time.Second
	maxLoginFailures      = 5
	loginThrottleWindow   = 15 * time.Minute
	maxThrottleBuckets    = 50_000
	minPasswordBytes      = 8
	maxPasswordBytes      = 72
	maxEmailChars         = 254
	maxFullNameChars      = 120
	refreshTokenByteCount = 32
)

type UserAuthRepository interface {
	CreateUser(ctx context.Context, email, passwordHash, fullName string) (model.User, error)
	GetUserByEmail(ctx context.Context, email string) (model.User, error)
	GetUserByID(ctx context.Context, userID string) (model.User, error)
	UpdatePassword(ctx context.Context, userID, newPasswordHash string, changedAt time.Time) error
	DeleteUser(ctx context.Context, userID string) error
}

type RefreshTokenRepository interface {
	Create(ctx context.Context, tok model.RefreshToken, now time.Time) error
	Rotate(ctx context.Context, oldHash, newID, newHash string, refreshTTL time.Duration, now time.Time) (repository.RotateOutcome, error)
	FindByHash(ctx context.Context, hash string) (model.RefreshToken, error)
	RevokeFamily(ctx context.Context, familyID, reason string, now time.Time) error
	RevokeAllForUser(ctx context.Context, userID, reason string, now time.Time) error
}

type AuthConfig struct {
	JWTSecret       string
	JWTIssuer       string
	JWTAudience     string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	SessionMaxAge   time.Duration
	BcryptCost      int
}

type AuthSession struct {
	Response        api.AuthSessionResponse
	RawRefreshToken string
	CookieMaxAge    int
}

type AuthService struct {
	userRepo  UserAuthRepository
	tokenRepo RefreshTokenRepository
	cfg       AuthConfig
	dummyHash []byte
	now       func() time.Time

	throttleMu sync.Mutex
	failures   map[string][]time.Time
}

func NewAuthService(userRepo UserAuthRepository, tokenRepo RefreshTokenRepository, cfg AuthConfig) *AuthService {
	cost := cfg.BcryptCost
	if cost < 10 || cost > 14 {
		cost = 12
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("skillradar-dummy-password-guard"), cost)
	if err != nil {
		// Fallback to MinCost only if cost failed unexpectedly.
		dummy, _ = bcrypt.GenerateFromPassword([]byte("skillradar-dummy-password-guard"), bcrypt.MinCost)
	}
	return &AuthService{
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		cfg:       cfg,
		dummyHash: dummy,
		now:       time.Now,
		failures:  make(map[string][]time.Time),
	}
}

func (s *AuthService) VerifyAccessToken(tokenStr string) (string, error) {
	if len(s.cfg.JWTSecret) == 0 {
		return "", model.ErrUnauthorized
	}

	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(
		tokenStr,
		claims,
		func(t *jwt.Token) (any, error) {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, model.ErrUnauthorized
			}
			return []byte(s.cfg.JWTSecret), nil
		},
		jwt.WithIssuer(s.cfg.JWTIssuer),
		jwt.WithAudience(s.cfg.JWTAudience),
		jwt.WithLeeway(30*time.Second),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return "", model.ErrTokenExpired
		}
		return "", model.ErrUnauthorized
	}
	if !token.Valid || claims.Subject == "" {
		return "", model.ErrUnauthorized
	}
	return claims.Subject, nil
}

func (s *AuthService) Register(ctx context.Context, rawEmail, password, rawFullName string) (AuthSession, error) {
	email, fullName, err := validateRegisterInput(rawEmail, password, rawFullName)
	if err != nil {
		return AuthSession{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cfg.BcryptCost)
	if err != nil {
		return AuthSession{}, err
	}

	user, err := s.userRepo.CreateUser(ctx, email, string(hash), fullName)
	if err != nil {
		return AuthSession{}, err
	}

	return s.issueNewSession(ctx, user)
}

func (s *AuthService) Login(ctx context.Context, rawEmail, password string) (AuthSession, error) {
	email, err := normalizeAndValidateEmail(rawEmail)
	if err != nil {
		return AuthSession{}, err
	}
	if len(password) == 0 || len([]byte(password)) > maxPasswordBytes {
		return AuthSession{}, model.ErrInvalidCredentials
	}

	now := s.now()
	if s.isThrottled(email, now) {
		return AuthSession{}, model.ErrTooManyAttempts
	}

	user, err := s.userRepo.GetUserByEmail(ctx, email)
	if errors.Is(err, model.ErrNotFound) {
		// Timing-attack mitigation (FR-20): always execute bcrypt compare on unknown email.
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		s.recordFailure(email, now)
		return AuthSession{}, model.ErrInvalidCredentials
	}
	if err != nil {
		return AuthSession{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		s.recordFailure(email, now)
		return AuthSession{}, model.ErrInvalidCredentials
	}

	s.clearFailures(email)
	return s.issueNewSession(ctx, user)
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (AuthSession, error) {
	raw := strings.TrimSpace(rawRefreshToken)
	if raw == "" {
		return AuthSession{}, model.ErrInvalidRefreshToken
	}

	now := s.now()
	oldHash := hashToken(raw)

	newRaw, err := generateRefreshToken()
	if err != nil {
		return AuthSession{}, err
	}
	newID := uuid.NewString()
	newHash := hashToken(newRaw)

	outcome, err := s.tokenRepo.Rotate(ctx, oldHash, newID, newHash, s.cfg.RefreshTokenTTL, now)
	if err != nil {
		return AuthSession{}, err
	}

	if outcome.Rotated {
		user, err := s.userRepo.GetUserByID(ctx, outcome.UserID)
		if errors.Is(err, model.ErrNotFound) {
			return AuthSession{}, model.ErrUnauthorized
		}
		if err != nil {
			return AuthSession{}, err
		}
		return s.buildSession(user, newRaw, outcome.NewExpiresAt, now)
	}

	// Token was not rotated: determine exact cause (SRS §8.4).
	existing, err := s.tokenRepo.FindByHash(ctx, oldHash)
	if errors.Is(err, model.ErrNotFound) {
		return AuthSession{}, model.ErrInvalidRefreshToken
	}
	if err != nil {
		return AuthSession{}, err
	}

	if existing.RevokedAt == nil {
		if !now.Before(existing.FamilyExpiresAt) {
			return AuthSession{}, model.ErrSessionExpired
		}
		return AuthSession{}, model.ErrInvalidRefreshToken
	}

	reason := ""
	if existing.RevokedReason != nil {
		reason = *existing.RevokedReason
	}
	if reason == "rotated" && now.Sub(*existing.RevokedAt) < RefreshGracePeriod {
		// Benign concurrent multi-tab refresh within 30s grace period; keep family intact.
		return AuthSession{}, model.ErrTokenRotated
	}

	// Reuse detected outside grace period (or after logout/password change): revoke whole family.
	if err := s.tokenRepo.RevokeFamily(ctx, existing.FamilyID, "reuse_detected", now); err != nil {
		return AuthSession{}, err
	}
	slog.Warn("refresh_token_reuse_detected",
		slog.String("user_id", existing.UserID),
		slog.String("family_id", existing.FamilyID),
	)
	return AuthSession{}, model.ErrRefreshTokenReused
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	raw := strings.TrimSpace(rawRefreshToken)
	if raw == "" {
		return nil
	}
	existing, err := s.tokenRepo.FindByHash(ctx, hashToken(raw))
	if errors.Is(err, model.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.tokenRepo.RevokeFamily(ctx, existing.FamilyID, "logout", s.now())
}

func (s *AuthService) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) (AuthSession, error) {
	if err := validateNewPassword(newPassword, "new_password"); err != nil {
		return AuthSession{}, err
	}
	if newPassword == currentPassword {
		return AuthSession{}, model.NewValidationError(model.FieldError{
			Field:   "new_password",
			Message: "must differ from current_password",
		})
	}
	if len([]byte(currentPassword)) == 0 || len([]byte(currentPassword)) > maxPasswordBytes {
		return AuthSession{}, model.ErrInvalidCredentials
	}

	user, err := s.userRepo.GetUserByID(ctx, userID)
	if errors.Is(err, model.ErrNotFound) {
		return AuthSession{}, model.ErrUnauthorized
	}
	if err != nil {
		return AuthSession{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(currentPassword)); err != nil {
		return AuthSession{}, model.ErrInvalidCredentials
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), s.cfg.BcryptCost)
	if err != nil {
		return AuthSession{}, err
	}

	now := s.now()
	if err := s.userRepo.UpdatePassword(ctx, user.ID, string(newHash), now); err != nil {
		return AuthSession{}, err
	}
	if err := s.tokenRepo.RevokeAllForUser(ctx, user.ID, "password_changed", now); err != nil {
		return AuthSession{}, err
	}

	return s.issueNewSession(ctx, user)
}

func (s *AuthService) DeleteAccount(ctx context.Context, userID, password string) error {
	if len([]byte(password)) == 0 || len([]byte(password)) > maxPasswordBytes {
		return model.ErrInvalidCredentials
	}

	user, err := s.userRepo.GetUserByID(ctx, userID)
	if errors.Is(err, model.ErrNotFound) {
		return model.ErrUnauthorized
	}
	if err != nil {
		return err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return model.ErrInvalidCredentials
	}

	return s.userRepo.DeleteUser(ctx, user.ID)
}

func (s *AuthService) issueNewSession(ctx context.Context, user model.User) (AuthSession, error) {
	now := s.now()
	rawRefresh, err := generateRefreshToken()
	if err != nil {
		return AuthSession{}, err
	}

	familyExpiresAt := now.Add(s.cfg.SessionMaxAge)
	expiresAt := now.Add(s.cfg.RefreshTokenTTL)
	if expiresAt.After(familyExpiresAt) {
		expiresAt = familyExpiresAt
	}

	tok := model.RefreshToken{
		ID:              uuid.NewString(),
		UserID:          user.ID,
		FamilyID:        uuid.NewString(),
		TokenHash:       hashToken(rawRefresh),
		ExpiresAt:       expiresAt,
		FamilyExpiresAt: familyExpiresAt,
	}
	if err := s.tokenRepo.Create(ctx, tok, now); err != nil {
		return AuthSession{}, err
	}
	return s.buildSession(user, rawRefresh, expiresAt, now)
}

func (s *AuthService) buildSession(user model.User, rawRefresh string, expiresAt, now time.Time) (AuthSession, error) {
	accessToken, err := s.signAccessToken(user.ID, now)
	if err != nil {
		return AuthSession{}, err
	}
	userDTO, err := toUserProfile(user)
	if err != nil {
		return AuthSession{}, err
	}

	maxAge := int(expiresAt.Sub(now).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}

	return AuthSession{
		Response: api.AuthSessionResponse{
			Success: true,
			Data: api.AuthSessionData{
				AccessToken: accessToken,
				TokenType:   api.Bearer,
				ExpiresIn:   int(s.cfg.AccessTokenTTL.Seconds()),
				User:        userDTO,
			},
		},
		RawRefreshToken: rawRefresh,
		CookieMaxAge:    maxAge,
	}, nil
}

func (s *AuthService) signAccessToken(userID string, now time.Time) (string, error) {
	claims := jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    s.cfg.JWTIssuer,
		Audience:  jwt.ClaimStrings{s.cfg.JWTAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.cfg.AccessTokenTTL)),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(s.cfg.JWTSecret))
}

func (s *AuthService) isThrottled(email string, now time.Time) bool {
	s.throttleMu.Lock()
	defer s.throttleMu.Unlock()

	cutoff := now.Add(-loginThrottleWindow)
	recent := filterRecent(s.failures[email], cutoff)
	if len(recent) == 0 {
		delete(s.failures, email)
		return false
	}
	s.failures[email] = recent
	return len(recent) >= maxLoginFailures
}

func (s *AuthService) recordFailure(email string, now time.Time) {
	s.throttleMu.Lock()
	defer s.throttleMu.Unlock()

	cutoff := now.Add(-loginThrottleWindow)
	if len(s.failures) >= maxThrottleBuckets {
		for k, times := range s.failures {
			if len(filterRecent(times, cutoff)) == 0 {
				delete(s.failures, k)
			}
		}
	}
	recent := filterRecent(s.failures[email], cutoff)
	s.failures[email] = append(recent, now)
}

func (s *AuthService) clearFailures(email string) {
	s.throttleMu.Lock()
	delete(s.failures, email)
	s.throttleMu.Unlock()
}

func filterRecent(times []time.Time, cutoff time.Time) []time.Time {
	out := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

func generateRefreshToken() (string, error) {
	b := make([]byte, refreshTokenByteCount)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func validateRegisterInput(rawEmail, password, rawFullName string) (string, string, error) {
	var errs []model.FieldError

	email, emailErr := normalizeAndValidateEmail(rawEmail)
	if emailErr != nil {
		errs = append(errs, model.FieldError{Field: "email", Message: "must be a valid email address (max 254 chars)"})
	}

	if pwErr := validateNewPassword(password, "password"); pwErr != nil {
		var valErr *model.ValidationError
		if errors.As(pwErr, &valErr) {
			errs = append(errs, valErr.Details...)
		}
	}

	fullName := strings.TrimSpace(rawFullName)
	if len(fullName) < 1 || len(fullName) > maxFullNameChars {
		errs = append(errs, model.FieldError{Field: "full_name", Message: "must be between 1 and 120 characters"})
	}

	if len(errs) > 0 {
		return "", "", model.NewValidationError(errs...)
	}
	return email, fullName, nil
}

func normalizeAndValidateEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmailChars {
		return "", model.NewValidationError(model.FieldError{Field: "email", Message: "must be a valid email address (max 254 chars)"})
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", model.NewValidationError(model.FieldError{Field: "email", Message: "must be a valid email address"})
	}
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", model.NewValidationError(model.FieldError{Field: "email", Message: "must be a valid email address"})
	}
	return email, nil
}

func validateNewPassword(pw, field string) error {
	byteLen := len([]byte(pw))
	if byteLen < minPasswordBytes || byteLen > maxPasswordBytes {
		return model.NewValidationError(model.FieldError{
			Field:   field,
			Message: "must be between 8 and 72 bytes",
		})
	}
	if strings.TrimSpace(pw) == "" {
		return model.NewValidationError(model.FieldError{
			Field:   field,
			Message: "must not be all whitespace",
		})
	}
	return nil
}

func toUserProfile(u model.User) (api.UserProfile, error) {
	parsedID, err := uuid.Parse(u.ID)
	if err != nil {
		return api.UserProfile{}, err
	}
	return api.UserProfile{
		Id:        parsedID,
		Email:     openapi_types.Email(u.Email),
		FullName:  u.FullName,
		CreatedAt: u.CreatedAt.UTC(),
	}, nil
}
