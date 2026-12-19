package users

import (
	"context"
	"testing"
	"time"

	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeStepUpChallengeRepo mirrors the production conditional-delete semantics:
// Consume succeeds at most once for the current approved revision and removes
// the row; a replay therefore fails at GetByID/Consume.
type fakeStepUpChallengeRepo struct {
	mfachallengedomain.Repository
	current    *mfachallengedomain.Challenge
	getErr     error
	consumeErr error
	consumed   int
}

func (r *fakeStepUpChallengeRepo) GetByID(_ context.Context, id string) (*mfachallengedomain.Challenge, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	if r.current == nil || r.current.ID != id {
		return nil, apperrors.NewNotFound("challenge not found")
	}
	return r.current, nil
}

func (r *fakeStepUpChallengeRepo) Consume(_ context.Context, challenge *mfachallengedomain.Challenge) error {
	if r.consumeErr != nil {
		return r.consumeErr
	}
	if r.current == nil || challenge == nil ||
		r.current.ID != challenge.ID ||
		r.current.Revision != challenge.Revision ||
		r.current.State != mfachallengedomain.StateApproved ||
		challenge.State != mfachallengedomain.StateApproved {
		return apperrors.NewConflict("step-up challenge cannot be consumed")
	}
	r.consumed++
	r.current = nil
	return nil
}

func approvedMfaReplaceChallenge(actorOrg, actorUser, sessionID, targetUser string, now time.Time) *mfachallengedomain.Challenge {
	return &mfachallengedomain.Challenge{
		ID:             "challenge-step-up",
		OrganizationID: actorOrg,
		UserID:         actorUser,
		State:          mfachallengedomain.StateApproved,
		MethodType:     mfachallengedomain.StepUpMethodType,
		Revision:       3,
		ExpiresAt:      now.Add(5 * time.Minute),
		Metadata: map[string]any{
			mfachallengedomain.StepUpMetadataSessionID:      sessionID,
			mfachallengedomain.StepUpMetadataOperationScope:  mfachallengedomain.MfaReplaceMethodsOperationScope(targetUser),
		},
	}
}

func mfaReplaceStepUpProof(actorOrg, actorUser, sessionID, challengeID string) ReplaceUserMfaMethodsStepUp {
	return ReplaceUserMfaMethodsStepUp{
		ActorOrganizationID: actorOrg,
		ActorUserID:         actorUser,
		SessionID:           sessionID,
		ChallengeID:         challengeID,
	}
}

func setMfaChallengeRepo(t *testing.T, svc *Service, repo mfachallengedomain.Repository) {
	t.Helper()
	switch uow := svc.UOW.(type) {
	case *svcTestUnitOfWork:
		uow.mfaChallenges = repo
	case *testUnitOfWork:
		uow.mfaChallenges = repo
	default:
		t.Fatalf("unsupported UOW fixture %T", svc.UOW)
	}
}

func TestVerifyMfaReplaceStepUp_ValidProofConsumesOnce(t *testing.T) {
	now := time.Now().UTC()
	challenge := approvedMfaReplaceChallenge("org-1", "actor-1", "session-1", "user-1", now)
	repo := &fakeStepUpChallengeRepo{current: challenge}
	uow := &svcTestUnitOfWork{mfaChallenges: repo}

	proof := mfaReplaceStepUpProof("org-1", "actor-1", "session-1", challenge.ID)
	require.NoError(t, verifyMfaReplaceStepUp(context.Background(), uow, "org-1", "user-1", proof, now))
	assert.Equal(t, 1, repo.consumed)
	assert.Nil(t, repo.current)

	// Replaying the same proof is rejected (one-time use).
	err := verifyMfaReplaceStepUp(context.Background(), uow, "org-1", "user-1", proof, now)
	require.Error(t, err)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeUnauthorized, appErr.Code)
	assert.Equal(t, "step_up_invalid", appErr.Meta["reason"])
	assert.Equal(t, 1, repo.consumed, "replay must not consume again")
}

