package users

import (
	"context"
	"errors"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

type permissionCacheInvalidatorSpy struct {
	calls int
}

func (s *permissionCacheInvalidatorSpy) InvalidateAllPermissionCaches() { s.calls++ }

type adminGuardHiddenRepo struct {
	userdomain.Repository
}

type adminGuardHiddenUOW struct {
	*testUnitOfWork
	users userdomain.Repository
}

func (u *adminGuardHiddenUOW) Users() userdomain.Repository { return u.users }

func (u *adminGuardHiddenUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func adminPatchFixture(t *testing.T, isAdmin bool, activeAdmins int64) (*Service, *mockUserRepo, *permissionCacheInvalidatorSpy, *bool) {
	t.Helper()
	current := newTestUser()
	current.IsAdmin = isAdmin
	updated := false
	repo := &mockUserRepo{
		getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			copy := *current
			return &copy, nil
		},
		updateForOrganizationFn: func(_ context.Context, user *userdomain.User, _ string) error {
			updated = true
			current = user
			return nil
		},
		countActiveAdminsFn: func(_ context.Context, _ string) (int64, error) { return activeAdmins, nil },
	}
	cache := &permissionCacheInvalidatorSpy{}
	svc := &Service{
		Clock:                      fakeClock{fixedTime: time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)},
		UOW:                        &testUnitOfWork{users: repo},
		PermissionCacheInvalidator: cache,
	}
	demote := false
	t.Cleanup(func() {
		if t.Failed() && updated {
			t.Log("unexpected user update in failed admin guard test")
		}
	})
	return svc, repo, cache, &demote
}

func TestPatchUser_AdminFlagGuards(t *testing.T) {
	t.Run("self demotion is forbidden before count or write", func(t *testing.T) {
		svc, repo, _, demote := adminPatchFixture(t, true, 2)
		countCalls := 0
		repo.countActiveAdminsFn = func(context.Context, string) (int64, error) {
			countCalls++
			return 2, nil
		}
		err := svc.PatchUser(context.Background(), PatchUserCommand{
			OrganizationID: testOrganizationID, ID: testUserID, ActorID: testUserID,
			IsAdmin: demote, Revision: 1,
		})
		assertAdminErrorCode(t, err, apperrors.CodeForbidden)
		if countCalls != 0 {
			t.Fatalf("count calls = %d, want 0 after self-demotion rejection", countCalls)
		}
	})

	t.Run("last active admin cannot be demoted", func(t *testing.T) {
		svc, repo, cache, demote := adminPatchFixture(t, true, 1)
		updateCalls := 0
		repo.updateForOrganizationFn = func(context.Context, *userdomain.User, string) error {
			updateCalls++
			return nil
		}
		err := svc.PatchUser(context.Background(), PatchUserCommand{
			OrganizationID: testOrganizationID, ID: testUserID, ActorID: "another-admin",
			IsAdmin: demote, Revision: 1,
		})
		assertAdminErrorCode(t, err, apperrors.CodeConflict)
		if updateCalls != 0 || cache.calls != 0 {
			t.Fatalf("updates=%d cache invalidations=%d, want 0/0", updateCalls, cache.calls)
		}
	})

	t.Run("last active admin cannot be disabled", func(t *testing.T) {
		svc, _, _, _ := adminPatchFixture(t, true, 1)
		status := "disabled"
		err := svc.PatchUser(context.Background(), PatchUserCommand{
			OrganizationID: testOrganizationID, ID: testUserID, ActorID: "another-admin",
			Status: &status, Revision: 1,
		})
		assertAdminErrorCode(t, err, apperrors.CodeConflict)
	})

	t.Run("another admin may be demoted and cache is invalidated", func(t *testing.T) {
		svc, repo, cache, demote := adminPatchFixture(t, true, 2)
		updateCalls := 0
		repo.updateForOrganizationFn = func(_ context.Context, user *userdomain.User, _ string) error {
			updateCalls++
			if user.IsAdmin {
				t.Fatal("persisted user still has admin flag")
			}
			return nil
		}
		err := svc.PatchUser(context.Background(), PatchUserCommand{
			OrganizationID: testOrganizationID, ID: testUserID, ActorID: "another-admin",
			IsAdmin: demote, Revision: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		if updateCalls != 1 || cache.calls != 1 {
			t.Fatalf("updates=%d cache invalidations=%d, want 1/1", updateCalls, cache.calls)
		}
	})

	t.Run("missing repository guard fails closed", func(t *testing.T) {
		svc, repo, _, demote := adminPatchFixture(t, true, 2)
		hidden := &adminGuardHiddenRepo{Repository: repo}
		svc.UOW = &adminGuardHiddenUOW{testUnitOfWork: &testUnitOfWork{users: repo}, users: hidden}
		err := svc.PatchUser(context.Background(), PatchUserCommand{
			OrganizationID: testOrganizationID, ID: testUserID, ActorID: "another-admin",
			IsAdmin: demote, Revision: 1,
		})
		assertAdminErrorCode(t, err, apperrors.CodeUnavailable)
	})
}

func TestDeleteUser_LastActiveAdminRejected(t *testing.T) {
	current := newTestUser()
	current.IsAdmin = true
	repo := &mockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) {
			copy := *current
			return &copy, nil
		},
		countActiveAdminsFn: func(context.Context, string) (int64, error) { return 1, nil },
	}
	svc := Service{Clock: fakeClock{fixedTime: time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)}, UOW: &testUnitOfWork{users: repo}}
	err := svc.DeleteUser(context.Background(), DeleteUserCommand{
		OrganizationID: testOrganizationID, ID: testUserID, ActorID: "another-admin",
	})
	assertAdminErrorCode(t, err, apperrors.CodeConflict)
}

func assertAdminErrorCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %q, got nil", code)
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected application error, got %T: %v", err, err)
	}
	if appErr.Code != code {
		t.Fatalf("error code = %q, want %q (%v)", appErr.Code, code, err)
	}
}
