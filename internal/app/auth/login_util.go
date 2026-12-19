package auth

import (
	"context"
	"strings"
	"time"

	"github.com/guliangiam/guliangiam/cred"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	mfachallengedomain "github.com/guliangiam/guliangiam/internal/domain/mfachallenges"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
)

func invalidChallengeError() error {
	return apperrors.NewUnauthorized("mfa challenge is invalid or expired")
}

// genericLoginFailureError is the single external shape of every credential
// level login rejection. A locked account, an unknown username and a wrong
// password must be indistinguishable to the caller: same status code, same
// code and same message. Operational detail (lockout remaining time) stays in
// server-side logs and audit payloads.
func genericLoginFailureError() error {
	return apperrors.NewUnauthorized("invalid username or password")
}

func checkLoginAdmission(ctx context.Context, tx appuow.UnitOfWork, organization *orgdomain.Organization, application *applicationdomain.Application, user *userdomain.User, now time.Time) error {
	locked, _, err := accountLockoutStatus(ctx, tx, user.ID, now)
	if err != nil {
		return err
	}
	if locked {
		return genericLoginFailureError()
	}
	if !user.CanLogin() {
		return apperrors.NewUnauthorized("user cannot sign in")
	}
	if organization.DisableSignin {
		return apperrors.NewUnauthorized("organization has sign-in disabled")
	}
	if application != nil && !application.SigninAllowed() {
		return apperrors.NewUnauthorized("application has sign-in disabled or is inactive")
	}
	if application == nil {
		return nil
	}
	return checkApplicationTagAccess(application, user)
}

func checkApplicationTagAccess(application *applicationdomain.Application, user *userdomain.User) error {
	if len(application.Tags) == 0 {
		return nil
	}
	userTag := strings.TrimSpace(user.Tag)
	if userTag == "" {
		return apperrors.NewUnauthorized("user does not have a required tag for this application")
	}
	for _, tag := range application.Tags {
		if strings.TrimSpace(tag) == userTag {
			return nil
		}
	}
	return apperrors.NewUnauthorized("user tag does not match any application tag")
}

// SubscriptionEntitlementChecker is the login path's minimal dependency on the
// Commerce subscription domain. IAM auth must not import domain/subscriptions,
// so the composition root injects an implementation (app/subscriptions).
type SubscriptionEntitlementChecker interface {
	HasEntitledSubscription(ctx context.Context, tx appuow.UnitOfWork, userID string, now time.Time) (bool, error)
}

// subscriptionEntitlement is written once at the composition root before the
// server starts serving (appauth.SetSubscriptionEntitlement).
var subscriptionEntitlement SubscriptionEntitlementChecker

// SetSubscriptionEntitlement wires the paid-user entitlement checker.
func SetSubscriptionEntitlement(checker SubscriptionEntitlementChecker) {
	subscriptionEntitlement = checker
}

func checkPaidUserSubscription(ctx context.Context, tx appuow.UnitOfWork, user *userdomain.User, now time.Time) error {
	if user.UserType != "paid-user" {
		return nil
	}
	if subscriptionEntitlement == nil {
		return apperrors.NewUnavailable("paid subscription entitlement checker is not configured")
	}
	entitled, err := subscriptionEntitlement.HasEntitledSubscription(ctx, tx, user.ID, now)
	if err != nil {
		return err
	}
	if !entitled {
		return apperrors.NewForbidden("paid user has no active subscription")
	}
	return nil
}

func isCredentialError(err error) bool {
	if err == nil {
		return false
	}
	typed, ok := err.(*apperrors.Error)
	if !ok {
		return false
	}
	return typed.Code == apperrors.CodeUnauthorized
}

// mfaChallengeFailure is the sidecar of a rejected MFA attempt. Every MFA
// rejection makes the login transaction roll back, so the failure counter
// cannot be written in place: it is collected here and committed by
// persistMfaChallengeFailure in its own transaction after the rollback.
type mfaChallengeFailure struct {
	ChallengeID string
	MethodType  string
	Now         time.Time
	// Exhausted marks an observer rejected before reserving another attempt.
	// The exhausted challenge remains until consumption or expiry so an
	// in-flight RADIUS reservation can still finish its final attempt.
	Exhausted bool
	// AlreadyReserved marks a RADIUS attempt counted atomically before UDP.
	AlreadyReserved bool
}

