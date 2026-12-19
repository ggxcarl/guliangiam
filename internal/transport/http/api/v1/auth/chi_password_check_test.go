package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	appauth "github.com/guliangiam/guliangiam/internal/app/auth"
	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	orgmock "github.com/guliangiam/guliangiam/internal/domain/organizations/mock"
	domainuow "github.com/guliangiam/guliangiam/internal/domain/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	usermock "github.com/guliangiam/guliangiam/internal/domain/users/mock"
	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	verificationmock "github.com/guliangiam/guliangiam/internal/domain/verifications/mock"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// R2-B02: /password/check must ignore caller-supplied organizationSlug and
// username and use the authenticated session instead — otherwise the endpoint
// is a cross-tenant password-guessing oracle. The gomock expectations are
// strict: any lookup with the body values fails the test.
func TestPasswordCheckOverridesBodyWithSessionContext(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditAuthUnitOfWork(ctrl)
	orgRepo := orgmock.NewMockRepository(ctrl)
	userRepo := usermock.NewMockRepository(ctrl)

	uow.EXPECT().Organizations().Return(orgRepo).AnyTimes()
	uow.EXPECT().Users().Return(userRepo).AnyTimes()
	orgRepo.EXPECT().GetBySlug(gomock.Any(), "session-org").
		Return(&orgdomain.Organization{ID: "org-1", Slug: "session-org"}, nil)
	userRepo.EXPECT().GetByUsername(gomock.Any(), "org-1", "sessionuser").
		Return(nil, apperrors.NewNotFound("user not found"))

	svc := &appauth.Service{UOW: uow, Clock: clock.SystemClock{}}
	router := chi.NewRouter()
	registerPasswordRoutes(router, Handler{Service: svc})

	body := `{"organizationSlug":"attacker-org","username":"victim","password":"guess-me"}`
	req := httptest.NewRequest(http.MethodPost, "/password/check", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(WithSessionContext(req.Context(), SessionContext{
		UserID:           "user-1",
		Username:         "sessionuser",
		OrganizationID:   "org-1",
		OrganizationSlug: "session-org",
	}))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var result map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	require.Equal(t, false, result["valid"])
}

type resetHTTPUOW struct {
	domainuow.UnitOfWork
	orgs          *orgmock.MockRepository
	users         *usermock.MockRepository
	verifications *verificationmock.MockRepository
}

func (u *resetHTTPUOW) WithinTransaction(ctx context.Context, fn func(context.Context, domainuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *resetHTTPUOW) Organizations() orgdomain.Repository           { return u.orgs }
func (u *resetHTTPUOW) Users() userdomain.Repository                  { return u.users }
func (u *resetHTTPUOW) Verifications() verificationsdomain.Repository { return u.verifications }

func TestPasswordResetRoutesDoNotRevealUserExistence(t *testing.T) {
	for _, path := range []string{"/password/reset", "/reset-password"} {
		t.Run(path, func(t *testing.T) {
			responses := make([]string, 0, 2)
			for _, username := range []string{"known@example.com", "unknown@example.com"} {
				ctrl := gomock.NewController(t)
				orgs := orgmock.NewMockRepository(ctrl)
				users := usermock.NewMockRepository(ctrl)
				verifications := verificationmock.NewMockRepository(ctrl)
				uow := &resetHTTPUOW{
					UnitOfWork:    appuowmock.NewMockUnitOfWork(ctrl),
					orgs:          orgs,
					users:         users,
					verifications: verifications,
				}
				org := &orgdomain.Organization{ID: "org-1", Slug: "acme"}
				orgs.EXPECT().GetBySlug(gomock.Any(), "acme").Return(org, nil)
				orgs.EXPECT().GetByID(gomock.Any(), "org-1").Return(org, nil)
				if strings.HasPrefix(username, "known") {
					users.EXPECT().GetByLoginIdentifier(gomock.Any(), "org-1", username).
						Return(&userdomain.User{
							ID: "user-1", OrganizationID: "org-1", Username: username,
							Profile: userdomain.UserProfile{Email: username},
						}, nil)
					users.EXPECT().CountLoginEmailUsers(gomock.Any(), "org-1", username).
						Return(int64(1), nil)
				} else {
					users.EXPECT().GetByLoginIdentifier(gomock.Any(), "org-1", username).
						Return(nil, apperrors.NewNotFound("user not found"))
				}
				verifications.EXPECT().GetActiveByRecipientAndCode(gomock.Any(), "org-1", gomock.Any(), "000000", "email").
					Return(nil, apperrors.NewNotFound("verification not found"))
				verifications.EXPECT().GetActiveByRecipient(gomock.Any(), "org-1", gomock.Any(), "email").
					Return(nil, apperrors.NewNotFound("verification not found"))

				svc := &appauth.Service{
					UOW:                uow,
					Clock:              clock.SystemClock{},
					ResetResponseDelay: func(context.Context, time.Duration) error { return nil },
				}
				router := chi.NewRouter()
				registerPasswordRoutes(router, Handler{Service: svc})
				body := fmt.Sprintf(`{"organizationSlug":"acme","username":%q,"verificationCode":"000000","newPassword":"Reset!A2026Lp4$Q"}`, username)
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				responses = append(responses, rec.Body.String())
			}
			require.JSONEq(t, responses[0], responses[1])
		})
	}
}

func TestPasswordCheckRequiresSession(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditAuthUnitOfWork(ctrl)

	svc := &appauth.Service{UOW: uow, Clock: clock.SystemClock{}}
	router := chi.NewRouter()
	registerPasswordRoutes(router, Handler{Service: svc})

	body := `{"organizationSlug":"attacker-org","username":"victim","password":"guess-me"}`
	req := httptest.NewRequest(http.MethodPost, "/password/check", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
}
