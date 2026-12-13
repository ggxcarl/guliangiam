---
doc_id: GL-IAM-ADR-023
title: 多方言抽象与 MySQL/国产库支持边界
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/bootstrap/wire_db.go, internal/infra/dialect/kingbase.go, internal/infra/dialect/gaussdb.go, internal/infra/postgres/shared/dialect.go, internal/infra/mysql/uow/uow.go, contracts/registries/open-items.yaml, .trae/documents/sdlc-evidence/database.md]
classification: internal
---

# ADR-023：多方言抽象与 MySQL/国产库支持边界

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确 OPEN-API-105/106 与 Gauss/Kingbase 的未注入反证 | 待评审 |

**决策状态：Current**——PG 唯一产品基线，MySQL 独立镜像可启动；**Open**——`OPEN-API-105/106` 均未关闭；**Target**——GaussDB/openGauss/KingbaseES 仅为 PG 复用部分适配，完整应用兼容未证实。

## 背景
共享 Repository 端口不能消除方言差异。历史 MySQL 仓储曾按过时 users 宽表编写，真实请求出现未知列；“服务可启动”“DDL 可生成”“少量 sqlmock 通过”都不能证明组合根、跨租户、后台任务和故障恢复等价。国产库还存在 PG 协议兼容与实际 SQL/RLS 行为不一致的问题。

## 决策
1. **PostgreSQL 是唯一产品、安全与升级基线**：完整迁移史、RLS、审计链、角色检查和恢复承诺以 PG 为准。
2. **MySQL 是受证据约束的 infra 镜像方言**：使用 `database/sql`、独立 UoW/SQL 和显式 organization 谓词，不承诺 RLS、合规审计哈希链或平台管理全能力；不支持项必须明确 unavailable。
3. **启用靠运行期证据**：`mysqlusers.Preflight` 等 schema/仓储一致性探针失败时受控拒绝启动；新增/修改 MySQL SQL 至少补真实 MySQL 8.4 的读、写、拒绝路径。`OPEN-API-105` 跟踪组合根、DPoP/region/crypto、其他模块跨租户矩阵和仅 PG 启动的支付 query/reconcile scheduler。
4. **Outbox 独立验收**：MySQL 单事务领取、租约回收和 owner/revision fencing 不等于死锁、断连、未知提交或生产双实例通过；`OPEN-API-106` 保持 open。
5. **GaussDB/openGauss/KingbaseES 定性为 PG 复用部分适配**：驱动归入 pgx，复用 PG UoW/仓储，DDL 复用 PG 渲染；商业 GaussDB、社区 openGauss、Kingbase 各兼容模式不得互相替代验收。
6. **不得误读 Dialect 能力表**：`wireDeps()` 构造并记录 `d`，但没有赋给 `postgres/shared.Dialect`；生产该单例仍是 `PostgresDialect`，只有测试替换入口。因此 Kingbase `RLS=false` 不会自动触发应用层降级或拒绝启动，Cast/ArrayLiteral 也未通过此接线生效。
7. 冻结新增数据库产品和全量仓储复制；允许不扩张支持面的缺陷修复与单一最小 IAM 闭环验证。MySQL/国产库 V1 重渲染均不是既有库增量升级方案。

## 理由与替代方案
保留 MySQL 可验证迁移可行性和独立 SQL 能力，但不支付“全功能等价”的无限成本；冻结扩张可避免在缺少客户/合规需求时复制仓储。让 MySQL 成为第二主库会弱化 RLS 与审计链；仅凭编译或 CI DDL 宣称国产库适配会制造虚假交付承诺；直接修改稳定 PG 仓储适配所有方言会增加主基线风险。

## 后果
MySQL 部署的支付后台、跨租户与审计能力必须按开放项单独披露；国产库手工导入当前态后，若没有结构 1..N 和数据账本，默认严格完整性检查可能拒绝启动。能力声明、实际接线和运行期保障必须分开审查。

## 验证证据
- 代码事实：`wire_db.go` 的 `dialect.New` 与 PG/MySQL UoW 分支；`postgres/shared/dialect.go` 的生产默认值；`kingbase.go`、`gaussdb.go`；`wire_commerce_workers.go` 的 MySQL scheduler 跳过。
- 静态复验：`for d in postgresql mysql kingbasees gaussdb; do python3 scripts/gen_schema.py --dialect "$d" --check || exit; done`。
- MySQL 隔离复验：`MYSQL_DSN='user:pass@tcp(...)/<隔离库>_verify' go test ./internal/infra/mysql -run TestMySQLSchemaAndB2BRuntime -count=1`，并运行目标仓储与真实 HTTP 矩阵。
- 国产库出口：精确版本/模式下完成 DDL 两次、catalog、真实服务启动、非超级角色、RLS 双租户、登录/读写、事务/审计/Outbox、迁移账本与备份恢复；openGauss/Kingbase 的 DDL CI 不替代这些步骤。

## 复审条件
仅在明确商业项目与完整证据齐备后扩大支持矩阵；任何“完整适配/可部署候选”结论须按 database.md 的分级出口逐项满足。关闭 105/106 只能依据各自 `close_condition`，不得用国产库或其他 OPEN 的证据替代。
