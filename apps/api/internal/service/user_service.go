package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"skillradar/api/internal/api"
	"skillradar/api/internal/model"
)

const (
	MaxHistoryPerUser   = 100
	defaultHistoryLimit = 20
	maxHistoryLimit     = 100
	maxHistoryOffset    = 10_000
)

type UserWorkspaceRepository interface {
	GetUserByID(ctx context.Context, userID string) (model.User, error)
	UpdateFullName(ctx context.Context, userID, fullName string) (model.User, error)
	ListUserSkills(ctx context.Context, userID string) ([]model.Skill, error)
	ReplaceUserSkills(ctx context.Context, userID string, skillIDs []int) error
	ListBookmarks(ctx context.Context, userID string) ([]model.Bookmark, error)
	AddBookmark(ctx context.Context, userID string, roleID int) error
	RemoveBookmark(ctx context.Context, userID, roleSlug string) error
	ListHistory(ctx context.Context, userID string, roleID *int, limit, offset int) ([]model.HistoryRecord, int, error)
	CreateHistory(ctx context.Context, userID string, roleID int, rec model.HistoryRecord, maxPerUser int) (model.HistoryRecord, error)
	DeleteHistory(ctx context.Context, userID string, historyID int64) error
}

type UserService struct {
	userRepo    UserWorkspaceRepository
	refRepo     ReferenceRepository
	analyzerSvc *AnalyzerService
}

func NewUserService(
	userRepo UserWorkspaceRepository,
	refRepo ReferenceRepository,
	analyzerSvc *AnalyzerService,
) *UserService {
	return &UserService{
		userRepo:    userRepo,
		refRepo:     refRepo,
		analyzerSvc: analyzerSvc,
	}
}

func (s *UserService) GetMe(ctx context.Context, userID string) (api.MeResponse, error) {
	user, err := s.userRepo.GetUserByID(ctx, userID)
	if errors.Is(err, model.ErrNotFound) {
		return api.MeResponse{}, model.ErrUnauthorized
	}
	if err != nil {
		return api.MeResponse{}, err
	}

	skills, err := s.userRepo.ListUserSkills(ctx, userID)
	if err != nil {
		return api.MeResponse{}, err
	}

	userDTO, err := toUserProfile(user)
	if err != nil {
		return api.MeResponse{}, err
	}

	return api.MeResponse{
		Success: true,
		Data: api.MeData{
			User:   userDTO,
			Skills: toSkillItems(skills),
		},
	}, nil
}

func (s *UserService) UpdateProfile(ctx context.Context, userID, rawFullName string) (api.UpdateProfileResponse, error) {
	fullName := strings.TrimSpace(rawFullName)
	if len(fullName) < 1 || len(fullName) > maxFullNameChars {
		return api.UpdateProfileResponse{}, model.NewValidationError(model.FieldError{
			Field:   "full_name",
			Message: "must be between 1 and 120 characters",
		})
	}

	user, err := s.userRepo.UpdateFullName(ctx, userID, fullName)
	if errors.Is(err, model.ErrNotFound) {
		return api.UpdateProfileResponse{}, model.ErrUnauthorized
	}
	if err != nil {
		return api.UpdateProfileResponse{}, err
	}

	userDTO, err := toUserProfile(user)
	if err != nil {
		return api.UpdateProfileResponse{}, err
	}

	return api.UpdateProfileResponse{
		Success: true,
		Data:    userDTO,
	}, nil
}

