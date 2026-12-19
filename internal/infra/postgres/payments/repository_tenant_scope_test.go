package payments

import (
	"context"
	"strings"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/payments"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertScopedQuery(t *testing.T, query string) {
	t.Helper()
	assert.True(t, strings.Contains(query, "organization_id = guliangiam.resolve_org_id"),
		"scoped by-ID SQL must carry the tenant predicate")
}

func TestAttemptsRepository_GetByIDForOrganization_PassesTrustedOrganization(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewAttemptsRepository(db)
	_, err := repo.GetByIDForOrganization(context.Background(), "attempt-1", "org-1")
	require.Error(t, err)
	assertScopedQuery(t, gotSQL)
	require.Len(t, gotArgs, 2)
	assert.Equal(t, "attempt-1", gotArgs[0])
	assert.Equal(t, "org-1", gotArgs[1])
}

func TestAttemptsRepository_ListByPaymentForOrganization_PassesTrustedOrganization(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRows(nil), nil
		},
	}
	repo := NewAttemptsRepository(db)
	_, err := repo.ListByPaymentForOrganization(context.Background(), "payment-1", "org-1")
	require.NoError(t, err)
	assertScopedQuery(t, gotSQL)
	require.Len(t, gotArgs, 2)
	assert.Equal(t, "payment-1", gotArgs[0])
	assert.Equal(t, "org-1", gotArgs[1])
}

func TestRefundsRepository_GetByIDForOrganization_PassesTrustedOrganization(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewRefundsRepository(db)
	_, err := repo.GetByIDForOrganization(context.Background(), "refund-1", "org-1")
	require.Error(t, err)
	assertScopedQuery(t, gotSQL)
	require.Len(t, gotArgs, 2)
	assert.Equal(t, "refund-1", gotArgs[0])
	assert.Equal(t, "org-1", gotArgs[1])
}

func TestRefundsRepository_TransitionStateFrom_NextStateIsNoop(t *testing.T) {
	call := 0
	db := &shared.MockDBTX{QueryRowFn: func(ctx context.Context, sqlText string, args ...any) pgx.Row {
		call++
		if call == 1 {
			assert.Contains(t, sqlText, "AND state=$3")
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		}
		now := time.Now()
		return shared.NewMockRow([]any{
			"refund-1", "org-1", "pay-1", "out-1", "stripe", "12.50", "USD", "",
			domain.RefundStateSucceeded, "ch-1", nil, nil, now, &now, now, now, int64(7),
		}, nil)
	}}
	repo := NewRefundsRepository(db)
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", State: domain.RefundStateFailed}
	changed, err := repo.TransitionStateFrom(context.Background(), refund, domain.RefundStateRequested)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, 2, call, "lost transition re-reads the authoritative scoped row")
}

func TestRefundsRepository_TransitionStateFrom_SameStateIsRevisionConflict(t *testing.T) {
	call := 0
	db := &shared.MockDBTX{QueryRowFn: func(ctx context.Context, sqlText string, args ...any) pgx.Row {
		call++
		if call == 1 {
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		}
		now := time.Now()
		return shared.NewMockRow([]any{
			"refund-1", "org-1", "pay-1", "out-1", "stripe", "12.50", "USD", "",
			domain.RefundStateRequested, "", nil, nil, now, nil, now, now, int64(6),
		}, nil)
	}}
	repo := NewRefundsRepository(db)
	refund := &domain.Refund{ID: "refund-1", OrganizationID: "org-1", State: domain.RefundStateSucceeded}
	_, err := repo.TransitionStateFrom(context.Background(), refund, domain.RefundStateRequested)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, int64(6), appErr.Meta["revision"])
}

func TestChannelConfigsRepository_GetByIDForOrganization_PassesTrustedOrganization(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewChannelConfigsRepository(db)
	_, err := repo.GetByIDForOrganization(context.Background(), "cfg-1", "org-1")
	require.Error(t, err)
	assertScopedQuery(t, gotSQL)
	require.Len(t, gotArgs, 2)
	assert.Equal(t, "cfg-1", gotArgs[0])
	assert.Equal(t, "org-1", gotArgs[1])
}

func TestChannelConfigsRepository_UpdateCarriesEntityOrganization(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			gotSQL = sql
			gotArgs = args
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewChannelConfigsRepository(db)
	err := repo.Update(context.Background(), newChannelConfigForTenantTest())
	require.NoError(t, err)
	assertScopedQuery(t, gotSQL)
	assert.Contains(t, gotSQL, "$9")
	require.Len(t, gotArgs, 9)
	assert.Equal(t, "org-1", gotArgs[8])
}

func TestChannelConfigsRepository_UpdateZeroRowsClassifiesRevision(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
			assert.Equal(t, QueryChannelConfigRevision, sql)
			return shared.NewMockRow([]any{int64(3)}, nil)
		},
	}
	repo := NewChannelConfigsRepository(db)
	cfg := newChannelConfigForTenantTest()
	err := repo.Update(context.Background(), cfg)
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, int64(3), appErr.Meta["revision"])
}

func TestReconRepository_UpdateBatchCarriesOrganization(t *testing.T) {
	var gotArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			assert.Equal(t, ReconBatchUpdate, sql)
			gotArgs = append([]any(nil), args...)
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewReconRepository(db)
	batch := &domain.ReconBatch{ID: "batch-1", OrganizationID: "org-1", Revision: 1}
	require.NoError(t, repo.UpdateBatch(context.Background(), batch))
	require.Len(t, gotArgs, 9)
	assert.Equal(t, "org-1", gotArgs[8])
	assert.Equal(t, int64(2), batch.Revision)
}

func newChannelConfigForTenantTest() *domain.PayChannelConfig {
	return &domain.PayChannelConfig{
		ID:             "cfg-1",
		OrganizationID: "org-1",
		Channel:        "alipay",
		Environment:    "production",
		Status:         "draft",
		Revision:       1,
	}
}

func TestReconRepository_GetBatchForOrganization_PassesTrustedOrganization(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		},
	}
	repo := NewReconRepository(db)
	_, err := repo.GetBatchForOrganization(context.Background(), "batch-1", "org-1")
	require.Error(t, err)
	assertScopedQuery(t, gotSQL)
	require.Len(t, gotArgs, 2)
	assert.Equal(t, "batch-1", gotArgs[0])
	assert.Equal(t, "org-1", gotArgs[1])
}

func TestReconRepository_ListItemsForOrganization_PassesTrustedOrganization(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		QueryFn: func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
			gotSQL = sql
			gotArgs = args
			return shared.NewMockRows(nil), nil
		},
	}
	repo := NewReconRepository(db)
	_, err := repo.ListItemsForOrganization(context.Background(), "batch-1", "org-1")
	require.NoError(t, err)
	assertScopedQuery(t, gotSQL)
	require.Len(t, gotArgs, 2)
	assert.Equal(t, "batch-1", gotArgs[0])
	assert.Equal(t, "org-1", gotArgs[1])
}

func TestReconRepository_ResolveItemForOrganization_CarriesTenantAndNotFound(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			gotSQL = sql
			gotArgs = args
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	}
	repo := NewReconRepository(db)
	err := repo.ResolveItemForOrganization(context.Background(), "item-1", "org-1", "ops")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
	assertScopedQuery(t, gotSQL)
	require.Len(t, gotArgs, 5)
	assert.Equal(t, "ops", gotArgs[0])
	assert.Equal(t, "item-1", gotArgs[3])
	assert.Equal(t, "org-1", gotArgs[4])
}
