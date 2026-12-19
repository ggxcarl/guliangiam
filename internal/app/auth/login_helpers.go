package auth

import (
	"fmt"
	"strings"

	"github.com/guliangiam/guliangiam/cred"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func stringConfigValue(config map[string]any, key string) string {
	if config == nil {
		return ""
	}
	value, ok := config[key]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return strings.TrimSpace(fmt.Sprint(typed))
	}
}

// verifyPassword is the single local-password gate. A credential row only
// proves a local password when PasswordHash is non-empty; the algorithm column
// selects a verifier but can never make an empty hash or an external-source
// marker (ldap/plain/unknown) pass. Legacy verifiers are accepted read-only so
// an existing hash can be upgraded to argon2id after successful verification
// (see upgradePasswordAlgorithm).
func verifyPassword(password, algorithm, passwordHash string) error {
	credentials := userdomain.UserCredentials{
		PasswordAlgo: algorithm,
		PasswordHash: passwordHash,
	}
	passwordType, ok := credentials.PasswordVerificationAlgorithm()
	if !ok {
		return apperrors.NewUnauthorized("password sign in is unavailable")
	}

	manager := cred.GetCredManager(passwordType)
	if manager == nil {
		return apperrors.NewUnauthorized("password sign in is unavailable")
	}

	if !manager.IsPasswordCorrect(password, passwordHash, "") {
		return apperrors.NewUnauthorized("invalid username or password")
	}

	return nil
}
