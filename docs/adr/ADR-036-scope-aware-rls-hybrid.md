---
doc_id: GL-IAM-ADR-036
title: Scope-aware RLS 混合模式 C1
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/tenantctx/scope.go, internal/platform/scopeauthorizer/allow_if_scoped.go, internal/transport/http/middleware/tenant_resolution.go, internal/infra/postgres/uow/rls_cross_integration_test.go, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-036：Scope-aware RLS 混合模式 C1

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留 C1 已闭环范围及 C1b、C2、票据审批未决边界 | 待评审 |

**决策状态：Current**——C1 的单一 target 精确过滤、ScopeAuthorizer 和旁路审计已落地，`OPEN-API-42` 仅按其范围关闭；**Open**——无 target 全租户总览、高危操作票据产品闭环和多租户集合仍需独立裁决。

## 背景
平台管理员和跨租户运维需要有限访问，而普通租户必须被 RLS 限制在本组织。若一旦识别为 platform admin 就使用空组织 super_admin，会把“指定一个目标租户”的合法运维扩大为全库可读；若直接允许请求字段决定 target，又可伪造跨租户。

## 决策
- 保留 `app.current_role` 与 `app.current_organization_id` GUC 及现有 RLS 谓词，不引入租户数组或新的 `tenant_mode`。
- 显式跨租户仅在 ScopeAuthorizer 批准后进入 `TenantFilterCross`：role 固定 member，org 为单一、非空、已验证 target；target 无法解析时 fail-closed，不回退全库。
- `auth.TrustedOrganizationID` 只返回受信会话/scope/target；请求中的 organizationId 不能覆盖它。MySQL 继续使用显式 organization 谓词，不获得 RLS 等价承诺。
- `TenantFilterSystem` 仅限 Worker、迁移和内部框架入口，不得由 HTTP 直接设置；HTTP 无 target 的平台管理员全租户路径保留 super_admin 总览并写授权审计，Worker/system 记录集中启动 scope 事件。
- 多租户集合 C2/B、scoped admin 默认仅看 scope 的 C1b 不在本 ADR 内；高危跨租户写的 operation ticket 判定保留，但产品内申请/审批/消费闭环未完成。

## 理由与替代方案
C1 以最小改动把显式跨租户收敛为单目标，避免重写全部策略；保留无 target 总览避免破坏平台运营，但明确其残余风险。直接上 scope 数组会改变 GUC、生成器和全部策略；每次跨租户都使用 super_admin 则违反最小权限；完全禁止跨租户又使受控运维无法进行。

## 后果
同一请求仍只能访问一个租户，需要聚合多租户的控制台/任务必须显式逐租户执行。无 target 平台管理员仍是全库旁路，审计不能替代收紧授权。MySQL 的安全性依赖每个仓储谓词；跨租户高风险操作可能因没有可用审批 UI 而被安全拒绝。

## 验证证据
- 代码事实：`tenantctx` cross 分支、`allow_if_scoped.go`、`tenant_resolution.go`、PG `rls_cross_integration_test.go`。
- 复验：`go test ./internal/platform/scopeauthorizer ./internal/transport/http/middleware ./internal/infra/postgres/uow -run 'Cross|Scope|Tenant|Bypass' -count=1`。
- 真实 PG 需用非超级角色覆盖 cross 只见 target、写他租户拒绝/0 行、空 target 失败、system 与无 scope 行为；MySQL 另跑跨组织 HTTP/path-ID 矩阵。
- 开放边界：`OPEN-API-42` 的关闭不覆盖 C1b/C2；高危票据端到端 surface 仍 open，任何新增路由/权限点须单独授权。

## 复审条件
产品承诺多租户集合、收紧平台管理员默认总览、开放票据申请审批 UI 或改变 system 入口时复审。不得把 C1 的单 target 实现扩展成隐式多租户数组而不更新 Schema、RLS 和测试。
