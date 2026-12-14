package bootstrap

import (
	"context"
	"time"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	appusers "github.com/guliangiam/guliangiam/internal/app/users"
	appverifications "github.com/guliangiam/guliangiam/internal/app/verifications"
	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
)

// contactVerificationAdapter bridges app/users to the verification service so
// neither application package has to import the other.
type contactVerificationAdapter struct {
	service *appverifications.Service
}

func newContactVerificationAdapter(service *appverifications.Service) appusers.ContactVerificationGateway {
	return contactVerificationAdapter{service: service}
}

func (a contactVerificationAdapter) Send(ctx context.Context, organizationID, userID, channel, recipient, captchaID, captchaToken string) (appusers.ContactVerificationTicket, error) {
	result, err := a.service.SendVerification(ctx, appverifications.SendVerificationCommand{
		OrganizationID: organizationID,
		Type:           channel,
		Purpose:        verificationsdomain.PurposeContactVerification,
		UserID:         userID,
		Recipient:      recipient,
		CaptchaID:      captchaID,
		CaptchaToken:   captchaToken,
	})
	if err != nil {
		return appusers.ContactVerificationTicket{}, err
	}
	ticket := appusers.ContactVerificationTicket{
		Channel:   channel,
		Recipient: recipient,
	}
	if !result.ExpiresAt.IsZero() {
		ticket.ExpiresAt = result.ExpiresAt
	} else {
		ticket.ExpiresAt = time.Now().Add(10 * time.Minute)
	}
	return ticket, nil
}

func (a contactVerificationAdapter) Consume(ctx context.Context, organizationID, userID, channel, recipient, code string) error {
	return a.service.ConsumeVerificationCodeForPurposeAndUser(ctx, organizationID, userID, channel, recipient, code, "", verificationsdomain.PurposeContactVerification)
}

func (a contactVerificationAdapter) ConsumeTx(ctx context.Context, tx appuow.AuthUoW, organizationID, userID, channel, recipient, code string) error {
	return a.service.ConsumeVerificationCodeForPurposeAndUserTx(ctx, tx, organizationID, userID, channel, recipient, code, "", verificationsdomain.PurposeContactVerification)
}

// SendContactBinding delivers proof for a new, not-yet-stored contact. The
// purpose remains contact_binding (not the post-update contact_verification
// ceremony) and the target user is always supplied by the trusted user route.
func (a contactVerificationAdapter) SendContactBinding(ctx context.Context, organizationID, userID, channel, recipient, captchaID, captchaToken string) (appusers.ContactVerificationTicket, error) {
	result, err := a.service.SendVerification(ctx, appverifications.SendVerificationCommand{
		OrganizationID: organizationID,
		Type:           channel,
		Purpose:        verificationsdomain.PurposeContactBinding,
		UserID:         userID,
		Recipient:      recipient,
		CaptchaID:      captchaID,
		CaptchaToken:   captchaToken,
	})
	if err != nil {
		return appusers.ContactVerificationTicket{}, err
	}
	return appusers.ContactVerificationTicket{Channel: channel, Recipient: recipient, ExpiresAt: result.ExpiresAt}, nil
}

// ConsumeContactBindingTx claims the new-contact proof in the same transaction
// that writes the profile. The recipient and channel are selected by the app
// from the actual changed fields, never from a separate proof body field.
func (a contactVerificationAdapter) ConsumeContactBindingTx(ctx context.Context, tx appuow.AuthUoW, organizationID, userID, channel, recipient, code string) error {
	return a.service.ConsumeVerificationCodeForPurposeAndUserTx(ctx, tx, organizationID, userID, channel, recipient, code, "", verificationsdomain.PurposeContactBinding)
}

// SendMfaSetupCode implements appusers.MfaSetupCodeGateway. Purpose and subject
// are fixed here, never accepted from the HTTP request body.
func (a contactVerificationAdapter) SendMfaSetupCode(ctx context.Context, organizationID, userID, channel, recipient, captchaID, captchaToken string) (appusers.ContactVerificationTicket, error) {
	result, err := a.service.SendVerification(ctx, appverifications.SendVerificationCommand{
		OrganizationID: organizationID,
		Type:           channel,
		Purpose:        verificationsdomain.PurposeMFASetup,
		UserID:         userID,
		Recipient:      recipient,
		CaptchaID:      captchaID,
		CaptchaToken:   captchaToken,
	})
	if err != nil {
		return appusers.ContactVerificationTicket{}, err
	}
	ticket := appusers.ContactVerificationTicket{Channel: channel, Recipient: recipient, ExpiresAt: result.ExpiresAt}
	if ticket.ExpiresAt.IsZero() {
		ticket.ExpiresAt = time.Now().Add(10 * time.Minute)
	}
	return ticket, nil
}