func consumeMfaChallenge(ctx context.Context, tx appuow.UnitOfWork, challenge *mfachallengedomain.Challenge) error {
	if err := tx.MfaChallenges().Consume(ctx, challenge); err != nil {
		if apperrors.FromError(err).Code == apperrors.CodeConflict {
			return invalidChallengeError()
		}
		return err
	}
	return nil
}

// recordMfaFailure mutates the in-memory challenge so the current request can
// keep using the counter (resync gate, attempt limit); persistence is deferred.
func recordMfaFailure(challenge *mfachallengedomain.Challenge, now time.Time) {
	if challenge == nil {
		return
	}
	challenge.RecordFailure(now)
}

func mfaFailureOf(challenge *mfachallengedomain.Challenge, methodType string, now time.Time) *mfaChallengeFailure {
	if challenge == nil {
		return nil
	}
	return &mfaChallengeFailure{ChallengeID: challenge.ID, MethodType: methodType, Now: now}
}

// persistMfaChallengeFailure applies a rejected MFA attempt after the login
// transaction has rolled back. Reloading the challenge keeps the optimistic
// revision honest. Exhausted challenges remain locked out until successful
// consumption or expiry; only expired rows are deleted here. Failures only warn
// at the call site and never change the response returned to the caller.
func (s *Service) persistMfaChallengeFailure(ctx context.Context, failure mfaChallengeFailure) error {
	for attempt := 0; ; attempt++ {
		err := s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
			challenge, err := tx.MfaChallenges().GetByID(ctx, failure.ChallengeID)
			if err != nil {
				if apperrors.FromError(err).Code == apperrors.CodeNotFound {
					return nil
				}
				return err
			}
			if challenge == nil {
				return nil
			}
			if !challenge.ExpiresAt.After(failure.Now) {
				return tx.MfaChallenges().Delete(ctx, challenge.ID)
			}
			if failure.Exhausted || failure.AlreadyReserved || challenge.FailedAttempts >= maxMfaAttempts {
				return nil
			}

			prior := challenge.FailedAttempts
			challenge.RecordFailure(failure.Now)
			challenge.Revision++
			if err := tx.MfaChallenges().Update(ctx, challenge); err != nil {
				return err
			}
			if failure.MethodType == mfaTypeTotp &&
				prior < totpResyncAfterFailures && challenge.FailedAttempts >= totpResyncAfterFailures {
				emitTotpResyncAudit(ctx, tx, challenge)
			}
			return nil
		})
		if err == nil || attempt >= 2 || apperrors.FromError(err).Code != apperrors.CodeConflict {
			return err
		}
	}
}

// deleteExpiredLoginChallenge drops a challenge that the rolled back login
// transaction tried to clean up. Anything still valid is left untouched.
func (s *Service) deleteExpiredLoginChallenge(ctx context.Context, challengeID string) error {
	return s.UOW.WithinTransaction(tenantctx.System(ctx), func(ctx context.Context, tx appuow.UnitOfWork) error {
		challenge, err := tx.MfaChallenges().GetByID(ctx, challengeID)
		if err != nil {
			if apperrors.FromError(err).Code == apperrors.CodeNotFound {
				return nil
			}
			return err
		}
		if challenge == nil || challenge.ExpiresAt.After(s.Clock.Now()) {
			return nil
		}
		return tx.MfaChallenges().Delete(ctx, challenge.ID)
	})
}

func upgradePasswordAlgorithm(password string, credentials *userdomain.UserCredentials) (bool, error) {
	if credentials == nil {
		return false, nil
	}

	manager := cred.GetCredManager(hashArgon2ID)
	if manager == nil {
		return false, apperrors.NewInternal("argon2id credential manager unavailable")
	}

	newHash := manager.GetHashedPassword(password, "")
	if strings.TrimSpace(newHash) == "" {
		return false, apperrors.NewInternal("argon2id hash produced empty result")
	}

	now := time.Now()
	credentials.PasswordHash = newHash
	credentials.PasswordAlgo = hashArgon2ID
	credentials.PasswordUpdatedAt = &now

	return true, nil
}
