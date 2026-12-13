package users

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	recordsdomain "github.com/guliangiam/guliangiam/internal/domain/records"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

const (
	adminRebindAuditAction   = "mfa.totp.admin_rebind"
	adminRebindReasonMaxLen  = 500
	adminRebindCooldown      = 24 * time.Hour
	adminRebindPlatformAdmin = string(scopeauthorizer.PrincipalPlatformAdmin)
)

// AdminRebindTOTPCommand resets another user's TOTP factor on behalf of a
// platform administrator. It is cross-tenant by design: the target user's
// organization is read from the user row, never from the request.
type AdminRebindTOTPCommand struct {
	ActorID            string
	ActorPrincipalType string
	// ActorOrganizationID is the trusted session organization. It is used only
	// to distinguish same-tenant operations from explicit cross-tenant grants.
	ActorOrganizationID string
	TargetUserID        string
	Reason              string
	Confirm             bool
	// PreviousSessionID is the trusted internal session of the platform admin.
	// It preserves the admin's own login when an admin resets their own TOTP;
	// for the normal admin→other-user path it cannot match a target session.
	PreviousSessionID string
}

// AdminRebindTOTP clears the target user's TOTP secret and recovery codes,
// removes the stored totp MFA method, and records an audit event. Platform
// administrators only; a 24h cooldown per target user prevents repeated resets.
func (s *Service) AdminRebindTOTP(ctx context.Context, command AdminRebindTOTPCommand) error {
	if err := validateAdminRebindTOTPCommand(command); err != nil {
		return err
	}

	now := s.Clock.Now().UTC()
	since := now.Add(-adminRebindCooldown)

	return s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		user, err := tx.Users().GetByID(ctx, command.TargetUserID)
		if err != nil {
			return err
		}
		// This path intentionally runs without RLS so a platform administrator
		// can reset a user in another organization. The trusted principal type
		// alone is not a tenant grant: resolve the target from the user row and
		// require the same target-scope decision as other explicit
		// cross-tenant operations before reading cooldown records or mutating
		// the factor. Invalid persisted identities fail closed.
		if err := s.authorizeAdminRebindTarget(ctx, command, user.OrganizationID); err != nil {
			return err
		}

		// Records() is nil in lightweight unit tests; the cooldown check is
		// skipped there instead of failing the use case.
		if records := tx.Records(); records != nil {
			_, total, err := records.Search(ctx, recordsdomain.SearchCriteria{
				Page:           1,
				PageSize:       1,
				OrganizationID: user.OrganizationID,
				Action:         adminRebindAuditAction,
				ResourceType:   "User",
				ResourceID:     command.TargetUserID,
				StartTime:      &since,
			})
			if err != nil {
				return err
			}
			if err := adminRebindCoolingDown(total, since); err != nil {
				return err
			}
		}

		// Recovery hashes are an independently accepted second factor and are
		// cleared below, so their presence also makes this an access-revocation
		// event even when the TOTP row/secret was already absent.
		hadTOTPFactor := user.TotpSecret != "" || len(user.RecoveryCodeHashes) > 0
		for _, method := range user.MfaMethods {
			if normalizeExistingUserMfaMethodType(method.MethodType) == mfaMethodTOTP {
				hadTOTPFactor = true
				break
			}
		}

		user.TotpSecret = ""
		user.RecoveryCodeHashes = nil
		if hadTOTPFactor {
			user.MfaRememberDeadline = nil
		}
		user.MfaMethods = removeTOTPMfaMethod(user.MfaMethods)

		// Server-owned mirror: the cleared TOTP factor must disappear from the
		// collections entries together with the mfa-methods row.
		if err := deriveUserMfaCollections(ctx, tx, user); err != nil {
			return err
		}

		user.UpdatedAt = now
		user.Revision++

		if err := tx.Users().Update(ctx, user); err != nil {
			return err
		}
		if err := tx.Users().ReplaceMfaMethods(ctx, user.ID, user.MfaMethods); err != nil {
			return err
		}

		// Removing a second factor must invalidate existing target sessions and
		// tokens, matching PUT /users/{id}/mfa-methods and AC-USER-003. Failures
		// roll back the factor clear, so the reset never reports success while
		// old sessions remain valid due to a revocation-store error.
		if hadTOTPFactor {
			if err := revokeMfaDerivedAccess(ctx, tx, user.ID, user.OrganizationID, command.PreviousSessionID, now); err != nil {
				return err
			}
		}

		return s.embedAuditEvent(
			tx,
			ctx,
			user.OrganizationID,
			"",
			adminRebindAuditAction,
			"User",
			user.ID,
			"User",
			adminRebindAuditAction,
			map[string]any{
				"actorId":      command.ActorID,
				"targetUserId": user.ID,
				"reason":       strings.TrimSpace(command.Reason),
			},
		)
	})
}

