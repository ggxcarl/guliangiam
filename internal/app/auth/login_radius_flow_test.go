package auth

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationsdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	lockoutattempts "github.com/guliangiam/guliangiam/internal/domain/lockoutattempts"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	subscriptiondomain "github.com/guliangiam/guliangiam/internal/domain/subscriptions"
	trusteddevicesdomain "github.com/guliangiam/guliangiam/internal/domain/trusteddevices"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/crypto"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"go.uber.org/mock/gomock"
)

type radiusLoginProviderRepository struct {
	providerdomain.Repository
	config         *providerdomain.ProviderConfig
	provider       *providerdomain.Provider
	onRead         func()
	requestedID    string
	requestedOrgID string
	err            error
}

func (r *radiusLoginProviderRepository) GetByIDForOrganization(_ context.Context, id, organizationID string) (*providerdomain.Provider, error) {
	r.requestedID = id
	r.requestedOrgID = organizationID
	if r.onRead != nil {
		r.onRead()
	}
	if r.err != nil {
		return nil, r.err
	}
	if r.provider != nil {
		if r.provider.ID != id || r.provider.OrganizationID != organizationID {
			return nil, apperrors.NewNotFound("provider not found")
		}
		return r.provider, nil
	}
	if id != "radius-provider-1" || organizationID != testOrgID {
		return nil, apperrors.NewNotFound("provider not found")
	}
	return &providerdomain.Provider{
		ID:             "radius-provider-1",
		OrganizationID: testOrgID,
		Category:       providerdomain.CategoryMFA,
		ProviderType:   "radius",
		Enabled:        true,
		ProviderURL:    "radius://radius.internal:1812",
		ClientSecret:   "synthetic-radius-secret",
	}, nil
}

func (r *radiusLoginProviderRepository) GetConfig(context.Context, string) (*providerdomain.ProviderConfig, error) {
	return r.config, nil
}

type radiusLoginUnitOfWork struct {
	*loginTestUnitOfWork
	inTransaction     bool
	providerRepo      *radiusLoginProviderRepository
	challengeRepo     mfachallengedomain.Repository
	subscriptionRepo  subscriptiondomain.Repository
	beforeTransaction func(int)
	transactionCount  int
}

func (u *radiusLoginUnitOfWork) MfaChallenges() mfachallengedomain.Repository {
	if u.challengeRepo != nil {
		return u.challengeRepo
	}
	return u.loginTestUnitOfWork.MfaChallenges()
}

func (u *radiusLoginUnitOfWork) Subscriptions() subscriptiondomain.Repository {
	return u.subscriptionRepo
}

type radiusLoginSubscriptionRepository struct {
	subscriptiondomain.Repository
}

func (radiusLoginSubscriptionRepository) List(context.Context, subscriptiondomain.ListQuery) ([]*subscriptiondomain.Subscription, int64, error) {
	return nil, 0, nil
}

func (u *radiusLoginUnitOfWork) Providers() providerdomain.Repository {
	return u.providerRepo
}

func newRadiusLoginChallenge(org *orgdomain.Organization, user *userdomain.User, app *applicationsdomain.Application, id string, now time.Time) *mfachallengedomain.Challenge {
	return &mfachallengedomain.Challenge{
		ID: id, OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
}

func TestLoginRadiusAdmissionFailureDoesNotContactProvider(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg(func(o *orgdomain.Organization) { o.DisableSignin = true })
	user := newTestUser(func(u *userdomain.User) {
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{
			ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true,
		}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
		},
	}
	called := false
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		called = true
		return nil
	}

	svc := newTestService(uow)
	_, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		Password:         testPassword,
		ApplicationID:    app.ID,
		MfaType:          mfaTypeRadius,
		Passcode:         "radius-password",
	})
	if err == nil {
		t.Fatal("expected disabled organization to reject login")
	}
	if called {
		t.Fatal("RADIUS provider must not be contacted before login admission succeeds")
	}
}

