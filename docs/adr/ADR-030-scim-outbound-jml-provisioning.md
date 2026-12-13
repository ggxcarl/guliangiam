---
doc_id: GL-IAM-ADR-030
title: SCIM 出站与 JML 身份生命周期编排
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/scim, internal/app/jml/orchestrator.go, cmd/scim-reconcile/main.go, internal/transport/http/api/v1/scim/routes.go, internal/outbound/ssf/handler.go, contracts/schema/80_governance.yaml]
classification: internal
---

# ADR-030：SCIM 出站与 JML 身份生命周期编排

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 区分入站服务端、出站投递、对账和 JML 全链路 | 待评审 |

**决策状态：Current**——入站 SCIM Users/Groups、出站 handler、期望态 diff、报告持久化和 CLI 存在；**Target**——下游兼容性、死信/重放、JML 全链路和外部供给/回收证据。

## 背景
企业身份生命周期要求 Joiner/Mover/Leaver 在本地、下游 SaaS 和目录间一致。请求路径内同步推送会因外部不可用导致注册失败；只依赖事件又会产生漂移，因此需要 Outbox 投递与定期 expected-state 对账共同构成闭环。

## 决策
- 入站 SCIM 服务端支持标准 User/Group 资源、过滤、分页、PATCH、ServiceProviderConfig/Schemas，并使用 SCIM 专用错误响应，不混用管理面错误契约。
- 出站以版本化领域事件进入统一 Outbox/Worker，不在用户写请求内同步调用下游；重试、速率、死信和人工重放沿用 ADR-008。
- 连接器凭据信封加密，出站目标经 SSRF 管控；字段映射、externalId、组成员关系和停用语义需可审计。
- 对账拉取下游 User/Group，与 expected state 比较 missing/extra/attribute/state/member mismatch，报告持久化；自动修复与人工处置必须区分。
- JML 编排组织加入、移动、离开及会话/令牌/权限联动；本地事务提交不等于所有下游已完成，需跟踪每个副作用状态。

## 理由与替代方案
Outbox 解决本地提交与外部请求的双写窗口，对账修复丢失事件、人工修改和漂移。请求内同步推送放大外部故障；只做定期全量同步时效不足；为每个厂商写独立生命周期工作流会重复建设。SCIM 标准接口覆盖通用 SaaS，特殊连接器可走适配器。

## 后果
下游可能重复接收创建/更新，必须以 externalId/event ID 幂等；组成员和分页边界容易产生部分失败。对账报告可能含个人信息，需要访问控制和保留期。JML 跨系统失败需要补偿、重试和人工台账，不能宣称强一致。

## 验证证据
- 代码事实：`internal/app/scim`、`internal/app/jml/orchestrator.go`、`cmd/scim-reconcile/main.go`、SCIM 路由与报告表。
- 复验：`go test ./internal/app/scim ./internal/app/jml ./internal/transport/http/api/v1/scim -count=1`。
- 出站/对账：`go run ./cmd/scim-reconcile --help` 核对当前参数后，对隔离下游执行 dry-run、分页、漂移、报告落库和重放。
- 外部 IdP/SaaS 的真实兼容性未逐一验证；完整 JML 还需覆盖 HR/目录触发、禁用、会话撤销和下游回收。

## 复审条件
引入新的供给协议、自动修复策略、HR 权威源或跨区域身份复制时复审。将外部系统设为身份权威、删除本地租户边界或跳过 SoD 必须重新裁决。
