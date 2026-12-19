---
doc_id: GL-IAM-ADR-002
title: PostgreSQL 作为身份事实源
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [go.mod, contracts/schema/00_infra.yaml, internal/infra/postgres/uow/uow.go, internal/platform/db/migrate.go, docs/database/persistence-portability.md, .trae/documents/sdlc-evidence/database.md]
classification: internal
---

# ADR-002：PostgreSQL 作为身份事实源

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确 PG 唯一产品基线及 MySQL/国产库证据边界 | 待评审 |

**决策状态：Current**——PostgreSQL 是唯一产品、安全与升级基线；MySQL 镜像和 PG 复用候选不改变该结论。

## 背景
用户、组织、应用、策略、会话、令牌、一次性认证状态和审计需要事务、外键、条件更新、备份恢复与租户强制隔离。缓存、外部 IdP 和目录都可能暂时不可用，不能与主数据库并列成为不可裁决的权威源。

## 决策
- PostgreSQL 承载 IAM、AI、Commerce 的当前事务事实；结构由 `contracts/schema/*.yaml` 声明，PG 维护 V1 与连续增量迁移、配对回滚和校验和账本。
- 核心写入通过 UoW 和同一事务 DBTX；普通事务设置租户 GUC，连接池采用无上下文默认拒绝，RLS 是应用过滤之外的数据库强制层。
- Redis 只保存可重建缓存、限流、短期挑战或派生会话视图；外部 IdP/LDAP 是联邦或同步来源，不取代本系统内的授权、会话和审计事实。
- `DB_DRIVER=mysql` 走独立 `database/sql` 镜像；GaussDB/openGauss/KingbaseES 复用 pgx/PG 仓储仅属部分适配，均不是第二产品基线。

## 理由与替代方案
单库 ACID 简化令牌消费、会话撤销、支付状态、审计与 Outbox 的原子性。多存储并列权威会产生跨库一致性和备份拼接问题；让外部 IdP 成为唯一事实源则无法独立承载本产品的租户策略、协议授权与审计。接受 PG 的 HA、容量和升级责任，比模糊多主事实更可控。

## 后果
PG 不可用时核心认证与管理写入不可用；必须连接池治理、备份恢复、索引容量和迁移演练。MySQL 无同等 RLS，需显式 `organization_id` 谓词，且其 V1 只是当前态全量基线。国产库的真实方言、账本与 RLS 行为不得由 PG 结果外推。

## 验证证据
- 代码事实：`internal/bootstrap/wire_db.go` 的 pgx/MySQL 分支；`internal/infra/postgres/uow/uow.go` 的事务与 `setTenantContext`；`internal/platform/db/migrate.go` 的 `(kind, version)` 账本。
- 结构复验：`python3 scripts/gen_schema.py --dialect postgresql --check && bash scripts/check-migrations.sh`。
- 隔离库复验：`POSTGRES_TEST_DSN='postgres://.../<新建隔离库>' go test -p=1 ./internal/infra/postgres/uow`；禁止指向开发库。
- 证据边界：`.trae/documents/sdlc-evidence/database.md` 记录静态事实和登记实测；本轮未连接数据库。`OPEN-API-105/106` 保持 open。

## 复审条件
引入经批准的多区域写事实源、外部托管身份权威、PG 无法满足的容量/可用性目标，或正式提升其他数据库为产品基线时复审。任何变更都须同时裁决事务、RLS、迁移账本、备份恢复和审计链。
