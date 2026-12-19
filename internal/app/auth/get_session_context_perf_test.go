package auth

import (
	"context"
	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// perfSessionRepo records whether the authoritative session read was used and
// how many activity touches happened.
type perfSessionRepo struct {
	sessiondomain.Repository
	session          *sessiondomain.Session
	getByIDCalls     int
	getByHashCalls   int
	getActivityCalls int
	touchCalls       int
}

func (r *perfSessionRepo) GetActivity(_ context.Context, id string) (*sessiondomain.Session, error) {
	r.getActivityCalls++
	if r.session != nil && r.session.ID == id {
		return r.session, nil
	}
	return nil, apperrors.NewNotFound("session not found")
}

func (r *perfSessionRepo) GetByID(_ context.Context, id string) (*sessiondomain.Session, error) {
	r.getByIDCalls++
	if r.session != nil && r.session.ID == id {
		return r.session, nil
	}
	return nil, apperrors.NewNotFound("session not found")
}

func (r *perfSessionRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*sessiondomain.Session, error) {
	r.getByHashCalls++
	if r.session != nil && r.session.TokenHash == tokenHash {
		return r.session, nil
	}
	return r.GetByID(ctx, tokenHash)
}

func (r *perfSessionRepo) Touch(_ context.Context, _ string, _ time.Time) error {
	r.touchCalls++
	return nil
}

// perfPolicyRepo implements the narrow SessionPolicyReader.
type perfPolicyRepo struct {
	orgdomain.Repository
	policy map[string]any
	calls  int
}

func (r *perfPolicyRepo) GetSessionPolicy(_ context.Context, _ string) (map[string]any, error) {
	r.calls++
	return r.policy, nil
}

// perfUOW is a UnitOfWork double that exposes the optional session-cache
// capability and counts transactions. The embedded nil interface supplies all
// repository accessors the read path does not use.
type perfUOW struct {
	audituow.AuditUOW
	sessions sessiondomain.Repository
	orgs     orgdomain.Repository
	users    userdomain.Repository
	cached   *sessiondomain.Session
	txCount  int
}

func (u *perfUOW) Sessions() sessiondomain.Repository  { return u.sessions }
func (u *perfUOW) Organizations() orgdomain.Repository { return u.orgs }
func (u *perfUOW) Users() userdomain.Repository {
	if u.users != nil {
		return u.users
	}
	return &loginTestUserRepository{users: map[string]*userdomain.User{
		"user-perf-1": {ID: "user-perf-1", OrganizationID: "org-perf-1", Status: "active"},
	}}
}
func (u *perfUOW) Records() recordsdomain.Repository { return u.RecordsOrNoop(nil) }
func (u *perfUOW) CachedSession(_ context.Context, id string) (*sessiondomain.Session, bool) {
	if u.cached != nil && (u.cached.ID == id || u.cached.TokenHash == id) {
		return u.cached, true
	}
	return nil, false
}

func (u *perfUOW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	u.txCount++
	return fn(ctx, u)
}

func perfActiveSession(now time.Time) *sessiondomain.Session {
	return &sessiondomain.Session{
		ID:               "sess-perf-1",
		TokenHash:        HashSessionCredential("cred-perf-1"),
		UserID:           "user-perf-1",
		OrganizationID:   "org-perf-1",
		OrganizationSlug: "perf",
		SessionState:     sessiondomain.StateActive,
		ExpiresAt:        now.Add(time.Hour),
		LastSeenAt:       now,
		CreatedAt:        now,
	}
}

// TestResolveSessionContext_CacheHitUsesSinglePolicyReadTx pins the PERF-01
// win: a warm cache resolves the session with exactly one narrow, RLS-scoped
// policy-read transaction (organizations is FORCE RLS, so the read must run
// inside a transaction to get the tenant GUC) and never touches the sessions
// table.
func TestResolveSessionContext_CacheHitUsesSinglePolicyReadTx(t *testing.T) {
	now := time.Now().UTC()
	session := perfActiveSession(now)
	sessionRepo := &perfSessionRepo{session: session}
	policyRepo := &perfPolicyRepo{policy: map[string]any{"idleTimeoutMinutes": 30}}
	uow := &perfUOW{sessions: sessionRepo, orgs: policyRepo, cached: session}

	svc := &Service{UOW: uow, Clock: fakeClock{fixedTime: now}}
	identity, err := svc.ResolveSessionContextForClient(context.Background(), "cred-perf-1", "", "")
	require.NoError(t, err)

	assert.Equal(t, 1, uow.txCount, "warm cache opens exactly one RLS-scoped policy+liveness transaction")
	assert.Equal(t, 1, policyRepo.calls, "exactly one narrow policy read")
	assert.Equal(t, 1, sessionRepo.getActivityCalls, "cache hit validates authoritative liveness by primary key")
	assert.Equal(t, 0, sessionRepo.getByIDCalls, "full joined session row must not be read")
	assert.Equal(t, "sess-perf-1", identity.ID)
}

// TestResolveSessionContext_CacheHitRejectsRevokedDatabaseState reproduces the
// stale Redis projection window: cache says active, DB says revoked. The narrow
// activity read must win, and the shared cached object must not be mutated.
func TestResolveSessionContext_CacheHitRejectsRevokedDatabaseState(t *testing.T) {
	now := time.Now().UTC()
	cached := perfActiveSession(now)
	authoritative := perfActiveSession(now)
	revokedAt := now.Add(-time.Minute)
	authoritative.SessionState = sessiondomain.StateRevoked
	authoritative.RevokedAt = &revokedAt
	sessionRepo := &perfSessionRepo{session: authoritative}
	policyRepo := &perfPolicyRepo{policy: map[string]any{}}
	uow := &perfUOW{sessions: sessionRepo, orgs: policyRepo, cached: cached}

	svc := &Service{UOW: uow, Clock: fakeClock{fixedTime: now}}
	identity, err := svc.ResolveSessionContextForClient(context.Background(), "cred-perf-1", "", "")
	require.Error(t, err)
	assert.Nil(t, identity)
	assert.Equal(t, sessiondomain.StateActive, cached.SessionState, "cache projection must remain untouched")
	assert.Nil(t, cached.RevokedAt)
	assert.Equal(t, 1, sessionRepo.getActivityCalls)
}

// TestResolveSessionContext_CacheMissFallsBackToTransaction pins the fallback:
// without a cached row the authoritative transactional read still runs.
func TestResolveSessionContext_CacheMissFallsBackToTransaction(t *testing.T) {
	now := time.Now().UTC()
	session := perfActiveSession(now)
	sessionRepo := &perfSessionRepo{session: session}
	policyRepo := &perfPolicyRepo{policy: map[string]any{}}
	uow := &perfUOW{sessions: sessionRepo, orgs: policyRepo}

	svc := &Service{UOW: uow, Clock: fakeClock{fixedTime: now}}
	identity, err := svc.ResolveSessionContextForClient(context.Background(), "cred-perf-1", "", "")
	require.NoError(t, err)

	assert.Equal(t, 1, uow.txCount, "cache miss must keep the transactional read")
	assert.Equal(t, 1, sessionRepo.getByHashCalls)
	assert.Equal(t, 0, sessionRepo.getByIDCalls)
	assert.Equal(t, 1, policyRepo.calls)
	assert.Equal(t, "sess-perf-1", identity.ID)
}

// TestResolveSessionContext_ActivityTouchUsesItsOwnTransaction pins the write
// decoupling: when the throttled window has elapsed, last_seen is written in a
// dedicated transaction instead of turning the authentication read into a
// write transaction.
func TestResolveSessionContext_ActivityTouchUsesItsOwnTransaction(t *testing.T) {
	now := time.Now().UTC()
	session := perfActiveSession(now)
	session.LastSeenAt = now.Add(-10 * time.Minute) // beyond the 5-minute window
	sessionRepo := &perfSessionRepo{session: session}
	policyRepo := &perfPolicyRepo{policy: map[string]any{"idleTimeoutMinutes": 30}}
	uow := &perfUOW{sessions: sessionRepo, orgs: policyRepo, cached: session}

	svc := &Service{UOW: uow, Clock: fakeClock{fixedTime: now}}
	_, err := svc.ResolveSessionContextForClient(context.Background(), "cred-perf-1", "", "")
	require.NoError(t, err)

	assert.Equal(t, 2, uow.txCount, "policy-read transaction plus the dedicated touch transaction")
	assert.Equal(t, 1, sessionRepo.touchCalls)
	assert.Equal(t, 0, sessionRepo.getByIDCalls, "session row still comes from cache")
}

func TestMergeAuthoritativeActivity_OverlaysPrivilegeState(t *testing.T) {
	tests := []struct {
		name           string
		cached         sessiondomain.Session
		authoritative  sessiondomain.Session
		wantPrivileged bool
		wantLifecycle  string
		wantTicket     string
	}{
		{
			name:           "new elevation becomes visible",
			cached:         sessiondomain.Session{IsPrivileged: false},
			authoritative:  sessiondomain.Session{IsPrivileged: true, LifecycleID: "lc-1", TicketID: "ticket-1"},
			wantPrivileged: true, wantLifecycle: "lc-1", wantTicket: "ticket-1",
		},
		{
			name:           "revoked elevation is cleared",
			cached:         sessiondomain.Session{IsPrivileged: true, LifecycleID: "lc-1", TicketID: "ticket-1"},
			authoritative:  sessiondomain.Session{IsPrivileged: false, LifecycleID: "", TicketID: ""},
			wantPrivileged: false, wantLifecycle: "", wantTicket: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cached := tt.cached
			mergeAuthoritativeActivity(&cached, &tt.authoritative)
			assert.Equal(t, tt.wantPrivileged, cached.IsPrivileged)
			assert.Equal(t, tt.wantLifecycle, cached.LifecycleID)
			assert.Equal(t, tt.wantTicket, cached.TicketID)
		})
	}
}
