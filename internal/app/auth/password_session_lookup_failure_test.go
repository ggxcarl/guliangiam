package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestChangePasswordPreviousSessionLookupFailureAborts(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.sessions.getByIDErr = errors.New("session store unavailable")
	originalHash := uow.users.user.Credentials.PasswordHash

	_, _, err := service.ChangePassword(context.Background(), ChangePasswordCommand{
		OrganizationSlug:  testOrgSlug,
		Username:          testUsername,
		OldPassword:       testPassword,
		NewPassword:       "Xq7!mK2#vR9zLp4$",
		PreviousSessionID: "previous-session",
	})
	require.Error(t, err)
	assert.Equal(t, originalHash, uow.users.user.Credentials.PasswordHash,
		"password write occurs after the session read and must not run")
	assert.Zero(t, uow.sessions.revocations)
	assert.Zero(t, uow.records.created)
	assert.Zero(t, uow.outbox.enqueued)
}

func TestResetPasswordPreviousSessionLookupFailureAborts(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.sessions.getByIDErr = errors.New("session store unavailable")
	originalHash := uow.users.user.Credentials.PasswordHash

	_, sessionCredential, err := service.ResetPassword(context.Background(), ResetPasswordCommand{
		OrganizationSlug:  testOrgSlug,
		Username:          testUsername,
		VerificationCode:  "123456",
		NewPassword:       "Reset!A2026Lp4$Q",
		PreviousSessionID: "previous-session",
	})
	require.Error(t, err)
	assert.Empty(t, sessionCredential)
	assert.Equal(t, originalHash, uow.users.user.Credentials.PasswordHash,
		"credential update must roll back when rotation evidence cannot be read")
	assert.Zero(t, uow.records.created)
	assert.Zero(t, uow.outbox.enqueued)
}

func TestPasswordSessionLookupNotFoundRemainsCompatible(t *testing.T) {
	service, uow := newHistoryStack(0)
	uow.sessions.getByIDErr = apperrors.NewUnauthorized("session is no longer active")

	_, _, err := service.ChangePassword(context.Background(), ChangePasswordCommand{
		OrganizationSlug:  testOrgSlug,
		Username:          testUsername,
		OldPassword:       testPassword,
		NewPassword:       "Xq7!mK2#vR9zLp4$",
		PreviousSessionID: "stale-session",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, uow.sessions.revocations)
}
