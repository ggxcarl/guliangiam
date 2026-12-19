package users

import (
	"context"
	"testing"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/require"
)

type contactBindingProofCall struct {
	organizationID string
	userID         string
	channel        string
	recipient      string
	code           string
}

type recordingContactBindingGateway struct {
	calls  []contactBindingProofCall
	err    error
	sendTo string
}

func (g *recordingContactBindingGateway) Send(context.Context, string, string, string, string, string, string) (ContactVerificationTicket, error) {
	return ContactVerificationTicket{}, nil
}

func (g *recordingContactBindingGateway) Consume(context.Context, string, string, string, string, string) error {
	return nil
}

func (g *recordingContactBindingGateway) SendContactBinding(_ context.Context, _, _, channel, recipient, _, _ string) (ContactVerificationTicket, error) {
	g.sendTo = channel + ":" + recipient
	return ContactVerificationTicket{Channel: channel, Recipient: recipient}, nil
}

func (g *recordingContactBindingGateway) ConsumeContactBindingTx(_ context.Context, _ appuow.AuthUoW, organizationID, userID, channel, recipient, code string) error {
	g.calls = append(g.calls, contactBindingProofCall{
		organizationID: organizationID, userID: userID, channel: channel, recipient: recipient, code: code,
	})
	return g.err
}

func contactBindingService(t *testing.T, storedEmail, storedPhone string, gateway ContactVerificationGateway) (*Service, *svcMockUserRepo, **userdomain.UserProfile) {
	t.Helper()
	var saved *userdomain.UserProfile
	userRepo := &svcMockUserRepo{
		getByIDForOrganizationFn: func(_ context.Context, id, organizationID string) (*userdomain.User, error) {
			require.Equal(t, "org-1", organizationID)
			return &userdomain.User{
				ID:             id,
				OrganizationID: organizationID,
				Profile: userdomain.UserProfile{
					UserID:        id,
					Email:         storedEmail,
					EmailVerified: storedEmail != "",
					Phone:         storedPhone,
					PhoneVerified: storedPhone != "",
				},
			}, nil
		},
		updateProfileFn: func(_ context.Context, profile *userdomain.UserProfile) error {
			copied := *profile
			saved = &copied
			return nil
		},
	}
	svc := &Service{
		Clock:               svcFakeClock{fixedTime: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)},
		UOW:                 &svcTestUnitOfWork{users: userRepo},
		ContactVerification: gateway,
	}
	return svc, userRepo, &saved
}

func TestUpdateUserProfile_ConsumesMatchingBindingProofAndMarksContactVerified(t *testing.T) {
	gateway := &recordingContactBindingGateway{}
	svc, _, saved := contactBindingService(t, "old@example.test", "", gateway)

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID:   "org-1",
		UserID:           "user-1",
		Email:            " New@Example.Test ",
		VerificationCode: "123456",
	})
	require.NoError(t, err)
	require.NotNil(t, *saved)
	require.Equal(t, "New@Example.Test", (*saved).Email)
	require.True(t, (*saved).EmailVerified)
	require.Len(t, gateway.calls, 1)
	call := gateway.calls[0]
	require.Equal(t, "user-1", call.userID)
	require.Equal(t, "org-1", call.organizationID)
	require.Equal(t, "email", call.channel)
	require.Equal(t, "New@Example.Test", call.recipient)
	require.Equal(t, "123456", call.code)
}

func TestUpdateUserProfile_RejectsAmbiguousProofWhenNoContactChanged(t *testing.T) {
	gateway := &recordingContactBindingGateway{}
	svc, _, _ := contactBindingService(t, "same@example.test", "+8613800000000", gateway)

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID:   "org-1",
		UserID:           "user-1",
		Email:            "same@example.test",
		Phone:            "+8613800000000",
		VerificationCode: "123456",
	})
	require.Error(t, err)
	require.Empty(t, gateway.calls)
}

func TestUpdateUserProfile_AllowsExplicitProofForUnchangedContact(t *testing.T) {
	gateway := &recordingContactBindingGateway{}
	svc, _, saved := contactBindingService(t, "same@example.test", "+8613800000000", gateway)

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID:      "org-1",
		UserID:              "user-1",
		Email:               "same@example.test",
		Phone:               "+8613800000000",
		VerificationCode:    "123456",
		VerificationChannel: "phone",
		CountryCode:         "CN",
	})
	require.NoError(t, err)
	require.Len(t, gateway.calls, 1)
	require.Equal(t, "phone", gateway.calls[0].channel)
	require.Equal(t, "+8613800000000", gateway.calls[0].recipient)
	require.NotNil(t, *saved)
	require.True(t, (*saved).PhoneVerified)
}

func TestUpdateUserProfile_RejectsOneCodeForTwoChangedContacts(t *testing.T) {
	gateway := &recordingContactBindingGateway{}
	svc, _, _ := contactBindingService(t, "old@example.test", "", gateway)

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID:   "org-1",
		UserID:           "user-1",
		Email:            "new@example.test",
		Phone:            "+8613900000000",
		VerificationCode: "123456",
	})
	require.Error(t, err)
	require.Empty(t, gateway.calls)
}

func TestUpdateUserProfile_InvalidProofPreventsProfileWrite(t *testing.T) {
	gateway := &recordingContactBindingGateway{err: apperrors.NewInvalidArgument("invalid code")}
	svc, userRepo, _ := contactBindingService(t, "old@example.test", "", gateway)
	updates := 0
	userRepo.updateForOrganizationFn = func(context.Context, *userdomain.User, string) error {
		updates++
		return nil
	}

	err := svc.UpdateUserProfile(context.Background(), UpdateUserProfileCommand{
		OrganizationID:   "org-1",
		UserID:           "user-1",
		Email:            "new@example.test",
		VerificationCode: "bad",
	})
	require.Error(t, err)
	require.Equal(t, 0, updates)
}

func TestSendUserContactBindingCode_AcceptsISOCountryHint(t *testing.T) {
	gateway := &recordingContactBindingGateway{}
	svc, _, _ := contactBindingService(t, "old@example.test", "", gateway)

	_, err := svc.SendUserContactBindingCode(context.Background(), "org-1", "user-1",
		"phone", "13800138000", "CN", "cap", "answer")
	require.NoError(t, err)
	require.Equal(t, "phone:+8613800138000", gateway.sendTo)
}

func TestSameProfilePhoneUsesCountryHint(t *testing.T) {
	require.True(t, sameProfilePhone("13800138000", "+8613800138000", "CN"))
	require.False(t, sameProfilePhone("13900139000", "+8613800138000", "CN"))
}

func TestSendUserContactBindingCode_UsesTargetAndNewDestination(t *testing.T) {
	gateway := &recordingContactBindingGateway{}
	svc, _, _ := contactBindingService(t, "old@example.test", "", gateway)

	ticket, err := svc.SendUserContactBindingCode(context.Background(), "org-1", "user-1",
		"email", "new@example.test", "", "cap", "answer")
	require.NoError(t, err)
	require.Equal(t, "email:new@example.test", gateway.sendTo)
	require.Equal(t, "ne*@example.test", ticket.Recipient)
}
