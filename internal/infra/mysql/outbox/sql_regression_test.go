package outbox

import (
	"strings"
	"testing"
)

// TestMarkDeadLetterCopiesOrganizationID 回归：MySQL 镜像同样必须复制
// organization_id（OPEN-API-37 下不宣称可用，但 SQL 语义保持与 Postgres 对齐）。
func TestMarkDeadLetterCopiesOrganizationID(t *testing.T) {
	insertLine := "id, organization_id, aggregate_type, aggregate_id, event_type, event_id, payload, headers"
	selectLine := "SELECT source.id, source.organization_id, source.aggregate_type, source.aggregate_id, source.event_type, source.id, source.payload, source.headers"

	if !strings.Contains(sqlMarkDead_Letter, insertLine) {
		t.Fatalf("dead letter INSERT 列清单缺少 organization_id: %s", sqlMarkDead_Letter)
	}
	if !strings.Contains(sqlMarkDead_Letter, selectLine) {
		t.Fatalf("dead letter SELECT 未按源表逐列复制 organization_id 等字段: %s", sqlMarkDead_Letter)
	}
	if !strings.Contains(sqlMarkDead_Letter, "ON DUPLICATE KEY UPDATE `outbox_dead_letters`.`id` = `outbox_dead_letters`.`id`") {
		t.Fatalf("dead letter 必须使用 MySQL 后缀冲突子句: %s", sqlMarkDead_Letter)
	}
	if strings.Contains(sqlMarkDead_Letter, "INSERT IGNORE") {
		t.Fatalf("DoNothing 方言片段是前缀，不能拼在 SELECT 之后: %s", sqlMarkDead_Letter)
	}
}
