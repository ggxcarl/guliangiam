package users

import (
	"context"
	"testing"
	"time"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	platformadmins "github.com/guliangiam/guliangiam/internal/domain/platform_admins"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	webauthndomain "github.com/guliangiam/guliangiam/internal/domain/webauthn"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// C08：删除路径的平台管理员目标保护 + 自删守卫
// ---------------------------------------------------------------------------

func deleteGuardsService(uow *testUnitOfWork) *Service {
	return &Service{
		Clock: fakeClock{fixedTime: time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)},
		UOW:   uow,
	}
}

func TestDeleteUser_SelfDeleteRejected(t *testing.T) {
	userRepo := &mockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) {
			user := newTestUser()
			return user, nil
		},
	}
	uow := &testUnitOfWork{users: userRepo, platformAdmins: platformAdminNotFound()}

	err := deleteGuardsService(uow).DeleteUser(context.Background(), DeleteUserCommand{
		OrganizationID: testOrganizationID,
		ID:             testUserID,
		ActorID:        testUserID,
	})
	requireCode(t, err, apperrors.CodeUnprocessableEntity)
}

func TestDeleteUser_PlatformAdminTargetRejectedForNonPlatformActor(t *testing.T) {
	userRepo := &mockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) {
			return newTestUser(), nil
		},
	}
	uow := &testUnitOfWork{
		users: userRepo,
		platformAdmins: stubPlatformAdminRepo{admin: &platformadmins.PlatformAdmin{
			ID: "pa-1", UserID: testUserID, IsActive: true,
		}},
	}

	err := deleteGuardsService(uow).DeleteUser(context.Background(), DeleteUserCommand{
		OrganizationID: testOrganizationID,
		ID:             testUserID,
		ActorID:        "019operator-0000-7000-8000-000000000002",
	})
	// 非平台管理员调用方 → 404，不暴露目标存在性。
	requireCode(t, err, apperrors.CodeNotFound)
}

func TestDeleteUser_BootstrapPlatformAdminRejectedEvenForPlatformActor(t *testing.T) {
	userRepo := &mockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) {
			return newTestUser(), nil
		},
	}
	uow := &testUnitOfWork{
		users: userRepo,
		platformAdmins: stubPlatformAdminRepo{admin: &platformadmins.PlatformAdmin{
			ID: "pa-1", UserID: testUserID, IsActive: true,
		}},
		platformAdminScope: stubPlatformAdminScopeRepo{scopes: []*platformadmins.PlatformAdminScope{
			{PlatformAdminID: "pa-1", IsBootstrap: true},
		}},
	}

	err := deleteGuardsService(uow).DeleteUser(context.Background(), DeleteUserCommand{
		OrganizationID:       testOrganizationID,
		ID:                   testUserID,
		ActorID:              "019operator-0000-7000-8000-000000000002",
		ActorIsPlatformAdmin: true,
	})
	// bootstrap 平台管理员即使由平台管理员调用也 404。
	requireCode(t, err, apperrors.CodeNotFound)
}

