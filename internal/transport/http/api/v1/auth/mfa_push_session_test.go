package auth

import (
	"context"
	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	notificationproviderdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	domainproviders "github.com/guliangiam/guliangiam/internal/domain/providers"
	domainsessions "github.com/guliangiam/guliangiam/internal/domain/sessions"
	domaintokens "github.com/guliangiam/guliangiam/internal/domain/tokens"
	domainusers "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	pushMfaSessionUser = "01a0ea76-0c00-7000-8000-000000000003"
	pushMfaForeignUser = "body-user-b"
	pushMfaOrgID       = "org-a"
	pushMfaProviderID  = "provider-a"
	pushMfaSessionID   = "session-a"
	pushMfaBearerToken = "gl_pat_synthetic-push-bearer-token"
)

type pushMfaUserRepo struct {
	domainusers.Repository
	requested []string
	updates   int
	user      *domainusers.User
}

func (r *pushMfaUserRepo) GetByID(_ context.Context, id string) (*domainusers.User, error) {
	r.requested = append(r.requested, id)
	if r.user == nil || r.user.ID != id {
		return nil, apperrors.NewNotFound("user not found")
	}
	return r.user, nil
}

func (r *pushMfaUserRepo) GetByIDForOrganization(ctx context.Context, id, organizationID string) (*domainusers.User, error) {
	user, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("user not found")
	}
	return user, nil
}

func (r *pushMfaUserRepo) Update(_ context.Context, _ *domainusers.User) error {
	r.updates++
	return nil
}

func (r *pushMfaUserRepo) ReplaceMfaMethods(_ context.Context, _ string, _ []domainusers.UserMfaMethod) error {
	return nil
}

type pushMfaProviderRepo struct {
	domainproviders.Repository
	provider *domainproviders.Provider
}

func (r *pushMfaProviderRepo) GetByID(_ context.Context, id string) (*domainproviders.Provider, error) {
	if r.provider == nil || r.provider.ID != id {
		return nil, apperrors.NewNotFound("provider not found")
	}
	return r.provider, nil
}

func (r *pushMfaProviderRepo) GetConfig(_ context.Context, providerID string) (*domainproviders.ProviderConfig, error) {
	return &domainproviders.ProviderConfig{ProviderID: providerID, Config: map[string]any{}}, nil
}

func (r *pushMfaProviderRepo) GetByIDForOrganization(_ context.Context, id, organizationID string) (*domainproviders.Provider, error) {
	provider, err := r.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if provider.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("provider not found")
	}
	return provider, nil
}

type pushMfaSessionRepo struct {
	domainsessions.Repository
	revokedUsers []string
	getErr       error
}

func (r *pushMfaSessionRepo) GetByID(_ context.Context, id string) (*domainsessions.Session, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if id != pushMfaSessionID {
		return nil, apperrors.NewNotFound("session not found")
	}
	now := time.Now()
	return &domainsessions.Session{
		ID: id, UserID: pushMfaSessionUser, Username: "alice",
		OrganizationID: pushMfaOrgID, SessionState: domainsessions.StateActive,
		ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}, nil
}

func (r *pushMfaSessionRepo) GetByTokenHash(ctx context.Context, _ string) (*domainsessions.Session, error) {
	return r.GetByID(ctx, pushMfaSessionID)
}

func (r *pushMfaSessionRepo) Create(_ context.Context, _ *domainsessions.Session) error { return nil }

func (r *pushMfaSessionRepo) Revoke(_ context.Context, _ string, _ time.Time) error { return nil }

func (r *pushMfaSessionRepo) RevokeByUser(_ context.Context, userID string, _ time.Time) (int64, error) {
	r.revokedUsers = append(r.revokedUsers, userID)
	return 0, nil
}

type pushMfaTokenRepo struct {
	domaintokens.Repository
	revokedUsers []string
}

func (r *pushMfaTokenRepo) RevokeRefreshByUser(_ context.Context, userID string, _ time.Time) (int64, error) {
	r.revokedUsers = append(r.revokedUsers, userID)
	return 0, nil
}

