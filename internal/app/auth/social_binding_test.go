package auth

import (
	"context"
	"testing"

	appuowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	usersmock "github.com/guliangiam/guliangiam/internal/domain/users/mock"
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

func TestSocialBindingRules(t *testing.T) {
	require.Equal(t, []string{"Email"}, socialBindingRules(nil))
	require.Equal(t, []string{"Email"}, socialBindingRules(&applicationdomain.ProviderItem{}))
	require.Empty(t, socialBindingRules(&applicationdomain.ProviderItem{BindingRule: []string{}}))
	require.Equal(t,
		[]string{"email", "phone", "name"},
		socialBindingRules(&applicationdomain.ProviderItem{BindingRule: []string{" Email ", "PHONE", "name", ""}}),
	)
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
