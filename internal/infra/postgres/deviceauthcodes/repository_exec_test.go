package deviceauthcodes

import (
	"context"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeviceauthcodes_NewRepository(t *testing.T) {
	db := &shared.MockDBTX{}
	repo := NewRepository(db)
	assert.NotNil(t, repo)
}

func TestDeviceauthcodes_Create(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.DeviceAuthCode{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "INSERT")
}

func TestDeviceauthcodes_Create_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.DeviceAuthCode{ID: "test-1"}
	err := repo.Create(t.Context(), item)
	assert.Error(t, err)
}

func TestDeviceauthcodes_UpdateVerification(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	repo := NewRepository(db)

	item := &domain.DeviceAuthCode{ID: "test-1"}
	err := repo.UpdateVerification(t.Context(), item)
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "UPDATE")
}

func TestDeviceauthcodes_UpdateVerification_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	item := &domain.DeviceAuthCode{ID: "test-1"}
	err := repo.UpdateVerification(t.Context(), item)
	assert.Error(t, err)
}

func TestDeviceauthcodes_DeleteByDeviceCode(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteByDeviceCode(t.Context(), "test-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestDeviceauthcodes_DeleteByDeviceCode_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteByDeviceCode(t.Context(), "test-1")
	assert.Error(t, err)
}

func TestDeviceauthcodes_ConsumeVerifiedByDeviceCode(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		tag     string
		changed bool
	}{
		{name: "one row consumed", tag: "DELETE 1", changed: true},
		{name: "concurrent loser or stale state consumes zero", tag: "DELETE 0", changed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var capturedSQL string
			var capturedArgs []any
			db := &shared.MockDBTX{ExecFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
				capturedSQL, capturedArgs = sql, args
				return pgconn.NewCommandTag(tc.tag), nil
			}}
			changed, err := NewRepository(db).ConsumeVerifiedByDeviceCode(t.Context(), "device-1", "client-1", now)
			require.NoError(t, err)
			assert.Equal(t, tc.changed, changed)
			assert.Contains(t, capturedSQL, "verified = TRUE")
			assert.Contains(t, capturedSQL, "expires_at > $3")
			assert.Equal(t, []any{"device-1", "client-1", now}, capturedArgs)
		})
	}
}

func TestDeviceauthcodes_ConsumeVerifiedByDeviceCode_Error(t *testing.T) {
	db := &shared.MockDBTX{ExecFn: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.CommandTag{}, assert.AnError
	}}
	changed, err := NewRepository(db).ConsumeVerifiedByDeviceCode(t.Context(), "device-1", "client-1", time.Now())
	assert.ErrorIs(t, err, assert.AnError)
	assert.False(t, changed)
}

func TestDeviceauthcodes_DeleteByUserCode(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteByUserCode(t.Context(), "test-1")
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestDeviceauthcodes_DeleteByUserCode_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	err := repo.DeleteByUserCode(t.Context(), "test-1")
	assert.Error(t, err)
}

func TestDeviceauthcodes_DeleteExpired(t *testing.T) {
	var capturedSQL string
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}
	repo := NewRepository(db)

	_, err := repo.DeleteExpired(t.Context())
	require.NoError(t, err)
	assert.Contains(t, capturedSQL, "DELETE")
}

func TestDeviceauthcodes_DeleteExpired_Error(t *testing.T) {
	db := &shared.MockDBTX{
		ExecFn: func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, assert.AnError
		},
	}
	repo := NewRepository(db)

	_, err := repo.DeleteExpired(t.Context())
	assert.Error(t, err)
}
