package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	invitationsdomain "github.com/guliangiam/guliangiam/internal/domain/invitations"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/require"
)

// historyInvitationRepo is a single-row invitations fake. reuseAfterFirstGet
// simulates a concurrent request accepting the same code between the pre-check
// and the in-transaction re-read.
type historyInvitationRepo struct {
	invitationsdomain.Repository

	invitation         *invitationsdomain.Invitation
	reuseAfterFirstGet bool
	gets               int
	updated            *invitationsdomain.Invitation
}

func (r *historyInvitationRepo) GetByCode(_ context.Context, _ string) (*invitationsdomain.Invitation, error) {
	if r.invitation == nil {
		return nil, apperrors.NewNotFound("invitation not found")
	}
	r.gets++
	if r.reuseAfterFirstGet && r.gets > 1 {
		acceptedAt := time.Date(2026, 11, 6, 9, 59, 0, 0, time.UTC)
		r.invitation.Status = invitationsdomain.StatusAccepted
		r.invitation.AcceptedAt = &acceptedAt
	}
	return r.invitation, nil
}

func (r *historyInvitationRepo) Update(_ context.Context, invitation *invitationsdomain.Invitation) error {
	r.updated = invitation
	return nil
}

func assertAppErrorCode(t *testing.T, err error, want apperrors.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %q, got nil", want)
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("error type = %T, want *apperrors.Error", err)
	}
	if appErr.Code != want {
		t.Fatalf("error code = %q, want %q", appErr.Code, want)
	}
}

func newSignupInvitation(mutators ...func(*invitationsdomain.Invitation)) *invitationsdomain.Invitation {
	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	invitation := &invitationsdomain.Invitation{
		ID:             "invitation-1",
		OrganizationID: testOrgID,
		Email:          "invited@example.com",
		Code:           "invite-code",
		Status:         invitationsdomain.StatusPending,
		ExpiresAt:      time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		InvitedBy:      testUserID,
		CreatedAt:      now,
		UpdatedAt:      now,
		Revision:       1,
	}
	for _, fn := range mutators {
		fn(invitation)
	}
	return invitation
}

func TestResetPasswordAcceptsEmailLoginIdentifier(t *testing.T) {
	service, uow := newHistoryStack(0)

	_, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "testuser@example.com",
		VerificationCode: "123456",
		NewPassword:      "Reset!A2026Lp4$Q",
	})
	if err != nil {
		t.Fatalf("reset by email: %v", err)
	}
	if uow.users.user.Credentials.PasswordHash == testPasswordHash {
		t.Fatal("email identifier returned generic success without updating password")
	}
}

// R2-A01: anonymous reset/signup must resolve org/user rows under the system
// tenant scope (mirrors Login, login_flow.go); without it FORCE RLS rejects the
// lookup for every non-built-in tenant.
func TestResetPasswordRunsUnderSystemTenantScope(t *testing.T) {
	service, uow := newHistoryStack(0)

	if _, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		VerificationCode: "123456",
		NewPassword:      "Reset!A2026Lp4$Q",
	}); err != nil {
		t.Fatalf("reset password: %v", err)
	}

	if uow.orgs.lastCtx == nil {
		t.Fatal("organization lookup never ran")
	}
	if scope := tenantctx.TenantScopeFromContext(uow.orgs.lastCtx); scope.Mode != tenantctx.TenantFilterSystem {
		t.Fatalf("tenant scope mode = %q, want %q", scope.Mode, tenantctx.TenantFilterSystem)
	}
}

func TestSignupRunsUnderSystemTenantScope(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil

	if _, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		Email:            "newuser@example.com",
	}); err != nil {
		t.Fatalf("signup: %v", err)
	}

	if uow.orgs.lastCtx == nil {
		t.Fatal("organization lookup never ran")
	}
	if scope := tenantctx.TenantScopeFromContext(uow.orgs.lastCtx); scope.Mode != tenantctx.TenantFilterSystem {
		t.Fatalf("tenant scope mode = %q, want %q", scope.Mode, tenantctx.TenantFilterSystem)
	}
}

