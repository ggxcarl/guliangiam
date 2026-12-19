package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	tokendomain "github.com/guliangiam/guliangiam/internal/domain/tokens"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	scopeauth "github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
)

const (
	rebindActorID     = "00000000-0000-7000-8000-00000000a001"
	rebindSourceOrgID = "00000000-0000-7000-8000-00000000a002"
	rebindTargetOrgID = "00000000-0000-7000-8000-00000000a003"
)

type adminRebindAuthorizerFunc func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error)

func (f adminRebindAuthorizerFunc) Authorize(ctx context.Context, req scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
	return f(ctx, req)
}

func allowAdminRebindScope() adminRebindAuthorizerFunc {
	return func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
		return scopeauth.AuthorizationResult{Allowed: true}, nil
	}
}

func validAdminRebindCommand() AdminRebindTOTPCommand {
	return AdminRebindTOTPCommand{
		ActorID:             rebindActorID,
		ActorPrincipalType:  "platform_admin",
		ActorOrganizationID: rebindSourceOrgID,
		TargetUserID:        "target-user-1",
		Reason:              "device compromised",
		Confirm:             true,
	}
}

// adminRebindRecordsRepo is a minimal audit repository: Search answers the
// cooldown probe (and records its criteria), Create captures the audit event
// written by EmbedAuditEvent, and the hash-chain methods are unused here.
type adminRebindRecordsRepo struct {
	searchTotal  int64
	searchErr    error
	searchCalls  []recordsdomain.SearchCriteria
	created      []*recordsdomain.Record
	createCalled bool
}

func (r *adminRebindRecordsRepo) Create(_ context.Context, record *recordsdomain.Record) error {
	r.createCalled = true
	r.created = append(r.created, record)
	return nil
}

func (r *adminRebindRecordsRepo) List(context.Context, recordsdomain.ListQuery) ([]*recordsdomain.Record, int64, error) {
	return nil, 0, nil
}

func (r *adminRebindRecordsRepo) Search(_ context.Context, criteria recordsdomain.SearchCriteria) ([]*recordsdomain.Record, int64, error) {
	r.searchCalls = append(r.searchCalls, criteria)
	return nil, r.searchTotal, r.searchErr
}

func (r *adminRebindRecordsRepo) LoadLastChainEntry(context.Context, string) (int64, []byte, error) {
	return 0, nil, nil
}

func (r *adminRebindRecordsRepo) LoadAnchorSeq(context.Context, string, string) (int64, error) {
	return 0, nil
}

func (r *adminRebindRecordsRepo) InsertAnchor(context.Context, *recordsdomain.ChainAnchor) error {
	return nil
}

func (r *adminRebindRecordsRepo) ListChainEntries(context.Context, string) ([]recordsdomain.ChainEntry, error) {
	return nil, nil
}

func rebindErrorCode(err error) apperrors.Code {
	var appErr *apperrors.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestValidateAdminRebindTOTPCommand(t *testing.T) {
	tests := []struct {
		name    string
		command AdminRebindTOTPCommand
		want    apperrors.Code
	}{
		{
			name:    "tenant administrator denied",
			command: AdminRebindTOTPCommand{ActorPrincipalType: "user", Confirm: true, Reason: "compromised device"},
			want:    apperrors.CodeForbidden,
		},
		{
			name:    "non admin principal denied",
			command: AdminRebindTOTPCommand{ActorPrincipalType: "service_account", Confirm: true, Reason: "compromised device"},
			want:    apperrors.CodeForbidden,
		},
		{
			name:    "confirmation missing",
			command: AdminRebindTOTPCommand{ActorPrincipalType: "platform_admin", Confirm: false, Reason: "compromised device"},
			want:    apperrors.CodeUnprocessableEntity,
		},
		{
			name:    "reason blank",
			command: AdminRebindTOTPCommand{ActorPrincipalType: "platform_admin", Confirm: true, Reason: "   "},
			want:    apperrors.CodeInvalidArgument,
		},
		{
			name:    "reason empty",
			command: AdminRebindTOTPCommand{ActorPrincipalType: "platform_admin", Confirm: true, Reason: ""},
			want:    apperrors.CodeInvalidArgument,
		},
		{
			name:    "reason too long",
			command: AdminRebindTOTPCommand{ActorPrincipalType: "platform_admin", Confirm: true, Reason: strings.Repeat("a", 501)},
			want:    apperrors.CodeUnprocessableEntity,
		},
		{
			name:    "platform administrator accepted",
			command: AdminRebindTOTPCommand{ActorPrincipalType: "platform_admin", Confirm: true, Reason: "compromised device"},
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAdminRebindTOTPCommand(tt.command)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("validateAdminRebindTOTPCommand() error = %v, want nil", err)
				}
				return
			}
			if got := rebindErrorCode(err); got != tt.want {
				t.Errorf("error code = %q, want %q (err = %v)", got, tt.want, err)
			}
		})
	}
}

