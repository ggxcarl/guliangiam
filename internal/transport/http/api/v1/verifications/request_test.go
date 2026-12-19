package verifications

import (
	"context"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrustedVerificationOrganizationIgnoresEmptyAndUsesScope(t *testing.T) {
	orgID, ok := trustedVerificationOrganization(context.Background())
	assert.False(t, ok)
	assert.Empty(t, orgID)

	ctx := tenantctx.WithTenantScope(context.Background(), "01900000-0000-7000-8000-000000000001", "acme", tenantctx.TenantFilterOptional)
	orgID, ok = trustedVerificationOrganization(ctx)
	assert.True(t, ok)
	assert.Equal(t, "01900000-0000-7000-8000-000000000001", orgID)
}

func TestTrustedBindingUserID(t *testing.T) {
	userID, err := trustedBindingUserID(context.Background(), "login")
	require.NoError(t, err)
	assert.Empty(t, userID)

	_, err = trustedBindingUserID(context.Background(), "contact_binding")
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeUnauthorized, apperrors.FromError(err).Code)

	ctx := authtransport.WithSessionContext(context.Background(), authtransport.SessionContext{UserID: "user-a"})
	userID, err = trustedBindingUserID(ctx, " CONTACT_BINDING ")
	require.NoError(t, err)
	assert.Equal(t, "user-a", userID)
}

func TestSendVerificationCodeRequest_Fields(t *testing.T) {
	t.Run("full_fields", func(t *testing.T) {
		req := SendVerificationCodeRequest{
			OrganizationID: "org-001",
			Type:           "email",
			Recipient:      "user@example.com",
		}

		assert.Equal(t, "org-001", req.OrganizationID)
		assert.Equal(t, "email", req.Type)
		assert.Equal(t, "user@example.com", req.Recipient)
	})
}

func TestVerifyCodeRequest_Fields(t *testing.T) {
	t.Run("full_fields", func(t *testing.T) {
		req := VerifyCodeRequest{
			Type:      "sms",
			Recipient: "+1234567890",
			Code:      "123456",
			ClientIP:  "192.168.1.1",
		}

		assert.Equal(t, "sms", req.Type)
		assert.Equal(t, "+1234567890", req.Recipient)
		assert.Equal(t, "123456", req.Code)
		assert.Equal(t, "192.168.1.1", req.ClientIP)
	})
}

func TestListVerificationsRequest_Fields(t *testing.T) {
	t.Run("full_fields", func(t *testing.T) {
		req := ListVerificationsRequest{
			Page:           1,
			PageSize:       20,
			OrganizationID: "org-001",
			Type:           "email",
			Status:         "pending",
			Recipient:      "user@example.com",
		}

		assert.Equal(t, 1, req.Page)
		assert.Equal(t, "pending", req.Status)
	})
}