// R2-A03: the policy 422 must be independent of user existence — before the
// reorder a weak password returned 422 only for existing users and a generic
// 200 for everyone else, which is a username-enumeration oracle.
func TestResetPasswordPolicyErrorDoesNotRevealUserExistence(t *testing.T) {
	service, _ := newHistoryStack(0)

	// Weak password + nonexistent user → 422 (previously generic 200).
	_, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "ghost",
		VerificationCode: "123456",
		NewPassword:      "short",
	})
	assertAppErrorCode(t, err, apperrors.CodeUnprocessableEntity)

	// Weak password + existing user → the same 422, no distinguishing signal.
	_, _, err = service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		VerificationCode: "123456",
		NewPassword:      "short",
	})
	assertAppErrorCode(t, err, apperrors.CodeUnprocessableEntity)

	// Policy-conforming password + nonexistent user → generic success.
	result, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "ghost",
		VerificationCode: "123456",
		NewPassword:      "Reset!A2026Lp4$Q",
	})
	if err != nil {
		t.Fatalf("strong password for nonexistent user must return the generic result, got %v", err)
	}
	if result == nil || result.Status != verificationPurposeReset {
		t.Fatalf("result = %#v, want generic %q status", result, verificationPurposeReset)
	}
}

func TestResetPasswordUnknownUserAndBadCodeShareGenericResult(t *testing.T) {
	const password = "Reset!A2026Lp4$Q"

	tests := []struct {
		name          string
		username      string
		noContact     bool
		codeMissing   bool
		wantSynthetic bool
	}{
		{name: "unknown user", username: "ghost", codeMissing: true, wantSynthetic: true},
		{name: "existing user wrong code", username: testUsername, codeMissing: true},
		{name: "existing user without contact", username: testUsername, noContact: true, codeMissing: true, wantSynthetic: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service, uow := newHistoryStack(0)
			if tc.noContact {
				uow.users.user.Profile.Email = ""
				uow.users.user.Profile.Phone = ""
			}
			if tc.codeMissing {
				uow.verifications.verification = nil
			}
			delayCalls := 0
			service.ResetResponseDelay = func(_ context.Context, d time.Duration) error {
				delayCalls++
				if d <= 0 {
					t.Fatalf("delay = %v, want positive remaining duration", d)
				}
				return nil
			}

			result, session, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
				OrganizationSlug: testOrgSlug,
				Username:         tc.username,
				VerificationCode: "000000",
				NewPassword:      password,
			})
			if err != nil {
				t.Fatalf("reset returned distinguishable error: %v", err)
			}
			if result == nil || result.Status != verificationPurposeReset || session != "" {
				t.Fatalf("result=%#v session=%q, want generic reset and no session", result, session)
			}
			if delayCalls != 1 {
				t.Fatalf("delay calls = %d, want 1", delayCalls)
			}
			if uow.users.updated != nil || len(uow.users.history) != 0 || uow.sessions.revocations != 0 {
				t.Fatal("failed reset mutated credentials, history or sessions")
			}
			if tc.wantSynthetic && !strings.HasPrefix(uow.verifications.recipient, resetDummyRecipientPrefix) {
				t.Fatalf("recipient = %q, want synthetic namespace", uow.verifications.recipient)
			}
			if !tc.wantSynthetic && uow.verifications.recipient != "testuser@example.com" {
				t.Fatalf("recipient = %q, want real contact %q", uow.verifications.recipient, "testuser@example.com")
			}
		})
	}
}

func TestResetPasswordUnknownAndWrongCodeBothObserveMinimumDelay(t *testing.T) {
	const password = "Reset!A2026Lp4$Q"
	observations := make([]time.Duration, 0, 2)
	results := make([]*ResetPasswordResult, 0, 2)
	for _, username := range []string{"ghost", testUsername} {
		service, uow := newHistoryStack(0)
		uow.verifications.verification = nil
		// Use the production timer rather than the unit-test no-op.
		service.ResetResponseDelay = nil
		started := time.Now()
		result, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
			OrganizationSlug: testOrgSlug,
			Username:         username,
			VerificationCode: "000000",
			NewPassword:      password,
		})
		require.NoError(t, err)
		observations = append(observations, time.Since(started))
		results = append(results, result)
	}
	for i, elapsed := range observations {
		if elapsed < defaultResetResponseDelay {
			t.Fatalf("case %d elapsed = %v, want >= %v", i, elapsed, defaultResetResponseDelay)
		}
	}
	if results[0].Status != results[1].Status {
		t.Fatalf("statuses differ: %q vs %q", results[0].Status, results[1].Status)
	}
}

