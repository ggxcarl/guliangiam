package users

import (
	"context"
	"testing"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mfaCodeStage is one observation of the setup ceremony reaching the
// verification-code seam: which step ran and with what arguments.
type mfaCodeStage struct {
	stage          string // "verify" (验证) or "consume" (启用)
	organizationID string
	userID         string
	channel        string
	recipient      string
}

// fakeMfaCodeStore stands in for the verifications table the way the SQL guards
// behave: only a pending row is visible and consumption retires it. The matcher's
// own semantics are pinned in internal/app/verifications/mfa_code_test.go.
type fakeMfaCodeStore struct {
	stages   []mfaCodeStage
	issued   map[string]string // channel|recipient -> code
	consumed map[string]bool
	expired  map[string]bool
}

func newFakeMfaCodeStore() *fakeMfaCodeStore {
	return &fakeMfaCodeStore{
		issued:   map[string]string{},
		consumed: map[string]bool{},
		expired:  map[string]bool{},
	}
}

func (f *fakeMfaCodeStore) issue(channel, recipient, code string) {
	f.issued[channel+"|"+recipient] = code
}

func (f *fakeMfaCodeStore) expire(channel, recipient string) {
	f.expired[channel+"|"+recipient] = true
}

func (f *fakeMfaCodeStore) match(stage, organizationID, userID, channel, recipient, code string, consume bool) error {
	key := channel + "|" + recipient
	f.stages = append(f.stages, mfaCodeStage{stage: stage, organizationID: organizationID, userID: userID, channel: channel, recipient: recipient})
	if userID != "user-1" {
		return apperrors.NewInvalidArgument("verification code is invalid or expired")
	}
	if stored, ok := f.issued[key]; !ok || f.consumed[key] || f.expired[key] || stored != code {
		return apperrors.NewInvalidArgument("verification code is invalid or expired")
	}
	if consume {
		f.consumed[key] = true
	}
	return nil
}

func (f *fakeMfaCodeStore) wire(t *testing.T) {
	t.Helper()
	originalVerify, originalConsume := mfaCodeVerify, mfaCodeConsume
	t.Cleanup(func() {
		mfaCodeVerify, mfaCodeConsume = originalVerify, originalConsume
	})
	WireMfaCodeVerification(
		func(_ context.Context, organizationID, channel, recipient, code, userID string) error {
			return f.match("verify", organizationID, userID, channel, recipient, code, false)
		},
		func(_ context.Context, organizationID, channel, recipient, code, userID string) error {
			return f.match("consume", organizationID, userID, channel, recipient, code, true)
		},
	)
}

// wireAcceptAllMfaCodes stubs the code seam so a ceremony test can reach the
// state changes without a pending verification row.
func wireAcceptAllMfaCodes(t *testing.T) {
	t.Helper()
	originalVerify, originalConsume := mfaCodeVerify, mfaCodeConsume
	t.Cleanup(func() {
		mfaCodeVerify, mfaCodeConsume = originalVerify, originalConsume
	})
	WireMfaCodeVerification(
		func(context.Context, string, string, string, string, string) error { return nil },
		func(context.Context, string, string, string, string, string) error { return nil },
	)
}

func mfaSetupServiceFor(user *userdomain.User) *Service {
	return &Service{
		Clock: svcFakeClock{fixedTime: timeNow()},
		UUID:  svcFakeUUID{fixedID: "method-id-1"},
		UOW: &svcTestUnitOfWork{
			users: &svcMockUserRepo{
				getByIDFn: func(_ context.Context, _ string) (*userdomain.User, error) {
					return user, nil
				},
				updateFn:        func(_ context.Context, _ *userdomain.User) error { return nil },
				updateProfileFn: func(_ context.Context, _ *userdomain.UserProfile) error { return nil },
				replaceMfaMethodsFn: func(_ context.Context, _ string, _ []userdomain.UserMfaMethod) error {
					return nil
				},
			},
		},
	}
}

func mfaEmailUser() *userdomain.User {
	return &userdomain.User{
		ID: "user-1", OrganizationID: "org-1", Username: "alice",
		Profile: userdomain.UserProfile{Email: "alice@example.com", EmailVerified: true},
	}
}

func mfaSmsUser() *userdomain.User {
	return &userdomain.User{
		ID: "user-1", OrganizationID: "org-1", Username: "alice",
		Profile: userdomain.UserProfile{Phone: "+8613800000000", PhoneVerified: true, CountryCode: "86"},
	}
}

// The setup ceremony is 发送 → 验证 → 启用. Verifying must not retire the code: the
// terminal enable step is the one that consumes it, otherwise a correctly
// received code can never finish the ceremony.
func TestUserMfaSetup_EmailCode_VerifyDoesNotConsumeAndEnableDoes(t *testing.T) {
	store := newFakeMfaCodeStore()
	store.issue("email", "alice@example.com", "123456")
	store.wire(t)
	svc := mfaSetupServiceFor(mfaEmailUser())

	require.NoError(t, svc.VerifyUserMfaSetup(ctx(), VerifyUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "email",
		Dest: "alice@example.com", Passcode: "123456",
	}))

	_, err := svc.EnableUserMfaSetup(ctx(), EnableUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "email",
		Dest: "alice@example.com", Passcode: "123456", RecoveryCodes: []string{"recovery1"},
	})
	require.NoError(t, err, "enable must accept the code the verify step just proved")

	_, err = svc.EnableUserMfaSetup(ctx(), EnableUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "email",
		Dest: "alice@example.com", Passcode: "123456", RecoveryCodes: []string{"recovery1"},
	})
	assert.Error(t, err, "a consumed code must never verify again")
}

