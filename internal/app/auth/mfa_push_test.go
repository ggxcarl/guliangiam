package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	notificationproviderdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	providerdomain "github.com/guliangiam/guliangiam/internal/domain/providers"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pushVerifyUnitOfWork struct {
	*loginTestUnitOfWork
	challenges            mfachallengedomain.Repository
	providers             providerdomain.Repository
	notificationProviders notificationproviderdomain.Repository
}

func (u *pushVerifyUnitOfWork) NotificationProviders() notificationproviderdomain.Repository {
	return u.notificationProviders
}

func (u *pushVerifyUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

func (u *pushVerifyUnitOfWork) MfaChallenges() mfachallengedomain.Repository {
	return u.challenges
}

func (u *pushVerifyUnitOfWork) Providers() providerdomain.Repository {
	return u.providers
}

type pushStatefulChallengeRepository struct {
	items        map[string]*mfachallengedomain.Challenge
	createErr    error
	updateErr    error
	consumeCalls int
	deleteCalls  int
}

func (r *pushStatefulChallengeRepository) GetByID(_ context.Context, id string) (*mfachallengedomain.Challenge, error) {
	challenge, ok := r.items[id]
	if !ok {
		return nil, apperrors.NewNotFound("login challenge not found")
	}
	return challenge, nil
}

func (r *pushStatefulChallengeRepository) Create(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.items[challenge.ID] = challenge
	return nil
}

func (r *pushStatefulChallengeRepository) Update(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	current, ok := r.items[challenge.ID]
	if !ok || current.Revision != challenge.Revision-1 {
		return apperrors.NewConflict("login challenge state changed")
	}
	r.items[challenge.ID] = challenge
	return nil
}

func (r *pushStatefulChallengeRepository) Consume(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	r.consumeCalls++
	current, ok := r.items[challenge.ID]
	if !ok || current.Revision != challenge.Revision || current.State != challenge.State {
		return apperrors.NewConflict("login challenge state changed")
	}
	delete(r.items, challenge.ID)
	return nil
}

func (r *pushStatefulChallengeRepository) Delete(_ context.Context, id string) error {
	r.deleteCalls++
	delete(r.items, id)
	return nil
}

type pushMfaProviderRepository struct {
	providerdomain.Repository
	provider *providerdomain.Provider
	config   *providerdomain.ProviderConfig
	getErr   error
	getFn    func(context.Context, string) (*providerdomain.Provider, error)
}

func (r *pushMfaProviderRepository) GetByID(ctx context.Context, id string) (*providerdomain.Provider, error) {
	if r.getFn != nil {
		return r.getFn(ctx, id)
	}
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.provider == nil || r.provider.ID != id {
		return nil, apperrors.NewNotFound("provider not found")
	}
	return r.provider, nil
}

func (r *pushMfaProviderRepository) GetByIDForOrganization(_ context.Context, id, organizationID string) (*providerdomain.Provider, error) {
	provider, err := r.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if provider.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("provider not found")
	}
	return provider, nil
}

func (r *pushMfaProviderRepository) GetConfig(_ context.Context, id string) (*providerdomain.ProviderConfig, error) {
	if r.config == nil || r.config.ProviderID != id {
		return nil, apperrors.NewNotFound("provider config not found")
	}
	return r.config, nil
}

type recordingPushNotifier struct {
	calls        int
	providerType string
	config       pushProviderConfig
	receiver     string
	title        string
	body         string
	err          error
}

func (n *recordingPushNotifier) Send(_ context.Context, providerType string, config pushProviderConfig, receiver, title, body string) error {
	n.calls++
	n.providerType = providerType
	n.config = config
	n.receiver = receiver
	n.title = title
	n.body = body
	return n.err
}

type pushTestOutbox struct {
	domainoutbox.Repository
	events        []*domainoutbox.OutboxEvent
	err           error
	failAggregate string
}

func (r *pushTestOutbox) Enqueue(_ context.Context, event *domainoutbox.OutboxEvent) error {
	if r.err != nil && (r.failAggregate == "" || r.failAggregate == event.AggregateType) {
		return r.err
	}
	r.events = append(r.events, event)
	return nil
}

type pushTestRecords struct {
	recordsdomain.Repository
	records []*recordsdomain.Record
	err     error
}

func (r *pushTestRecords) Create(_ context.Context, record *recordsdomain.Record) error {
	if r.err != nil {
		return r.err
	}
	r.records = append(r.records, record)
	return nil
}

type pushRollbackUnitOfWork struct {
	*pushVerifyUnitOfWork
	outbox  *pushTestOutbox
	records *pushTestRecords
}

func (u *pushRollbackUnitOfWork) Outbox() domainoutbox.Repository   { return u.outbox }
func (u *pushRollbackUnitOfWork) Records() recordsdomain.Repository { return u.records }

func (u *pushRollbackUnitOfWork) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	challenges := u.challenges.(*pushStatefulChallengeRepository)
	before := clonePushChallenges(challenges.items)
	outboxCount, recordCount := len(u.outbox.events), len(u.records.records)
	err := fn(ctx, u)
	if err != nil {
		challenges.items = before
		u.outbox.events = u.outbox.events[:outboxCount]
		u.records.records = u.records.records[:recordCount]
	}
	return err
}

func clonePushChallenges(source map[string]*mfachallengedomain.Challenge) map[string]*mfachallengedomain.Challenge {
	cloned := make(map[string]*mfachallengedomain.Challenge, len(source))
	for id, challenge := range source {
		copyChallenge := *challenge
		if challenge.VerifiedAt != nil {
			verifiedAt := *challenge.VerifiedAt
			copyChallenge.VerifiedAt = &verifiedAt
		}
		if challenge.Metadata != nil {
			copyChallenge.Metadata = make(map[string]any, len(challenge.Metadata))
			for key, value := range challenge.Metadata {
				copyChallenge.Metadata[key] = value
			}
		}
		cloned[id] = &copyChallenge
	}
	return cloned
}

func newPushMfaTestUser() *userdomain.User {
	return newTestUser(func(user *userdomain.User) {
		user.MfaPushEnabled = true
		user.MfaPushReceiver = "receiver-a"
		user.MfaPushProvider = "provider-push"
		user.PreferredMfaType = mfaTypePush
		user.MfaMethods = []userdomain.UserMfaMethod{{
			ID: "mfa-push-1", UserID: user.ID, MethodType: mfaTypePush, Enabled: true, Verified: true,
		}}
	})
}

