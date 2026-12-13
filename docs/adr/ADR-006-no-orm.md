---
doc_id: GL-IAM-ADR-006
title: pgx/raw SQL 而非 ORM
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [go.mod, internal/infra/postgres/users/sql.go, internal/infra/postgres/shared/optimistic_lock.go, internal/infra/mysql/uow/uow.go, scripts/check-layers.sh, docs/database/logical-model.md]
classification: internal
---

# ADR-006：pgx/raw SQL 而非 ORM

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留显式 SQL、事务和扫描映射决策 | 待评审 |

**决策状态：Current**——PG 使用 pgx/v5 与显式 SQL，MySQL 使用 `database/sql`；复杂查询性能证据仍按场景补齐。

## 背景
IAM 查询涉及 RLS GUC、行锁、递归组织、条件消费、乐观锁、部分索引和审计链。通用 ORM 的隐式更新、事务传播和迁移行为可能掩盖关键谓词，也不利于精确审查租户条件与 SQL 性能。

## 决策
- PostgreSQL 仓储使用 pgxpool/pgx.Tx 与参数化 SQL；MySQL 独立实现使用 `*sql.DB`/`*sql.Tx`，不复用 PG 占位符或方言片段。
- SQL 仅放在 Infra 及获豁免的平台维护作业；App、Transport、Domain 不出现非测试 SQL 字面量。
- 仓储显式选择列、扫描行并处理 NULL；更新必须携带租户、资源状态和所需 revision/状态谓词，区分 404、409、412 与幂等结果。
- 动态排序、过滤和表/列片段只能来自白名单；禁止把用户输入直接拼接为 SQL。
- 不用 ORM AutoMigrate 管理结构；结构演进遵守 ADR-022。

## 理由与替代方案
显式 SQL 让事务、锁、`RETURNING`、`SKIP LOCKED`、`ON CONFLICT` 和执行计划可直接审查，避免 ORM 生成不可控更新。替代方案“全量 ORM”降低简单 CRUD 代码量，却牺牲方言与并发控制；“query builder + 隐式迁移”仍会形成第二结构源。重复 mapper 的成本由生成类型、静态检查和集成测试约束。

## 后果
列变更需要同步声明、扫描目标和测试；漏列/错列可能在运行时才暴露。SQL 方言复制增加维护成本，schema parity 不能证明仓储 SQL 正确。复杂查询需保存 `EXPLAIN (ANALYZE, BUFFERS)` 与数据规模，而不是只凭索引声明判断性能。

## 验证证据
- 代码事实：`internal/infra/postgres/**`、`internal/infra/mysql/**`、`internal/infra/postgres/shared/optimistic_lock.go`。
- 静态复验：`bash scripts/check-layers.sh`，并执行 `python3 scripts/check-sql-columns.py`（若目标分支脚本入口以此名称提供）与 `bash scripts/check-migrations.sh`。
- 集成复验：`go test ./internal/infra/postgres/users ./internal/infra/postgres/payments`，真实 DSN 使用隔离库并 `-p=1`。
- `OPEN-API-103` 保持 open：部分通用 CRUD、跨实例竞争和前端 412 处理尚未形成全仓闭环。

## 复审条件
引入新的持久化范式、查询语言或 ORM，或出现重复 SQL 已明显损害一致性时复审。任何为通过测试而删除租户谓词、放宽 CAS 或屏蔽扫描错误的做法都不被视为有效修复。