func (r *pushMfaTokenRepo) RevokeByQuery(_ context.Context, query domaintokens.RevokeQuery, _ time.Time) (int64, error) {
	r.revokedUsers = append(r.revokedUsers, query.UserID)
	return 0, nil
}

type pushMfaOrgRepo struct {
	orgdomain.Repository
	organization *orgdomain.Organization
}

func (r *pushMfaOrgRepo) GetByID(_ context.Context, id string) (*orgdomain.Organization, error) {
	if r.organization == nil || r.organization.ID != id {
		return nil, apperrors.NewNotFound("organization not found")
	}
	return r.organization, nil
}

type pushMfaUUID struct{}

func (pushMfaUUID) NewString() (string, error) { return "generated-push-mfa-id", nil }

// pushMfaTestUOW embeds the full UnitOfWork solely to satisfy WithinTransaction's
// callback type; every repository used by the push MFA mutations is overridden.
type pushMfaTestUOW struct {
	audituow.AuditUOW
	users                 *pushMfaUserRepo
	orgs                  *pushMfaOrgRepo
	providers             *pushMfaProviderRepo
	notificationProviders *pushMfaChallengeNativeProviderRepo
	sessions              *pushMfaSessionRepo
	tokens                *pushMfaTokenRepo
}

func (u *pushMfaTestUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *pushMfaTestUOW) Users() domainusers.Repository { return u.users }

func (u *pushMfaTestUOW) Organizations() orgdomain.Repository { return u.orgs }

func (u *pushMfaTestUOW) Providers() domainproviders.Repository { return u.providers }

func (u *pushMfaTestUOW) NotificationProviders() notificationproviderdomain.Repository {
	return u.notificationProviders
}

func (u *pushMfaTestUOW) Sessions() domainsessions.Repository { return u.sessions }

func (u *pushMfaTestUOW) Tokens() domaintokens.Repository { return u.tokens }

func newPushMfaTestHandler(t *testing.T) (Handler, *pushMfaUserRepo, *pushMfaSessionRepo, *pushMfaTokenRepo, *pushMfaTestUOW) {
	t.Helper()
	users := &pushMfaUserRepo{user: &domainusers.User{
		ID:             pushMfaSessionUser,
		OrganizationID: pushMfaOrgID,
		Username:       "alice",
		MfaMethods: []domainusers.UserMfaMethod{{
			ID: "mfa-push-a", UserID: pushMfaSessionUser, MethodType: "push",
			Enabled: true, Verified: true, DisplayName: "Push Notification",
		}},
	}}
	sessions := &pushMfaSessionRepo{}
	tokens := &pushMfaTokenRepo{}
	uow := &pushMfaTestUOW{
		users: users,
		orgs: &pushMfaOrgRepo{organization: &orgdomain.Organization{
			ID: pushMfaOrgID, Slug: "org-a", DisplayName: "Org A",
		}},
		providers: &pushMfaProviderRepo{provider: &domainproviders.Provider{
			ID: pushMfaProviderID, OrganizationID: pushMfaOrgID,
			Category:     domainproviders.ProviderCategory("Notification"),
			ProviderType: domainproviders.ProviderType("pushbullet"),
			Enabled:      true,
		}},
		notificationProviders: &pushMfaChallengeNativeProviderRepo{provider: &notificationproviderdomain.NotificationProvider{
			ID: pushMfaProviderID, OrganizationID: pushMfaOrgID, ProviderType: "pushbullet",
			AccessToken: "synthetic-native-token", IsEnabled: true,
		}},
		sessions: sessions,
		tokens:   tokens,
	}
	service := &appauth.Service{Clock: clock.SystemClock{}, UUIDGenerator: pushMfaUUID{}, UOW: uow}
	return Handler{Service: service}, users, sessions, tokens, uow
}

func pushMfaSessionRequest(path, body, userID string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if userID == "" {
		return req
	}
	ctx := WithSessionContext(req.Context(), SessionContext{
		ID: pushMfaSessionID, UserID: userID, Username: "alice", OrganizationID: pushMfaOrgID,
	})
	return req.WithContext(ctx)
}

