---
doc_id: GL-IAM-ADR-017
title: 领域事件与事件总线边界
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/auditoutbox/embed.go, internal/platform/outbox, internal/bootstrap/wire_outbox.go, cmd/outbox-worker/main.go, contracts/registries/open-items.yaml, docs/architecture/data-flow-and-integration.md]
classification: internal
---

# ADR-017：领域事件与事件总线边界

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确事件是 Outbox payload，不引入事件溯源 | 待评审 |

**决策状态：Current**——事件注册、Outbox 持久化和部分 handler 存在；**Target**——完整 schema 兼容、重放/去重和消费者覆盖；**Open**——投递故障矩阵见 `OPEN-API-106`。

## 背景
用户创建、会话撤销、策略变化、支付状态和 AI 用量需要通知审计、Webhook、SSF、SCIM 与计量等下游。若各消费者在请求事务内直接执行，会产生耦合和部分成功；若把事件当作当前状态唯一来源，又会引入事件溯源的重建和版本治理成本。

## 决策
- 领域事件是带类型、版本、聚合、组织和发生时间的 Outbox payload；Outbox 是其事务投递机制，不是第二套独立事件总线。
- 事件与业务事实、审计在同一事务写入；消费者按 event ID、聚合版本或业务幂等键处理，允许重复、乱序和延迟。
- 事件用于通知、集成和最终一致的跨上下文副作用，不替代用户、会话、订单、支付等当前状态表，不做事件溯源。
- 事件 schema 变更保持向后兼容，敏感字段最小化；密钥、令牌、完整个人信息不得进入 payload 或日志。
- 主进程和独立 worker 的 handler 注册差异必须在部署清单显式化；未注册 handler 的事件不能被视为已消费。

## 理由与替代方案
复用 Outbox 降低双写和基础设施复杂度，同时保留未来接入 Kafka 的可能。独立消息总线直接发布仍有提交后丢失窗口；事件溯源要求全部状态可重建、快照和长期 schema 演进，超出当前需求。同步事件链则把外部可用性放大到认证和支付请求。

## 后果
消费者需要自行处理重复、乱序、死信和补偿；事件积压会延迟通知和计量。payload 演进和下游契约需要版本治理，Outbox 清理不能早于超过最大重试/保留要求。跨域强一致不能靠“最终会有事件”口头保证。

## 验证证据
- 代码事实：`internal/platform/auditoutbox`、`internal/platform/outbox`、`internal/bootstrap/wire_outbox.go`、`cmd/outbox-worker/main.go`。
- 复验：`go test ./internal/platform/outbox ./internal/app/webhooks ./internal/outbound/... -run 'Event|Handler|Idempot|Retry' -count=1`。
- 契约检查：`python3 scripts/check-registry-sync.py --strict` 与 `bash scripts/check-generated-zero-diff.sh`。
- 故障证据需覆盖重复投递、worker 崩溃、租约过期、下游 5xx、死信重放和乱序；本轮未执行。

## 复审条件
引入 Kafka/Schema Registry、事件溯源、跨区域事件复制或要求严格顺序时复审。新增事件不得绕过 schema/敏感字段评审和消费者注册核对。
