package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"skillradar/api/internal/api"
	"skillradar/api/internal/middleware"
	"skillradar/api/internal/service"
)

func (s *Server) GetMe(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	resp, err := s.user.GetMe(c.Request.Context(), middleware.GetUserID(c))
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) PatchMe(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var req struct {
		FullName *string `json:"full_name"`
	}
	if !decodeJSONBody(c, &req) {
		return
	}
	if req.FullName == nil {
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, "Request validation failed", []api.ErrorDetail{
			{Field: "full_name", Message: "is required"},
		})
		return
	}

	resp, err := s.user.UpdateProfile(c.Request.Context(), middleware.GetUserID(c), *req.FullName)
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) PutMePassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var req struct {
		CurrentPassword *string `json:"current_password"`
		NewPassword     *string `json:"new_password"`
	}
	if !decodeJSONBody(c, &req) {
		return
	}
	var missing []api.ErrorDetail
	if req.CurrentPassword == nil {
		missing = append(missing, api.ErrorDetail{Field: "current_password", Message: "is required"})
	}
	if req.NewPassword == nil {
		missing = append(missing, api.ErrorDetail{Field: "new_password", Message: "is required"})
	}
	if len(missing) > 0 {
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, "Request validation failed", missing)
		return
	}

	session, err := s.auth.ChangePassword(c.Request.Context(), middleware.GetUserID(c), *req.CurrentPassword, *req.NewPassword)
	if err != nil {
		HandleDomainError(c, err)
		return
	}

	s.setSessionCookies(c, session)
	c.JSON(http.StatusOK, session.Response)
}

func (s *Server) PostMeDelete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var req struct {
		Password *string `json:"password"`
	}
	if !decodeJSONBody(c, &req) {
		return
	}
	if req.Password == nil {
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, "Request validation failed", []api.ErrorDetail{
			{Field: "password", Message: "is required"},
		})
		return
	}

	if err := s.auth.DeleteAccount(c.Request.Context(), middleware.GetUserID(c), *req.Password); err != nil {
		HandleDomainError(c, err)
		return
	}

	s.clearSessionCookies(c)
	c.Status(http.StatusNoContent)
}

func (s *Server) PutMeSkills(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var req struct {
		SkillSlugs *[]string `json:"skill_slugs"`
	}
	if !decodeJSONBody(c, &req) {
		return
	}
	if req.SkillSlugs == nil {
		WriteError(c, http.StatusBadRequest, api.VALIDATIONERROR, "Request validation failed", []api.ErrorDetail{
			{Field: "skill_slugs", Message: "is required"},
		})
		return
	}

	resp, err := s.user.ReplaceSkills(c.Request.Context(), middleware.GetUserID(c), *req.SkillSlugs)
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) GetMeBookmarks(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	resp, err := s.user.ListBookmarks(c.Request.Context(), middleware.GetUserID(c))
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) PutMeBookmark(c *gin.Context, roleSlug string) {
	c.Header("Cache-Control", "no-store")

	if err := s.user.AddBookmark(c.Request.Context(), middleware.GetUserID(c), roleSlug); err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) DeleteMeBookmark(c *gin.Context, roleSlug string) {
	c.Header("Cache-Control", "no-store")

	if err := s.user.RemoveBookmark(c.Request.Context(), middleware.GetUserID(c), roleSlug); err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) GetMeHistory(c *gin.Context, params api.GetMeHistoryParams) {
	c.Header("Cache-Control", "no-store")

	resp, err := s.user.ListHistory(
		c.Request.Context(),
		middleware.GetUserID(c),
		params.Role,
		params.Limit,
		params.Offset,
	)
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) PostMeHistory(c *gin.Context) {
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

	resp, err := s.user.CreateHistory(c.Request.Context(), middleware.GetUserID(c), service.AnalyzeInput{
		RoleSlug:   *req.RoleSlug,
		SkillSlugs: *req.SkillSlugs,
		Levels:     req.Levels,
	})
	if err != nil {
		HandleDomainError(c, err)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

func (s *Server) DeleteMeHistoryItem(c *gin.Context, id int64) {
	c.Header("Cache-Control", "no-store")

	if err := s.user.DeleteHistory(c.Request.Context(), middleware.GetUserID(c), id); err != nil {
		HandleDomainError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