func TestLoginRadiusChallengeRechecksAdmissionBeforeProvider(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	for _, entry := range []struct {
		name   string
		mutate func(*orgdomain.Organization, *applicationsdomain.Application, *userdomain.User, *loginTestUnitOfWork, time.Time)
		code   apperrors.Code
	}{
		{
			name: "forbidden user",
			mutate: func(_ *orgdomain.Organization, _ *applicationsdomain.Application, user *userdomain.User, _ *loginTestUnitOfWork, _ time.Time) {
				user.IsForbidden = true
			},
			code: apperrors.CodeUnauthorized,
		},
		{
			name: "inactive user",
			mutate: func(_ *orgdomain.Organization, _ *applicationsdomain.Application, user *userdomain.User, _ *loginTestUnitOfWork, _ time.Time) {
				user.Status = "disabled"
			},
			code: apperrors.CodeUnauthorized,
		},
		{
			name: "locked account",
			mutate: func(_ *orgdomain.Organization, _ *applicationsdomain.Application, _ *userdomain.User, base *loginTestUnitOfWork, now time.Time) {
				lockedUntil := now.Add(30 * time.Minute)
				base.lockoutAttempt.attempts = map[string]*lockoutattempts.Attempt{
					testUserID: {ID: "lockout-1", UserID: testUserID, Attempts: 5, LockedUntil: &lockedUntil},
				}
			},
			code: apperrors.CodeUnauthorized,
		},
		{
			name: "disabled organization",
			mutate: func(org *orgdomain.Organization, _ *applicationsdomain.Application, _ *userdomain.User, _ *loginTestUnitOfWork, _ time.Time) {
				org.DisableSignin = true
			},
			code: apperrors.CodeUnauthorized,
		},
		{
			name: "disabled application",
			mutate: func(_ *orgdomain.Organization, app *applicationsdomain.Application, _ *userdomain.User, _ *loginTestUnitOfWork, _ time.Time) {
				app.DisableSignin = true
			},
			code: apperrors.CodeUnauthorized,
		},
		{
			name: "application tag mismatch",
			mutate: func(_ *orgdomain.Organization, app *applicationsdomain.Application, _ *userdomain.User, _ *loginTestUnitOfWork, _ time.Time) {
				app.Tags = []string{"required-tag"}
			},
			code: apperrors.CodeUnauthorized,
		},
		{
			name: "paid user without entitlement",
			mutate: func(_ *orgdomain.Organization, _ *applicationsdomain.Application, user *userdomain.User, _ *loginTestUnitOfWork, _ time.Time) {
				user.UserType = "paid-user"
			},
			code: apperrors.CodeForbidden,
		},
	} {
		t.Run(entry.name, func(t *testing.T) {
			org := newTestOrg()
			user := newTestUser(func(u *userdomain.User) {
				u.MfaRadiusUsername = "radius-user"
				u.MfaRadiusProvider = "radius-provider-1"
				u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
			})
			app := newTestApp()
			base := newTestUow(org, user, app)
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			entry.mutate(org, app, user, base, now)
			challenge := &mfachallengedomain.Challenge{
				ID: "radius-admission-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
				State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
				CreatedAt: now, UpdatedAt: now, Revision: 1,
			}
			base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
			uow := &radiusLoginUnitOfWork{
				loginTestUnitOfWork: base,
				providerRepo: &radiusLoginProviderRepository{
					config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
					onRead: func() { t.Fatal("admission failure must not read the RADIUS provider") },
				},
				subscriptionRepo: radiusLoginSubscriptionRepository{},
			}
			verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
				t.Fatal("admission failure must not contact the RADIUS provider")
				return nil
			}
			svc := newTestService(uow)

			result, err := svc.Login(context.Background(), LoginCommand{
				OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: app.ID,
				ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password",
			})
			if err == nil || apperrors.FromError(err).Code != entry.code {
				t.Fatalf("Login() error = %v, want %s", err, entry.code)
			}
			if result != nil || len(base.sessRepo.sessions) != 0 {
				t.Fatal("admission failure must not issue a session")
			}
		})
	}
}

func TestLoginRadiusRejectsAdmissionChangeAfterProof(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-admission-change-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo:        &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		org.DisableSignin = true
		return nil
	}
	svc := newTestService(uow)

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: app.ID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password",
	})
	if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized {
		t.Fatalf("Login() error = %v, want unauthorized", err)
	}
	if result != nil || len(base.sessRepo.sessions) != 0 {
		t.Fatal("admission changed after proof must not issue a session")
	}
}

func TestLoginRadiusRejectsCrossOrganizationProvider(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	org := newTestOrg()
	user := newTestUser(func(user *userdomain.User) {
		user.PreferredMfaType = mfaTypeRadius
		user.MfaRadiusUsername = "radius-user"
		user.MfaRadiusProvider = "radius-provider-1"
		user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := newRadiusLoginChallenge(org, user, app, "radius-cross-tenant-1", now)
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	repository := &radiusLoginProviderRepository{
		config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
		provider: &providerdomain.Provider{
			ID: "radius-provider-1", OrganizationID: "other-org", Category: providerdomain.CategoryMFA,
			ProviderType: "radius", Enabled: true, ProviderURL: "radius://radius.internal:1812",
			ClientSecret: "synthetic-radius-secret",
		},
	}
	uow := &radiusLoginUnitOfWork{loginTestUnitOfWork: base, providerRepo: repository}
	radiusCalls := 0
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		radiusCalls++
		return nil
	}
	svc := newTestService(uow)

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: app.ID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password",
	})
	if err == nil || apperrors.FromError(err).Code != apperrors.CodeNotFound {
		t.Fatalf("Login() error = %v, want not found", err)
	}
	if repository.requestedID != user.MfaRadiusProvider || repository.requestedOrgID != org.ID {
		t.Fatalf("provider lookup = (%q, %q), want (%q, %q)", repository.requestedID, repository.requestedOrgID, user.MfaRadiusProvider, org.ID)
	}
	if radiusCalls != 0 || result != nil || len(base.sessRepo.sessions) != 0 {
		t.Fatalf("cross-tenant provider must not be contacted or issue a session: UDP=%d result=%+v sessions=%d", radiusCalls, result, len(base.sessRepo.sessions))
	}
}