func newPushMfaTestProvider() *pushMfaProviderRepository {
	return &pushMfaProviderRepository{
		provider: &providerdomain.Provider{
			ID:             "provider-push",
			OrganizationID: testOrgID,
			Category:       providerdomain.CategoryNotification,
			ProviderType:   providerdomain.ProviderType("pushbullet"),
			ClientSecret:   "synthetic-token",
			Enabled:        true,
		},
		config: &providerdomain.ProviderConfig{ProviderID: "provider-push", Config: map[string]any{}},
	}
}

func newPushMfaTestUOW(user *userdomain.User) *pushRollbackUnitOfWork {
	base := newTestUow(newTestOrg(), user, newTestApp())
	return &pushRollbackUnitOfWork{
		pushVerifyUnitOfWork: &pushVerifyUnitOfWork{
			loginTestUnitOfWork: base,
			challenges:          &pushStatefulChallengeRepository{items: make(map[string]*mfachallengedomain.Challenge)},
			providers:           newPushMfaTestProvider(),
			notificationProviders: &pushNativeProviderRepository{provider: &notificationproviderdomain.NotificationProvider{
				ID: "provider-push", OrganizationID: testOrgID, ProviderType: "pushbullet",
				AccessToken: "synthetic-native-token", IsEnabled: true,
			}},
		},
		outbox:  &pushTestOutbox{},
		records: &pushTestRecords{},
	}
}

func addPushMfaSession(uow *pushVerifyUnitOfWork, userID, organizationID, applicationID string) {
	if uow.sessRepo.sessions == nil {
		uow.sessRepo.sessions = make(map[string]*sessiondomain.Session)
	}
	uow.sessRepo.sessions[testSessID] = &sessiondomain.Session{
		ID: testSessID, UserID: userID, OrganizationID: organizationID, ApplicationID: applicationID,
		SessionState: sessiondomain.StateActive, ExpiresAt: time.Date(2026, 5, 15, 11, 0, 0, 0, time.UTC),
	}
}

func pushMfaEvents(events []*domainoutbox.OutboxEvent) []*domainoutbox.OutboxEvent {
	filtered := make([]*domainoutbox.OutboxEvent, 0)
	for _, event := range events {
		if event.AggregateType == "mfa_push" {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func TestPushMfaEnableDisableAdvanceRevisionOncePerWrite(t *testing.T) {
	user := newPushMfaTestUser()
	user.Revision = 4
	uow := newPushMfaTestUOW(user)
	uow.userRepo.revisionGuard = true
	uow.tokenRepo = &testTokenRepository{}
	svc := newTestService(uow)

	if _, _, err := svc.EnablePushMfa(context.Background(), EnablePushMfaCommand{
		UserID: user.ID, MfaPushReceiver: "receiver-b", MfaPushProvider: "provider-push",
	}); err != nil {
		t.Fatalf("EnablePushMfa() error = %v", err)
	}
	if user.Revision != 5 || uow.userRepo.loadedRevisions[user.ID] != 5 {
		t.Fatalf("after enable revision = %d, loaded = %d; want 5/5", user.Revision, uow.userRepo.loadedRevisions[user.ID])
	}

	if _, _, err := svc.DisablePushMfa(context.Background(), DisablePushMfaCommand{UserID: user.ID}); err != nil {
		t.Fatalf("DisablePushMfa() error = %v", err)
	}
	if user.Revision != 6 || uow.userRepo.loadedRevisions[user.ID] != 6 {
		t.Fatalf("after disable revision = %d, loaded = %d; want 6/6", user.Revision, uow.userRepo.loadedRevisions[user.ID])
	}
}

func TestPushMfaRejectsUnsupportedNotificationProvider(t *testing.T) {
	for _, operation := range []string{"enable", "initiate"} {
		t.Run(operation, func(t *testing.T) {
			user := newPushMfaTestUser()
			user.MfaPushEnabled = false
			uow := newPushMfaTestUOW(user)
			uow.providers.(*pushMfaProviderRepository).provider.ProviderType = providerdomain.ProviderType("webpush")
			svc := newTestService(uow)

			var err error
			if operation == "enable" {
				_, _, err = svc.EnablePushMfa(context.Background(), EnablePushMfaCommand{UserID: user.ID, MfaPushReceiver: "receiver-b", MfaPushProvider: "provider-push"})
			} else {
				_, err = svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID, ApplicationID: testAppID})
			}
			if err == nil {
				t.Fatal("unsupported notification provider was accepted")
			}
			if user.MfaPushEnabled || user.MfaPushReceiver != "receiver-a" {
				t.Fatalf("unsupported provider mutated user MFA configuration: %+v", user)
			}
			challenges := uow.challenges.(*pushStatefulChallengeRepository)
			if len(challenges.items) != 0 || len(uow.outbox.events) != 0 {
				t.Fatalf("unsupported provider created challenges=%d outbox=%d", len(challenges.items), len(uow.outbox.events))
			}
		})
	}
}

func TestEnablePushMfaRejectsDisabledOrganizationPolicyBeforeProviderLookup(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	for _, org := range uow.orgRepo.orgs {
		org.Settings.MfaItems = []orgdomain.MfaItem{{Name: "Push", Rule: "Disabled"}}
	}
	providerLookups := 0
	uow.providers.(*pushMfaProviderRepository).getFn = func(context.Context, string) (*providerdomain.Provider, error) {
		providerLookups++
		return newPushMfaTestProvider().provider, nil
	}

	svc := newTestService(uow)
	_, _, err := svc.EnablePushMfa(context.Background(), EnablePushMfaCommand{
		UserID: user.ID, MfaPushReceiver: "receiver-b", MfaPushProvider: "provider-push",
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeForbidden, appErr.Code)
	assert.Contains(t, err.Error(), "disabled by organization policy")
	assert.Zero(t, providerLookups)
	assert.Equal(t, "receiver-a", user.MfaPushReceiver, "rejected enable must not mutate the stored receiver")
}

func TestEnablePushMfaPreservesProviderRepositoryFailures(t *testing.T) {
	storageErr := errors.New("synthetic provider storage failure")
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	uow.providers.(*pushMfaProviderRepository).getErr = storageErr

	svc := newTestService(uow)
	_, _, err := svc.EnablePushMfa(context.Background(), EnablePushMfaCommand{UserID: user.ID, MfaPushReceiver: "receiver-b", MfaPushProvider: "provider-push"})
	if !errors.Is(err, storageErr) || apperrors.FromError(err).Code != apperrors.CodeInternal {
		t.Fatalf("EnablePushMfa() error = %v, want preserved internal storage failure", err)
	}
}

func TestVerifyPushMfaTerminalStateDoesNotConsume(t *testing.T) {
	for _, tc := range []struct {
		name      string
		state     string
		wantError bool
	}{
		{name: "approved", state: mfachallengedomain.StateApproved},
		{name: "rejected", state: mfachallengedomain.StateRejected, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			challenge := &mfachallengedomain.Challenge{
				ID: "push-terminal-1", OrganizationID: testOrgID, UserID: testUserID, ApplicationID: testAppID,
				State: tc.state, MethodType: mfaTypePush, ExpiresAt: now.Add(5 * time.Minute), Revision: 1,
			}
			uow := newPushMfaTestUOW(newPushMfaTestUser())
			addPushMfaSession(uow.pushVerifyUnitOfWork, testUserID, testOrgID, testAppID)
			challenges := &pushStatefulChallengeRepository{items: map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}}
			uow.challenges = challenges
			svc := newTestService(uow)

			result, err := svc.VerifyPushMfa(context.Background(), VerifyPushMfaCommand{ChallengeID: challenge.ID, UserID: testUserID, SessionID: testSessID})

			if tc.wantError {
				if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized || result != nil {
					t.Fatalf("VerifyPushMfa() result=%+v error=%v, want unauthorized", result, err)
				}
			} else if err != nil || result == nil || !result.Approved {
				t.Fatalf("VerifyPushMfa() result=%+v error=%v, want approved", result, err)
			}
			if challenges.consumeCalls != 0 || challenges.deleteCalls != 0 {
				t.Fatalf("poll mutated challenge: consume=%d delete=%d", challenges.consumeCalls, challenges.deleteCalls)
			}
			if challenges.items[challenge.ID] == nil {
				t.Fatal("VerifyPushMfa() deleted a terminal challenge")
			}
			if len(uow.AuditRecords()) != 0 || len(uow.AuditEvents()) != 0 {
				t.Fatal("VerifyPushMfa() wrote audit state while polling")
			}
		})
	}
}