func (s *UserService) ReplaceSkills(ctx context.Context, userID string, rawSkillSlugs []string) (api.UpdateSkillsResponse, error) {
	if len(rawSkillSlugs) > MaxAnalyzerSkillsIn {
		return api.UpdateSkillsResponse{}, model.NewValidationError(model.FieldError{
			Field:   "skill_slugs",
			Message: "must contain at most 100 items",
		})
	}

	deduped := make([]string, 0, len(rawSkillSlugs))
	seen := make(map[string]bool, len(rawSkillSlugs))
	var invalidFields []model.FieldError
	for i, raw := range rawSkillSlugs {
		slug := strings.ToLower(strings.TrimSpace(raw))
		if !ValidSlug(slug) {
			invalidFields = append(invalidFields, model.FieldError{
				Field:   fmt.Sprintf("skill_slugs[%d]", i),
				Message: "must match ^[a-z0-9]+(-[a-z0-9]+)*$ (max 50 chars)",
			})
			continue
		}
		if !seen[slug] {
			seen[slug] = true
			deduped = append(deduped, slug)
		}
	}
	if len(invalidFields) > 0 {
		return api.UpdateSkillsResponse{}, model.NewValidationError(invalidFields...)
	}

	if _, err := s.userRepo.GetUserByID(ctx, userID); errors.Is(err, model.ErrNotFound) {
		return api.UpdateSkillsResponse{}, model.ErrUnauthorized
	} else if err != nil {
		return api.UpdateSkillsResponse{}, err
	}

	activeMap, err := s.refRepo.GetSkillsBySlugs(ctx, deduped)
	if err != nil {
		return api.UpdateSkillsResponse{}, err
	}

	skillIDs := make([]int, 0, len(activeMap))
	activeSkills := make([]model.Skill, 0, len(activeMap))
	ignored := make([]string, 0)
	for _, slug := range deduped {
		if sk, ok := activeMap[slug]; ok {
			skillIDs = append(skillIDs, sk.ID)
			activeSkills = append(activeSkills, sk)
		} else {
			ignored = append(ignored, slug)
		}
	}

	if err := s.userRepo.ReplaceUserSkills(ctx, userID, skillIDs); err != nil {
		return api.UpdateSkillsResponse{}, err
	}

	sort.Slice(activeSkills, func(i, j int) bool {
		if activeSkills[i].Name != activeSkills[j].Name {
			return activeSkills[i].Name < activeSkills[j].Name
		}
		return activeSkills[i].Slug < activeSkills[j].Slug
	})

	return api.UpdateSkillsResponse{
		Success: true,
		Data: api.UpdateSkillsData{
			Skills:            toSkillItems(activeSkills),
			IgnoredSkillSlugs: ignored,
		},
	}, nil
}

func (s *UserService) ListBookmarks(ctx context.Context, userID string) (api.BookmarksResponse, error) {
	if _, err := s.userRepo.GetUserByID(ctx, userID); errors.Is(err, model.ErrNotFound) {
		return api.BookmarksResponse{}, model.ErrUnauthorized
	} else if err != nil {
		return api.BookmarksResponse{}, err
	}

	bookmarks, err := s.userRepo.ListBookmarks(ctx, userID)
	if err != nil {
		return api.BookmarksResponse{}, err
	}

	items := make([]api.BookmarkItem, 0, len(bookmarks))
	for _, b := range bookmarks {
		items = append(items, api.BookmarkItem{
			RoleSlug:          b.RoleSlug,
			RoleName:          b.RoleName,
			TotalJobs:         b.TotalJobs,
			TotalJobsAnalyzed: b.TotalJobsAnalyzed,
			CreatedAt:         b.CreatedAt.UTC(),
		})
	}
	return api.BookmarksResponse{
		Success: true,
		Data:    items,
	}, nil
}

func (s *UserService) AddBookmark(ctx context.Context, userID, rawRoleSlug string) error {
	slug := strings.ToLower(strings.TrimSpace(rawRoleSlug))
	if !ValidSlug(slug) {
		return model.NewValidationError(model.FieldError{Field: "role_slug", Message: "must be a valid role slug"})
	}
	if _, err := s.userRepo.GetUserByID(ctx, userID); errors.Is(err, model.ErrNotFound) {
		return model.ErrUnauthorized
	} else if err != nil {
		return err
	}

	role, err := s.refRepo.GetRoleBySlug(ctx, slug)
	if err != nil {
		return err
	}
	return s.userRepo.AddBookmark(ctx, userID, role.ID)
}

