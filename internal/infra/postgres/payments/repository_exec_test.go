package payments

import (
	"context"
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

var fixedReceiptTime = time.Date(2026, 10, 27, 10, 0, 0, 0, time.UTC)

func TestPayments_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestPayments_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Payment{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestPayments_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Payment{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestPayments_Update(t *testing.T) {
	var capturedSQL string
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			capturedArgs = args
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.Payment{
		ID: "test-1", OrganizationID: "org-1",
		ChannelOrderNo: "CH-001", AttemptCount: 3,
		LastErrorCode: "E_TIMEOUT", LastErrorMessage: "gateway timeout",
	}
	err := repo.Update(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
	assert.Contains(t, capturedSQL, "organization_id = guliangiam.resolve_org_id($14)")
	assert.Contains(t, capturedSQL, "channel_order_no=$15")
	assert.Contains(t, capturedSQL, "attempt_count=$16")
	assert.Contains(t, capturedSQL, "last_error_code=$17")
	assert.Contains(t, capturedSQL, "last_error_message=$18")
	require.Len(t, capturedArgs, 18)
	assert.Equal(t, "org-1", capturedArgs[13])
	assert.Equal(t, "CH-001", capturedArgs[14])
	assert.Equal(t, 3, capturedArgs[15])
	assert.Equal(t, "E_TIMEOUT", capturedArgs[16])
	assert.Equal(t, "gateway timeout", capturedArgs[17])
}

func TestPayments_Update_ZeroRowsIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Update(t.Context(), &domain.Payment{ID: "test-1", OrganizationID: "org-1"})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestPayments_UpdateExpectedRevisionUsesPrecondition(t *testing.T) {
	var capturedSQL string
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL, capturedArgs = sql, args
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewRepository(db)
	err := repo.UpdateExpectedRevision(t.Context(), &domain.Payment{
		ID: "test-1", OrganizationID: "org-1", Revision: 4,
	})
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "AND revision=$19")
	require.Len(t, capturedArgs, 19)
	assert.EqualValues(t, 3, capturedArgs[18])
}

func TestPayments_UpdateExpectedRevisionStaleReturnsCurrentRevision(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
		QueryRowFn: func(ctx context.Context, sql string, args ...any) pgx.Row {
			return shared.NewMockRow([]any{int64(9)}, nil)
		},
	}
	repo := NewRepository(db)
	err := repo.UpdateExpectedRevision(t.Context(), &domain.Payment{
		ID: "test-1", OrganizationID: "org-1", Revision: 4,
	})
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.EqualValues(t, 9, appErr.Meta["revision"])
}

func TestPayments_Update_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.Payment{ID: "test-1"}
	err := repo.Update(t.Context(), item)
	assert.Error(t, err)
}

func TestPayments_Delete(t *testing.T) {
	var capturedSQL string
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			capturedArgs = args
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1", "org-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
	assert.Contains(t, capturedSQL, "organization_id = guliangiam.resolve_org_id($2)")
	require.Len(t, capturedArgs, 2)
	assert.Equal(t, "test-1", capturedArgs[0])
	assert.Equal(t, "org-1", capturedArgs[1])
}

func TestPayments_Delete_ForeignOrganizationIsNotFound(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("DELETE 0"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1", "org-1")
	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}

func TestPayments_Delete_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.Delete(t.Context(), "test-1", "org-1")
	assert.Error(t, err)
}

func TestCallbackReceiptsRepository_OrganizationLookupAndCAS(t *testing.T) {
	t.Run("organization lookup binds trusted tenant", func(t *testing.T) {
		var gotSQL string
		var gotArgs []any
		db := &shared.MockDBTX{QueryRowFn: func(_ context.Context, query string, args ...any) pgx.Row {
			gotSQL, gotArgs = query, args
			return shared.NewMockRow(nil, pgx.ErrNoRows)
		}}
		repo := NewCallbackReceiptsRepository(db)
		_, err := repo.GetByPayloadHashForOrganization(t.Context(), "org-1", "alipay", "sha-256")
		require.Error(t, err)
		assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
		assert.Equal(t, ReceiptGetByPayloadSHA256ForOrganization, gotSQL)
		assert.Equal(t, []any{"org-1", "alipay", "sha-256"}, gotArgs)
	})

	for _, tc := range []struct {
		name        string
		rows        int64
		wantChanged bool
	}{
		{name: "revision matches", rows: 1, wantChanged: true},
		{name: "concurrent writer won", rows: 0, wantChanged: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotArgs []any
			db := &shared.MockDBTX{ExecFn: func(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
				assert.Equal(t, ReceiptUpdateExpectedRevision, query)
				gotArgs = args
				return pgconn.NewCommandTag("UPDATE 1"), nil
			}}
			if tc.rows == 0 {
				db.ExecFn = func(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
					assert.Equal(t, ReceiptUpdateExpectedRevision, query)
					gotArgs = args
					return pgconn.NewCommandTag("UPDATE 0"), nil
				}
			}
			repo := NewCallbackReceiptsRepository(db)
			rec := &domain.CallbackReceipt{
				ID: "receipt-1", OrganizationID: "org-1", ProcessState: domain.ReceiptStateAccepted,
				UpdatedAt: fixedReceiptTime, Revision: 3,
			}
			changed, err := repo.UpdateExpectedRevision(t.Context(), rec)
			require.NoError(t, err)
			assert.Equal(t, tc.wantChanged, changed)
			assert.Equal(t, []any{domain.ReceiptStateAccepted, (*string)(nil), (*string)(nil), (*[]byte)(nil), (*string)(nil), fixedReceiptTime, "receipt-1", "org-1", int64(3)}, gotArgs)
			wantRevision := int64(3)
			if tc.wantChanged {
				wantRevision = 4
			}
			assert.Equal(t, wantRevision, rec.Revision)
		})
	}
}

func TestCallbackReceiptsRepository_UpdateExpectedRevisionErrors(t *testing.T) {
	rec := &domain.CallbackReceipt{ID: "receipt-1", OrganizationID: "org-1", Revision: 1}
	t.Run("raw event marshal", func(t *testing.T) {
		rec.RawEvent = map[string]any{"bad": make(chan int)}
		_, err := NewCallbackReceiptsRepository(&shared.MockDBTX{}).UpdateExpectedRevision(t.Context(), rec)
		require.Error(t, err)
	})
	t.Run("exec", func(t *testing.T) {
		rec.RawEvent = nil
		db := &shared.MockDBTX{ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		}}
		_, err := NewCallbackReceiptsRepository(db).UpdateExpectedRevision(t.Context(), rec)
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestCallbackReceiptsRepository_CreateUsesAuditFields(t *testing.T) {
	var capturedArgs []any
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			assert.Equal(t, ReceiptInsert, sql)
			capturedArgs = args
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewCallbackReceiptsRepository(db)
	rec := &domain.CallbackReceipt{
		ID: "receipt-1", OrganizationID: "org-1", Channel: "alipay",
		PayloadSHA256: "sha256", Payload: []byte("payload"),
		ReceivedAt: fixedReceiptTime, ProcessState: domain.ReceiptStateReceived,
		CreatedAt: fixedReceiptTime, UpdatedAt: fixedReceiptTime.Add(time.Second), Revision: 1,
	}
	require.NoError(t, repo.Create(t.Context(), rec))
	require.Len(t, capturedArgs, 16)
	assert.Equal(t, rec.CreatedAt, capturedArgs[13])
	assert.Equal(t, rec.UpdatedAt, capturedArgs[14])
	assert.Equal(t, int64(1), capturedArgs[15])
	assert.NotEqual(t, rec.ID, capturedArgs[15])
}