func TestVerifyPushMfaRejectsChallengeOutsideUserTenantOrMethod(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*mfachallengedomain.Challenge)
	}{
		{name: "foreign organization", mutate: func(c *mfachallengedomain.Challenge) { c.OrganizationID = "org-foreign" }},
		{name: "non push method", mutate: func(c *mfachallengedomain.Challenge) { c.MethodType = "totp" }},
		{name: "missing method", mutate: func(c *mfachallengedomain.Challenge) { c.MethodType = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			uow := newPushMfaTestUOW(user)
			addPushMfaSession(uow.pushVerifyUnitOfWork, user.ID, user.OrganizationID, testAppID)
			challenge := &mfachallengedomain.Challenge{
				ID: "push-invalid-1", OrganizationID: user.OrganizationID, UserID: user.ID, ApplicationID: testAppID,
				State: mfachallengedomain.StateApproved, MethodType: mfaTypePush,
				ExpiresAt: time.Now().Add(time.Hour), Revision: 1,
			}
			tc.mutate(challenge)
			challenges := &pushStatefulChallengeRepository{items: map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}}
			uow.challenges = challenges
			svc := newTestService(uow)

			result, err := svc.VerifyPushMfa(context.Background(), VerifyPushMfaCommand{ChallengeID: challenge.ID, UserID: user.ID, SessionID: testSessID})

			if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized || result != nil {
				t.Fatalf("VerifyPushMfa() result=%+v error=%v, want unauthorized", result, err)
			}
			if challenges.consumeCalls != 0 || challenges.deleteCalls != 0 || challenges.items[challenge.ID] == nil {
				t.Fatal("rejected challenge was consumed or deleted")
			}
		})
	}
}

func TestVerifyPushMfaExpiredStateDoesNotDelete(t *testing.T) {
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "push-expired-1", OrganizationID: testOrgID, UserID: testUserID, ApplicationID: testAppID,
		State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush, ExpiresAt: now.Add(-time.Minute), Revision: 1,
	}
	uow := newPushMfaTestUOW(newPushMfaTestUser())
	addPushMfaSession(uow.pushVerifyUnitOfWork, testUserID, testOrgID, testAppID)
	challenges := &pushStatefulChallengeRepository{items: map[string]*mfachallengedomain.Challenge{challenge.ID: challenge}}
	uow.challenges = challenges
	svc := newTestService(uow)

	result, err := svc.VerifyPushMfa(context.Background(), VerifyPushMfaCommand{ChallengeID: challenge.ID, UserID: testUserID, SessionID: testSessID})

	if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized || result != nil {
		t.Fatalf("VerifyPushMfa() result=%+v error=%v, want unauthorized", result, err)
	}
	if challenges.deleteCalls != 0 || challenges.items[challenge.ID] == nil {
		t.Fatal("VerifyPushMfa() deleted an expired challenge while polling")
	}
	if len(uow.AuditRecords()) != 0 || len(uow.AuditEvents()) != 0 {
		t.Fatal("VerifyPushMfa() wrote audit state while polling")
	}
}

func TestInitiatePushMfaEnqueuesNotificationWithoutSynchronousSend(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	notifier := &recordingPushNotifier{}
	svc := newTestService(uow)
	svc.PushNotifier = notifier

	result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID, ApplicationID: testAppID})

	if err != nil {
		t.Fatalf("InitiatePushMfa() error = %v", err)
	}
	if notifier.calls != 0 {
		t.Fatalf("synchronous push sends = %d, want 0", notifier.calls)
	}
	if uow.challenges.(*pushStatefulChallengeRepository).items[result.ChallengeID] == nil {
		t.Fatal("InitiatePushMfa() did not create challenge")
	}
	events := pushMfaEvents(uow.outbox.events)
	if len(events) != 1 || events[0].AggregateID != result.ChallengeID {
		t.Fatalf("push outbox events = %+v, want one event for challenge %q", events, result.ChallengeID)
	}
}