func TestAdminRebindCoolingDown(t *testing.T) {
	since := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)

	if err := adminRebindCoolingDown(0, since); err != nil {
		t.Errorf("adminRebindCoolingDown(0) error = %v, want nil", err)
	}
	err := adminRebindCoolingDown(1, since)
	if got := rebindErrorCode(err); got != apperrors.CodeTooManyRequests {
		t.Errorf("error code = %q, want %q", got, apperrors.CodeTooManyRequests)
	}
}

func TestService_AdminRebindTOTP_Success(t *testing.T) {
	now := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)
	target := &userdomain.User{
		ID:                 "target-user-1",
		OrganizationID:     rebindTargetOrgID,
		Username:           "alice",
		TotpSecret:         "JBSWY3DPEHPK3PXP",
		RecoveryCodeHashes: []string{"recovery-1", "recovery-2"},
		MfaMethods: []userdomain.UserMfaMethod{
			{ID: "mfa-totp", UserID: "target-user-1", MethodType: "totp", Enabled: true, Verified: true},
			{ID: "mfa-email", UserID: "target-user-1", MethodType: "email", Enabled: true, Verified: true},
		},
		Revision: 4,
	}

	var updated *userdomain.User
	var replacedMethods []userdomain.UserMfaMethod
	userRepo := &svcMockUserRepo{
		getByIDFn: func(context.Context, string) (*userdomain.User, error) {
			return target, nil
		},
		updateFn: func(_ context.Context, user *userdomain.User) error {
			updated = user
			return nil
		},
		replaceMfaMethodsFn: func(_ context.Context, userID string, methods []userdomain.UserMfaMethod) error {
			if userID != "target-user-1" {
				t.Errorf("ReplaceMfaMethods userID = %q, want %q", userID, "target-user-1")
			}
			replacedMethods = methods
			return nil
		},
	}

	recordsRepo := &adminRebindRecordsRepo{searchTotal: 0}
	sessions := &mockSessionRepo{}
	tokens := &mockTokenRepo{}
	var revokedUser, excludedSession string
	sessions.revokeByUserExceptFn = func(_ context.Context, userID, excludeSessionID string, _ time.Time) (int64, error) {
		revokedUser, excludedSession = userID, excludeSessionID
		return 2, nil
	}
	var refreshUser string
	tokens.revokeRefreshByUserFn = func(_ context.Context, userID string, _ time.Time) (int64, error) {
		refreshUser = userID
		return 1, nil
	}
	accessUser := ""
	tokens.revokeByQueryFn = func(_ context.Context, query tokendomain.RevokeQuery, _ time.Time) (int64, error) {
		accessUser = query.UserID
		return 3, nil
	}
	var authorizationRequest scopeauth.AuthorizationRequest
	svc := Service{
		Clock: svcFakeClock{fixedTime: now},
		UOW:   &svcTestUnitOfWork{users: userRepo, records: recordsRepo, sessions: sessions, tokens: tokens},
		ScopeAuthorizer: adminRebindAuthorizerFunc(func(_ context.Context, req scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
			authorizationRequest = req
			return scopeauth.AuthorizationResult{Allowed: true}, nil
		}),
	}

	command := validAdminRebindCommand()
	command.PreviousSessionID = "admin-session"
	err := svc.AdminRebindTOTP(context.Background(), command)
	if err != nil {
		t.Fatalf("AdminRebindTOTP() error = %v", err)
	}

	if authorizationRequest.ActorID.String() != rebindActorID ||
		authorizationRequest.SourceTenant.String() != rebindSourceOrgID ||
		authorizationRequest.TargetTenant.String() != rebindTargetOrgID ||
		authorizationRequest.ActorType != scopeauth.PrincipalPlatformAdmin ||
		authorizationRequest.RiskLevel != scopeauth.RiskMedium {
		t.Errorf("authorization request = %+v, want verified actor/source/target and unchanged POST risk", authorizationRequest)
	}

	if updated == nil {
		t.Fatal("Update() was not called")
	}
	if updated.TotpSecret != "" {
		t.Errorf("TotpSecret = %q, want empty", updated.TotpSecret)
	}
	if updated.RecoveryCodeHashes != nil {
		t.Errorf("RecoveryCodes = %v, want nil", updated.RecoveryCodeHashes)
	}
	if updated.Revision != 5 {
		t.Errorf("Revision = %d, want 5", updated.Revision)
	}
	if len(updated.MfaMethods) != 1 || updated.MfaMethods[0].MethodType != "email" {
		t.Errorf("MfaMethods = %+v, want the email method only", updated.MfaMethods)
	}
	if len(replacedMethods) != 1 || replacedMethods[0].MethodType != "email" {
		t.Errorf("ReplaceMfaMethods = %+v, want the email method only", replacedMethods)
	}
	if revokedUser != "target-user-1" || excludedSession != "admin-session" {
		t.Errorf("session revocation = (%q except %q), want target-user-1 except admin-session", revokedUser, excludedSession)
	}
	if refreshUser != "target-user-1" || accessUser != "target-user-1" {
		t.Errorf("token revocation users = refresh %q access %q, want target-user-1", refreshUser, accessUser)
	}

	if len(recordsRepo.searchCalls) != 1 {
		t.Fatalf("Search() calls = %d, want 1", len(recordsRepo.searchCalls))
	}
	criteria := recordsRepo.searchCalls[0]
	if criteria.Action != "mfa.totp.admin_rebind" ||
		criteria.ResourceType != "User" ||
		criteria.ResourceID != "target-user-1" ||
		criteria.OrganizationID != rebindTargetOrgID {
		t.Errorf("cooldown criteria = %+v, want the target user's rebind records", criteria)
	}
	if criteria.StartTime == nil || !criteria.StartTime.Equal(now.Add(-24*time.Hour)) {
		t.Errorf("StartTime = %v, want %v", criteria.StartTime, now.Add(-24*time.Hour))
	}

	if !recordsRepo.createCalled {
		t.Fatal("audit event was not written")
	}
	if len(recordsRepo.created) != 1 {
		t.Fatalf("audit records = %d, want 1", len(recordsRepo.created))
	}
	auditRecord := recordsRepo.created[0]
	if auditRecord.Action != "mfa.totp.admin_rebind" ||
		auditRecord.ResourceType != "User" ||
		auditRecord.ResourceID != "target-user-1" ||
		auditRecord.OrganizationID != rebindTargetOrgID {
		t.Errorf("audit record = %+v, want the rebind event for the target user", auditRecord)
	}
}

