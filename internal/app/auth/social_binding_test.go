package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	usersmock "github.com/guliangiam/guliangiam/internal/domain/users/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformhttp "github.com/guliangiam/guliangiam/internal/platform/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestValidateProviderEmail(t *testing.T) {
	provider := &providerdomain.Provider{EmailRegex: `^[^@]+@example\.com$`}
	require.NoError(t, validateProviderEmail(provider, "alice@example.com"))

	err := validateProviderEmail(provider, "alice@other.com")
	require.Error(t, err)
	assert.Equal(t, 401, appErrorStatus(t, err))

	require.NoError(t, validateProviderEmail(&providerdomain.Provider{}, "anything"))
	require.NoError(t, validateProviderEmail(nil, "anything"))
}

func TestValidateProviderEmailRejectsPatternInvalidAtLoginTime(t *testing.T) {
	err := validateProviderEmail(&providerdomain.Provider{EmailRegex: "["}, "alice@example.com")
	require.Error(t, err)
	assert.Equal(t, 500, appErrorStatus(t, err))
}

func TestProviderItemForApplicationMatchesIDOrName(t *testing.T) {
	provider := &providerdomain.Provider{ID: "provider-1", Name: "github"}
	application := &applicationdomain.Application{ProviderItems: []applicationdomain.ProviderItem{
		{Provider: "other", CanSignIn: true},
		{Provider: "provider-1", CanSignIn: true},
	}}

	assert.Equal(t, "provider-1", providerItemForApplication(application, provider).Provider)

	application.ProviderItems = []applicationdomain.ProviderItem{{Provider: "github", CanSignIn: true}}
	assert.Equal(t, "github", providerItemForApplication(application, provider).Provider)

	application.ProviderItems = nil
	assert.Nil(t, providerItemForApplication(application, provider))
	assert.Nil(t, providerItemForApplication(nil, provider))
}

func TestProviderItemSigninKillSwitch(t *testing.T) {
	for _, tc := range []struct {
		name    string
		item    *applicationdomain.ProviderItem
		allowed bool
	}{
		{name: "not bound historically", allowed: true},
		{name: "explicit true", item: &applicationdomain.ProviderItem{Provider: "provider-1", CanSignIn: true, CanSignInSet: true}, allowed: true},
		{name: "explicit false", item: &applicationdomain.ProviderItem{Provider: "provider-1", CanSignIn: false, CanSignInSet: true}, allowed: false},
		{name: "legacy omitted remains compatible", item: &applicationdomain.ProviderItem{Provider: "provider-1"}, allowed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			application := &applicationdomain.Application{}
			if tc.item != nil {
				application.ProviderItems = []applicationdomain.ProviderItem{*tc.item}
			}
			provider := &providerdomain.Provider{ID: "provider-1", Name: "github"}
			item := providerItemForApplication(application, provider)
			assert.Equal(t, tc.allowed, providerItemSigninAllowed(item))
		})
	}
}

func TestSocialBindingRules(t *testing.T) {
	require.Equal(t, []string{"Email"}, socialBindingRules(nil))
	require.Equal(t, []string{"Email"}, socialBindingRules(&applicationdomain.ProviderItem{}))
	require.Empty(t, socialBindingRules(&applicationdomain.ProviderItem{BindingRule: []string{}}))
	require.Equal(t,
		[]string{"email", "phone", "name"},
		socialBindingRules(&applicationdomain.ProviderItem{BindingRule: []string{" Email ", "PHONE", "name", ""}}),
	)
}