func TestLoginRadiusRejectsProviderConfigurationDrift(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{
			ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true,
		}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-provider-drift-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	repository := &radiusLoginProviderRepository{
		config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
		provider: &providerdomain.Provider{
			ID: "radius-provider-1", OrganizationID: org.ID, Category: providerdomain.CategoryMFA,
			ProviderType: "radius", Enabled: true, ProviderURL: "radius://radius.internal:1812",
			ClientSecret: "synthetic-radius-secret",
		},
	}
	uow := &radiusLoginUnitOfWork{loginTestUnitOfWork: base, providerRepo: repository}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		repository.provider.ClientSecret = "rotated-synthetic-radius-secret"
		return nil
	}

	svc := newTestService(uow)
	_, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		Password:         testPassword,
		ApplicationID:    app.ID,
		ChallengeID:      challenge.ID,
		MfaType:          mfaTypeRadius,
		Passcode:         "radius-password",
	})
	if err == nil || !strings.Contains(err.Error(), "configuration changed") {
		t.Fatalf("Login() error = %v, want provider configuration rejection", err)
	}
	if len(base.sessRepo.sessions) != 0 {
		t.Fatal("configuration drift must not create a session")
	}
	persisted := base.challengeRepo.items[challenge.ID]
	if persisted == nil || persisted.FailedAttempts != 1 || persisted.Revision != 2 {
		t.Fatalf("persisted challenge = %+v, want one reservation and revision 2", persisted)
	}
}

func (u *radiusLoginUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.transactionCount++
	if u.beforeTransaction != nil {
		u.beforeTransaction(u.transactionCount)
	}
	type challengeSnapshot struct {
		challenge *mfachallengedomain.Challenge
		value     mfachallengedomain.Challenge
		metadata  map[string]any
	}
	snapshots := make(map[string]challengeSnapshot)
	for id, challenge := range u.loginTestUnitOfWork.challengeRepo.items {
		snapshot := challengeSnapshot{challenge: challenge, value: *challenge}
		if challenge.Metadata != nil {
			snapshot.metadata = make(map[string]any, len(challenge.Metadata))
			for key, value := range challenge.Metadata {
				snapshot.metadata[key] = value
			}
		}
		snapshots[id] = snapshot
	}
	u.inTransaction = true
	defer func() { u.inTransaction = false }()
	if err := fn(ctx, u); err != nil {
		for id, snapshot := range snapshots {
			snapshot.value.Metadata = snapshot.metadata
			*snapshot.challenge = snapshot.value
			u.loginTestUnitOfWork.challengeRepo.items[id] = snapshot.challenge
		}
		return err
	}
	return nil
}

type singleUseCaptchaFactory struct {
	*fakeCaptchaFactory
	calls int
}

func (f *singleUseCaptchaFactory) VerifyCaptcha(ctx context.Context, providerType, token, remoteIP string) (bool, error) {
	f.calls++
	if f.calls > 1 {
		return false, nil
	}
	return f.fakeCaptchaFactory.VerifyCaptcha(ctx, providerType, token, remoteIP)
}

func TestLoginRadiusOtpFirstFactorIsConsumedOnce(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	for _, entry := range []struct {
		name             string
		identifier       string
		verificationType string
		mutate           func(*userdomain.User)
	}{
		{name: "email", identifier: "TESTUSER@example.com", verificationType: "email"},
		{
			name: "sms", identifier: "13800138000", verificationType: "sms",
			mutate: func(user *userdomain.User) { user.Profile.Phone = "13800138000" },
		},
	} {
		t.Run(entry.name, func(t *testing.T) {
			org := newTestOrg()
			user := newTestUser(func(user *userdomain.User) {
				user.MfaRadiusUsername = "radius-user"
				user.MfaRadiusProvider = "radius-provider-1"
				user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
				if entry.mutate != nil {
					entry.mutate(user)
				}
			})
			app := newTestApp()
			base := newTestUow(org, user, app)
			uow := &radiusLoginUnitOfWork{
				loginTestUnitOfWork: base,
				providerRepo:        &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
			}
			otpCalls := 0
			withLoginVerificationConsumer(t, func(context.Context, string, string, string, string, string, string, string) error {
				otpCalls++
				if otpCalls > 1 {
					return apperrors.NewUnauthorized("one-time code already consumed")
				}
				return nil
			})
			radiusCalls := 0
			verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
				radiusCalls++
				return nil
			}
			svc := newTestService(uow)
			command := otpLoginCommand(entry.identifier, entry.verificationType, "123456")
			first, err := svc.Login(context.Background(), command)
			if err != nil {
				t.Fatalf("first Login() error = %v, want nil", err)
			}
			if first == nil || first.Response.Status != LoginStatusMfaRequired || first.Response.ChallengeID == "" {
				t.Fatalf("first Login() result = %+v, want MFA challenge", first)
			}
			result, err := svc.Login(context.Background(), LoginCommand{
				OrganizationSlug: org.Slug,
				Username:         entry.identifier,
				ApplicationID:    app.ID,
				ChallengeID:      first.Response.ChallengeID,
				MfaType:          mfaTypeRadius,
				Passcode:         "radius-password",
			})
			if err != nil {
				t.Fatalf("Login() error = %v, want nil", err)
			}
			if result == nil || result.Response.Status != LoginStatusSuccess {
				t.Fatalf("Login() result = %+v, want successful login", result)
			}
			if otpCalls != 1 || radiusCalls != 1 {
				t.Fatalf("verification calls: OTP=%d RADIUS=%d, want one each", otpCalls, radiusCalls)
			}
		})
	}
}