func (s *UserService) RemoveBookmark(ctx context.Context, userID, rawRoleSlug string) error {
	slug := strings.ToLower(strings.TrimSpace(rawRoleSlug))
	if !ValidSlug(slug) {
		return model.NewValidationError(model.FieldError{Field: "role_slug", Message: "must be a valid role slug"})
	}
	return s.userRepo.RemoveBookmark(ctx, userID, slug)
}

func (s *UserService) ListHistory(
	ctx context.Context,
	userID string,
	roleSlug *string,
	limitArg *int,
	offsetArg *int,
) (api.HistoryListResponse, error) {
	limit := defaultHistoryLimit
	if limitArg != nil {
		if *limitArg < 1 || *limitArg > maxHistoryLimit {
			return api.HistoryListResponse{}, model.NewValidationError(model.FieldError{
				Field:   "limit",
				Message: "must be between 1 and 100",
			})
		}
		limit = *limitArg
	}
	offset := 0
	if offsetArg != nil {
		if *offsetArg < 0 || *offsetArg > maxHistoryOffset {
			return api.HistoryListResponse{}, model.NewValidationError(model.FieldError{
				Field:   "offset",
				Message: "must be between 0 and 10000",
			})
		}
		offset = *offsetArg
	}

	if _, err := s.userRepo.GetUserByID(ctx, userID); errors.Is(err, model.ErrNotFound) {
		return api.HistoryListResponse{}, model.ErrUnauthorized
	} else if err != nil {
		return api.HistoryListResponse{}, err
	}

	var roleID *int
	if roleSlug != nil && strings.TrimSpace(*roleSlug) != "" {
		slug := strings.ToLower(strings.TrimSpace(*roleSlug))
		if !ValidSlug(slug) {
			return api.HistoryListResponse{}, model.NewValidationError(model.FieldError{
				Field:   "role",
				Message: "must be a valid role slug",
			})
		}
		role, err := s.refRepo.GetRoleBySlug(ctx, slug)
		if err != nil {
			return api.HistoryListResponse{}, err
		}
		id := role.ID
		roleID = &id
	}

	records, total, err := s.userRepo.ListHistory(ctx, userID, roleID, limit, offset)
	if err != nil {
		return api.HistoryListResponse{}, err
	}

	items := make([]api.HistoryItem, 0, len(records))
	for _, rec := range records {
		items = append(items, toHistoryItem(rec))
	}

	return api.HistoryListResponse{
		Success: true,
		Data:    items,
		Meta: api.PaginationMeta{
			Total:  total,
			Limit:  limit,
			Offset: offset,
		},
	}, nil
}

func (s *UserService) CreateHistory(ctx context.Context, userID string, in AnalyzeInput) (api.HistoryCreateResponse, error) {
	if _, err := s.userRepo.GetUserByID(ctx, userID); errors.Is(err, model.ErrNotFound) {
		return api.HistoryCreateResponse{}, model.ErrUnauthorized
	} else if err != nil {
		return api.HistoryCreateResponse{}, err
	}

	analysis, err := s.analyzerSvc.Analyze(ctx, in)
	if err != nil {
		return api.HistoryCreateResponse{}, err
	}

	role, err := s.refRepo.GetRoleBySlug(ctx, analysis.Data.Role.Slug)
	if err != nil {
		return api.HistoryCreateResponse{}, err
	}

	levels := make([]string, 0, len(analysis.Data.Levels))
	for _, l := range analysis.Data.Levels {
		levels = append(levels, string(l))
	}

	// Normalized input slugs: valid owned skills (matched + other_owned) preserve exact evaluated set.
	inputSlugs := make([]string, 0, len(in.SkillSlugs))
	seen := make(map[string]bool, len(in.SkillSlugs))
	for _, raw := range in.SkillSlugs {
		slug := strings.ToLower(strings.TrimSpace(raw))
		if slug != "" && !seen[slug] {
			seen[slug] = true
			inputSlugs = append(inputSlugs, slug)
		}
	}

	rec := model.HistoryRecord{
		RoleSlug:              role.Slug,
		RoleName:              role.Name,
		Levels:                levels,
		TopN:                  analysis.Data.TopN,
		MatchScore:            analysis.Data.MatchScore,
		InputSkillSlugs:       inputSlugs,
		MatchedSkills:         toSnapshotSkills(analysis.Data.MatchedSkills),
		MissingPrioritySkills: toSnapshotSkills(analysis.Data.MissingPrioritySkills),
		DataAsOf:              analysis.Meta.DataAsOf,
	}

	saved, err := s.userRepo.CreateHistory(ctx, userID, role.ID, rec, MaxHistoryPerUser)
	if err != nil {
		return api.HistoryCreateResponse{}, err
	}

	return api.HistoryCreateResponse{
		Success: true,
		Data:    toHistoryItem(saved),
	}, nil
}

