package users

import (
	"context"
	"errors"
	"testing"
	"time"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestPatchUser_ResultRevisionIsPersistedVersion(t *testing.T) {
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	stored := newTestUser()
	stored.Revision = 7
	repo := &mockUserRepo{
		getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return stored, nil
		},
	}
	svc := Service{Clock: fakeClock{fixedTime: now}, UOW: &testUnitOfWork{users: repo}}
	var revision int64
	err := svc.PatchUser(context.Background(), PatchUserCommand{
		ID: testUserID, OrganizationID: testOrganizationID, Revision: 7, ResultRevision: &revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	if revision != 8 || stored.Revision != 8 {
		t.Fatalf("result/stored revision = %d/%d, want 8/8", revision, stored.Revision)
	}
}

func TestUpdateUserProfile_OptionalCASAndResultRevision(t *testing.T) {
	newService := func(revision int64) (*Service, *userdomain.User, *int) {
		stored := newTestUser()
		stored.Revision = revision
		updates := 0
		repo := &mockUserRepo{
			getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
				return stored, nil
			},
			updateForOrganizationFn: func(_ context.Context, user *userdomain.User, _ string) error {
				updates++
				stored = user
				return nil
			},
		}
		return &Service{
			Clock: fakeClock{fixedTime: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)},
			UOW:   &testUnitOfWork{users: repo},
		}, stored, &updates
	}

	t.Run("mismatch rejects without update", func(t *testing.T) {
		svc, _, updates := newService(9)
		var revision int64 = 123
		err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
			UserID: testUserID, OrganizationID: testOrganizationID, Revision: 8, ResultRevision: &revision,
		})
		var appErr *apperrors.Error
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodePreconditionFailed {
			t.Fatalf("error = %v, want precondition failed", err)
		}
		if *updates != 0 || revision != 123 {
			t.Fatalf("updates=%d revision=%d, want no write and untouched output", *updates, revision)
		}
	})

	t.Run("matching precondition returns next revision", func(t *testing.T) {
		svc, _, updates := newService(9)
		var revision int64
		err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
			UserID: testUserID, OrganizationID: testOrganizationID, Revision: 9, ResultRevision: &revision,
		})
		if err != nil {
			t.Fatal(err)
		}
		if *updates != 1 || revision != 10 {
			t.Fatalf("updates=%d revision=%d, want 1/10", *updates, revision)
		}
	})

	t.Run("negative revision is invalid before any read or write", func(t *testing.T) {
		svc, _, updates := newService(9)
		err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
			UserID: testUserID, OrganizationID: testOrganizationID, Revision: -1,
		})
		var appErr *apperrors.Error
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidArgument {
			t.Fatalf("error = %v, want invalid argument", err)
		}
		if *updates != 0 {
			t.Fatalf("updates=%d, want no write", *updates)
		}
	})

	t.Run("zero preserves legacy last-write-wins behavior", func(t *testing.T) {
		svc, _, updates := newService(9)
		err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
			UserID: testUserID, OrganizationID: testOrganizationID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if *updates != 1 {
			t.Fatalf("updates=%d, want legacy write", *updates)
		}
	})
}

func TestUpdateUserCollections_ResultRevisionDoesNotIncrement(t *testing.T) {
	stored := newTestUser()
	stored.Revision = 11
	repo := &mockUserRepo{
		getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return stored, nil
		},
	}
	svc := Service{Clock: fakeClock{fixedTime: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}, UOW: &testUnitOfWork{users: repo}}
	var revision int64
	err := svc.UpdateUserCollections(context.Background(), UpdateUserCollectionsCommand{
		UserID: testUserID, OrganizationID: testOrganizationID, ResultRevision: &revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	if revision != 11 || stored.Revision != 11 {
		t.Fatalf("result/stored revision = %d/%d, want unchanged 11", revision, stored.Revision)
	}
}

func TestUpdateUserCredentials_ResultRevision(t *testing.T) {
	stored := newTestUser()
	stored.Revision = 4
	repo := &mockUserRepo{
		getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
			return stored, nil
		},
	}
	svc := Service{Clock: fakeClock{fixedTime: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}, UOW: &testUnitOfWork{users: repo}}
	needUpdatePassword := false
	result, err := svc.UpdateUserCredentials(context.Background(), UpdateUserCredentialsCommand{
		UserID: testUserID, OrganizationID: testOrganizationID, NeedUpdatePassword: &needUpdatePassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Revision != 5 || stored.Revision != 5 {
		t.Fatalf("result/stored revision = %d/%d, want 5/5", result.Revision, stored.Revision)
	}
}