func TestResetPasswordExhaustedVerificationBudgetRemains429(t *testing.T) {
	service, _ := newHistoryStack(0)
	limiter := &stubAttemptLimiter{allowed: false}
	useStubLimiter(t, limiter)

	_, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		VerificationCode: "000000",
		NewPassword:      "Reset!A2026Lp4$Q",
	})
	assertAppErrorCode(t, err, apperrors.CodeTooManyRequests)
}

func TestResetPasswordOrganizationLookupFailureIsNotGenericSuccess(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.orgs.lookupErr = errors.New("database connection unavailable")

	result, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		VerificationCode: "000000",
		NewPassword:      "Reset!A2026Lp4$Q",
	})
	if err == nil || err.Error() != "database connection unavailable" {
		t.Fatalf("organization lookup error = %v, want propagated failure", err)
	}
	if result != nil {
		t.Fatalf("result = %#v, want nil on infrastructure failure", result)
	}
}

func TestResetPasswordDoesNotConvertInfrastructureFailureToGenericSuccess(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.verifications.verification = nil
	uow.verifications.lookupErr = errors.New("verification digest pepper unavailable")

	_, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		VerificationCode: "000000",
		NewPassword:      "Reset!A2026Lp4$Q",
	})
	if err == nil || err.Error() != "verification digest pepper unavailable" {
		t.Fatalf("infrastructure error = %v, want propagated lookup failure", err)
	}
}

func TestResetPasswordDirectCodeLookupFailureIsNotMaskedByFallbackNotFound(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.verifications.verification = nil
	uow.verifications.codeLookupErr = errors.New("direct verification query unavailable")
	// lookupErr stays nil: the legacy fallback would return NotFound and could
	// otherwise hide the first query's infrastructure failure.

	result, _, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		VerificationCode: "000000",
		NewPassword:      "Reset!A2026Lp4$Q",
	})
	require.EqualError(t, err, "direct verification query unavailable")
	require.Nil(t, result)
}

func TestResetPasswordResponseTimerHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service, _ := newHistoryStack(0)
	service.ResetResponseDelay = waitResetResponseDelay

	timer := service.startResetResponseTimer(context.Background())
	timer.ctx = ctx
	if err := timer.finish(); !errors.Is(err, context.Canceled) {
		t.Fatalf("finish() error = %v, want context.Canceled", err)
	}
}

// R2-B03: a consumed or expired invitation must surface the dedicated codes
// registered in errors.yaml instead of a generic invalid_argument.
func TestSignupInvitationAlreadyUsed(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil
	uow.invitations.invitation = newSignupInvitation(func(invitation *invitationsdomain.Invitation) {
		invitation.Status = invitationsdomain.StatusAccepted
		acceptedAt := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
		invitation.AcceptedAt = &acceptedAt
	})

	_, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		InvitationCode:   "invite-code",
	})
	assertAppErrorCode(t, err, apperrors.CodeInvitationUsed)
}

func TestSignupInvitationExpired(t *testing.T) {
	cases := []struct {
		name    string
		mutator func(*invitationsdomain.Invitation)
	}{
		{"status expired", func(invitation *invitationsdomain.Invitation) {
			invitation.Status = invitationsdomain.StatusExpired
		}},
		{"pending past expiresAt", func(invitation *invitationsdomain.Invitation) {
			invitation.ExpiresAt = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, uow := newHistoryStack(0)
			uow.users.user = nil
			uow.invitations.invitation = newSignupInvitation(tc.mutator)

			_, err := service.Signup(context.Background(), SignupCommand{
				OrganizationSlug: testOrgSlug,
				Username:         "newuser",
				Password:         "Signup!A2026Lp4$",
				InvitationCode:   "invite-code",
			})
			assertAppErrorCode(t, err, apperrors.CodeInvitationExpired)
		})
	}
}

