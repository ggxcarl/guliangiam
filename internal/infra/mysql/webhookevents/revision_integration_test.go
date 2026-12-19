package webhookevents_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	domain "github.com/guliangiam/guliangiam/internal/domain/webhookevents"
	mysqlwebhookevents "github.com/guliangiam/guliangiam/internal/infra/mysql/webhookevents"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

func TestWebhookEventUpdateCASMySQL(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL webhook event CAS evidence")
	}
	if !strings.Contains(dsn, "_verify") {
		t.Skip("refusing webhook event CAS test: database name must contain _verify")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.PingContext(ctx))

	orgID, webhookID, eventID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, err = db.ExecContext(ctx, `INSERT INTO organizations (id, slug, display_name, status, created_at, updated_at, revision)
VALUES (?, ?, 'Webhook CAS org', 'active', NOW(6), NOW(6), 1)`, orgID, "wh-cas-"+orgID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO webhooks (id, organization_id, name, url, secret, is_enabled, created_at, updated_at, revision)
VALUES (?, ?, 'cas-webhook', 'https://example.invalid/hook', 'synthetic-secret', true, NOW(6), NOW(6), 1)`, webhookID, orgID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO webhook_events (id, webhook_id, event_type, payload, status, retry_count, created_at, updated_at, revision)
VALUES (?, ?, 'test.event', JSON_OBJECT(), 'pending', 0, NOW(6), NOW(6), 1)`, eventID, webhookID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM webhook_events WHERE id=?", eventID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM webhooks WHERE id=?", webhookID)
		_, _ = db.ExecContext(context.Background(), "DELETE FROM organizations WHERE id=?", orgID)
	})

	repo := mysqlwebhookevents.NewRepository(db)
	event := &domain.WebhookEvent{ID: eventID, Status: "delivered", ResponseCode: 200, Revision: 1, UpdatedAt: time.Now().UTC()}
	require.NoError(t, repo.Update(ctx, event))
	require.EqualValues(t, 2, event.Revision)

	stale := &domain.WebhookEvent{ID: eventID, Status: "failed", Revision: 1, UpdatedAt: time.Now().UTC()}
	err = repo.Update(ctx, stale)
	appErr := apperrors.FromError(err)
	require.Equal(t, apperrors.CodePreconditionFailed, appErr.Code)
	require.EqualValues(t, 2, appErr.Meta["revision"])
}
