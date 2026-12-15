package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"skillradar/api/internal/model"
)

type fakeUserWorkspaceRepo struct {
	user          model.User
	userSkills    []int
	bookmarks     map[int]bool
	history       []model.HistoryRecord
	lastCapPassed int
}

func (f *fakeUserWorkspaceRepo) GetUserByID(_ context.Context, userID string) (model.User, error) {
	if f.user.ID != userID {
		return model.User{}, model.ErrNotFound
	}
	return f.user, nil
}

func (f *fakeUserWorkspaceRepo) UpdateFullName(_ context.Context, userID, fullName string) (model.User, error) {
	if f.user.ID != userID {
		return model.User{}, model.ErrNotFound
	}
	f.user.FullName = fullName
	return f.user, nil
}

func (f *fakeUserWorkspaceRepo) ListUserSkills(context.Context, string) ([]model.Skill, error) {
	return nil, nil
}

func (f *fakeUserWorkspaceRepo) ReplaceUserSkills(_ context.Context, _ string, skillIDs []int) error {
	f.userSkills = append([]int(nil), skillIDs...)
	return nil
}

func (f *fakeUserWorkspaceRepo) ListBookmarks(context.Context, string) ([]model.Bookmark, error) {
	return nil, nil
}

func (f *fakeUserWorkspaceRepo) AddBookmark(_ context.Context, _ string, roleID int) error {
	f.bookmarks[roleID] = true
	return nil
}

func (f *fakeUserWorkspaceRepo) RemoveBookmark(context.Context, string, string) error {
	return nil
}

func (f *fakeUserWorkspaceRepo) ListHistory(_ context.Context, _ string, _ *int, _, _ int) ([]model.HistoryRecord, int, error) {
	return f.history, len(f.history), nil
}

func (f *fakeUserWorkspaceRepo) CreateHistory(_ context.Context, _ string, _ int, rec model.HistoryRecord, maxPerUser int) (model.HistoryRecord, error) {
	f.lastCapPassed = maxPerUser
	rec.ID = int64(len(f.history) + 1)
	rec.CreatedAt = time.Now().UTC()
	f.history = append(f.history, rec)
	return rec, nil
}

func (f *fakeUserWorkspaceRepo) DeleteHistory(_ context.Context, _ string, historyID int64) error {
	for i, h := range f.history {
		if h.ID == historyID {
			f.history = append(f.history[:i], f.history[i+1:]...)
			return nil
		}
	}
	return model.ErrNotFound
}

func TestUserWorkspaceSkillsAndHistory(t *testing.T) {
	analyzerSvc, refRepo, _ := makeAnalyzerFixture()
	uid := uuid.NewString()
	uRepo := &fakeUserWorkspaceRepo{
		user: model.User{
			ID:        uid,
			Email:     "dev@example.com",
			FullName:  "Dev User",
			CreatedAt: time.Now().UTC(),
		},
		bookmarks: make(map[int]bool),
	}
	svc := NewUserService(uRepo, refRepo, analyzerSvc)
	ctx := context.Background()

	// ReplaceSkills deduplicates and reports unknown slugs in ignored_skill_slugs.
	skResp, err := svc.ReplaceSkills(ctx, uid, []string{"skill-01", "SKILL-01", "unknown-slug"})
	if err != nil {
		t.Fatalf("ReplaceSkills failed: %v", err)
	}
	if len(skResp.Data.Skills) != 1 || skResp.Data.Skills[0].Slug != "skill-01" {
		t.Fatalf("unexpected saved skills: %+v", skResp.Data.Skills)
	}
	if len(skResp.Data.IgnoredSkillSlugs) != 1 || skResp.Data.IgnoredSkillSlugs[0] != "unknown-slug" {
		t.Fatalf("unexpected ignored slugs: %+v", skResp.Data.IgnoredSkillSlugs)
	}

	// CreateHistory runs server-side analyzer and enforces 100-entry cap.
	histResp, err := svc.CreateHistory(ctx, uid, AnalyzeInput{
		RoleSlug:   "small-role",
		SkillSlugs: []string{"skill-02"},
	})
	if err != nil {
		t.Fatalf("CreateHistory failed: %v", err)
	}
	if histResp.Data.MatchScore != 33.33 {
		t.Fatalf("expected server-computed match_score=33.33, got %v", histResp.Data.MatchScore)
	}
	if uRepo.lastCapPassed != MaxHistoryPerUser {
		t.Fatalf("expected history cap=%d, got %d", MaxHistoryPerUser, uRepo.lastCapPassed)
	}

	// DeleteHistory on unknown ID returns ErrNotFound.
	if err := svc.DeleteHistory(ctx, uid, 999); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := svc.DeleteHistory(ctx, uid, histResp.Data.Id); err != nil {
		t.Fatalf("expected delete own history to succeed, got %v", err)
	}
}