func (s *UserService) DeleteHistory(ctx context.Context, userID string, historyID int64) error {
	if historyID < 1 {
		return model.ErrNotFound
	}
	return s.userRepo.DeleteHistory(ctx, userID, historyID)
}

func toSkillItems(skills []model.Skill) []api.SkillItem {
	items := make([]api.SkillItem, 0, len(skills))
	for _, sk := range skills {
		items = append(items, api.SkillItem{
			Slug:     sk.Slug,
			Name:     sk.Name,
			Category: api.SkillCategory(sk.Category),
		})
	}
	return items
}

func toSnapshotSkills(items []api.SkillDemand) []model.HistorySkillSnapshot {
	out := make([]model.HistorySkillSnapshot, 0, len(items))
	for _, item := range items {
		out = append(out, model.HistorySkillSnapshot{
			SkillSlug:        item.SkillSlug,
			SkillName:        item.SkillName,
			Category:         string(item.Category),
			DemandCount:      item.DemandCount,
			DemandPercentage: item.DemandPercentage,
		})
	}
	return out
}

func toHistoryItem(rec model.HistoryRecord) api.HistoryItem {
	levels := make([]api.ExperienceLevel, 0, len(rec.Levels))
	for _, l := range rec.Levels {
		levels = append(levels, api.ExperienceLevel(l))
	}
	matched := make([]api.SkillDemand, 0, len(rec.MatchedSkills))
	for _, m := range rec.MatchedSkills {
		matched = append(matched, api.SkillDemand{
			SkillSlug:        m.SkillSlug,
			SkillName:        m.SkillName,
			Category:         api.SkillCategory(m.Category),
			DemandCount:      m.DemandCount,
			DemandPercentage: m.DemandPercentage,
		})
	}
	missing := make([]api.SkillDemand, 0, len(rec.MissingPrioritySkills))
	for _, m := range rec.MissingPrioritySkills {
		missing = append(missing, api.SkillDemand{
			SkillSlug:        m.SkillSlug,
			SkillName:        m.SkillName,
			Category:         api.SkillCategory(m.Category),
			DemandCount:      m.DemandCount,
			DemandPercentage: m.DemandPercentage,
		})
	}
	inputs := rec.InputSkillSlugs
	if inputs == nil {
		inputs = []string{}
	}
	return api.HistoryItem{
		Id: rec.ID,
		Role: api.RoleRef{
			Slug: rec.RoleSlug,
			Name: rec.RoleName,
		},
		Levels:                levels,
		TopN:                  rec.TopN,
		MatchScore:            rec.MatchScore,
		InputSkillSlugs:       inputs,
		MatchedSkills:         matched,
		MissingPrioritySkills: missing,
		DataAsOf:              rec.DataAsOf.UTC(),
		CreatedAt:             rec.CreatedAt.UTC(),
	}
}