func TestLoginRadiusCaptchaIsVerifiedOnce(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	ctrl := gomock.NewController(t)
	org := newTestOrg()
	user := newTestUser(func(user *userdomain.User) {
		user.MfaRadiusUsername = "radius-user"
		user.MfaRadiusProvider = "radius-provider-1"
		user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newCaptchaGateUow(ctrl, org, user, app)
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo:        &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
	}
	factory := &singleUseCaptchaFactory{fakeCaptchaFactory: &fakeCaptchaFactory{verifyResult: true}}
	radiusCalls := 0
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		radiusCalls++
		return nil
	}
	svc := newTestService(uow)
	svc.CaptchaFactory = factory

	first, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		Password:         testPassword,
		ApplicationID:    app.ID,
		CaptchaToken:     "123456",
		CaptchaID:        "cap-1",
	})
	if err != nil {
		t.Fatalf("first Login() error = %v, want nil", err)
	}
	if first == nil || first.Response.Status != LoginStatusMfaRequired || first.Response.ChallengeID == "" {
		t.Fatalf("first Login() result = %+v, want MFA challenge", first)
	}
	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		ApplicationID:    app.ID,
		ChallengeID:      first.Response.ChallengeID,
		MfaType:          mfaTypeRadius,
		Passcode:         "radius-password",
	})
	if err != nil {
		t.Fatalf("Login() error = %v, want nil", err)
	}
	if result == nil || result.Response.Status != LoginStatusSuccess {
		t.Fatalf("Login() result = %+v, want successful login", result)
	}
	if factory.calls != 1 || radiusCalls != 1 {
		t.Fatalf("verification calls: CAPTCHA=%d RADIUS=%d, want one each", factory.calls, radiusCalls)
	}
}

func TestLoginRadiusPreverificationPreservesProviderError(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := newRadiusLoginChallenge(org, user, app, "radius-provider-error-1", now)
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	providerErr := apperrors.NewInternal("synthetic provider registry outage")
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo:        &radiusLoginProviderRepository{err: providerErr},
	}
	called := false
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		called = true
		return nil
	}
	svc := newTestService(uow)
	_, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username,
		ApplicationID: testAppID, ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password",
	})
	if err != providerErr {
		t.Fatalf("Login() error = %v, want original provider error %v", err, providerErr)
	}
	if called {
		t.Fatal("provider registry failure must not trigger a RADIUS request")
	}
}

func TestLoginRadiusFailurePersistsAfterRollback(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-failure-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo:        &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
	}
	verifyRadiusCredentials = func(_ context.Context, _ radiusProviderConfig, _, password string) error {
		if uow.inTransaction {
			t.Fatal("RADIUS rejection must be recorded outside the database transaction")
		}
		if password != "   " {
			t.Fatalf("RADIUS password = %q, want whitespace preserved", password)
		}
		return apperrors.NewUnauthorized("invalid radius credentials")
	}
	svc := newTestService(uow)
	_, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: app.ID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "   ",
	})
	if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized {
		t.Fatalf("Login() error = %v, want unauthorized", err)
	}
	persisted := base.challengeRepo.items[challenge.ID]
	if persisted == nil || persisted.FailedAttempts != 1 || persisted.Revision != 2 {
		t.Fatalf("persisted challenge = %+v, want exactly one failure and revision 2", persisted)
	}
	if len(base.sessRepo.sessions) != 0 {
		t.Fatal("RADIUS rejection must not create a session")
	}
}

