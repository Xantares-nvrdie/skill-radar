package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
	"skillradar/api/internal/cache"
	"skillradar/api/internal/config"
	"skillradar/api/internal/database"
	"skillradar/api/internal/handler"
	"skillradar/api/internal/middleware"
	"skillradar/api/internal/repository"
	"skillradar/api/internal/service"
)

// Overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", slog.String("error", err.Error()))
		os.Exit(1)
	}

	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, cfg)
	if err != nil {
		logger.Error("database initialization failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	schemaVer, err := database.CheckSchemaVersion(ctx, pool)
	if err != nil {
		logger.Error("schema version check failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	logger.Info("database ready", slog.Int64("schema_version", schemaVer))

	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		logger.Error("set trusted proxies failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	generalLimiter := middleware.NewRateLimiter(ctx, 120)

	router.Use(
		middleware.RequestID(),
		middleware.ClientIP(cfg.ProxySharedSecrets, cfg.TrustedProxyHops),
		middleware.Logger(logger),
		gin.CustomRecovery(func(c *gin.Context, _ any) {
			handler.WriteError(c, http.StatusInternalServerError, api.INTERNALERROR, "Internal server error", nil)
		}),
		middleware.SecurityHeaders(),
		middleware.BodyLimit(),
		generalLimiter.Middleware("general"),
	)

	router.NoRoute(func(c *gin.Context) {
		handler.WriteError(c, http.StatusNotFound, api.NOTFOUND, "Route not found", nil)
	})

	responseCache := cache.NewLRU[any](1000, 15*time.Minute)
	refRepo := repository.NewReferenceRepo(pool)
	analyticsRepo := repository.NewAnalyticsRepo(pool)

	analyticsSvc := service.NewAnalyticsService(refRepo, analyticsRepo, responseCache, cfg.LowSampleThreshold, cfg.StaleAfter)
	analyzerSvc := service.NewAnalyzerService(refRepo, analyticsRepo, responseCache, cfg.LowSampleThreshold, cfg.StaleAfter)
	compareSvc := service.NewCompareService(refRepo, analyticsRepo, responseCache, cfg.LowSampleThreshold, cfg.StaleAfter)

	srvHandler := handler.NewServer(pool, version, analyticsSvc, analyzerSvc, compareSvc)
	api.RegisterHandlersWithOptions(router, srvHandler, api.GinServerOptions{
		BaseURL: "/api",
		ErrorHandler: func(c *gin.Context, err error, statusCode int) {
			handler.WriteError(c, statusCode, api.VALIDATIONERROR, err.Error(), nil)
		},
	})

	if cfg.SwaggerEnabled {
		handler.RegisterDocs(router)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server starting", slog.String("port", cfg.Port), slog.String("version", version))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server exited with error", slog.String("error", err.Error()))
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		logger.Info("server stopped cleanly")
	}
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
