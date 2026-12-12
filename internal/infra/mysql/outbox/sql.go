package outbox

import (
	"fmt"

	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
)

// PG → MySQL 转换规则：
//   $1..$N → ?（占位符）
//   guliangiam.table → `table`（无 schema 前缀）
//   now() → NOW()（统一）
//   方言敏感片段通过 mysqlshared.Dialect 生成（Upsert / ForUpdateSkipLocked / ...）

var (
	// sqlInsert — 业务事务内写入 outbox 行（非方言敏感）
	sqlInsert = `
INSERT INTO ` + "`outbox`" + ` (
    id, organization_id, aggregate_type, aggregate_id, event_type,
    event_version, payload, headers, status, attempts, max_attempts,
    available_at, created_at, updated_at, revision
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW(), 1)
`

	// sqlLockBatch_Pick — 在当前事务内选中并锁定待领取/租约过期的行。
	// 第一个参数是 TTL 微秒数，最后一个参数是 LIMIT；FOR UPDATE SKIP LOCKED
	// 必须与后续 UPDATE/回读处于同一事务和连接，否则行锁无法保护领取过程。
	sqlLockBatch_Pick = `
SELECT id
FROM ` + "`outbox`" + `
WHERE (status = 'pending' AND available_at <= NOW(6))
   OR (status = 'processing'
       AND (locked_at IS NULL OR locked_at < DATE_SUB(NOW(6), INTERVAL ? MICROSECOND)))
ORDER BY created_at ASC
LIMIT ?
` + mysqlshared.Dialect.ForUpdateSkipLocked() + `
`

	// sqlLockBatch_Update — 锁 picked 行（非方言敏感）
	sqlLockBatch_Update = `
UPDATE ` + "`outbox`" + `
SET
    status      = 'processing',
    locked_by   = ?,
    locked_at   = NOW(6),
    updated_at  = NOW(6),
    revision    = revision + 1
WHERE id IN (__PICKED_IDS__)
`

	// sqlLockBatch_Select — 取回已锁行（非方言敏感）
	sqlLockBatch_Select = `
SELECT id, organization_id, aggregate_type, aggregate_id, event_type,
       event_version, payload, headers, status, attempts, max_attempts,
       available_at, locked_by, locked_at, processed_at, last_error,
       created_at, updated_at, revision
FROM ` + "`outbox`" + `
WHERE id IN (__PICKED_IDS__)
`

	sqlMarkSuccess = `
UPDATE ` + "`outbox`" + `
SET status = 'succeeded',
    processed_at = ?,
    updated_at = NOW(),
    revision = revision + 1
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'
`

	sqlMarkRetry = `
UPDATE ` + "`outbox`" + `
SET
    status       = 'pending',
    attempts     = attempts + 1,
    last_error   = ?,
    available_at = ?,
    updated_at   = NOW(),
    revision     = revision + 1
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'
`

	// sqlMarkDead_Letter — 原子 INSERT dead letter（方言敏感：冲突静默跳过 → Upsert DoNothing）
	// 用 Sprintf 拼装（而非 + 号拼接）以显式区分「静态表名」与「运行时方言片段」，
	// 两者都不来自调用方输入。
	sqlMarkDead_Letter = fmt.Sprintf(`
INSERT INTO %s
    (id, organization_id, aggregate_type, aggregate_id, event_type, event_id, payload, headers,
     status, attempts, last_error, dead_at)
SELECT source.id, source.organization_id, source.aggregate_type, source.aggregate_id, source.event_type, source.id, source.payload, source.headers,
       'dead', source.attempts, ?, ?
FROM %s AS source
WHERE source.id = ? AND source.locked_by = ? AND source.revision = ? AND source.status = 'processing'
%s
`, "`outbox_dead_letters`", "`outbox`",
		"ON DUPLICATE KEY UPDATE `outbox_dead_letters`.`id` = `outbox_dead_letters`.`id`")

	sqlMarkDead_Outbox = `
UPDATE ` + "`outbox`" + `
SET status = 'dead',
    last_error = ?,
    updated_at = NOW(),
    revision = revision + 1
WHERE id = ? AND locked_by = ? AND revision = ? AND status = 'processing'
`
)