func TestLoginRadiusVerifiesOutsideDatabaseTransaction(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{
			ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true,
		}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-challenge-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
		},
	}
	called := false
	verifyRadiusCredentials = func(_ context.Context, config radiusProviderConfig, username, password string) error {
		called = true
		if uow.inTransaction {
			t.Fatal("RADIUS network verification must not run inside the login database transaction")
		}
		if config.Host != "radius.internal" || username != "radius-user" || password != "radius-password" {
			t.Fatalf("unexpected RADIUS proof: host=%q username=%q password=%q", config.Host, username, password)
		}
		return nil
	}
	svc := newTestService(uow)

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		ApplicationID:    app.ID,
		ChallengeID:      challenge.ID,
		MfaType:          mfaTypeRadius,
		Passcode:         "radius-password",
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if !called {
		t.Fatal("expected RADIUS verification")
	}
	if result.Response.Status != LoginStatusSuccess {
		t.Fatalf("Login() status = %q, want %q", result.Response.Status, LoginStatusSuccess)
	}
	if _, exists := base.challengeRepo.items[challenge.ID]; exists {
		t.Fatal("successful MFA challenge was not consumed")
	}
}

func TestLoginRadiusLastReservedAttemptCanSucceed(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.PreferredMfaType = mfaTypeRadius
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{
			ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true,
		}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-last-attempt-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1, FailedAttempts: maxMfaAttempts - 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
		},
	}
	verifyRadiusCredentials = func(_ context.Context, config radiusProviderConfig, username, password string) error {
		if challenge.FailedAttempts != maxMfaAttempts || challenge.Revision != 2 {
			t.Fatalf("last attempt was not reserved before UDP: %+v", challenge)
		}
		return nil
	}

	svc := newTestService(uow)
	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: app.ID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password",
	})
	if err != nil {
		t.Fatalf("Login() error = %v, want the reserved last attempt to succeed", err)
	}
	if result.Response.Status != LoginStatusSuccess {
		t.Fatalf("Login() status = %q, want %q", result.Response.Status, LoginStatusSuccess)
	}
	if _, exists := base.challengeRepo.items[challenge.ID]; exists {
		t.Fatal("successful last-attempt challenge was not consumed")
	}
}

func TestLoginRadiusExhaustedChallengePrecedesPreverification(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.PreferredMfaType = mfaTypeRadius
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-exhausted-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1, FailedAttempts: maxMfaAttempts,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			onRead: func() { t.Fatal("exhausted challenge must not read the RADIUS provider") },
		},
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		t.Fatal("exhausted challenge must not contact the RADIUS provider")
		return nil
	}

	svc := newTestService(uow)
	_, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: app.ID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password",
	})
	if err == nil || apperrors.FromError(err).Code != apperrors.CodeForbidden {
		t.Fatalf("Login() error = %v, want forbidden", err)
	}
	if persisted := base.challengeRepo.items[challenge.ID]; persisted == nil || persisted.FailedAttempts != maxMfaAttempts {
		t.Fatal("exhausted MFA challenge must remain locked until consumption or expiry")
	}
}

func TestLoginRadiusRecoveryCodeBypassesRadiusPreverification(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	const recoveryCode = "synthetic-radius-recovery-code"
	hash, err := crypto.HashClientSecret(recoveryCode)
	if err != nil {
		t.Fatal(err)
	}
	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.PreferredMfaType = mfaTypeRadius
		u.RecoveryCodeHashes = []string{hash}
		u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-recovery-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			onRead: func() { t.Fatal("recovery code must not read the RADIUS provider") },
		},
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		t.Fatal("recovery code must not contact the RADIUS provider")
		return nil
	}

	svc := newTestService(uow)
	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: app.ID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, RecoveryCode: recoveryCode,
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if result.Response.Status != LoginStatusSuccess {
		t.Fatalf("Login() status = %q, want success", result.Response.Status)
	}
	if len(user.RecoveryCodeHashes) != 0 {
		t.Fatal("recovery code was not consumed")
	}
	if len(base.sessRepo.sessions) != 1 {
		t.Fatal("recovery code login must create one session")
	}
}