func TestInitiatePushMfaAuditUsesChallengeTenantAndActor(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	svc := newTestService(uow)
	svc.PushNotifier = &recordingPushNotifier{}

	result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID, ApplicationID: testAppID})
	if err != nil {
		t.Fatalf("InitiatePushMfa() error = %v", err)
	}
	for _, record := range uow.records.records {
		if record.Action != "mfa.challenge.created" {
			continue
		}
		if record.OrganizationID != testOrgID || record.ActorID != user.ID || record.ResourceID != result.ChallengeID {
			t.Fatalf("challenge audit tenant/actor/resource = %q/%q/%q", record.OrganizationID, record.ActorID, record.ResourceID)
		}
		return
	}
	t.Fatal("InitiatePushMfa() did not write challenge creation audit")
}

func TestInitiatePushMfaCreateFailureRollsBackWithoutSending(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	storageErr := errors.New("synthetic create failure")
	uow.challenges.(*pushStatefulChallengeRepository).createErr = storageErr
	notifier := &recordingPushNotifier{}
	svc := newTestService(uow)
	svc.PushNotifier = notifier

	result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID, ApplicationID: testAppID})

	if !errors.Is(err, storageErr) || result != nil {
		t.Fatalf("InitiatePushMfa() result=%+v error=%v, want create failure", result, err)
	}
	if notifier.calls != 0 || len(uow.challenges.(*pushStatefulChallengeRepository).items) != 0 || len(uow.outbox.events) != 0 || len(uow.records.records) != 0 {
		t.Fatalf("failed initiate leaked side effects: sends=%d challenges=%d outbox=%d records=%d", notifier.calls, len(uow.challenges.(*pushStatefulChallengeRepository).items), len(uow.outbox.events), len(uow.records.records))
	}
}

func TestInitiatePushMfaAuditFailureRollsBackWithoutSending(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	storageErr := errors.New("synthetic audit failure")
	uow.records.err = storageErr
	notifier := &recordingPushNotifier{}
	svc := newTestService(uow)
	svc.PushNotifier = notifier

	result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID, ApplicationID: testAppID})

	if !errors.Is(err, storageErr) || result != nil {
		t.Fatalf("InitiatePushMfa() result=%+v error=%v, want audit failure", result, err)
	}
	if notifier.calls != 0 || len(uow.challenges.(*pushStatefulChallengeRepository).items) != 0 || len(uow.outbox.events) != 0 {
		t.Fatalf("failed initiate leaked side effects: sends=%d challenges=%d outbox=%d", notifier.calls, len(uow.challenges.(*pushStatefulChallengeRepository).items), len(uow.outbox.events))
	}
}

func TestInitiatePushMfaNotificationOutboxFailureRollsBack(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	storageErr := errors.New("synthetic notification outbox failure")
	uow.outbox.err = storageErr
	uow.outbox.failAggregate = "mfa_push"
	notifier := &recordingPushNotifier{}
	svc := newTestService(uow)
	svc.PushNotifier = notifier

	result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID, ApplicationID: testAppID})

	if !errors.Is(err, storageErr) || result != nil {
		t.Fatalf("InitiatePushMfa() result=%+v error=%v, want outbox failure", result, err)
	}
	if notifier.calls != 0 || len(uow.challenges.(*pushStatefulChallengeRepository).items) != 0 || len(uow.outbox.events) != 0 || len(uow.records.records) != 0 {
		t.Fatalf("failed initiate leaked side effects: sends=%d challenges=%d outbox=%d records=%d", notifier.calls, len(uow.challenges.(*pushStatefulChallengeRepository).items), len(uow.outbox.events), len(uow.records.records))
	}
}

func TestVerifyLoginMfaPushUpdateFailureRollsBackWithoutSending(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	storageErr := errors.New("synthetic update failure")
	challenges := uow.challenges.(*pushStatefulChallengeRepository)
	challenges.updateErr = storageErr
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "push-pending-1", OrganizationID: testOrgID, UserID: user.ID, ApplicationID: testAppID,
		State: mfachallengedomain.StatePending, ExpiresAt: now.Add(10 * time.Minute), Revision: 1,
	}
	challenges.items[challenge.ID] = challenge
	notifier := &recordingPushNotifier{}
	var result loginMfaVerificationResult
	var err error

	err = uow.WithinTransaction(context.Background(), func(ctx context.Context, tx appuow.UnitOfWork) error {
		result, err = verifyLoginMfa(ctx, tx, LoginCommand{MfaType: mfaTypePush}, newTestOrg(), user, challenge, enabledVerifiedMfaMethods(user), now, notifier)
		return err
	})

	if !errors.Is(err, storageErr) || result.Completed {
		t.Fatalf("verifyLoginMfa() result=%+v error=%v, want update failure", result, err)
	}
	stored := challenges.items[challenge.ID]
	if stored == nil || stored.State != mfachallengedomain.StatePending || stored.Revision != 1 {
		t.Fatalf("failed update leaked challenge mutation: %+v", stored)
	}
	if notifier.calls != 0 || len(uow.outbox.events) != 0 {
		t.Fatalf("failed update leaked side effects: sends=%d outbox=%d", notifier.calls, len(uow.outbox.events))
	}
}

