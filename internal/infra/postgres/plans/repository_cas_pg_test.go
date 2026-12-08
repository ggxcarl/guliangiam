package plans

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/plans"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// TestPlanRevisionCASPostgres is opt-in evidence for the atomic WHERE guard.
// GIAM_TEST_PG_DSN must point to an already-migrated disposable database whose
// role bypasses FORCE RLS. The fixture removes only its own organization.
func TestPlanRevisionCASPostgres(t *testing.T) {
	dsn := os.Getenv("GIAM_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("GIAM_TEST_PG_DSN is not set; skipping real PostgreSQL plan CAS test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(new(string)))

	orgID := uuid.NewString()
	slug := "cas-plan-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name) VALUES ($1::uuid, $2, $3)`, orgID, slug, "CAS plan fixture")
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.plans WHERE organization_id=$1::uuid`, orgID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM guliangiam.organizations WHERE id=$1::uuid`, orgID)
	})

	plan := &domain.Plan{
		ID: uuid.NewString(), OrganizationID: orgID, Name: "cas-plan", DisplayName: "CAS Plan",
		Currency: "CNY", Period: "monthly", State: domain.StateDraft,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), Revision: 1,
	}
	require.NoError(t, NewRepository(pool).Create(ctx, plan))

	loaded, err := NewRepository(pool).GetByID(ctx, plan.ID, orgID)
	require.NoError(t, err)
	winner := *loaded
	winner.DisplayName = "winner"
	winner.UpdatedAt = time.Now().UTC()
	winner.Revision++
	require.NoError(t, NewRepository(pool).Update(ctx, &winner))

	stale := *loaded
	stale.DisplayName = "stale"
	stale.UpdatedAt = time.Now().UTC()
	stale.Revision++
	err = NewRepository(pool).Update(ctx, &stale)
	var appErr *apperrors.Error
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	assert.Equal(t, int64(2), appErr.Meta["revision"])

	current, err := NewRepository(pool).GetByID(ctx, plan.ID, orgID)
	require.NoError(t, err)
	assert.Equal(t, "winner", current.DisplayName)
	assert.Equal(t, int64(2), current.Revision)

	foreign := *loaded
	foreign.OrganizationID = uuid.NewString()
	foreign.Revision++
	err = NewRepository(pool).Update(ctx, &foreign)
	require.True(t, errors.As(err, &appErr))
	assert.Equal(t, apperrors.CodeNotFound, appErr.Code)
}