func TestLoginRadiusRejectsMfaStateDriftAfterProof(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	for _, entry := range []struct {
		name           string
		mutate         func(*userdomain.User)
		explicitRadius bool
	}{
		{
			name: "method disabled",
			mutate: func(user *userdomain.User) {
				user.MfaMethods[0].Enabled = false
			},
		},
		{
			name: "method unverified",
			mutate: func(user *userdomain.User) {
				user.MfaMethods[0].Verified = false
			},
		},
		{
			name: "method removed",
			mutate: func(user *userdomain.User) {
				user.MfaMethods = nil
			},
		},
		{
			name: "method replaced",
			mutate: func(user *userdomain.User) {
				user.MfaMethods[0].ID = "radius-method-2"
			},
		},
		{
			name: "remember deadline enabled",
			mutate: func(user *userdomain.User) {
				deadline := now.Add(time.Hour)
				user.MfaRememberDeadline = &deadline
			},
		},
		{
			name: "preferred method changed",
			mutate: func(user *userdomain.User) {
				user.PreferredMfaType = mfaTypeTotp
				user.MfaMethods = append(user.MfaMethods, userdomain.UserMfaMethod{
					ID: "totp-method-1", MethodType: mfaTypeTotp, Enabled: true, Verified: true,
				})
			},
		},
		{
			name:           "preferred method changed with explicit radius",
			explicitRadius: true,
			mutate: func(user *userdomain.User) {
				user.PreferredMfaType = mfaTypeTotp
				user.MfaMethods = append(user.MfaMethods, userdomain.UserMfaMethod{
					ID: "totp-method-1", MethodType: mfaTypeTotp, Enabled: true, Verified: true,
				})
			},
		},
	} {
		t.Run(entry.name, func(t *testing.T) {
			org := newTestOrg()
			user := newTestUser(func(user *userdomain.User) {
				user.PreferredMfaType = mfaTypeRadius
				user.MfaRadiusUsername = "radius-user"
				user.MfaRadiusProvider = "radius-provider-1"
				user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
			})
			app := newTestApp()
			base := newTestUow(org, user, app)
			challenge := newRadiusLoginChallenge(org, user, app, "radius-state-drift-1", now)
			base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
			uow := &radiusLoginUnitOfWork{
				loginTestUnitOfWork: base,
				providerRepo:        &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
			}
			radiusCalls := 0
			verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
				radiusCalls++
				entry.mutate(user)
				return nil
			}
			svc := newTestService(uow)

			command := LoginCommand{
				OrganizationSlug: org.Slug,
				Username:         user.Username,
				ApplicationID:    app.ID,
				ChallengeID:      challenge.ID,
				Passcode:         "radius-password",
			}
			if entry.explicitRadius {
				command.MfaType = mfaTypeRadius
			}
			result, err := svc.Login(context.Background(), command)
			if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized || !strings.Contains(err.Error(), "configuration changed") {
				t.Fatalf("Login() error = %v, want unauthorized configuration change", err)
			}
			if result != nil || len(base.sessRepo.sessions) != 0 {
				t.Fatal("MFA state drift after proof must not issue a session")
			}
			if radiusCalls != 1 {
				t.Fatalf("RADIUS calls = %d, want one", radiusCalls)
			}
		})
	}
}

func TestLoginRadiusReservesAttemptBeforeUdp(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	org := newTestOrg()
	user := newTestUser(func(user *userdomain.User) {
		user.PreferredMfaType = mfaTypeRadius
		user.MfaRadiusUsername = "radius-user"
		user.MfaRadiusProvider = "radius-provider-1"
		user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	base := newTestUow(org, user, newTestApp())
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-reserve-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: testAppID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1, FailedAttempts: maxMfaAttempts - 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo:        &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		if challenge.FailedAttempts != maxMfaAttempts || challenge.Revision != 2 {
			t.Fatalf("attempt was not atomically reserved before UDP: %+v", challenge)
		}
		return apperrors.NewUnauthorized("invalid radius credentials")
	}
	svc := newTestService(uow)
	_, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: testAppID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password",
	})
	if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized {
		t.Fatalf("Login() error = %v, want unauthorized", err)
	}
	if challenge.FailedAttempts != maxMfaAttempts || challenge.Revision != 2 {
		t.Fatalf("reserved attempt must be counted exactly once: %+v", challenge)
	}
}

type radiusConcurrentChallengeRepository struct {
	mu        sync.Mutex
	challenge *mfachallengedomain.Challenge
}

func (r *radiusConcurrentChallengeRepository) GetByID(context.Context, string) (*mfachallengedomain.Challenge, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := *r.challenge
	return &copy, nil
}

func (r *radiusConcurrentChallengeRepository) Create(context.Context, *mfachallengedomain.Challenge) error {
	return nil
}

func (r *radiusConcurrentChallengeRepository) Update(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if challenge.Revision-1 != r.challenge.Revision {
		return apperrors.NewConflict("login challenge revision conflict")
	}
	copy := *challenge
	r.challenge = &copy
	return nil
}

func (r *radiusConcurrentChallengeRepository) Consume(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.challenge == nil || challenge.Revision != r.challenge.Revision || challenge.State != r.challenge.State {
		return apperrors.NewConflict("login challenge state changed")
	}
	r.challenge = nil
	return nil
}

func (r *radiusConcurrentChallengeRepository) Delete(context.Context, string) error { return nil }

type radiusConcurrentUnitOfWork struct {
	*loginTestUnitOfWork
	challenges mfachallengedomain.Repository
	providers  providerdomain.Repository
}

