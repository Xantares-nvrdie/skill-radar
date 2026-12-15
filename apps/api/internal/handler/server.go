package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/api/internal/api"
	"skillradar/api/internal/database"
	"skillradar/api/internal/service"
)

const publicCacheControl = "public, max-age=60, stale-while-revalidate=300"

// Server implements api.ServerInterface generated from contracts/openapi.yaml.
type Server struct {
	pool         *pgxpool.Pool
	version      string
	cookieSecure bool
	analytics    *service.AnalyticsService
	analyzer     *service.AnalyzerService
	compare      *service.CompareService
	auth         *service.AuthService
	user         *service.UserService
}

var _ api.ServerInterface = (*Server)(nil)

func NewServer(
	pool *pgxpool.Pool,
	version string,
	cookieSecure bool,
	analytics *service.AnalyticsService,
	analyzer *service.AnalyzerService,
	compare *service.CompareService,
	auth *service.AuthService,
	user *service.UserService,
) *Server {
	return &Server{
		pool:         pool,
		version:      version,
		cookieSecure: cookieSecure,
		analytics:    analytics,
		analyzer:     analyzer,
		compare:      compare,
		auth:         auth,
		user:         user,
	}
}

func (s *Server) GetHealthLive(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, api.HealthLiveResponse{
		Success: true,
		Data: api.HealthLiveData{
			Status:  api.HealthLiveDataStatusOk,
			Version: s.version,
		},
	})
}

func (s *Server) GetHealthReady(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()

	if err := s.pool.Ping(ctx); err != nil {
		WriteError(c, http.StatusServiceUnavailable, api.SERVICEUNAVAILABLE, "Database unavailable", nil)
		return
	}

	schemaVer, err := database.CheckSchemaVersion(ctx, s.pool)
	if err != nil {
		WriteError(c, http.StatusServiceUnavailable, api.SERVICEUNAVAILABLE, "Database schema not ready", nil)
		return
	}

	c.JSON(http.StatusOK, api.HealthReadyResponse{
		Success: true,
		Data: api.HealthReadyData{
			Status:        api.Ready,
			Version:       s.version,
			Db:            api.HealthReadyDataDbOk,
			SchemaVersion: schemaVer,
		},
	})
}

func (s *Server) GetRoles(c *gin.Context) {
	resp, err := s.analytics.ListRoles(c.Request.Context())
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Header("Cache-Control", publicCacheControl)
	c.JSON(http.StatusOK, resp)
}

func (s *Server) GetSkills(c *gin.Context, params api.GetSkillsParams) {
	q := ""
	if params.Q != nil {
		q = *params.Q
	}
	var category *string
	if params.Category != nil {
		val := string(*params.Category)
		category = &val
	}

	resp, err := s.analytics.ListSkills(c.Request.Context(), q, category)
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Header("Cache-Control", publicCacheControl)
	c.JSON(http.StatusOK, resp)
}

func (s *Server) GetLocations(c *gin.Context, params api.GetLocationsParams) {
	resp, err := s.analytics.ListLocations(c.Request.Context(), params.Role, splitCSVParam(params.Level))
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Header("Cache-Control", publicCacheControl)
	c.JSON(http.StatusOK, resp)
}

func (s *Server) GetAnalyticsOverview(c *gin.Context, params api.GetAnalyticsOverviewParams) {
	var workMode *string
	if params.WorkMode != nil {
		val := string(*params.WorkMode)
		workMode = &val
	}

	resp, err := s.analytics.GetOverview(c.Request.Context(), service.OverviewInput{
		RoleSlug: params.Role,
		Levels:   splitCSVParam(params.Level),
		WorkMode: workMode,
		Location: params.Location,
		Limit:    params.Limit,
	})
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Header("Cache-Control", publicCacheControl)
	c.JSON(http.StatusOK, resp)
}

func (s *Server) GetAnalyticsCompare(c *gin.Context, params api.GetAnalyticsCompareParams) {
	resp, err := s.compare.Compare(
		c.Request.Context(),
		params.RoleA,
		params.RoleB,
		splitCSVParam(params.Level),
	)
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Header("Cache-Control", publicCacheControl)
	c.JSON(http.StatusOK, resp)
}

func (s *Server) PostAnalyzerSkillGap(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var req struct {
		RoleSlug   *string   `json:"role_slug"`
		SkillSlugs *[]string `json:"skill_slugs"`
		Levels     []string  `json:"levels"`
	}
	if !decodeJSONBody(c, &req) {
		return
	}

	var missing []api.ErrorDetail
	if req.RoleSlug == nil || strings.TrimSpace(*req.RoleSlug) == "" {
		missing = append(missing, api.ErrorDetail{Field: "role_slug", Message: "is required"})
	}
	if req.SkillSlugs == nil {
		missing = append(missing, api.ErrorDetail{Field: "skill_slugs", Message: "is required"})
	}
	if len(missing) > 0 {
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, "Request validation failed", missing)
		return
	}

	resp, err := s.analyzer.Analyze(c.Request.Context(), service.AnalyzeInput{
		RoleSlug:   *req.RoleSlug,
		SkillSlugs: *req.SkillSlugs,
		Levels:     req.Levels,
	})
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func decodeJSONBody(c *gin.Context, dst any) bool {
	dec := json.NewDecoder(c.Request.Body)
	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			WriteError(c, http.StatusRequestEntityTooLarge, api.PAYLOADTOOLARGE, "Request body exceeds 64 KB limit", nil)
			return false
		}
		if errors.Is(err, io.EOF) {
			WriteError(c, http.StatusBadRequest, api.INVALIDJSON, "Request body is required", nil)
			return false
		}
		WriteError(c, http.StatusBadRequest, api.INVALIDJSON, "Invalid JSON payload", nil)
		return false
	}
	return true
}

func splitCSVParam(raw *string) []string {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	parts := strings.Split(*raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// RegisterDocs mounts the embedded OpenAPI JSON and Swagger UI at /api/docs.
func RegisterDocs(r *gin.Engine) {
	r.GET("/api/docs/openapi.json", func(c *gin.Context) {
		spec, err := api.GetSwagger()
		if err != nil {
			WriteError(c, http.StatusInternalServerError, api.INTERNALERROR, "Failed to load OpenAPI spec", nil)
			return
		}
		raw, err := spec.MarshalJSON()
		if err != nil {
			WriteError(c, http.StatusInternalServerError, api.INTERNALERROR, "Failed to encode OpenAPI spec", nil)
			return
		}
		c.Data(http.StatusOK, "application/json; charset=utf-8", raw)
	})

	r.GET("/api/docs", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(swaggerHTML))
	})
}

const swaggerHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>SkillRadar API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function () {
      window.ui = SwaggerUIBundle({ url: "/api/docs/openapi.json", dom_id: "#swagger-ui" });
    };
  </script>
</body>
</html>`