func TestPatchUser_PlatformAdminLifecycleMutationsAreProtected(t *testing.T) {
	for _, mutation := range []struct {
		name  string
		apply func(*PatchUserCommand)
	}{
		{name: "forbidden", apply: func(c *PatchUserCommand) { value := true; c.IsForbidden = &value }},
		{name: "disabled status", apply: func(c *PatchUserCommand) { value := "disabled"; c.Status = &value }},
		{name: "deleted", apply: func(c *PatchUserCommand) { value := true; c.IsDeleted = &value }},
		{name: "admin flag", apply: func(c *PatchUserCommand) { value := false; c.IsAdmin = &value }},
	} {
		t.Run(mutation.name+"/ordinary actor", func(t *testing.T) {
			updated := false
			user := newTestUser()
			user.IsAdmin = true
			uow := &testUnitOfWork{
				users: &mockUserRepo{
					getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) { return user, nil },
					updateForOrganizationFn: func(context.Context, *userdomain.User, string) error {
						updated = true
						return nil
					},
				},
				platformAdmins: stubPlatformAdminRepo{admin: &platformadmins.PlatformAdmin{
					ID: "pa-1", UserID: testUserID, IsActive: true,
				}},
			}
			command := PatchUserCommand{
				OrganizationID: testOrganizationID, ID: testUserID, Revision: 1,
				ActorID: "operator-user",
			}
			mutation.apply(&command)

			err := deleteGuardsService(uow).PatchUser(context.Background(), command)
			requireCode(t, err, apperrors.CodeNotFound)
			assert.False(t, updated, "rejected platform-target patch must not write the user")
		})
	}

	t.Run("bootstrap target rejected for platform actor", func(t *testing.T) {
		user := newTestUser()
		uow := &testUnitOfWork{
			users: &mockUserRepo{
				getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) { return user, nil },
			},
			platformAdmins: stubPlatformAdminRepo{admin: &platformadmins.PlatformAdmin{
				ID: "pa-1", UserID: testUserID, IsActive: true,
			}},
			platformAdminScope: stubPlatformAdminScopeRepo{scopes: []*platformadmins.PlatformAdminScope{
				{PlatformAdminID: "pa-1", IsBootstrap: true},
			}},
		}
		forbidden := true
		err := deleteGuardsService(uow).PatchUser(context.Background(), PatchUserCommand{
			OrganizationID: testOrganizationID, ID: testUserID, Revision: 1,
			ActorIsPlatformAdmin: true, IsForbidden: &forbidden,
		})
		requireCode(t, err, apperrors.CodeNotFound)
	})

	t.Run("ordinary status patch unchanged", func(t *testing.T) {
		user := newTestUser()
		updated := false
		uow := &testUnitOfWork{
			users: &mockUserRepo{
				getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) { return user, nil },
				updateForOrganizationFn: func(context.Context, *userdomain.User, string) error {
					updated = true
					return nil
				},
			},
			platformAdmins: platformAdminNotFound(),
		}
		forbidden := true
		err := deleteGuardsService(uow).PatchUser(context.Background(), PatchUserCommand{
			OrganizationID: testOrganizationID, ID: testUserID, Revision: 1,
			IsForbidden: &forbidden,
		})
		require.NoError(t, err)
		assert.True(t, updated)
	})
}

// ---------------------------------------------------------------------------
// C09：GetUser 回填 webauthnCredentialCount / consentSummary
// ---------------------------------------------------------------------------

func TestGetUser_BackfillsWebauthnAndConsentCounts(t *testing.T) {
	user := newTestUser()
	user.ApplicationScopes = []userdomain.ConsentRecord{
		{Application: "app-1", Scopes: []string{"read"}, GrantedAt: "2026-01-01T00:00:00Z"},
		{Application: "app-2", Scopes: []string{"write"}, GrantedAt: "2026-02-01T00:00:00Z"},
	}
	userRepo := &mockUserRepo{
		getByIDForOrganizationFn: func(context.Context, string, string) (*userdomain.User, error) {
			return user, nil
		},
	}
	orgRepo := &mockOrgRepo{
		getByIDFn: func(context.Context, string) (*orgdomain.Organization, error) {
			return newTestOrganization(), nil
		},
	}
	webauthn := &waMockRepo{
		listByUserIDFn: func(_ context.Context, userID string) ([]*webauthndomain.Credential, error) {
			require.Equal(t, testUserID, userID)
			return []*webauthndomain.Credential{{}, {}, {}}, nil
		},
	}
	uow := &testUnitOfWork{users: userRepo, organizations: orgRepo, webauthn: webauthn}

	detail, err := deleteGuardsService(uow).GetUser(context.Background(), testUserID, testOrganizationID)
	require.NoError(t, err)
	assert.Equal(t, 3, detail.WebauthnCredentialCount)
	assert.Equal(t, 2, detail.ConsentSummary["totalConsents"])
	assert.Equal(t, 2, detail.ConsentSummary["activeConsents"])
}

// ---------------------------------------------------------------------------
// C12：PATCH 空白 status/userType → 422（规范 4.14.1）
// ---------------------------------------------------------------------------

func TestValidatePatchUserCommand_BlankFieldsReturn422(t *testing.T) {
	blank := " "
	for _, cmd := range []PatchUserCommand{
		{UserType: &blank},
		{Status: &blank},
	} {
		err := validatePatchUserCommand(cmd)
		requireCode(t, err, apperrors.CodeUnprocessableEntity)
	}
}
