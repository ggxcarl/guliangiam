package verifications

import (
	"context"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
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