func TestPushMfaApproveThenLoginConsumesOnce(t *testing.T) {
	user := newPushMfaTestUser()
	base := newTestUow(newTestOrg(), user, newTestApp())
	uow := &pushVerifyUnitOfWork{
		loginTestUnitOfWork: base,
		challenges:          base.challengeRepo,
		providers:           newPushMfaTestProvider(),
		notificationProviders: &pushNativeProviderRepository{provider: &notificationproviderdomain.NotificationProvider{
			ID: "provider-push", OrganizationID: testOrgID, ProviderType: "pushbullet",
			AccessToken: "synthetic-native-token", IsEnabled: true,
		}},
	}
	addPushMfaSession(uow, user.ID, testOrgID, testAppID)
	notifier := &recordingPushNotifier{}
	svc := newTestService(uow)
	svc.PushNotifier = notifier

	initial, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug, Username: testUsername, Password: testPassword,
		ApplicationID: testAppID,
	})
	if err != nil {
		t.Fatalf("initial Login() error = %v", err)
	}
	if initial.Response.Status != LoginStatusMfaRequired || initial.Response.ChallengeState != mfachallengedomain.StatePending {
		t.Fatalf("initial Login() response = %+v, want pending", initial.Response)
	}
	challengeID := initial.Response.ChallengeID
	if challengeID == "" || base.challengeRepo.items[challengeID] == nil {
		t.Fatal("initial Login() did not create a push challenge")
	}
	dispatched, err := svc.Login(context.Background(), LoginCommand{
		ChallengeID: challengeID, Username: testUsername, MfaType: mfaTypePush,
	})
	if err != nil || dispatched.Response.ChallengeState != mfachallengedomain.StatePushPending {
		t.Fatalf("push dispatch Login() response=%+v error=%v", dispatched, err)
	}
	if notifier.calls != 0 {
		t.Fatalf("initial Login() sent synchronously %d times", notifier.calls)
	}
	events := pushMfaEvents(uow.AuditEvents())
	if len(events) != 1 || events[0].AggregateID != challengeID {
		t.Fatalf("initial Login() push outbox events = %+v, want one for %q", events, challengeID)
	}
	if events[0].ID != uuid.NewSHA1(uuid.NameSpaceOID, []byte("mfa_push:"+challengeID)).String() {
		t.Fatalf("push outbox event ID = %q, want stable challenge-derived ID", events[0].ID)
	}
	if strings.Contains(string(events[0].Payload), "synthetic-token") {
		t.Fatal("push outbox payload contains provider credentials")
	}

	approved, err := svc.ApproveLoginChallenge(context.Background(), LoginChallengeCommand{
		ChallengeID: challengeID, SessionUserID: user.ID, SessionOrganizationID: testOrgID, SessionID: testSessID,
	})
	if err != nil || approved.State != mfachallengedomain.StateApproved {
		t.Fatalf("ApproveLoginChallenge() response=%+v error=%v", approved, err)
	}
	verified, err := svc.VerifyPushMfa(context.Background(), VerifyPushMfaCommand{ChallengeID: challengeID, UserID: user.ID, SessionID: testSessID})
	if err != nil || verified == nil || !verified.Approved {
		t.Fatalf("VerifyPushMfa() result=%+v error=%v, want approved", verified, err)
	}
	if base.challengeRepo.items[challengeID] == nil {
		t.Fatal("VerifyPushMfa() consumed challenge before Login")
	}

	completed, err := svc.Login(context.Background(), LoginCommand{
		ChallengeID: challengeID, Username: testUsername, MfaType: mfaTypePush,
	})
	if err != nil {
		t.Fatalf("approved Login() error = %v", err)
	}
	if completed.Response.Status != LoginStatusSuccess || len(base.sessRepo.sessions) != 1 {
		t.Fatalf("approved Login() response=%+v sessions=%d, want one success", completed.Response, len(base.sessRepo.sessions))
	}
	if base.challengeRepo.items[challengeID] != nil {
		t.Fatal("successful Login() did not consume challenge")
	}
	foundConsumptionAudit := false
	for _, record := range uow.AuditRecords() {
		if record.Action != "mfa.challenge.deleted" {
			continue
		}
		foundConsumptionAudit = true
		if record.OrganizationID != testOrgID || record.ActorID != user.ID || record.ResourceID != challengeID {
			t.Fatalf("consumption audit tenant/actor/resource = %q/%q/%q", record.OrganizationID, record.ActorID, record.ResourceID)
		}
	}
	if !foundConsumptionAudit {
		t.Fatal("successful Login() did not write consumption audit")
	}

	replayed, err := svc.Login(context.Background(), LoginCommand{
		ChallengeID: challengeID, Username: testUsername, MfaType: mfaTypePush,
	})
	if err == nil || apperrors.FromError(err).Code != apperrors.CodeUnauthorized || replayed != nil {
		t.Fatalf("replayed Login() result=%+v error=%v, want unauthorized", replayed, err)
	}
	if len(base.sessRepo.sessions) != 1 {
		t.Fatalf("replayed Login() created another session: sessions=%d", len(base.sessRepo.sessions))
	}
}

func newPushMfaOutboxItem(t *testing.T, uow *pushRollbackUnitOfWork, challenge *mfachallengedomain.Challenge, user *userdomain.User) *platformoutbox.OutboxItem {
	t.Helper()
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	if err := enqueuePushMfaNotification(context.Background(), uow, challenge, user, now, "192.0.2.10"); err != nil {
		t.Fatal(err)
	}
	events := pushMfaEvents(uow.outbox.events)
	event := events[len(events)-1]
	orgID := testOrgID
	if event.OrganizationID != nil {
		orgID = *event.OrganizationID
	}
	return &platformoutbox.OutboxItem{
		ID: event.ID, OrganizationID: &orgID, AggregateType: event.AggregateType,
		AggregateID: event.AggregateID, EventType: event.EventType, Payload: event.Payload,
	}
}

func TestPushMfaOutboxHandlerSendsOnlyPendingChallenge(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   string
		expired bool
		missing bool
		want    int
	}{
		{name: "pending", state: mfachallengedomain.StatePushPending, want: 1},
		{name: "approved", state: mfachallengedomain.StateApproved},
		{name: "rejected", state: mfachallengedomain.StateRejected},
		{name: "expired", state: mfachallengedomain.StatePushPending, expired: true},
		{name: "consumed", state: mfachallengedomain.StatePushPending, missing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			uow := newPushMfaTestUOW(user)
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			expiresAt := now.Add(10 * time.Minute)
			if tc.expired {
				expiresAt = now.Add(-time.Minute)
			}
			challenge := &mfachallengedomain.Challenge{
				ID: "push-handler-1", OrganizationID: testOrgID, UserID: user.ID,
				State: tc.state, MethodType: mfaTypePush, ExpiresAt: expiresAt, CreatedAt: now,
			}
			uow.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
			item := newPushMfaOutboxItem(t, uow, challenge, user)
			if tc.missing {
				delete(uow.challenges.(*pushStatefulChallengeRepository).items, challenge.ID)
			}
			notifier := &recordingPushNotifier{}
			handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

			if err := handler.Handle(context.Background(), item); err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
			if notifier.calls != tc.want {
				t.Fatalf("push sends = %d, want %d", notifier.calls, tc.want)
			}
			if tc.want == 1 && (notifier.receiver != user.MfaPushReceiver || notifier.providerType != "pushbullet" || notifier.title == "" || notifier.body == "") {
				t.Fatalf("unexpected notification: %+v", notifier)
			}
		})
	}
}

