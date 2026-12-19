---
doc_id: GL-IAM-ADR-003
title: Casbin 与租户边界分工
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/bootstrap/chi.go, internal/transport/http/api/v1/auth/auth_middleware.go, internal/transport/http/api/v1/auth/context.go, internal/platform/scopeauthorizer/allow_if_scoped.go, internal/infra/casbin/manager.go, internal/app/rebac/evaluator.go]
classification: internal
---

# ADR-003：Casbin 与租户边界分工

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 重建认证、Casbin、ReBAC、Scope 与 RLS 的职责边界 | 待评审 |

**决策状态：Current**——认证、Casbin、Scope 和租户链已接线；**Open**——敏感操作 AAL2/scope 执行点缺口见 `OPEN-API-108`，不得据此宣称全部高危操作已完成 step-up。

## 背景
粗粒度角色权限、对象级关系、租户范围和数据库行安全回答不同问题。若由 Casbin 单独识别组织归属，或让请求中的 `organizationId` 决定信任域，跨租户伪造和越权将不可避免。

## 决策
- 先验证会话/令牌、用户状态、路由权限与 CSRF，再解析可信租户；query/body/header/path 中的组织字段只作为目标输入，不是信任根。
- Casbin 负责主体到资源/动作的端点级策略；manager 为 nil、Enforce 错误、主体为空或解析失败均 fail-closed。
- Casbin allow 后可叠加 ReBAC，ReBAC deny 覆盖 allow，引擎/namespace 故障返回 503；ReBAC 不替代租户隔离。
- ScopeAuthorizer 决定平台管理员跨租户范围、成员关系、active scope 与高风险 operation ticket；TenantFilter 和 PG RLS 再限定数据面。
- 业务状态、资源归属和禁用/删除仍由应用与仓储校验；公开、自助和标准协议端点走显式独立分支。

## 理由与替代方案
分层 PEP/PDP 使角色、关系、scope 和行过滤可独立测试，任何单点误配都不至于直接形成全库旁路。替代方案“Casbin 承担所有对象和租户判断”会膨胀策略且依赖不可信输入；“只靠 RLS”无法表达动作、审批和 scope；“ReBAC 替换 Casbin”会扩大迁移面并模糊端点权限。

## 后果
调用链较长，权限缓存、组织解析和策略故障会影响可用性；必须保留拒绝审计与可定位错误。平台管理员无 target 的全租户总览仍是已登记的残余旁路。MySQL 无 RLS，更依赖显式谓词和跨租户回归。

## 验证证据
- 代码事实：`internal/bootstrap/chi.go` 中间件顺序；`auth.TrustedOrganizationID`；`allow_if_scoped.go`；`auth_middleware.go` 的 fail-closed 分支。
- 目标复验：`go test ./internal/transport/http/api/v1/auth ./internal/platform/scopeauthorizer ./internal/bootstrap -run 'Authorization|Tenant|Scope|Route' -count=1`。
- 跨租户仓储用例按域运行，并以隔离 PG/MySQL 分别取证；历史测试存在不等于当前所有模块矩阵完成。
- `OPEN-API-107` 的组织移动全矩阵和 `OPEN-API-108` 的敏感操作保证仍开放；`OPEN-API-42` 已关闭的只是 C1 特定范围。

## 复审条件
改变授权顺序、引入多租户集合 scope、收紧无 target 平台管理员总览、启用高危操作 AAL2 或替换策略引擎时复审。任何安全默认值收紧和错误契约变更须单独批准。
