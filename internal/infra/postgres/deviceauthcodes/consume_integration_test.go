//go:build integration

package deviceauthcodes

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/deviceauthcodes"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeviceAuthCodeConsumeIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN is required for real PostgreSQL device-code consume evidence")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, pool.Ping(ctx))
	var database string
	require.NoError(t, pool.QueryRow(ctx, "SELECT current_database()").Scan(&database))
	if database == "guliangiam" || (!strings.Contains(database, "integration") && !strings.HasSuffix(database, "_verify")) {
		t.Fatalf("refusing non-isolated database %q; use a dedicated *_integration or *_verify database", database)
	}

	repo := NewRepository(pool)
	now := time.Now().UTC()
	runPrefix := "it-dev-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM \"guliangiam\".device_auth_codes WHERE device_code LIKE $1", runPrefix+"%")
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
		// Keep user/org NULL here so this case needs no foreign-key fixtures;
		// trusted ID binding is covered by application/HTTP tests.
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