func TestPushMfaOutboxHandlerUnavailableNotifierIsRetryable(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "push-handler-not-ready", OrganizationID: testOrgID, UserID: user.ID,
		State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush, ExpiresAt: now.Add(time.Minute), CreatedAt: now,
	}
	uow.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
	item := newPushMfaOutboxItem(t, uow, challenge, user)
	handler := NewPushMfaOutboxHandler(uow, nil, fakeClock{fixedTime: now}, nil)

	err := handler.Handle(context.Background(), item)
	if err == nil || platformoutbox.IsPermanent(err) || apperrors.FromError(err).Code != apperrors.CodeUnavailable {
		t.Fatalf("Handle() error = %v, want retryable unavailable", err)
	}

	notifier := &recordingPushNotifier{}
	handler = NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)
	if err := handler.Handle(context.Background(), item); err != nil {
		t.Fatalf("retry Handle() error = %v", err)
	}
	if notifier.calls != 1 {
		t.Fatalf("retry sends = %d, want 1", notifier.calls)
	}
	if uow.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] == nil {
		t.Fatal("successful delivery must leave consumption to Login")
	}
}

func TestPushMfaOutboxHandlerRejectsMalformedPayload(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*platformoutbox.OutboxItem)
	}{
		{name: "nil item", mutate: func(*platformoutbox.OutboxItem) {}},
		{name: "bad json", mutate: func(item *platformoutbox.OutboxItem) { item.Payload = []byte("{") }},
		{name: "aggregate type", mutate: func(item *platformoutbox.OutboxItem) { item.AggregateType = "other" }},
		{name: "aggregate id", mutate: func(item *platformoutbox.OutboxItem) { item.AggregateID = "other" }},
		{name: "event type", mutate: func(item *platformoutbox.OutboxItem) { item.EventType = "other" }},
		{name: "organization", mutate: func(item *platformoutbox.OutboxItem) { item.OrganizationID = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orgID := testOrgID
			item := &platformoutbox.OutboxItem{
				OrganizationID: &orgID, AggregateType: PushMfaOutboxAggregateType,
				AggregateID: "challenge", EventType: pushMfaOutboxEventType,
				Payload: []byte(`{"challengeId":"challenge","organizationId":"org","userId":"user"}`),
			}
			if tc.name != "nil item" {
				tc.mutate(item)
			}
			var candidate *platformoutbox.OutboxItem = item
			if tc.name == "nil item" {
				candidate = nil
			}
			handler := NewPushMfaOutboxHandler(newPushMfaTestUOW(newPushMfaTestUser()), &recordingPushNotifier{}, fakeClock{}, nil)
			if err := handler.Handle(context.Background(), candidate); !platformoutbox.IsPermanent(err) {
				t.Fatalf("Handle() error = %v, want permanent rejection", err)
			}
		})
	}
}

func TestPushMfaOutboxHandlerRejectsTenantDrift(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*pushRollbackUnitOfWork, *platformoutbox.OutboxItem, *mfachallengedomain.Challenge)
	}{
		{name: "event organization", mutate: func(_ *pushRollbackUnitOfWork, item *platformoutbox.OutboxItem, _ *mfachallengedomain.Challenge) {
			foreign := "org-foreign"
			item.OrganizationID = &foreign
		}},
		{name: "challenge user", mutate: func(uow *pushRollbackUnitOfWork, _ *platformoutbox.OutboxItem, challenge *mfachallengedomain.Challenge) {
			challenge.UserID = "user-foreign"
		}},
		{name: "provider organization", mutate: func(uow *pushRollbackUnitOfWork, _ *platformoutbox.OutboxItem, _ *mfachallengedomain.Challenge) {
			uow.providers.(*pushMfaProviderRepository).provider.OrganizationID = "org-foreign"
		}},
		{name: "provider category", mutate: func(uow *pushRollbackUnitOfWork, _ *platformoutbox.OutboxItem, _ *mfachallengedomain.Challenge) {
			uow.providers.(*pushMfaProviderRepository).provider.Category = providerdomain.CategoryCaptcha
		}},
		{name: "provider disabled", mutate: func(uow *pushRollbackUnitOfWork, _ *platformoutbox.OutboxItem, _ *mfachallengedomain.Challenge) {
			uow.providers.(*pushMfaProviderRepository).provider.Enabled = false
		}},
		{name: "non push method", mutate: func(_ *pushRollbackUnitOfWork, _ *platformoutbox.OutboxItem, challenge *mfachallengedomain.Challenge) {
			challenge.MethodType = "totp"
		}},
		{name: "missing method", mutate: func(_ *pushRollbackUnitOfWork, _ *platformoutbox.OutboxItem, challenge *mfachallengedomain.Challenge) {
			challenge.MethodType = ""
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			uow := newPushMfaTestUOW(user)
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			challenge := &mfachallengedomain.Challenge{
				ID: "push-handler-tenant", OrganizationID: testOrgID, UserID: user.ID,
				State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush, ExpiresAt: now.Add(time.Minute), CreatedAt: now,
			}
			uow.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
			item := newPushMfaOutboxItem(t, uow, challenge, user)
			tc.mutate(uow, item, challenge)
			notifier := &recordingPushNotifier{}
			handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

			err := handler.Handle(context.Background(), item)
			if !platformoutbox.IsPermanent(err) {
				t.Fatalf("Handle() error = %v, want permanent tenant/config rejection", err)
			}
			if notifier.calls != 0 {
				t.Fatalf("tenant drift sent %d notifications", notifier.calls)
			}
		})
	}
}