func TestVerifyMfaReplaceStepUp_RejectsMissingAndTamperedProofs(t *testing.T) {
	now := time.Now().UTC()

	cases := []struct {
		name      string
		mutate    func(c *mfachallengedomain.Challenge, proof *ReplaceUserMfaMethodsStepUp)
		assertErr func(t *testing.T, err error)
	}{
		{
			name: "missing challenge id",
			mutate: func(_ *mfachallengedomain.Challenge, proof *ReplaceUserMfaMethodsStepUp) {
				proof.ChallengeID = ""
			},
			assertErr: func(t *testing.T, err error) {
				var appErr *apperrors.Error
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, apperrors.CodeUnauthorized, appErr.Code)
				assert.Equal(t, "step_up_required", appErr.Meta["reason"])
				assert.Equal(t, mfachallengedomain.MfaReplaceMethodsOperationScope("user-1"), appErr.Meta["operationScope"])
			},
		},
		{
			name: "wrong actor organization",
			mutate: func(c *mfachallengedomain.Challenge, _ *ReplaceUserMfaMethodsStepUp) {
				c.OrganizationID = "org-other"
			},
			assertErr: assertStepUpInvalid,
		},
		{
			name: "wrong actor user",
			mutate: func(c *mfachallengedomain.Challenge, _ *ReplaceUserMfaMethodsStepUp) {
				c.UserID = "actor-other"
			},
			assertErr: assertStepUpInvalid,
		},
		{
			name: "wrong session",
			mutate: func(c *mfachallengedomain.Challenge, _ *ReplaceUserMfaMethodsStepUp) {
				c.Metadata[mfachallengedomain.StepUpMetadataSessionID] = "session-other"
			},
			assertErr: assertStepUpInvalid,
		},
		{
			name: "scope bound to another target user",
			mutate: func(c *mfachallengedomain.Challenge, _ *ReplaceUserMfaMethodsStepUp) {
				c.Metadata[mfachallengedomain.StepUpMetadataOperationScope] = mfachallengedomain.MfaReplaceMethodsOperationScope("user-other")
			},
			assertErr: assertStepUpInvalid,
		},
		{
			name: "expired challenge",
			mutate: func(c *mfachallengedomain.Challenge, _ *ReplaceUserMfaMethodsStepUp) {
				c.ExpiresAt = now.Add(-time.Minute)
			},
			assertErr: assertStepUpInvalid,
		},
		{
			name: "not approved",
			mutate: func(c *mfachallengedomain.Challenge, _ *ReplaceUserMfaMethodsStepUp) {
				c.State = mfachallengedomain.StatePending
			},
			assertErr: assertStepUpInvalid,
		},
		{
			name: "wrong method type",
			mutate: func(c *mfachallengedomain.Challenge, _ *ReplaceUserMfaMethodsStepUp) {
				c.MethodType = "totp"
			},
			assertErr: assertStepUpInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			challenge := approvedMfaReplaceChallenge("org-1", "actor-1", "session-1", "user-1", now)
			proof := mfaReplaceStepUpProof("org-1", "actor-1", "session-1", challenge.ID)
			tc.mutate(challenge, &proof)
			repo := &fakeStepUpChallengeRepo{current: challenge}
			uow := &svcTestUnitOfWork{mfaChallenges: repo}

			err := verifyMfaReplaceStepUp(context.Background(), uow, "org-1", "user-1", proof, now)
			require.Error(t, err)
			tc.assertErr(t, err)
			assert.Zero(t, repo.consumed, "rejected proof must not be consumed")
		})
	}
}

func TestVerifyMfaReplaceStepUp_ConsumeCASFailurePropagates(t *testing.T) {
	now := time.Now().UTC()
	challenge := approvedMfaReplaceChallenge("org-1", "actor-1", "session-1", "user-1", now)
	consumeErr := apperrors.NewConflict("challenge was concurrently consumed")
	repo := &fakeStepUpChallengeRepo{current: challenge, consumeErr: consumeErr}
	uow := &svcTestUnitOfWork{mfaChallenges: repo}
	proof := mfaReplaceStepUpProof("org-1", "actor-1", "session-1", challenge.ID)

	err := verifyMfaReplaceStepUp(context.Background(), uow, "org-1", "user-1", proof, now)
	require.ErrorIs(t, err, consumeErr)
}

func assertStepUpInvalid(t *testing.T, err error) {
	t.Helper()
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeUnauthorized, appErr.Code)
	assert.Equal(t, "step_up_invalid", appErr.Meta["reason"])
}

func TestMfaRequiresStepUp(t *testing.T) {
	verifiedEnabled := func(id, mtype string) userdomain.UserMfaMethod {
		return userdomain.UserMfaMethod{ID: id, UserID: "user-1", MethodType: mtype, Enabled: true, Verified: true}
	}

	cases := []struct {
		name         string
		existing     []userdomain.UserMfaMethod
		after        []userdomain.UserMfaMethod
		removedTypes []string
		want         bool
	}{
		{
			name:         "removal reported by removed types",
			existing:     []userdomain.UserMfaMethod{verifiedEnabled("m1", "totp")},
			after:        nil,
			removedTypes: []string{"totp"},
			want:         true,
		},
		{
			name:     "disabling a verified enabled factor",
			existing: []userdomain.UserMfaMethod{verifiedEnabled("m1", "totp")},
			after:    []userdomain.UserMfaMethod{{ID: "m1", UserID: "user-1", MethodType: "totp", Enabled: false, Verified: true}},
			want:     true,
		},
		{
			name:     "unchanged enabled factor is not destructive",
			existing: []userdomain.UserMfaMethod{verifiedEnabled("m1", "totp")},
			after:    []userdomain.UserMfaMethod{verifiedEnabled("m1", "totp")},
			want:     false,
		},
		{
			name:     "disabling an already disabled factor is not a weakening transition",
			existing: []userdomain.UserMfaMethod{{ID: "m1", UserID: "user-1", MethodType: "totp", Enabled: false, Verified: true}},
			after:    []userdomain.UserMfaMethod{{ID: "m1", UserID: "user-1", MethodType: "totp", Enabled: false, Verified: true}},
			want:     false,
		},
		{
			name:     "enrolling a new unverified factor is not destructive",
			existing: nil,
			after:    []userdomain.UserMfaMethod{{ID: "m-new", UserID: "user-1", MethodType: "totp", Enabled: false, Verified: false}},
			want:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			existing := &userdomain.User{ID: "user-1", MfaMethods: tc.existing}
			assert.Equal(t, tc.want, mfaRequiresStepUp(existing, tc.after, tc.removedTypes))
		})
	}
}
