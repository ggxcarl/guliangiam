---
doc_id: GL-IAM-ADR-011
title: 高增长表时间分区
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/domain/partitioning, internal/platform/partitioning/advisor.go, internal/infra/postgres/partitioning/prober.go, contracts/registries/lifecycle.yaml, contracts/schema/60_audit.yaml, .trae/documents/sdlc-evidence/database.md]
classification: internal
---

# ADR-011：高增长表时间分区

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 区分容量探测、生命周期覆盖与真实分区实施 | 待评审 |

**决策状态：Target**——分区策略和只读容量 Advisor 存在，但声明中 `partition_by` 为 0，不能宣称任何高增长表已分区。

## 背景
审计记录、AI 用量、计量、Outbox/Webhook 等表持续增长。过早分区会增加主键、唯一约束、外键、RLS、迁移和归档复杂度；只建立 TTL 声明又不能控制物理膨胀。

## 决策
- 先落实生命周期、归档、保留期、索引和容量指标，再按真实数据量与查询证据逐表启用 PostgreSQL 声明式时间分区。
- 候选表由 partitioning 策略与生命周期注册表共同维护，至少覆盖审计、AI 用量/计量等高增长对象；令牌类表暂不进入分区候选，除非新证据触发复审。
- 启用前必须证明时间谓词可裁剪、主键/唯一约束包含分区键、外键与 RLS 可执行、在线迁移锁可接受、归档/摘除与恢复可回滚。
- 分区不是 MySQL/GaussDB/KingbaseES 的等价承诺；非 PG 方言不得忽略差异或静默生成不支持的对象。

## 理由与替代方案
按证据分区可避免为假想规模牺牲约束和可迁移性。完全不分区会使历史清理、VACUUM、索引维护和归档成本随增长恶化；立即对所有表分区则会把大量简单查询和外键置于复杂分区语义下。先归档再分区或两者并行，应由数据访问模式决定。

## 后果
未分区前需依靠批量删除、归档和容量告警控制增长；大表迁移可能需要维护窗口或逻辑复制。分区后跨时间唯一约束、查询未带时间条件和跨分区外键会成为限制，备份恢复也必须覆盖分区定义。

## 验证证据
- 代码事实：`internal/platform/partitioning/advisor.go`、`internal/infra/postgres/partitioning/prober.go`；策略 `Enabled=false` 不等于已实施。
- 结构事实：`contracts/schema/*.yaml` 与 `.trae/documents/sdlc-evidence/database.md` 的 `partition_by=0` 静态计数；以 `python3 scripts/gen_schema.py --check` 重新核对。
- 生命周期复验：`python3 scripts/check-lifecycle-coverage.py`。
- 单测/真实只读探测：`go test ./internal/platform/partitioning ./internal/infra/postgres/partitioning`；真实容量需隔离 PG 和目标规模数据。

## 复审条件
任一候选表达到容量/时延阈值，或需要归档整块历史数据时启动逐表评审。出口为 `EXPLAIN (ANALYZE, BUFFERS)` 裁剪证据、锁与迁移演练、归档恢复演练、回滚方案和目标方言验证，而非仅修改策略为 enabled。
