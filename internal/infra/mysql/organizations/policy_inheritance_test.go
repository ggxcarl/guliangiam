package organizations

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	domain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	platformdb "github.com/guliangiam/guliangiam/internal/platform/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepositoryListPolicyInheritance(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryListPolicyInheritance)).
		WithArgs(testOrgID).
		WillReturnRows(sqlmock.NewRows([]string{"policy_key", "mode", "source_organization_id"}).
			AddRow("mfaItems", "lock", nil).
			AddRow("passwordPolicy", "override", "parent-org"))

	rules, err := NewRepository(db).ListPolicyInheritance(context.Background(), testOrgID)
	require.NoError(t, err)
	require.Len(t, rules, 2)
	assert.Equal(t, domain.PolicyInheritanceRule{PolicyKey: "mfaItems", Mode: domain.PolicyModeLock}, rules[0])
	assert.Equal(t, domain.PolicyInheritanceRule{
		PolicyKey: "passwordPolicy", Mode: domain.PolicyModeOverride, SourceOrganizationID: "parent-org",
	}, rules[1])
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRepositoryListPolicyInheritanceQueryError(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryListPolicyInheritance)).
		WithArgs(testOrgID).
		WillReturnError(errors.New("policy store unavailable"))

	_, err := NewRepository(db).ListPolicyInheritance(context.Background(), testOrgID)
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestParentPolicyChainMySQLIsSameRootAndNarrow(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if strings.TrimSpace(dsn) == "" {
		t.Skip("MYSQL_DSN is required for real MySQL parent policy evidence")
	}
	normalized, err := platformdb.NormalizeMySQLDSN(dsn)
	require.NoError(t, err)
	cfg, err := mysqlDriver.ParseDSN(normalized)
	require.NoError(t, err)
	if !strings.HasSuffix(cfg.DBName, "_verify") {
		t.Skipf("refusing parent-policy writes against %q; database must end in _verify", cfg.DBName)
	}
	db, err := sql.Open("mysql", normalized)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	require.NoError(t, db.PingContext(ctx))
	var currentDB string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&currentDB))
	require.Equal(t, cfg.DBName, currentDB)

	ids := []string{uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
	parents := []any{nil, ids[0], ids[1], nil}
	for i, id := range ids {
		_, err := db.ExecContext(ctx,
			`INSERT INTO organizations (id, parent_id, slug, display_name, status) VALUES (?, ?, ?, ?, 'active')`,
			id, parents[i], "parent-policy-"+id, "Parent policy verify")
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM organizations WHERE id IN (?, ?, ?, ?)`, ids[2], ids[1], ids[0], ids[3])
	})

	repo := NewRepository(db)
	snapshot, err := repo.GetMFAPolicyOrganization(ctx, ids[1])
	require.NoError(t, err)
	assert.Equal(t, ids[0], snapshot.ParentID)

	nodes, err := repo.ListOrganizationTopology(ctx, ids[0])
	require.NoError(t, err)
	byID := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = struct{}{}
	}
	assert.Contains(t, byID, ids[0])
	assert.Contains(t, byID, ids[1])
	assert.Contains(t, byID, ids[2])
	assert.NotContains(t, byID, ids[3], "other roots must be filtered before the HTTP response")
}