func TestAutoRegisterSocialUserReturnsClassifiedConflictAndAggregateIdentity(t *testing.T) {
	newFixture := func(createErr error) (*Service, *appuowmock.AuditUnitOfWork, *usersmock.MockRepository) {
		ctrl := gomock.NewController(t)
		uow := appuowmock.NewAuditUnitOfWork(ctrl)
		repo := usersmock.NewMockRepository(ctrl)
		uow.EXPECT().Users().Return(repo).AnyTimes()
		svc := &Service{UUIDGenerator: fakeUUIDGenerator{fixedID: "01900000-0000-7000-8000-000000000042"}}
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, user *userdomain.User) error {
				require.Len(t, user.Identities, 1, "the provider link must be part of Create")
				assert.Equal(t, "provider-1", user.Identities[0].ProviderID)
				assert.Equal(t, "external-subject", user.Identities[0].Subject)
				return createErr
			})
		return svc, uow, repo
	}
	org := &orgdomain.Organization{ID: "org-1"}
	info := &SocialUserInfo{ID: "external-subject", Email: "alice@example.test"}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	t.Run("email conflict remains a 409 through the outer login wrapper", func(t *testing.T) {
		conflict := apperrors.NewWithMeta(apperrors.CodeConflict, "email already exists in this organization", map[string]any{"reason": "email_conflict", "field": "email"})
		svc, uow, _ := newFixture(conflict)
		user, err := svc.autoRegisterSocialUser(context.Background(), uow, org, "provider-1", "github", info, now, nil)
		require.Error(t, err)
		assert.Nil(t, user)
		assert.True(t, errors.Is(err, conflict))
		// Login wraps auto-registration once more. The shared HTTP classifier
		// must still preserve the explicit email conflict instead of 500.
		wrapped := apperrors.WrapInternal(err, "auto-register social user")
		assert.Equal(t, 409, platformhttp.ClassifyError(wrapped).HTTPStatus())
	})

	t.Run("successful create needs no second identity write", func(t *testing.T) {
		svc, uow, _ := newFixture(nil)
		user, err := svc.autoRegisterSocialUser(context.Background(), uow, org, "provider-1", "github", info, now, nil)
		require.NoError(t, err)
		require.NotNil(t, user)
		assert.Equal(t, "01900000-0000-7000-8000-000000000042", user.ID)
	})
}

func TestMatchExistingSocialUserSkipsExplicitlyUnverifiedContacts(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	users := usersmock.NewMockRepository(ctrl)
	uow.EXPECT().Users().Return(users).AnyTimes()
	svc := &Service{}
	verified := false

	user, err := svc.matchExistingSocialUser(context.Background(), uow, "org-1", &SocialUserInfo{
		Email:         "alice@example.test",
		EmailVerified: &verified,
		Phone:         "+8613800138000",
		PhoneVerified: &verified,
	}, &applicationdomain.ProviderItem{BindingRule: []string{"Email", "Phone"}})
	require.NoError(t, err)
	assert.Nil(t, user)
	// No Count/List expectation is registered: contacting the repository for
	// either explicitly unverified identifier would fail this test.
}

func TestSocialContactCanAutoLinkTriState(t *testing.T) {
	verified, unverified := true, false
	assert.True(t, socialContactCanAutoLink(nil), "unknown claims retain the explicitly documented legacy compatibility path")
	assert.True(t, socialContactCanAutoLink(&verified))
	assert.False(t, socialContactCanAutoLink(&unverified))
}

func TestAutoRegisterSocialUserPersistsExplicitContactVerification(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	users := usersmock.NewMockRepository(ctrl)
	uow.EXPECT().Users().Return(users).AnyTimes()
	svc := &Service{UUIDGenerator: fakeUUIDGenerator{fixedID: "01900000-0000-7000-8000-000000000043"}}
	emailVerified, phoneVerified := true, false
	info := &SocialUserInfo{
		ID: "external-subject", Email: "alice@example.test", EmailVerified: &emailVerified,
		Phone: "+8613800138000", PhoneVerified: &phoneVerified,
	}
	users.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, user *userdomain.User) error {
			assert.Equal(t, "alice@example.test", user.Profile.Email)
			assert.True(t, user.Profile.EmailVerified)
			assert.Empty(t, user.Profile.Phone, "explicitly unverified phone must not create a shared-contact DoS")
			assert.False(t, user.Profile.PhoneVerified)
			return nil
		})
	_, err := svc.autoRegisterSocialUser(context.Background(), uow, &orgdomain.Organization{ID: "org-1"},
		"provider-1", "oidc", info, time.Now().UTC(), nil)
	require.NoError(t, err)
}

func TestMatchUserByEmailFailsClosedOnLegacyDuplicates(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	users := usersmock.NewMockRepository(ctrl)
	uow.EXPECT().Users().Return(users).AnyTimes()
	svc := &Service{}

	users.EXPECT().CountLoginEmailUsers(gomock.Any(), "org-1", "alice@example.test").Return(int64(2), nil)
	user, err := svc.matchUserByEmail(context.Background(), uow, "org-1", " ALICE@Example.TEST ")
	require.Error(t, err)
	assert.Nil(t, user)
	assert.Equal(t, 401, appErrorStatus(t, err))
}

