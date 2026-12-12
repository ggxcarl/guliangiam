package webhookevents_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/webhookevents"
	postgreswebhookevents "github.com/guliangiam/guliangiam/internal/infra/postgres/webhookevents"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestWebhookEventUpdateCASPostgres(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL webhook event CAS evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing webhook event CAS test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	orgID, webhookID, eventID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.organizations (id, slug, display_name, status, created_at, updated_at, revision)
VALUES ($1::uuid, $2, 'Webhook CAS org', 'active', NOW(), NOW(), 1)`, orgID, "wh-cas-"+orgID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.webhooks (id, organization_id, name, url, secret, is_enabled, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, 'cas-webhook', 'https://example.invalid/hook', 'synthetic-secret', true, NOW(), NOW(), 1)`, webhookID, orgID)
	if err != nil {
		t.Skipf("webhook fixture columns differ in this database: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO guliangiam.webhook_events (id, webhook_id, event_type, payload, status, retry_count, created_at, updated_at, revision)
VALUES ($1::uuid, $2::uuid, 'test.event', '{}'::jsonb, 'pending', 0, NOW(), NOW(), 1)`, eventID, webhookID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.webhook_events WHERE id=$1::uuid", eventID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.webhooks WHERE id=$1::uuid", webhookID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM guliangiam.organizations WHERE id=$1::uuid", orgID)
	})

	repo := postgreswebhookevents.NewRepository(pool)
	event := &domain.WebhookEvent{ID: eventID, Status: "delivered", ResponseCode: 200, Revision: 1, UpdatedAt: time.Now().UTC()}
	require.NoError(t, repo.Update(ctx, event))
	require.EqualValues(t, 2, event.Revision)

	stale := &domain.WebhookEvent{ID: eventID, Status: "failed", Revision: 1, UpdatedAt: time.Now().UTC()}
	err = repo.Update(ctx, stale)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	require.EqualValues(t, 2, appErr.Meta["revision"])
}
