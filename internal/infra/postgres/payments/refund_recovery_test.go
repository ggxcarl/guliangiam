package payments

import (
	"context"
	"testing"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefundsRepository_ListProcessingAfterRequiresSystemScope(t *testing.T) {
	repo := NewRefundsRepository(nil)
	for name, ctx := range map[string]context.Context{
		"background": context.Background(),
		"strict": tenantctx.WithTenantScope(context.Background(),
			"01900000-0000-7000-8000-000000000200", "", tenantctx.TenantFilterStrict),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := repo.ListProcessingAfter(ctx, "", 10)
			require.Error(t, err)
			assert.Equal(t, apperrors.CodeForbidden, apperrors.FromError(err).Code)
		})
	}
}
