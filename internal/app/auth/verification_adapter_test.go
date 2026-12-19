package auth

import (
	"context"
	"errors"
	"testing"

	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	verificationsdomain "github.com/guliangiam/guliangiam/internal/domain/verifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

// The SMS verify path used to build `countryCode + phone` verbatim, turning
// `profile.CountryCode = "CN"` into the recipient `CN13800138000`. It must
// reject ISO alpha-2 before touching the repository.
func TestVerifySmsCodeWithRepoRejectsISOAsDialCode(t *testing.T) {
	err := verifySmsCodeWithRepo(context.Background(), nil, "", "13800138000", "CN", "123456")
	if err == nil {
		t.Fatal("expected error")
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *apperrors.Error, got %T", err)
	}
	if appErr.Code != apperrors.CodeInvalidArgument || appErr.Meta["field"] != "countryCode" {
		t.Fatalf("code/meta = %v/%v, want invalid_argument countryCode", appErr.Code, appErr.Meta)
	}
}

func TestVerifySmsCodeWithRepoRejectsMissingPhone(t *testing.T) {
	err := verifySmsCodeWithRepo(context.Background(), nil, "", "", "86", "123456")
	if err == nil {
		t.Fatal("expected error")
	}
}

// tenantBindingVerificationRepo serves a code issued to one organization and
// records whether the consuming path attempted to mark it consumed.
type tenantBindingVerificationRepo struct {
	verificationsdomain.Repository
	verification  *verificationsdomain.Verification
	statusUpdates int
}

func (r *tenantBindingVerificationRepo) GetActiveByRecipientAndCode(_ context.Context, _, _, _, _ string) (*verificationsdomain.Verification, error) {
	return r.verification, nil
}

func (r *tenantBindingVerificationRepo) UpdateStatus(_ context.Context, _, _ string) error {
	r.statusUpdates++
	return nil
}

func TestVerificationUserMatches(t *testing.T) {
	if !verificationUserMatches("", nil) {
		t.Fatal("flows without an expected subject preserve legacy matching")
	}
	if verificationUserMatches("", []string{"user-a"}) {
		t.Fatal("a legacy/unbound code must not satisfy a user-specific flow")
	}
	if verificationUserMatches("user-b", []string{"user-a"}) {
		t.Fatal("a code issued to another user must be rejected")
	}
	if !verificationUserMatches("user-a", []string{" user-a "}) {
		t.Fatal("the expected subject should be trimmed before exact comparison")
	}
}

func TestVerifyEmailCodeWithRepoRejectsOtherOrganizationWithoutConsuming(t *testing.T) {
	repo := &tenantBindingVerificationRepo{verification: &verificationsdomain.Verification{
		ID:             "verification-1",
		OrganizationID: "org-other",
		Recipient:      "jane@example.com",
		Type:           verificationTypeEmail,
	}}

	err := verifyEmailCodeWithRepo(context.Background(), repo, "org-current", "jane@example.com", "123456")
	if err == nil {
		t.Fatal("expected cross-organization code to be rejected")
	}
	var appErr *apperrors.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidArgument {
		t.Fatalf("error = %v, want invalid_argument", err)
	}
	if repo.statusUpdates != 0 {
		t.Fatalf("status updates = %d, want 0 for rejected cross-tenant code", repo.statusUpdates)
	}
}

func TestVerifyEmailPasscodeBindsResolvedOrganization(t *testing.T) {
	original := verifyEmailCode
	defer func() { verifyEmailCode = original }()

	var gotOrganizationID string
	verifyEmailCode = func(_ context.Context, organizationID, _, _, _, _ string) error {
		gotOrganizationID = organizationID
		return nil
	}
	org := &orgdomain.Organization{ID: "org-login"}
	user := &userdomain.User{Profile: userdomain.UserProfile{Email: "jane@example.com"}}
	if err := verifyEmailPasscode(context.Background(), &loginTestUserRepository{}, org, user, "123456", ""); err != nil {
		t.Fatalf("verifyEmailPasscode() error = %v", err)
	}
	if gotOrganizationID != "org-login" {
		t.Fatalf("organizationID = %q, want org-login", gotOrganizationID)
	}
}

func TestServiceVerifyCodeUsesTrustedTenantScope(t *testing.T) {
	original := verifyEmailCode
	defer func() { verifyEmailCode = original }()

	var gotOrganizationID string
	verifyEmailCode = func(_ context.Context, organizationID, _, _, _, _ string) error {
		gotOrganizationID = organizationID
		return nil
	}
	ctx := tenantctx.WithTenantScope(context.Background(), "org-resolved", "acme", tenantctx.TenantFilterOptional)
	svc := &Service{}
	if err := svc.VerifyCode(ctx, VerifyCodeCommand{Type: contactEmail, Dest: "jane@example.com", Code: "123456"}); err != nil {
		t.Fatalf("VerifyCode() error = %v", err)
	}
	if gotOrganizationID != "org-resolved" {
		t.Fatalf("organizationID = %q, want org-resolved", gotOrganizationID)
	}
}
