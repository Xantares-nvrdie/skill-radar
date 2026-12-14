package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/api/internal/api"
	"skillradar/api/internal/database"
)

// Server implements api.ServerInterface generated from contracts/openapi.yaml.
type Server struct {
	pool    *pgxpool.Pool
	version string
}

var _ api.ServerInterface = (*Server)(nil)

func NewServer(pool *pgxpool.Pool, version string) *Server {
	return &Server{
		pool:    pool,
		version: version,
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
