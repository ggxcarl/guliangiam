package outbox

import (
	"context"
	"testing"
	"time"

	"github.com/guliangiam/guliangiam/internal/infra/postgres/shared"
	platformoutbox "github.com/guliangiam/guliangiam/internal/platform/outbox"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarkSuccessRejectsLostLease(t *testing.T) {
	db := &shared.MockDBTX{ExecFn: func(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
		assert.Equal(t, []any{"evt-1", fixedLeaseTime, "worker-old", int64(4)}, args)
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}}
	repo := NewRepository(db, nil)
	err := repo.MarkSuccess(context.Background(), "evt-1", "worker-old", 4, fixedLeaseTime)
	require.ErrorIs(t, err, platformoutbox.ErrLeaseLost)
}

func TestMarkRetryRejectsLostLease(t *testing.T) {
	db := &shared.MockDBTX{ExecFn: func(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
		assert.Equal(t, "evt-1", args[0])
		assert.Equal(t, "worker-old", args[3])
		assert.Equal(t, int64(4), args[4])
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}}
	repo := NewRepository(db, nil)
	err := repo.MarkRetry(context.Background(), "evt-1", "worker-old", 4, "temporary", fixedLeaseTime, fixedLeaseTime)
	require.ErrorIs(t, err, platformoutbox.ErrLeaseLost)
}

var fixedLeaseTime = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
