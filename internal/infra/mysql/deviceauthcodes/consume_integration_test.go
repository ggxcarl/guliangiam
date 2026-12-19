package deviceauthcodes

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeviceAuthCodeConsumeMySQLIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("MYSQL_DSN"))
	if dsn == "" {
		t.Skip("MYSQL_DSN is required for real MySQL device-code consume evidence")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var database string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "verify") && !strings.Contains(database, "integration")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_verify or integration database", database)
	}

	repo := NewRepository(db)
	now := time.Now().UTC().Truncate(time.Second)
	runPrefix := "it-dev-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, "DELETE FROM `device_auth_codes` WHERE device_code LIKE ?", runPrefix+"%")
	})
	newEntry := func(label string, verified bool, expiresAt time.Time) *domain.DeviceAuthCode {
		return &domain.DeviceAuthCode{
			ID: uuid.NewString(), DeviceCode: runPrefix + "-" + label, UserCode: runPrefix + "-" + label,
			ClientID: "it-device-client", Scope: "openid", ExpiresAt: expiresAt,
			PollIntervalSec: 5, Verified: verified, CreatedAt: now, UpdatedAt: now, Revision: 1,
		}
	}

	t.Run("unverified null IDs round trip and verification update", func(t *testing.T) {
		entry := newEntry("roundtrip", false, now.Add(time.Hour))
		require.NoError(t, repo.Create(ctx, entry))
		got, err := repo.GetByDeviceCode(ctx, entry.DeviceCode)
		require.NoError(t, err)
		assert.Empty(t, got.UserID)
		assert.Empty(t, got.OrganizationID)
		assert.False(t, got.Verified)

		got.Verified = true
		verifiedAt := now
		got.VerifiedAt = &verifiedAt
		got.UpdatedAt = now
		require.NoError(t, repo.UpdateVerification(ctx, got))
		changed, err := repo.ConsumeVerifiedByDeviceCode(ctx, entry.DeviceCode, entry.ClientID, now)
		require.NoError(t, err)
		assert.True(t, changed)
		_, err = repo.GetByDeviceCode(ctx, entry.DeviceCode)
		assert.Error(t, err)
	})

	for _, tc := range []struct {
		name     string
		verified bool
		expires  time.Time
		clientID string
	}{
		{name: "wrong client", verified: true, expires: now.Add(time.Hour), clientID: "other-client"},
		{name: "not verified", verified: false, expires: now.Add(time.Hour), clientID: "it-device-client"},
		{name: "expired", verified: true, expires: now.Add(-time.Minute), clientID: "it-device-client"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := newEntry(strings.ReplaceAll(tc.name, " ", "-"), tc.verified, tc.expires)
			require.NoError(t, repo.Create(ctx, entry))
			changed, err := repo.ConsumeVerifiedByDeviceCode(ctx, entry.DeviceCode, tc.clientID, now)
			require.NoError(t, err)
			assert.False(t, changed)
		})
	}

	t.Run("concurrent consumers exactly one wins", func(t *testing.T) {
		entry := newEntry("concurrent", true, now.Add(time.Hour))
		require.NoError(t, repo.Create(ctx, entry))
		const workers = 8
		start := make(chan struct{})
		results := make(chan bool, workers)
		errs := make(chan error, workers)
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				changed, err := repo.ConsumeVerifiedByDeviceCode(ctx, entry.DeviceCode, entry.ClientID, now)
				if err != nil {
					errs <- err
					return
				}
				results <- changed
			}()
		}
		close(start)
		wg.Wait()
		close(results)
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
		wins := 0
		for changed := range results {
			if changed {
				wins++
			}
		}
		assert.Equal(t, 1, wins)
	})
}
