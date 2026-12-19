---
doc_id: GL-IAM-ADR-022
title: 声明式 Schema 唯一源与版本化迁移
version: 1.0.1
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/schema, scripts/schema_common.py, scripts/gen_schema.py, scripts/check-migrations.sh, scripts/check-schema-parity.py, internal/platform/db/migrate.go, db/postgresql, db/seeds/V1__guliangiam_seed_init.sql, .trae/documents/sdlc-evidence/database.md]
classification: internal
---

# ADR-022：声明式 Schema 唯一源与版本化迁移

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 按当前 V1–V28 证据、四方言生成和账本边界压缩重建 | 待评审 |
| 1.0.1 | 2026-12-15 | 架构负责人 | 登记 V31/V32 经单独批准的结构迁移内窄 DML 例外，不改变种子禁增版本规则 | 待评审 |

**决策状态：Current**——声明加载、隐式列补齐、四方言生成、PG 活动快照/增量链、配对回滚和校验和账本存在；**Target**——真实库升级/回滚、checksum 漂移与国产库基线的持续证据。

## 背景
手写全量 `CREATE IF NOT EXISTS` 无法可靠表达删除、改名、类型收紧和版本回答，也不能生成多方言 DDL、Go/TS 类型和数据字典。历史增量与声明双源会持续漂移；种子数据的幂等和外键业务键又属于执行期语义，不适合再引入声明层副本。

## 决策
1. `contracts/schema/*.yaml` 是表、列、键、索引、约束、RLS 和引用的唯一结构事实源；`00_infra.yaml` 管理函数、角色、扩展与全局 RLS。加载必须经 `schema_common.load_tables()` 补齐 `created_at`、`updated_at`、`deleted_at`、`revision`，不得只统计显式列。
2. DDL、迁移、回滚、embed 副本、Go/TS 结构类型和生成字典均为产物，禁止手改。改结构先改声明，再运行 `scripts/gen_schema.py` 和零差异门禁。
3. PostgreSQL 维护冻结 V1 基线及连续 V2+ 增量；相邻 `history/active/V{N}` 快照 diff 生成正/回滚，最新活动快照须与当前声明一致。删除表/列和无法无歧义转换的变更默认拒绝，改名须在 `contracts/schema/migrations/renames.yaml` 显式登记。
4. MySQL、KingbaseES、GaussDB/openGauss 从同一声明生成**当前态全量 V1**，不维护 PG 等价的 V2+ 升级链；不得把重渲染 V1 当作既有库升级脚本。
5. `guliangiam.schema_migrations` 以 `(kind, version)` 区分结构/数据迁移；迁移与账本行同事务，校验连续、重复、checksum、未知新版本和镜像新旧。生产禁止漂移修复，回滚仅由显式运维命令/流水线执行。
6. 种子唯一编写源为 `db/seeds/V1__guliangiam_seed_init.sql`，禁止新增种子版本；`internal/bootstrap/seed_sql/V2__admin_profile_enrich.sql` 是不可变历史 data-enrich 例外，不得编辑或新增 V3+。结构版本原则上只含 DDL；V31 租户列确定性回填与 V32 内置 `users/admin` 精确策略补齐是经单独批准、由声明层 `migration_backfill`/`migration_dml` 和迁移门禁限定的历史例外，不得推广为任意结构迁移业务 DML。
7. 主键由应用显式生成，不依赖库函数；FK 覆盖由 `referential-integrity.yaml` 与检查脚本裁决，生命周期由 `lifecycle.yaml` 管理，注册表本身不是清理执行器。

## 理由与替代方案
声明层使 FK、RLS、唯一谓词、类型映射和生成物可在连库前静态校验；版本账本回答“库处于何版本”并阻止旧镜像误跑。手写迁移会形成第二结构源，ORM AutoMigrate 不可控，种子声明化则重复表达只能由真实重放证明的幂等语义。

## 后果
结构变更需同时提交声明、快照、迁移、回滚、类型和注册表 diff；破坏性删除必须先有保留/备份方案。生成器不能证明 SQL 在目标库可执行，parity 也不能证明仓储 SQL 或运行期权限正确。既有非 PG 库和手工导入的国产库尚无统一账本基线。

## 验证证据
- 登记实测：`.trae/documents/sdlc-evidence/database.md` 记录四方言 `gen_schema --check`、parity、FK 与生命周期 PASS；本轮未复跑，声明计数也不是数据库目录实测。
- 复验：`for d in postgresql mysql kingbasees gaussdb; do python3 scripts/gen_schema.py --dialect "$d" --check || exit; done`。
- 结构门禁：`bash scripts/check-migrations.sh && python3 scripts/check-active-schema-history.py && python3 scripts/check-fk-coverage.py && python3 scripts/check-lifecycle-coverage.py`。
- 隔离 PG：`ALLOW_SCHEMA_RESET=1 DATABASE_URL='postgres://.../<隔离库>' BOOTSTRAP_ADMIN_PASSWORD='<测试口令>' bash scripts/dev/validate_schema_replay.sh`，再执行 `go run ./cmd/migrate status`；禁止指向开发库。

## 复审条件
出现 diff 无法表达的数据迁移/分区演进、区域级结构差异、新方言或既有非 PG 库升级承诺时复审。改变已应用迁移、V2 data-enrich 或生产 checksum 策略须单独批准并保留备份/回滚证据。