func TestMatchUserByEmailNormalizesAndReturnsUniqueAccount(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := appuowmock.NewAuditUnitOfWork(ctrl)
	users := usersmock.NewMockRepository(ctrl)
	uow.EXPECT().Users().Return(users).AnyTimes()
	svc := &Service{}
	expected := &userdomain.User{ID: "u-1", OrganizationID: "org-1", Profile: userdomain.UserProfile{Email: "alice@example.test"}}

	users.EXPECT().CountLoginEmailUsers(gomock.Any(), "org-1", "alice@example.test").Return(int64(1), nil)
	users.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, query userdomain.ListQuery) ([]*userdomain.User, int64, error) {
			assert.Equal(t, "org-1", query.OrganizationID)
			assert.Equal(t, "alice@example.test", query.SearchValue)
			return []*userdomain.User{expected}, 1, nil
		})
	user, err := svc.matchUserByEmail(context.Background(), uow, "org-1", " ALICE@Example.TEST ")
	require.NoError(t, err)
	assert.Same(t, expected, user)
}

func TestMatchUserByPhoneRejectsSharedNumberAndMatchesNormalized(t *testing.T) {
	newFixture := func() (*Service, *appuowmock.AuditUnitOfWork, *usersmock.MockRepository) {
		ctrl := gomock.NewController(t)
		uow := appuowmock.NewAuditUnitOfWork(ctrl)
		repo := usersmock.NewMockRepository(ctrl)
		uow.EXPECT().Users().Return(repo).AnyTimes()
		return &Service{}, uow, repo
	}

	t.Run("shared phone fails closed", func(t *testing.T) {
		svc, uow, repo := newFixture()
		repo.EXPECT().CountLoginPhoneUsers(gomock.Any(), "org-1", gomock.Any()).Return(int64(2), nil)
		user, err := svc.matchUserByPhone(context.Background(), uow, "org-1", "+8613800138000")
		require.Error(t, err)
		assert.Nil(t, user)
		assert.Equal(t, 401, appErrorStatus(t, err))
	})

	t.Run("unique normalized phone selects the account", func(t *testing.T) {
		svc, uow, repo := newFixture()
		expected := &userdomain.User{ID: "u-1", OrganizationID: "org-1", Profile: userdomain.UserProfile{Phone: "+8613800138000"}}
		repo.EXPECT().CountLoginPhoneUsers(gomock.Any(), "org-1", gomock.Any()).Return(int64(1), nil)
		repo.EXPECT().List(gomock.Any(), gomock.Any()).Times(2).DoAndReturn(
			func(_ context.Context, query userdomain.ListQuery) ([]*userdomain.User, int64, error) {
				assert.Equal(t, "phone", query.SearchField)
				if query.SearchValue == "+8613800138000" {
					return []*userdomain.User{expected}, 1, nil
				}
				return nil, 0, nil
			})
		user, err := svc.matchUserByPhone(context.Background(), uow, "org-1", "+86 138 0013 8000")
		require.NoError(t, err)
		assert.Same(t, expected, user)
	})
}

func TestSocialProviderConfigCarriesRuntimeOptions(t *testing.T) {
	provider := &providerdomain.Provider{
		Category:     providerdomain.CategoryOAuth,
		ProviderType: providerdomain.ProviderGitHub,
		ClientID:     "client",
		ClientSecret: "secret",
		EnablePkce:   true,
		EnableProxy:  true,
		HttpHeaders:  map[string]string{"X-Tenant": "acme"},
	}
	config := socialProviderConfig(provider, "https://iam.example.com/callback")
	assert.True(t, config.EnablePkce)
	assert.True(t, config.EnableProxy)
	assert.Equal(t, "acme", config.HTTPHeaders["X-Tenant"])
	assert.Equal(t, "https://iam.example.com/callback", config.RedirectURI)
}

func appErrorStatus(t *testing.T, err error) int {
	t.Helper()
	type statusCoder interface{ HTTPStatus() int }
	coder, ok := err.(statusCoder)
	require.True(t, ok, "error %T does not expose HTTP status", err)
	return coder.HTTPStatus()
}