func (u radiusConcurrentUnitOfWork) MfaChallenges() mfachallengedomain.Repository {
	return u.challenges
}
func (u radiusConcurrentUnitOfWork) Providers() providerdomain.Repository { return u.providers }
func (u radiusConcurrentUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func TestLoginRadiusConcurrentRequestsReserveOnlyRemainingAttempt(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	org := newTestOrg()
	user := newTestUser(func(user *userdomain.User) {
		user.PreferredMfaType = mfaTypeRadius
		user.MfaRadiusUsername = "radius-user"
		user.MfaRadiusProvider = "radius-provider-1"
		user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenges := &radiusConcurrentChallengeRepository{challenge: &mfachallengedomain.Challenge{
		ID: "radius-concurrent-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1, FailedAttempts: maxMfaAttempts - 1,
	}}
	uow := radiusConcurrentUnitOfWork{
		loginTestUnitOfWork: base,
		challenges:          challenges,
		providers:           &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
	}
	svc := newTestService(uow)
	command := LoginCommand{ChallengeID: challenges.challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password"}
	firstFactor := &loginCredentialProof{
		organizationID: org.ID, applicationID: app.ID, userID: user.ID, challengeID: command.ChallengeID,
	}
	var calls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		if calls.Add(1) == 1 {
			close(entered)
		}
		<-release
		return apperrors.NewUnauthorized("invalid radius credentials")
	}
	type outcome struct {
		proof *radiusLoginProof
		err   error
	}
	outcomes := make(chan outcome, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			proof, _, err := svc.preverifyRadiusLogin(context.Background(), command, firstFactor, now)
			outcomes <- outcome{proof: proof, err: err}
		}()
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
	}
	close(release)
	wg.Wait()
	close(outcomes)
	var unauthorized int
	var forbidden int
	for outcome := range outcomes {
		if outcome.proof != nil || outcome.err == nil {
			t.Fatalf("rejected credentials must not produce a proof: proof=%v err=%v", outcome.proof, outcome.err)
		}
		switch apperrors.FromError(outcome.err).Code {
		case apperrors.CodeUnauthorized:
			unauthorized++
		case apperrors.CodeForbidden:
			forbidden++
		default:
			t.Fatalf("unexpected preverification outcome: %v", outcome.err)
		}
	}
	if calls.Load() != 1 || unauthorized != 1 || forbidden != 1 {
		t.Fatalf("UDP calls=%d unauthorized=%d forbidden=%d, want 1/1/1", calls.Load(), unauthorized, forbidden)
	}
	if challenges.challenge.FailedAttempts != maxMfaAttempts || challenges.challenge.Revision != 2 {
		t.Fatalf("concurrent reservation counted incorrectly: %+v", challenges.challenge)
	}
}

func TestLoginRadiusTrustedDeviceStillRejectsProviderDrift(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	org := newTestOrg()
	user := newTestUser(func(user *userdomain.User) {
		user.PreferredMfaType = mfaTypeRadius
		user.MfaRadiusUsername = "radius-user"
		user.MfaRadiusProvider = "radius-provider-1"
		user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	base := newTestUow(org, user, newTestApp())
	challenge := newRadiusLoginChallenge(org, user, newTestApp(), "radius-trusted-drift-1", now)
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	credential := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	device := &trusteddevicesdomain.TrustedDevice{
		ID: "device-1", OrganizationID: org.ID, UserID: user.ID,
		DeviceCredentialID: mustTrustedDeviceDigest(t, credential), UAHash: trustedDeviceUAHash("test-agent"),
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), Revision: 1, UpdatedAt: now,
	}
	trustedDevices := &capturingTrustedDeviceRepository{}
	base.trustedDeviceRepo = trustedDevices
	repository := &radiusLoginProviderRepository{
		config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
		provider: &providerdomain.Provider{
			ID: "radius-provider-1", OrganizationID: org.ID, Category: providerdomain.CategoryMFA,
			ProviderType: "radius", Enabled: true, ProviderURL: "radius://radius.internal:1812",
			ClientSecret: "synthetic-radius-secret",
		},
	}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo:        repository,
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		trustedDevices.rows = []*trusteddevicesdomain.TrustedDevice{device}
		repository.provider.ClientSecret = "changed-after-proof"
		return nil
	}
	svc := newTestService(uow)
	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug, Username: user.Username, ApplicationID: testAppID,
		ChallengeID: challenge.ID, MfaType: mfaTypeRadius, Passcode: "radius-password", TrustedDeviceCredentialID: credential, UserAgent: "test-agent",
	})
	if err == nil || !strings.Contains(err.Error(), "configuration changed") {
		t.Fatalf("Login() error = %v, want provider configuration rejection", err)
	}
	if result != nil || len(base.sessRepo.sessions) != 0 {
		t.Fatal("provider drift must not issue a session through trusted-device MFA skip")
	}
}