func TestService_AdminRebindTOTP_CoolingDown(t *testing.T) {
	now := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)
	target := &userdomain.User{ID: "target-user-1", OrganizationID: rebindTargetOrgID, Username: "alice"}

	userRepo := &svcMockUserRepo{
		getByIDFn: func(context.Context, string) (*userdomain.User, error) { return target, nil },
		updateFn: func(context.Context, *userdomain.User) error {
			t.Error("Update() must not be called while cooling down")
			return nil
		},
	}
	recordsRepo := &adminRebindRecordsRepo{searchTotal: 1}

	svc := Service{
		Clock:           svcFakeClock{fixedTime: now},
		UOW:             &svcTestUnitOfWork{users: userRepo, records: recordsRepo},
		ScopeAuthorizer: allowAdminRebindScope(),
	}

	err := svc.AdminRebindTOTP(context.Background(), validAdminRebindCommand())
	if got := rebindErrorCode(err); got != apperrors.CodeTooManyRequests {
		t.Errorf("error code = %q, want %q (err = %v)", got, apperrors.CodeTooManyRequests, err)
	}
	if recordsRepo.createCalled {
		t.Error("audit event must not be written when cooling down")
	}
}

func TestService_AdminRebindTOTP_ScopeDeniedBeforeReadSideEffects(t *testing.T) {
	target := &userdomain.User{ID: "target-user-1", OrganizationID: rebindTargetOrgID, TotpSecret: "secret"}
	updateCalls := 0
	userRepo := &svcMockUserRepo{
		getByIDFn: func(context.Context, string) (*userdomain.User, error) { return target, nil },
		updateFn: func(context.Context, *userdomain.User) error {
			updateCalls++
			return nil
		},
	}
	recordsRepo := &adminRebindRecordsRepo{}
	svc := Service{
		Clock: svcFakeClock{fixedTime: time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)},
		UOW:   &svcTestUnitOfWork{users: userRepo, records: recordsRepo},
		ScopeAuthorizer: adminRebindAuthorizerFunc(func(_ context.Context, req scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
			if req.TargetTenant.String() != rebindTargetOrgID {
				t.Errorf("TargetTenant = %s, want persisted target %s", req.TargetTenant, rebindTargetOrgID)
			}
			return scopeauth.AuthorizationResult{Allowed: false, Reason: "no active scope covering target tenant"}, nil
		}),
	}

	err := svc.AdminRebindTOTP(context.Background(), validAdminRebindCommand())
	if got := rebindErrorCode(err); got != apperrors.CodeForbidden {
		t.Fatalf("error code = %q, want forbidden (err = %v)", got, err)
	}
	if len(recordsRepo.searchCalls) != 0 || recordsRepo.createCalled {
		t.Fatalf("records touched after scope denial: searches=%d create=%v", len(recordsRepo.searchCalls), recordsRepo.createCalled)
	}
	if updateCalls != 0 || target.TotpSecret != "secret" {
		t.Fatalf("target mutated after scope denial: updates=%d secret=%q", updateCalls, target.TotpSecret)
	}
}