// R2-B08: an email-targeted invitation binds the signup email — a different
// email is rejected so the binding cannot be bypassed.
func TestSignupInvitationEmailMismatchRejected(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil
	uow.invitations.invitation = newSignupInvitation()

	_, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		Email:            "someone-else@example.com",
		InvitationCode:   "invite-code",
	})
	assertAppErrorCode(t, err, apperrors.CodeUnprocessableEntity)
	if uow.users.user != nil {
		t.Fatal("user was created despite the email mismatch")
	}
}

type signupRoleProjectionManager struct{}

func (signupRoleProjectionManager) SyncUserRoles(context.Context, string, string, string, []string) error {
	return nil
}

func enableSignupRoleProjection(service *Service, invitation *invitationsdomain.Invitation) {
	service.UserRolePolicies = signupRoleProjectionManager{}
	invitation.RoleIDs = []string{"role-invited"}
}

func requireSignupProjectionEvent(t *testing.T, uow *historyUoW) {
	t.Helper()
	for _, event := range uow.outbox.events {
		if event.AggregateType != "user_role_projection" {
			continue
		}
		if event.EventType != "user.role_bindings.projection_requested" {
			t.Fatalf("event type = %q", event.EventType)
		}
		var payload struct {
			UserID string `json:"userId"`
		}
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			t.Fatalf("decode projection: %v", err)
		}
		if payload.UserID != "generated-id" {
			t.Fatalf("payload user id = %q", payload.UserID)
		}
		return
	}
	t.Fatal("missing user role projection outbox event")
}

func TestSignupInvitationRolesEnqueueDurableProjection(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil
	invitation := newSignupInvitation()
	enableSignupRoleProjection(service, invitation)
	uow.invitations.invitation = invitation

	if _, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		InvitationCode:   "invite-code",
	}); err != nil {
		t.Fatalf("signup: %v", err)
	}
	if len(uow.users.roleBindings) != 1 || uow.users.roleBindings[0].RoleID != "role-invited" {
		t.Fatalf("role bindings = %+v", uow.users.roleBindings)
	}
	requireSignupProjectionEvent(t, uow)
}

func TestSignupInvitationRoleBindingFailureDoesNotAcceptCode(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil
	invitation := newSignupInvitation()
	enableSignupRoleProjection(service, invitation)
	uow.invitations.invitation = invitation
	uow.users.replaceRolesErr = errors.New("binding write failed")

	_, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		InvitationCode:   "invite-code",
	})
	if err == nil {
		t.Fatal("expected signup to fail when invitation roles cannot be persisted")
	}
	if uow.invitations.updated != nil {
		t.Fatal("invitation was accepted despite role-binding failure")
	}
}

func TestSignupInvitationGroupBindingFailureDoesNotAcceptCode(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil
	invitation := newSignupInvitation()
	invitation.GroupIDs = []string{"group-invited"}
	uow.invitations.invitation = invitation
	uow.users.replaceGroupsErr = errors.New("group binding write failed")

	_, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		InvitationCode:   "invite-code",
	})
	require.Error(t, err)
	require.Nil(t, uow.invitations.updated, "invitation must remain acceptable for retry")
}

func TestSignupInvitationEmailInherited(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil
	uow.invitations.invitation = newSignupInvitation()

	if _, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		InvitationCode:   "invite-code",
	}); err != nil {
		t.Fatalf("signup: %v", err)
	}

	if uow.users.user == nil {
		t.Fatal("user was not created")
	}
	if got := uow.users.user.Profile.Email; got != "invited@example.com" {
		t.Fatalf("profile email = %q, want the invitation email %q", got, "invited@example.com")
	}
	if uow.invitations.updated == nil {
		t.Fatal("invitation was not marked accepted")
	}
	if uow.invitations.updated.Status != invitationsdomain.StatusAccepted {
		t.Fatalf("invitation status = %q, want %q", uow.invitations.updated.Status, invitationsdomain.StatusAccepted)
	}
}

// Concurrent one-code-many-uses: the pre-check passed but the in-transaction
// re-read sees the code already accepted → the signup must fail with
// invitation_used so the whole transaction rolls back.
func TestSignupInvitationConcurrentReuseRejected(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.users.user = nil
	uow.invitations.invitation = newSignupInvitation()
	uow.invitations.reuseAfterFirstGet = true

	_, err := service.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		InvitationCode:   "invite-code",
	})
	assertAppErrorCode(t, err, apperrors.CodeInvitationUsed)
}