// The stored channel is "phone" even though the factor is "sms", and the digest is
// derived from the E.164 recipient; forwarding either spelling unchanged would
// never match the issued row.
func TestUserMfaSetup_SmsCode_UsesPhoneChannelAndE164Recipient(t *testing.T) {
	store := newFakeMfaCodeStore()
	store.issue("phone", "+8613800000000", "654321")
	store.wire(t)
	svc := mfaSetupServiceFor(mfaSmsUser())

	require.NoError(t, svc.VerifyUserMfaSetup(ctx(), VerifyUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "sms",
		Dest: "13800000000", CountryCode: "86", Passcode: "654321",
	}))
	require.Equal(t,
		[]mfaCodeStage{{stage: "verify", organizationID: "org-1", userID: "user-1", channel: "phone", recipient: "+8613800000000"}},
		store.stages)

	_, err := svc.EnableUserMfaSetup(ctx(), EnableUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "sms",
		Dest: "13800000000", CountryCode: "86", Passcode: "654321", RecoveryCodes: []string{"recovery1"},
	})
	require.NoError(t, err, "enable must accept the code the verify step just proved")
}

// The public send endpoint falls back to the profile address when the console
// leaves 接收地址 empty; verify must resolve that same recipient instead of failing
// with "destination is missing".
func TestUserMfaSetup_EmptyDestResolvesProfileAddress(t *testing.T) {
	t.Run("email", func(t *testing.T) {
		store := newFakeMfaCodeStore()
		store.issue("email", "alice@example.com", "111222")
		store.wire(t)
		svc := mfaSetupServiceFor(mfaEmailUser())

		require.NoError(t, svc.VerifyUserMfaSetup(ctx(), VerifyUserMfaSetupCommand{
			OrganizationID: "org-1", UserID: "user-1", MfaType: "email", Passcode: "111222",
		}))
		require.Equal(t, "alice@example.com", store.stages[0].recipient)
	})

	t.Run("sms", func(t *testing.T) {
		store := newFakeMfaCodeStore()
		store.issue("phone", "+8613800000000", "333444")
		store.wire(t)
		svc := mfaSetupServiceFor(mfaSmsUser())

		require.NoError(t, svc.VerifyUserMfaSetup(ctx(), VerifyUserMfaSetupCommand{
			OrganizationID: "org-1", UserID: "user-1", MfaType: "sms", Passcode: "333444",
		}))
		require.Equal(t, "+8613800000000", store.stages[0].recipient)
	})
}

// A row that is no longer pending must block both steps: 启用 never runs after a
// rejected 验证.
func TestUserMfaSetup_ExpiredCodeBlocksEnable(t *testing.T) {
	store := newFakeMfaCodeStore()
	store.issue("email", "alice@example.com", "123456")
	store.expire("email", "alice@example.com")
	store.wire(t)
	svc := mfaSetupServiceFor(mfaEmailUser())

	require.Error(t, svc.VerifyUserMfaSetup(ctx(), VerifyUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "email",
		Dest: "alice@example.com", Passcode: "123456",
	}))

	_, err := svc.EnableUserMfaSetup(ctx(), EnableUserMfaSetupCommand{
		OrganizationID: "org-1", UserID: "user-1", MfaType: "email",
		Dest: "alice@example.com", Passcode: "123456", RecoveryCodes: []string{"recovery1"},
	})
	require.Error(t, err)
	assert.Empty(t, store.consumed, "a code that is no longer pending must not be retired by the enable step")
}

func TestMfaSetupRecipientNormalization(t *testing.T) {
	fromProfile, err := resolveMfaSetupRecipient(mfaSmsUser(), mfaMethodSMS, "", "")
	require.NoError(t, err)
	assert.Equal(t, "+8613800000000", fromProfile)

	// An ISO selector from the country picker must be bridged to the dial code,
	// otherwise the recomposed E.164 never matches the stored digest.
	isoHint, err := resolveMfaSetupRecipient(mfaSmsUser(), mfaMethodSMS, "13800000000", "CN")
	require.NoError(t, err)
	assert.Equal(t, "+8613800000000", isoHint)

	_, err = resolveMfaSetupRecipient(&userdomain.User{ID: "user-1"}, mfaMethodEmail, "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "destination is missing")
}

func TestVerificationChannelForMfaType(t *testing.T) {
	assert.Equal(t, "phone", verificationChannelForMfaType(mfaMethodSMS))
	assert.Equal(t, "email", verificationChannelForMfaType(mfaMethodEmail))
}
