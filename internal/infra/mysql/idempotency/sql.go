package idempotency

import (
	"github.com/guliangiam/guliangiam/internal/infra/dialect"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
)

// MySQL 8.4+ SQL for idempotency_keys.
// Mirrors internal/infra/postgres/idempotency/sql.go.

const (
	QueryGetByScopeKey = `
			SELECT id, organization_id, scope, idempotency_key,
			       request_method, request_path, request_hash,
			       status, response_status, response_body, content_type,
			       completed_at, expires_at, created_at
			FROM idempotency_keys
			WHERE scope = ? AND idempotency_key = ? AND expires_at > NOW()
			LIMIT 1`

	QueryDeleteExpiredByKey = `
			DELETE FROM idempotency_keys
			WHERE scope = ? AND idempotency_key = ? AND expires_at <= NOW()`

	// QueryReacquireFailed atomically transfers a failed same-hash row back to
	// its owner. A concurrent loser reads the winner's in_progress/succeeded row.
	QueryReacquireFailed = `
				UPDATE idempotency_keys
				SET status = 'in_progress', request_method = ?, request_path = ?, request_hash = ?,
				    response_status = NULL, response_body = NULL, content_type = NULL,
				    completed_at = NULL, expires_at = DATE_ADD(NOW(), INTERVAL 24 HOUR), updated_at = NOW()
				WHERE scope = ? AND idempotency_key = ? AND status = 'failed' AND expires_at > NOW()`

	QueryComplete = `
			UPDATE idempotency_keys
			SET status = ?, response_status = ?, response_body = ?,
			    content_type = ?,
			    completed_at = NOW(), updated_at = NOW()
			WHERE id = ? AND status = 'in_progress'`
)

// QueryTryAcquire — 方言敏感：UPSERT DoNothing 经 mysqlshared.Dialect.Upsert 生成
// MySQL 无 RETURNING，调用方需在 Execute 后 SELECT 回读
var QueryTryAcquire = `
			INSERT INTO idempotency_keys
					(id, organization_id, scope, idempotency_key,
					 request_method, request_path, request_hash,
					 status, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'in_progress', DATE_ADD(NOW(), INTERVAL 24 HOUR))
` + mysqlshared.Dialect.Upsert(dialect.DialectUpsert{DoNothing: true}, nil) + `
`

// QueryDeleteExpired removes expired idempotency rows in bounded batches.

const QueryDeleteExpired = `
		DELETE FROM idempotency_keys
		WHERE expires_at < ?
		ORDER BY expires_at
		LIMIT ?
	`
