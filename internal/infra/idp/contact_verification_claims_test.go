package idp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOptionalBooleanClaimTriStateAndMalformedValues(t *testing.T) {
	claims := map[string]interface{}{
		"true_bool":    true,
		"false_bool":   false,
		"true_string":  "true",
		"false_string": "false",
		"nil_value":    nil,
		"bad_string":   "yes",
		"bad_number":   float64(0),
	}
	for _, key := range []string{"true_bool", "true_string"} {
		value, err := optionalBooleanClaim(claims, key)
		require.NoError(t, err)
		require.NotNil(t, value, key)
		assert.True(t, *value, key)
	}
	for _, key := range []string{"false_bool", "false_string"} {
		value, err := optionalBooleanClaim(claims, key)
		require.NoError(t, err)
		require.NotNil(t, value, key)
		assert.False(t, *value, key)
	}
	for _, key := range []string{"absent", "nil_value"} {
		value, err := optionalBooleanClaim(claims, key)
		require.NoError(t, err)
		assert.Nil(t, value, key)
	}
	for _, key := range []string{"bad_string", "bad_number"} {
		_, err := optionalBooleanClaim(claims, key)
		require.Error(t, err, key)
	}
}

func TestUserInfoFromOIDCClaimsPreservesExplicitVerification(t *testing.T) {
	info, err := userInfoFromOIDCClaims(map[string]interface{}{
		"sub": "subject-1", "email": "alice@example.test", "email_verified": false,
		"phone_number": "+8613800138000", "phone_number_verified": true,
	})
	require.NoError(t, err)
	require.NotNil(t, info.EmailVerified)
	assert.False(t, *info.EmailVerified)
	require.NotNil(t, info.PhoneVerified)
	assert.True(t, *info.PhoneVerified)

	legacy, err := userInfoFromOIDCClaims(map[string]interface{}{"sub": "subject-2"})
	require.NoError(t, err)
	assert.Nil(t, legacy.EmailVerified)
	assert.Nil(t, legacy.PhoneVerified)
}

func TestSAMLContactVerificationClaims(t *testing.T) {
	info, err := (&SAMLIdPProvider{}).GetUserInfo(context.Background(), &OAuthToken{
		AccessToken: "subject-1",
		Scope:       "email=alice@example.test|email_verified=false|phone=+8613800138000|phone_number_verified=true",
	})
	require.NoError(t, err)
	require.NotNil(t, info.EmailVerified)
	assert.False(t, *info.EmailVerified)
	require.NotNil(t, info.PhoneVerified)
	assert.True(t, *info.PhoneVerified)

	_, err = samlContactVerificationClaim(map[string]string{
		"email_verified": "false", "emailVerified": "true",
	}, "email_verified", "emailVerified")
	require.Error(t, err, "conflicting aliases must fail closed")
}

func TestAppleUserInfoPreservesEmailVerification(t *testing.T) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload, err := json.Marshal(map[string]interface{}{"sub": "apple-subject", "email": "alice@example.test", "email_verified": "false"})
	require.NoError(t, err)
	token := &OAuthToken{IDToken: header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"}
	info, err := (&AppleProvider{}).GetUserInfo(context.Background(), token)
	require.NoError(t, err)
	require.NotNil(t, info.EmailVerified)
	assert.False(t, *info.EmailVerified)
}

func TestBaseOAuthParseUserInfoPreservesVerificationClaims(t *testing.T) {
	provider := &BaseOAuthProvider{}
	info, err := provider.parseUserInfo([]byte(`{
		"sub":"subject-1",
		"email":"alice@example.test",
		"email_verified":false,
		"phone_number":"+8613800138000",
		"phone_verified":"true"
	}`))
	require.NoError(t, err)
	require.NotNil(t, info.EmailVerified)
	assert.False(t, *info.EmailVerified)
	require.NotNil(t, info.PhoneVerified)
	assert.True(t, *info.PhoneVerified)

	_, err = provider.parseUserInfo([]byte(`{"sub":"subject-1","email_verified":"yes"}`))
	require.Error(t, err, "a malformed present claim must not silently degrade to unknown")
}