func TestLoginRadiusChallengeExhaustedBeforePreverification(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(user *userdomain.User) {
		user.PreferredMfaType = mfaTypeRadius
		user.MfaRadiusUsername = "radius-user"
		user.MfaRadiusProvider = "radius-provider-1"
		user.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-exhausted-race-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			onRead: func() { t.Fatal("concurrently exhausted challenge must not read the RADIUS provider") },
		},
		beforeTransaction: func(transaction int) {
			if transaction == 2 {
				challenge.FailedAttempts = maxMfaAttempts
				challenge.Revision++
			}
		},
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		t.Fatal("concurrently exhausted challenge must not contact the RADIUS provider")
		return nil
	}
	svc := newTestService(uow)

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		ApplicationID:    app.ID,
		ChallengeID:      challenge.ID,
		Passcode:         "radius-password",
	})
	if err == nil || apperrors.FromError(err).Code != apperrors.CodeForbidden {
		t.Fatalf("Login() error = %v, want forbidden", err)
	}
	if result != nil || len(base.sessRepo.sessions) != 0 {
		t.Fatal("concurrently exhausted challenge must not issue a session")
	}
	if persisted := base.challengeRepo.items[challenge.ID]; persisted == nil || persisted.FailedAttempts != maxMfaAttempts {
		t.Fatal("concurrently exhausted MFA challenge must remain locked until consumption or expiry")
	}
}

func TestLoginRadiusRequiresChallengeBeforeProvider(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.PreferredMfaType = mfaTypeRadius
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	base := newTestUow(org, user, newTestApp())
	providerReads := 0
	radiusCalls := 0
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		providerRepo: &radiusLoginProviderRepository{
			config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"},
			onRead: func() { providerReads++ },
		},
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error {
		radiusCalls++
		return nil
	}
	svc := newTestService(uow)

	for range 6 {
		result, err := svc.Login(context.Background(), LoginCommand{
			OrganizationSlug: org.Slug,
			Username:         user.Username,
			Password:         testPassword,
			ApplicationID:    testAppID,
			MfaType:          mfaTypeRadius,
			Passcode:         "radius-password",
		})
		if err == nil || apperrors.FromError(err).Code != apperrors.CodeInvalidArgument {
			t.Fatalf("Login() = (%+v, %v), want invalid argument for missing challengeId", result, err)
		}
	}
	if providerReads != 0 || radiusCalls != 0 {
		t.Fatalf("missing challenge contacted provider reads=%d UDP=%d, want 0/0", providerReads, radiusCalls)
	}
	if len(base.sessRepo.sessions) != 0 {
		t.Fatal("missing challenge must not issue a session")
	}
}

type racingLoginChallengeRepository struct {
	*loginTestChallengeRepository
	raced bool
}

func (r *racingLoginChallengeRepository) race() {
	challenge := r.items["radius-consume-race-1"]
	challenge.State = mfachallengedomain.StateRejected
	challenge.Revision++
	r.raced = true
}

func (r *racingLoginChallengeRepository) Delete(context.Context, string) error {
	r.race()
	return nil
}

func (r *racingLoginChallengeRepository) Consume(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	revision := challenge.Revision
	state := challenge.State
	r.race()
	if challenge.Revision != revision || challenge.State != state {
		return apperrors.NewConflict("login challenge state changed")
	}
	delete(r.items, challenge.ID)
	return nil
}

func TestLoginRadiusRejectsChallengeStateChangeBeforeConsume(t *testing.T) {
	originalVerify := verifyRadiusCredentials
	t.Cleanup(func() { verifyRadiusCredentials = originalVerify })

	org := newTestOrg()
	user := newTestUser(func(u *userdomain.User) {
		u.PreferredMfaType = mfaTypeRadius
		u.MfaRadiusUsername = "radius-user"
		u.MfaRadiusProvider = "radius-provider-1"
		u.MfaMethods = []userdomain.UserMfaMethod{{ID: "radius-method-1", MethodType: mfaTypeRadius, Enabled: true, Verified: true}}
	})
	app := newTestApp()
	base := newTestUow(org, user, app)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "radius-consume-race-1", OrganizationID: org.ID, UserID: user.ID, ApplicationID: app.ID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(5 * time.Minute),
		CreatedAt: now, UpdatedAt: now, Revision: 1,
	}
	base.challengeRepo.items = map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}
	challenges := &racingLoginChallengeRepository{loginTestChallengeRepository: base.challengeRepo}
	uow := &radiusLoginUnitOfWork{
		loginTestUnitOfWork: base,
		challengeRepo:       challenges,
		providerRepo:        &radiusLoginProviderRepository{config: &providerdomain.ProviderConfig{ProviderID: "radius-provider-1"}},
	}
	verifyRadiusCredentials = func(context.Context, radiusProviderConfig, string, string) error { return nil }
	svc := newTestService(uow)

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: org.Slug,
		Username:         user.Username,
		ApplicationID:    app.ID,
		ChallengeID:      challenge.ID,
		MfaType:          mfaTypeRadius,
		Passcode:         "radius-password",
	})
	if err == nil {
		t.Fatalf("Login() = %+v, want challenge consumption race rejection", result)
	}
	if !challenges.raced {
		t.Fatal("test did not exercise the challenge consumption race")
	}
	if result != nil || len(base.sessRepo.sessions) != 0 {
		t.Fatal("challenge state changed before consumption must not issue a session")
	}
}
