package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv             string
	Port               string
	DatabaseURL        string
	JWTSecret          string
	JWTIssuer          string
	JWTAudience        string
	AccessTokenTTL     time.Duration
	RefreshTokenTTL    time.Duration
	SessionMaxAge      time.Duration
	BcryptCost         int
	AllowedOrigins     []string
	ProxySharedSecrets []string
	TrustedProxyHops   int
	CookieSecure       bool
	DBMaxConns         int32
	DBMaxConnIdleTime  time.Duration
	LowSampleThreshold int
	StaleAfter         time.Duration
	LogLevel           string
	SwaggerEnabled     bool
}

func Load() (Config, error) {
	cfg := Config{
		AppEnv:             envOrDefault("APP_ENV", "development"),
		Port:               envOrDefault("PORT", "8080"),
		DatabaseURL:        strings.TrimSpace(os.Getenv("DATABASE_URL")),
		JWTSecret:          os.Getenv("JWT_SECRET"),
		JWTIssuer:          envOrDefault("JWT_ISSUER", "skillradar-api"),
		JWTAudience:        envOrDefault("JWT_AUDIENCE", "skillradar-web"),
		AllowedOrigins:     parseCSV(os.Getenv("ALLOWED_ORIGINS")),
		ProxySharedSecrets: parseCSV(os.Getenv("PROXY_SHARED_SECRETS")),
		LogLevel:           strings.ToLower(envOrDefault("LOG_LEVEL", "info")),
	}

	var err error
	if cfg.AccessTokenTTL, err = parseDurationEnv("ACCESS_TOKEN_TTL", 15*time.Minute); err != nil {
		return cfg, err
	}
	if cfg.RefreshTokenTTL, err = parseDurationEnv("REFRESH_TOKEN_TTL", 168*time.Hour); err != nil {
		return cfg, err
	}
	if cfg.SessionMaxAge, err = parseDurationEnv("SESSION_MAX_AGE", 720*time.Hour); err != nil {
		return cfg, err
	}
	if cfg.BcryptCost, err = parseIntEnv("BCRYPT_COST", 12); err != nil {
		return cfg, err
	}
	if cfg.TrustedProxyHops, err = parseIntEnv("TRUSTED_PROXY_HOPS", 0); err != nil {
		return cfg, err
	}
	if cfg.CookieSecure, err = parseBoolEnv("COOKIE_SECURE", cfg.AppEnv == "production"); err != nil {
		return cfg, err
	}
	maxConns, err := parseIntEnv("DB_MAX_CONNS", 5)
	if err != nil {
		return cfg, err
	}
	if maxConns < 1 || maxConns > 100 {
		return cfg, fmt.Errorf("DB_MAX_CONNS must be between 1 and 100, got %d", maxConns)
	}
	cfg.DBMaxConns = int32(maxConns)

	if cfg.DBMaxConnIdleTime, err = parseDurationEnv("DB_MAX_CONN_IDLE_TIME", 2*time.Minute); err != nil {
		return cfg, err
	}
	if cfg.LowSampleThreshold, err = parseIntEnv("LOW_SAMPLE_THRESHOLD", 10); err != nil {
		return cfg, err
	}
	if cfg.StaleAfter, err = parseDurationEnv("STALE_AFTER", 240*time.Hour); err != nil {
		return cfg, err
	}
	if cfg.SwaggerEnabled, err = parseBoolEnv("SWAGGER_ENABLED", true); err != nil {
		return cfg, err
	}

	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if c.BcryptCost < 10 || c.BcryptCost > 14 {
		return fmt.Errorf("BCRYPT_COST must be between 10 and 14, got %d", c.BcryptCost)
	}
	if c.TrustedProxyHops < 0 {
		return fmt.Errorf("TRUSTED_PROXY_HOPS must be >= 0, got %d", c.TrustedProxyHops)
	}
	if c.IsProduction() {
		if len(c.JWTSecret) < 32 {
			return errors.New("JWT_SECRET must be at least 32 bytes in production")
		}
		if len(c.ProxySharedSecrets) == 0 {
			return errors.New("PROXY_SHARED_SECRETS must be set in production")
		}
	} else if c.JWTSecret != "" && len(c.JWTSecret) < 32 {
		return errors.New("JWT_SECRET must be at least 32 bytes when set")
	}
	return nil
}

func (c Config) IsProduction() bool {
	return c.AppEnv == "production"
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseIntEnv(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return v, nil
}

func parseBoolEnv(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s: %w", key, err)
	}
	return v, nil
}

func parseDurationEnv(key string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return v, nil
}
