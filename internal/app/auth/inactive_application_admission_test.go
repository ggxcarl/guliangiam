package auth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	authorizationcodedomain "github.com/guliangiam/guliangiam/internal/domain/authorizationcodes"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestPasswordLogin_InactiveApplicationRejected(t *testing.T) {
	org := newTestOrg()
	user := newTestUser()
	app := newTestApp(func(a *applicationdomain.Application) {
		a.Status = "inactive"
	})
	uow := newTestUow(org, user, app)
	svc := newTestService(uow)

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Password:         testPassword,
		ApplicationID:    testAppID,
	})
	require.Error(t, err)
	require.Nil(t, result)

	typed, ok := err.(*apperrors.Error)
	require.True(t, ok)
	require.Equal(t, apperrors.CodeUnauthorized, typed.Code)
}

func TestExchangeAuthorizationCode_InactiveApplicationRejectedBeforeRedemption(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	verifier := "inactive-app-code-verifier-0123456789-0123456789"
	app := &applicationdomain.Application{
		ID:                      "app-inactive-code",
		OrganizationID:          "org-1",
		Slug:                    "inactive-code-app",
		ClientID:                "inactive-code-client",
		TokenEndpointAuthMethod: applicationdomain.TokenEndpointAuthMethodNone,
		GrantTypes:              []string{grantAuthorizationCode},
	}
	currentApp := *app
	currentApp.Status = "inactive"
	baseAppRepo := &loginTestAppRepository{
		apps:       map[string]*applicationdomain.Application{app.ID: app},
		byClientID: map[string]*applicationdomain.Application{app.ClientID: app},
	}
	splitAppRepo := &phaseSplitAppRepository{
		loginTestAppRepository: baseAppRepo,
		currentByID:            &currentApp,
	}
	codeRepo := &familyAuthCodeRepository{code: &authorizationcodedomain.AuthorizationCode{
		ID:              "code-inactive",
		Code:            "plain-inactive-code",
		UserID:          "user-1",
		OrganizationID:  "org-1",
		ApplicationID:   app.ID,
		RedirectURI:     "https://portal.example.com/callback",
		CodeChallenge:   buildPKCEChallenge(verifier),
		ChallengeMethod: pkceChallengeMethodS256,
		ExpiresAt:       now.Add(5 * time.Minute),
	}}
	innerUow := &familyExchangeUnitOfWork{
		serviceTestUnitOfWork: &serviceTestUnitOfWork{
			loginTestUnitOfWork: &loginTestUnitOfWork{
				appRepo: baseAppRepo,
				orgRepo: &loginTestOrgRepository{orgs: map[string]*orgdomain.Organization{
					"org-1": {ID: "org-1", Slug: "org-1"},
				}},
				userRepo: &loginTestUserRepository{users: map[string]*userdomain.User{
					"user-1": {ID: "user-1", OrganizationID: "org-1", Username: "jane", Status: "active"},
				}},
			},
			tokenRepo: &testTokenRepository{},
		},
		codeRepo: codeRepo,
	}
	uow := &phaseSplitExchangeUnitOfWork{
		familyExchangeUnitOfWork: innerUow,
		appRepo:                  splitAppRepo,
	}
	svc := Service{
		Clock:         fakeClock{fixedTime: now},
		UUIDGenerator: &familySeqUUIDGenerator{},
		UOW:           uow,
	}

	resp, err := svc.ExchangeAuthorizationCode(context.Background(), ExchangeAuthorizationCodeCommand{
		GrantType:    grantAuthorizationCode,
		ClientID:     app.ClientID,
		Code:         codeRepo.code.Code,
		RedirectURI:  codeRepo.code.RedirectURI,
		CodeVerifier: verifier,
	})
	require.Error(t, err)
	require.Nil(t, resp)
	require.Empty(t, codeRepo.usedIDs, "inactive application must not redeem the authorization code")
}

type phaseSplitAppRepository struct {
	*loginTestAppRepository
	currentByID *applicationdomain.Application
}

func (r *phaseSplitAppRepository) GetByID(ctx context.Context, id string) (*applicationdomain.Application, error) {
	if r.currentByID != nil && id == r.currentByID.ID {
		return r.currentByID, nil
	}
	return r.loginTestAppRepository.GetByID(ctx, id)
}

type phaseSplitExchangeUnitOfWork struct {
	*familyExchangeUnitOfWork
	appRepo applicationdomain.Repository
}

func (u *phaseSplitExchangeUnitOfWork) Applications() applicationdomain.Repository {
	return u.appRepo
}

func (u *phaseSplitExchangeUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}