func TestService_AdminRebindTOTP_AuthorizationFailureAndMissingAuthorizer(t *testing.T) {
	tests := []struct {
		name       string
		authorizer ScopeAuthorizer
		wantCode   apperrors.Code
	}{
		{name: "missing authorizer fails closed", wantCode: apperrors.CodeUnavailable},
		{
			name: "authorization dependency error",
			authorizer: adminRebindAuthorizerFunc(func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
				return scopeauth.AuthorizationResult{}, errors.New("scope store unavailable")
			}),
			wantCode: apperrors.CodeInternal,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := &userdomain.User{ID: "target-user-1", OrganizationID: rebindTargetOrgID}
			recordsRepo := &adminRebindRecordsRepo{}
			svc := Service{
				Clock:           svcFakeClock{fixedTime: time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)},
				UOW:             &svcTestUnitOfWork{users: &svcMockUserRepo{getByIDFn: func(context.Context, string) (*userdomain.User, error) { return target, nil }}, records: recordsRepo},
				ScopeAuthorizer: tt.authorizer,
			}
			err := svc.AdminRebindTOTP(context.Background(), validAdminRebindCommand())
			if got := rebindErrorCode(err); got != tt.wantCode {
				t.Fatalf("error code = %q, want %q (err = %v)", got, tt.wantCode, err)
			}
			if len(recordsRepo.searchCalls) != 0 || recordsRepo.createCalled {
				t.Fatal("cooldown/audit records touched after authorization failure")
			}
		})
	}
}

func TestService_AdminRebindTOTP_InvalidActorOrTargetIdentityRejected(t *testing.T) {
	tests := []struct {
		name          string
		mutateCommand func(*AdminRebindTOTPCommand)
		targetOrg     string
		wantCode      apperrors.Code
	}{
		{
			name:          "actor id is not a UUID",
			mutateCommand: func(c *AdminRebindTOTPCommand) { c.ActorID = "platform-admin-1" },
			targetOrg:     rebindTargetOrgID,
			wantCode:      apperrors.CodeUnauthorized,
		},
		{
			name:          "source org is malformed",
			mutateCommand: func(c *AdminRebindTOTPCommand) { c.ActorOrganizationID = "org-1" },
			targetOrg:     rebindTargetOrgID,
			wantCode:      apperrors.CodeUnauthorized,
		},
		{
			name:      "persisted target org is malformed",
			targetOrg: "org-1",
			wantCode:  apperrors.CodeInvalidArgument,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command := validAdminRebindCommand()
			if tt.mutateCommand != nil {
				tt.mutateCommand(&command)
			}
			authorized := false
			svc := Service{
				Clock: svcFakeClock{fixedTime: time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)},
				UOW: &svcTestUnitOfWork{users: &svcMockUserRepo{getByIDFn: func(context.Context, string) (*userdomain.User, error) {
					return &userdomain.User{ID: command.TargetUserID, OrganizationID: tt.targetOrg}, nil
				}}},
				ScopeAuthorizer: adminRebindAuthorizerFunc(func(context.Context, scopeauth.AuthorizationRequest) (scopeauth.AuthorizationResult, error) {
					authorized = true
					return scopeauth.AuthorizationResult{Allowed: true}, nil
				}),
			}
			err := svc.AdminRebindTOTP(context.Background(), command)
			if got := rebindErrorCode(err); got != tt.wantCode {
				t.Fatalf("error code = %q, want %q (err = %v)", got, tt.wantCode, err)
			}
			if authorized {
				t.Fatal("authorizer called with an unverified identity")
			}
		})
	}
}
