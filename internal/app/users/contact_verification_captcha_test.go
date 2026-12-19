package users

import (
	"context"
	"testing"
	"time"

	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// recordingContactGateway captures what the app layer hands to the delivery
// gateway, so the human-check answer cannot silently disappear on the way.
type recordingContactGateway struct {
	captchaID    string
	captchaToken string
	sent         int
}

func (g *recordingContactGateway) Send(_ context.Context, _, _, _, _, captchaID, captchaToken string) (ContactVerificationTicket, error) {
	g.sent++
	g.captchaID = captchaID
	g.captchaToken = captchaToken
	return ContactVerificationTicket{Channel: "email", ExpiresAt: time.Now().Add(time.Minute)}, nil
}

func (g *recordingContactGateway) Consume(_ context.Context, _, _, _, _, _ string) error { return nil }

type recordingConsumeContactGateway struct {
	recordingContactGateway
	organizationID string
	userID         string
	channel        string
	recipient      string
	code           string
}

func (g *recordingConsumeContactGateway) Consume(_ context.Context, organizationID, userID, channel, recipient, code string) error {
	g.organizationID = organizationID
	g.userID = userID
	g.channel = channel
	g.recipient = recipient
	g.code = code
	return nil
}

func TestVerifyUserContactVerification_MarksOnlyMatchingChannel(t *testing.T) {
	user := newTestUser()
	user.Profile.Email = "Member@Example.com"
	user.Profile.EmailVerified = false
	user.Profile.Phone = "+8613800000000"
	user.Profile.PhoneVerified = true
	gateway := &recordingConsumeContactGateway{}
	var markedUser, markedOrg, markedChannel, markedRecipient string
	svc := Service{
		UOW: &testUnitOfWork{users: &mockUserRepo{
			getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
				clone := *user
				return &clone, nil
			},
			markContactVerifiedFn: func(_ context.Context, userID, organizationID, channel, recipient string) error {
				markedUser, markedOrg, markedChannel, markedRecipient = userID, organizationID, channel, recipient
				return nil
			},
		}},
		ContactVerification: gateway,
	}

	if err := svc.VerifyUserContactVerification(context.Background(), testOrganizationID, testUserID, " EMAIL ", "123456"); err != nil {
		t.Fatalf("VerifyUserContactVerification: %v", err)
	}
	if gateway.organizationID != testOrganizationID || gateway.userID != testUserID || gateway.channel != "email" ||
		gateway.recipient != user.Profile.Email || gateway.code != "123456" {
		t.Fatalf("gateway consume = (%q,%q,%q,%q,%q)", gateway.organizationID, gateway.userID, gateway.channel, gateway.recipient, gateway.code)
	}
	if markedUser != testUserID || markedOrg != testOrganizationID || markedChannel != "email" || markedRecipient != user.Profile.Email {
		t.Fatalf("mark contact = (%q,%q,%q,%q)", markedUser, markedOrg, markedChannel, markedRecipient)
	}
}

func TestVerifyUserContactVerification_DoesNotMarkWhenCodeConsumeFails(t *testing.T) {
	user := newTestUser()
	user.Profile.Phone = "+8613800000000"
	gateway := &failingConsumeContactGateway{}
	marked := false
	svc := Service{
		UOW: &testUnitOfWork{users: &mockUserRepo{
			getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
				clone := *user
				return &clone, nil
			},
			markContactVerifiedFn: func(context.Context, string, string, string, string) error {
				marked = true
				return nil
			},
		}},
		ContactVerification: gateway,
	}

	if err := svc.VerifyUserContactVerification(context.Background(), testOrganizationID, testUserID, "phone", "bad"); err == nil {
		t.Fatal("expected consume failure")
	}
	if marked {
		t.Fatal("contact marked verified after failed code consumption")
	}
}

type failingConsumeContactGateway struct{ recordingContactGateway }

func (g *failingConsumeContactGateway) Consume(context.Context, string, string, string, string, string) error {
	return apperrors.NewUnauthorized("invalid code")
}

// The management contact-verification send delivers a real SMS/email through the
// same service the public endpoint uses, and that service refuses any delivery
// without a solved human check. Dropping the answer here would therefore make
// the admin flow permanently fail with "captcha is required".
func TestSendUserContactVerification_CarriesHumanCheckAnswer(t *testing.T) {
	user := newTestUser()
	gateway := &recordingContactGateway{}
	svc := Service{
		Clock: clock.SystemClock{},
		UOW: &testUnitOfWork{users: &mockUserRepo{
			getByIDForOrganizationFn: func(_ context.Context, _, _ string) (*userdomain.User, error) {
				clone := *user
				return &clone, nil
			},
		}},
		ContactVerification: gateway,
	}

	if _, err := svc.SendUserContactVerification(context.Background(), testOrganizationID, testUserID, "email", "cap-1", "answer-1"); err != nil {
		t.Fatalf("SendUserContactVerification: %v", err)
	}
	if gateway.sent != 1 {
		t.Fatalf("gateway sends = %d, want 1", gateway.sent)
	}
	if gateway.captchaID != "cap-1" || gateway.captchaToken != "answer-1" {
		t.Errorf("gateway captcha = (%q, %q), want (cap-1, answer-1)", gateway.captchaID, gateway.captchaToken)
	}
}
