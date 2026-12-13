---
doc_id: GL-IAM-ADR-016
title: PostgreSQL RLS 多租户隔离
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/schema/00_infra.yaml, internal/infra/postgres/uow/uow.go, internal/platform/db/rls.go, internal/bootstrap/db_role_check.go, internal/infra/postgres/uow/rls_cross_integration_test.go, scripts/check-rls.sh]
classification: internal
---

# ADR-016：PostgreSQL RLS 多租户隔离

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留强制 RLS、非超级角色与逐表实机验证边界 | 待评审 |

**决策状态：Current**——PG 的 ENABLE/FORCE RLS、GUC、连接重置和 fail-closed 已接线；**Target**——目标版本、角色与全部策略的真实运行期矩阵；MySQL/国产库不得外推。

## 背景
应用层漏写 `organization_id` 是多租户数据泄露的高风险来源。RLS 提供第二道数据库强制边界，但只有非 owner、非 superuser、无 BYPASSRLS 的连接角色，以及正确的事务 GUC 和连接池重置，才能形成有效保证。

## 决策
- 租户表由声明层生成 `ENABLE` + `FORCE ROW LEVEL SECURITY` 和 `tenant_isolation` 策略；默认谓词为 super-admin GUC 或 `organization_id = current_organization_id()`，间接表使用经评审的 EXISTS 谓词。
- 普通事务使用 member 角色和可信 target org；无租户上下文时默认拒绝，system/super_admin 空组织仅允许内部显式流程。
- 连接池 AfterConnect 设置空角色/空组织，事务设置局部 GUC，归还连接重置；启动检查拒绝 superuser/BYPASSRLS 的运行角色或检查失败。
- 应用仍写显式租户谓词，RLS 不是跨租户授权或 ScopeAuthorizer 的替代品；跨租户 C1 目标精确过滤见 ADR-036。
- MySQL 使用显式 organization 过滤；KingbaseES/GaussDB 的能力声明不能替代实际 RLS 行为验证。

## 理由与替代方案
数据库策略即使在应用查询遗漏谓词时仍可过滤或拒绝，显著降低批量泄露风险。只靠应用层约定无法防住新仓储、复杂 JOIN 和原生维护 SQL；让应用使用 owner/superuser 会使 FORCE 之外的假设失效。完全为每租户建库/ schema 会扩大迁移和连接池成本，当前不采用。

## 后果
RLS 会影响后台系统任务、跨租户管理、外键检查和部分查询计划；祖先链等跨层级窄读需要受控 system 作用域，不能随意放宽为全表。策略错误可能表现为 0 行而非显式报错，测试必须同时覆盖可见与写入拒绝。

## 验证证据
- 代码事实：`00_infra.yaml`、`uow.go` 的 `setTenantContext`、`db_role_check.go`、`rls_cross_integration_test.go`。
- 静态复验：`bash scripts/check-rls.sh && python3 scripts/check-fk-coverage.py`。
- 隔离库复验：`POSTGRES_TEST_DSN='postgres://.../<新建隔离库>' go test -p=1 ./internal/infra/postgres/uow -run 'RLS|Tenant|Cross|FailsClosed' -count=1`。
- 必须另用非 superuser/BYPASSRLS 服务角色验证双租户 SELECT/INSERT/UPDATE/DELETE、WITH CHECK、池连接重置和跨租户 0 行/拒绝。

## 复审条件
更改 GUC 名称、角色模型、默认谓词、组织树数据面语义或引入租户集合时复审。国产库只有在目标兼容模式证明 RLS、函数、GUC、角色和事务行为后才能声称等价。
