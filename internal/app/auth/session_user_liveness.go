package auth

import (
	"context"
	"strings"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	sessiondomain "github.com/guliangiam/guliangiam/internal/domain/sessions"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// validateSessionUserLiveness closes the gap left by eager session revocation:
// a user disabled/locked/deleted through SCIM, directory sync, a direct status
// patch or a partially failed revocation must not retain a valid cookie. The
// read is explicitly scoped to the session's organization and runs in the same
// transaction as session/policy resolution.
func validateSessionUserLiveness(ctx context.Context, tx appuow.UnitOfWork, session *sessiondomain.Session) error {
	if session == nil || strings.TrimSpace(session.UserID) == "" || strings.TrimSpace(session.OrganizationID) == "" {
		return apperrors.NewUnauthorized("session user is unavailable")
	}
	if tx.Users() == nil {
		return apperrors.NewUnavailable("user liveness lookup is unavailable")
	}
	users := tx.Users()
	var (
		user *userdomain.User
		err  error
	)
	if liveness, ok := users.(userdomain.LivenessRepository); ok {
		user, err = liveness.GetLivenessByIDForOrganization(ctx, session.UserID, session.OrganizationID)
	} else {
		user, err = users.GetByIDForOrganization(ctx, session.UserID, session.OrganizationID)
	}
	if err != nil {
		if apperrors.FromError(err).Code == apperrors.CodeNotFound {
			return apperrors.NewUnauthorized("session user is unavailable")
		}
		return err
	}
	if user == nil || user.OrganizationID != session.OrganizationID || user.SoftDeleted() ||
		!isUserAllowedToLogin(user.Status, user.IsForbidden) {
		return apperrors.NewUnauthorized("session user is inactive")
	}
	return nil
}

func validateAccountUserActive(user *userdomain.User) error {
	if user == nil || user.SoftDeleted() || !isUserAllowedToLogin(user.Status, user.IsForbidden) {
		return apperrors.NewUnauthorized("user account is inactive")
	}
	return nil
}