// authorizeAdminRebindTarget binds the elevated read/write to the verified
// administrator and the target user's persisted organization. SourceTenant is
// optional for platform sessions without an organization: the scope authorizer
// then treats every valid target as cross-tenant and requires an active grant.
func (s *Service) authorizeAdminRebindTarget(ctx context.Context, command AdminRebindTOTPCommand, targetOrganizationID string) error {
	if s.ScopeAuthorizer == nil {
		return apperrors.NewUnavailable("scope authorizer is not configured")
	}
	actorID, err := uuid.Parse(strings.TrimSpace(command.ActorID))
	if err != nil || actorID == uuid.Nil {
		return apperrors.NewUnauthorized("caller user id is invalid")
	}
	targetTenant, err := uuid.Parse(strings.TrimSpace(targetOrganizationID))
	if err != nil || targetTenant == uuid.Nil {
		return apperrors.NewInvalidArgument("target organization id is invalid")
	}
	var sourceTenant uuid.UUID
	if raw := strings.TrimSpace(command.ActorOrganizationID); raw != "" {
		sourceTenant, err = uuid.Parse(raw)
		if err != nil || sourceTenant == uuid.Nil {
			return apperrors.NewUnauthorized("caller organization id is invalid")
		}
	}
	result, err := s.ScopeAuthorizer.Authorize(ctx, scopeauthorizer.AuthorizationRequest{
		ActorID:      actorID,
		ActorType:    scopeauthorizer.PrincipalPlatformAdmin,
		SourceTenant: sourceTenant,
		TargetTenant: targetTenant,
		ResourceType: "users",
		Action:       "mfa.totp.admin_rebind",
		// Keep the existing POST risk tier: this fix enforces the missing
		// target-tenant grant, not a new approved-ticket requirement.
		RiskLevel: scopeauthorizer.RiskMedium,
	})
	if err != nil {
		return apperrors.WrapInternal(err, "scope authorization failed")
	}
	if !result.Allowed {
		// The shared authorizer names the target tenant in its reason. Do not
		// echo that server-resolved UUID to a caller whose grant was denied.
		return apperrors.NewForbidden("platform administrator scope does not cover the target user's organization")
	}
	return nil
}

// validateAdminRebindTOTPCommand is the pure, side-effect-free guard so the
// authorization and confirmation rules can be tested without a UnitOfWork.
func validateAdminRebindTOTPCommand(command AdminRebindTOTPCommand) error {
	if command.ActorPrincipalType != adminRebindPlatformAdmin {
		return apperrors.NewForbidden("platform administrator required")
	}
	if !command.Confirm {
		return apperrors.NewWithMeta(
			apperrors.CodeUnprocessableEntity,
			"confirm must be true",
			map[string]any{"field": "confirm", "value": command.Confirm, "expected": true},
		)
	}
	reason := strings.TrimSpace(command.Reason)
	if reason == "" {
		return apperrors.NewInvalidArgument("reason is required")
	}
	if utf8.RuneCountInString(reason) > adminRebindReasonMaxLen {
		return apperrors.NewWithMeta(
			apperrors.CodeUnprocessableEntity,
			"reason must be at most 500 characters",
			map[string]any{
				"field": "reason",
				"value": utf8.RuneCountInString(reason),
				"max":   adminRebindReasonMaxLen,
			},
		)
	}
	return nil
}

// adminRebindCoolingDown reports whether the target user already had a TOTP
// rebind inside the cooldown window.
func adminRebindCoolingDown(total int64, since time.Time) error {
	if total <= 0 {
		return nil
	}
	return apperrors.NewWithMeta(
		apperrors.CodeTooManyRequests,
		"totp rebind is cooling down",
		map[string]any{"since": since.Format(time.RFC3339)},
	)
}

func removeTOTPMfaMethod(methods []userdomain.UserMfaMethod) []userdomain.UserMfaMethod {
	kept := make([]userdomain.UserMfaMethod, 0, len(methods))
	for _, method := range methods {
		if strings.EqualFold(strings.TrimSpace(method.MethodType), mfaMethodTOTP) {
			continue
		}
		kept = append(kept, method)
	}
	return kept
}