func pushMfaRouter(handler Handler) *chi.Mux {
	router := chi.NewRouter()
	registerMfaRoutes(router, handler)
	return router
}

func TestPushMfaEnableBindsUserIDToSession(t *testing.T) {
	handler, users, _, _, _ := newPushMfaTestHandler(t)
	req := pushMfaSessionRequest("/mfa/push/enable",
		`{"mfaPushReceiver":"receiver-a","mfaPushProvider":"`+pushMfaProviderID+`"}`, pushMfaSessionUser)

	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, []string{pushMfaSessionUser}, users.requested,
		"enable must resolve the session user, not a body-supplied id")
}

func TestPushMfaEnableDisabledReturns403(t *testing.T) {
	handler, users, _, _, uow := newPushMfaTestHandler(t)
	uow.orgs.organization.Settings.MfaItems = []orgdomain.MfaItem{{Name: "Push", Rule: "Disabled"}}
	req := pushMfaSessionRequest("/mfa/push/enable",
		`{"mfaPushReceiver":"receiver-b","mfaPushProvider":"`+pushMfaProviderID+`"}`, pushMfaSessionUser)

	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)

	require.Equal(t, http.StatusForbidden, recorder.Code, recorder.Body.String())
	assert.Contains(t, recorder.Body.String(), "mfa_method_disabled")
	assert.Zero(t, users.updates, "disabled enable must not persist user MFA state")
}

func TestPushMfaEnableRejectsForeignUserID(t *testing.T) {
	handler, users, _, _, _ := newPushMfaTestHandler(t)
	req := pushMfaSessionRequest("/mfa/push/enable",
		`{"userId":"`+pushMfaForeignUser+`","mfaPushReceiver":"attacker-receiver","mfaPushProvider":"`+pushMfaProviderID+`"}`,
		pushMfaSessionUser)

	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)

	require.Equal(t, http.StatusForbidden, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"code":"forbidden"`)
	assert.Empty(t, users.requested, "the foreign user must never reach the repository")
}

func TestPushMfaDisableBindsUserIDToSession(t *testing.T) {
	handler, users, sessions, tokens, _ := newPushMfaTestHandler(t)
	req := pushMfaSessionRequest("/mfa/push/disable",
		`{"userId":"`+pushMfaSessionUser+`"}`, pushMfaSessionUser)

	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, []string{pushMfaSessionUser}, users.requested)
	assert.Equal(t, []string{pushMfaSessionUser}, sessions.revokedUsers)
	assert.Equal(t, []string{pushMfaSessionUser, pushMfaSessionUser}, tokens.revokedUsers)
}

func TestPushMfaDisableRejectsForeignUserID(t *testing.T) {
	handler, users, sessions, _, _ := newPushMfaTestHandler(t)
	req := pushMfaSessionRequest("/mfa/push/disable",
		`{"userId":"`+pushMfaForeignUser+`"}`, pushMfaSessionUser)

	recorder := httptest.NewRecorder()
	pushMfaRouter(handler).ServeHTTP(recorder, req)

	require.Equal(t, http.StatusForbidden, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"code":"forbidden"`)
	assert.Empty(t, users.requested)
	assert.Empty(t, sessions.revokedUsers, "a foreign disable must not revoke the victim's sessions")
}

func TestPushMfaMutationsRequireSessionUser(t *testing.T) {
	cases := []struct {
		path string
		body string
	}{
		{"/mfa/push/enable", `{"mfaPushReceiver":"receiver-a","mfaPushProvider":"` + pushMfaProviderID + `"}`},
		{"/mfa/push/disable", `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := pushMfaSessionRequest(tc.path, tc.body, "")

			recorder := httptest.NewRecorder()
			pushMfaRouter(Handler{}).ServeHTTP(recorder, req)

			require.Equal(t, http.StatusUnauthorized, recorder.Code)
			assert.Contains(t, recorder.Body.String(), `"code":"unauthorized"`)
		})
	}
}