func TestPushMfaOutboxHandlerDeliveryFailureIsRetryable(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "push-handler-retry", OrganizationID: testOrgID, UserID: user.ID,
		State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush, ExpiresAt: now.Add(time.Minute), CreatedAt: now,
	}
	uow.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
	item := newPushMfaOutboxItem(t, uow, challenge, user)
	notifier := &recordingPushNotifier{err: errors.New("synthetic provider outage")}
	handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

	err := handler.Handle(context.Background(), item)
	if err == nil || platformoutbox.IsPermanent(err) || notifier.calls != 1 {
		t.Fatalf("Handle() error=%v sends=%d, want retryable delivery failure", err, notifier.calls)
	}
}

func TestPushMfaOutboxHandlerSanitizesAndClassifiesDeliveryFailures(t *testing.T) {
	const secret = "synthetic-webhook-secret"
	for _, tc := range []struct {
		name      string
		err       error
		permanent bool
	}{
		{name: "invalid configuration", err: fmt.Errorf("POST https://hooks.example.com/%s: %w", secret, apperrors.NewInvalidArgument("invalid webhook")), permanent: true},
		{name: "unsupported configuration", err: fmt.Errorf("https://hooks.example.com/%s: %w", secret, apperrors.NewUnimplemented("unsupported provider")), permanent: true},
		{name: "unavailable", err: fmt.Errorf("https://hooks.example.com/%s: %w", secret, apperrors.NewUnavailable("provider unavailable"))},
		{name: "network failure", err: fmt.Errorf("POST https://hooks.example.com/%s failed", secret)},
		{name: "provider bad request", err: apperrors.NewWithMeta(apperrors.CodeInternal, "provider response", map[string]any{"providerStatus": http.StatusBadRequest}), permanent: true},
		{name: "provider unauthorized", err: apperrors.NewWithMeta(apperrors.CodeInternal, "provider response", map[string]any{"providerStatus": http.StatusUnauthorized}), permanent: true},
		{name: "provider forbidden", err: apperrors.NewWithMeta(apperrors.CodeInternal, "provider response", map[string]any{"providerStatus": http.StatusForbidden}), permanent: true},
		{name: "provider not found", err: apperrors.NewWithMeta(apperrors.CodeInternal, "provider response", map[string]any{"providerStatus": http.StatusNotFound}), permanent: true},
		{name: "provider rate limited", err: apperrors.NewWithMeta(apperrors.CodeInternal, "provider response", map[string]any{"providerStatus": http.StatusTooManyRequests})},
		{name: "provider server error", err: apperrors.NewWithMeta(apperrors.CodeInternal, "provider response", map[string]any{"providerStatus": http.StatusBadGateway})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := newPushMfaTestUser()
			uow := newPushMfaTestUOW(user)
			now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
			challenge := &mfachallengedomain.Challenge{
				ID: "push-handler-sanitize", OrganizationID: testOrgID, UserID: user.ID,
				State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush, ExpiresAt: now.Add(time.Minute), CreatedAt: now,
			}
			uow.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
			item := newPushMfaOutboxItem(t, uow, challenge, user)
			var logs bytes.Buffer
			handler := NewPushMfaOutboxHandler(uow, &recordingPushNotifier{err: tc.err}, fakeClock{fixedTime: now}, slog.New(slog.NewTextHandler(&logs, nil)))

			err := handler.Handle(context.Background(), item)
			if err == nil || platformoutbox.IsPermanent(err) != tc.permanent {
				t.Fatalf("Handle() error=%v permanent=%v, want permanent=%v", err, platformoutbox.IsPermanent(err), tc.permanent)
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(logs.String(), secret) {
				t.Fatalf("delivery failure leaked provider credential: error=%q logs=%q", err, logs.String())
			}
		})
	}
}

func TestPushMfaOutboxHandlerRedeliveryCanRepeatExternalSend(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	now := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	challenge := &mfachallengedomain.Challenge{
		ID: "push-handler-redelivery", OrganizationID: testOrgID, UserID: user.ID,
		State: mfachallengedomain.StatePushPending, MethodType: mfaTypePush, ExpiresAt: now.Add(time.Minute), CreatedAt: now,
	}
	uow.challenges.(*pushStatefulChallengeRepository).items[challenge.ID] = challenge
	item := newPushMfaOutboxItem(t, uow, challenge, user)
	notifier := &recordingPushNotifier{}
	handler := NewPushMfaOutboxHandler(uow, notifier, fakeClock{fixedTime: now}, nil)

	for attempt := 0; attempt < 2; attempt++ {
		if err := handler.Handle(context.Background(), item); err != nil {
			t.Fatal(err)
		}
	}
	if notifier.calls != 2 || item.ID != pushMfaOutboxEventID(challenge.ID) {
		t.Fatalf("redelivery sends=%d eventID=%q", notifier.calls, item.ID)
	}
}

func TestInitiatePushMfaRejectsForeignProviderBeforeWrites(t *testing.T) {
	user := newPushMfaTestUser()
	uow := newPushMfaTestUOW(user)
	uow.providers.(*pushMfaProviderRepository).provider.OrganizationID = "org-foreign"
	notifier := &recordingPushNotifier{}
	svc := newTestService(uow)
	svc.PushNotifier = notifier

	result, err := svc.InitiatePushMfa(context.Background(), InitiatePushMfaCommand{UserID: user.ID, ApplicationID: testAppID})
	if err == nil || result != nil || notifier.calls != 0 ||
		len(uow.challenges.(*pushStatefulChallengeRepository).items) != 0 || len(uow.outbox.events) != 0 {
		t.Fatalf("foreign provider result=%+v error=%v sends=%d challenges=%d outbox=%d", result, err, notifier.calls, len(uow.challenges.(*pushStatefulChallengeRepository).items), len(uow.outbox.events))
	}
}

type pushNativeProviderRepository struct {
	notificationproviderdomain.Repository
	provider *notificationproviderdomain.NotificationProvider
	getErr   error
}

func (r *pushNativeProviderRepository) GetByIDForOrganization(_ context.Context, id, organizationID string) (*notificationproviderdomain.NotificationProvider, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.provider == nil || r.provider.ID != id || r.provider.OrganizationID != organizationID {
		return nil, apperrors.NewNotFound("notification provider not found")
	}
	return r.provider, nil
}

func TestVerifyPushMfaRejectsApprovedChallengeForAnotherMethod(t *testing.T) {
	challenge := &mfachallengedomain.Challenge{
		ID: "push-wrong-method", OrganizationID: testOrgID, UserID: testUserID,
		ApplicationID: testAppID, State: mfachallengedomain.StateApproved, MethodType: mfaTypeTotp,
		ExpiresAt: time.Now().Add(time.Hour), Revision: 1,
	}
	result, err := verifyPushMfa(context.Background(), nil, newTestOrg(), challenge, newPushMfaTestUser(), nil, time.Now(), nil, "")
	if err == nil || result.Completed {
		t.Fatalf("verifyPushMfa() result=%+v error=%v, want non-push approval rejected", result, err)
	}
}

func TestResolvePushProviderRequiresNativeRepositoryAndChannelCredential(t *testing.T) {
	for _, tc := range []struct {
		name         string
		providerType string
		native       *notificationproviderdomain.NotificationProvider
	}{
		{name: "missing native repository", providerType: "pushbullet"},
		{name: "missing token despite shell credential", providerType: "pushbullet", native: &notificationproviderdomain.NotificationProvider{}},
		{name: "missing webhook despite shell credential", providerType: "slack", native: &notificationproviderdomain.NotificationProvider{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := newPushMfaTestProvider()
			shell.provider.ProviderType = providerdomain.ProviderType(tc.providerType)
			shell.provider.ClientSecret = "synthetic-shell-secret"
			shell.config.Config = map[string]any{"metadata": "https://example.invalid/shell-webhook"}
			uow := &pushVerifyUnitOfWork{loginTestUnitOfWork: &loginTestUnitOfWork{}, providers: shell}
			if tc.native != nil {
				tc.native.ID = shell.provider.ID
				tc.native.OrganizationID = testOrgID
				tc.native.ProviderType = tc.providerType
				tc.native.IsEnabled = true
				uow.notificationProviders = &pushNativeProviderRepository{provider: tc.native}
			}
			if _, err := resolvePushProvider(context.Background(), uow, shell.provider.ID, testOrgID); err == nil {
				t.Fatal("resolvePushProvider() fell back to shell credentials")
			}
		})
	}
}

func TestPushMfaPreservesNativeProviderRepositoryFailures(t *testing.T) {
	storageErr := errors.New("synthetic native provider storage failure")
	shell := newPushMfaTestProvider()
	uow := &pushVerifyUnitOfWork{
		loginTestUnitOfWork: &loginTestUnitOfWork{},
		providers:           shell,
		notificationProviders: &pushNativeProviderRepository{
			getErr: storageErr,
		},
	}

	_, err := resolvePushProvider(context.Background(), uow, shell.provider.ID, testOrgID)
	if !errors.Is(err, storageErr) || apperrors.FromError(err).Code != apperrors.CodeInternal {
		t.Fatalf("resolvePushProvider() error = %v, want preserved internal storage failure", err)
	}
}

func TestPushMfaUsesNativeNotificationProviderConfig(t *testing.T) {
	for _, tc := range []struct {
		name         string
		providerType string
		native       notificationproviderdomain.NotificationProvider
		wantKey      string
		wantValue    string
	}{
		{
			name: "webhook", providerType: "slack",
			native:  notificationproviderdomain.NotificationProvider{WebhookURL: "https://example.invalid/native-webhook"},
			wantKey: "webhook_url", wantValue: "https://example.invalid/native-webhook",
		},
		{
			name: "token", providerType: "telegram",
			native:  notificationproviderdomain.NotificationProvider{AccessToken: "native-token"},
			wantKey: "botToken", wantValue: "native-token",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := newPushMfaTestProvider()
			shell.provider.ProviderType = providerdomain.ProviderType(tc.providerType)
			shell.provider.ClientSecret = "legacy-secret"
			native := tc.native
			native.ID = shell.provider.ID
			native.OrganizationID = testOrgID
			native.ProviderType = tc.providerType
			native.IsEnabled = true
			uow := &pushVerifyUnitOfWork{
				loginTestUnitOfWork:   &loginTestUnitOfWork{},
				providers:             shell,
				notificationProviders: &pushNativeProviderRepository{provider: &native},
			}

			config, err := resolvePushProvider(context.Background(), uow, shell.provider.ID, testOrgID)
			if err != nil {
				t.Fatalf("resolvePushProvider() error = %v", err)
			}
			factory := &recordingNotificationFactory{}
			if err := NewDefaultPushNotifier(factory).Send(context.Background(), config.providerType, config, "receiver", "title", "body"); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			if factory.notification == nil || factory.notification.Metadata[tc.wantKey] != tc.wantValue {
				t.Fatalf("notification metadata = %+v, want %s=%s", factory.notification, tc.wantKey, tc.wantValue)
			}
			if tc.name == "webhook" && factory.notification.Recipient != tc.wantValue {
				t.Fatalf("recipient = %q, want native webhook", factory.notification.Recipient)
			}
		})
	}
}

func TestPushMfaRejectsDisabledOrForeignNativeProvider(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*notificationproviderdomain.NotificationProvider)
	}{
		{name: "disabled", mutate: func(p *notificationproviderdomain.NotificationProvider) { p.IsEnabled = false }},
		{name: "foreign", mutate: func(p *notificationproviderdomain.NotificationProvider) { p.OrganizationID = "org-foreign" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shell := newPushMfaTestProvider()
			native := &notificationproviderdomain.NotificationProvider{
				ID: shell.provider.ID, OrganizationID: testOrgID, ProviderType: "pushbullet",
				AccessToken: "synthetic-native-token", IsEnabled: true,
			}
			tc.mutate(native)
			uow := &pushVerifyUnitOfWork{
				loginTestUnitOfWork: &loginTestUnitOfWork{}, providers: shell,
				notificationProviders: &pushNativeProviderRepository{provider: native},
			}
			if _, err := resolvePushProvider(context.Background(), uow, shell.provider.ID, testOrgID); err == nil {
				t.Fatal("resolvePushProvider() accepted invalid native provider")
			}
		})
	}
}
