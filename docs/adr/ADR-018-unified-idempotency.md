---
doc_id: GL-IAM-ADR-018
title: 统一幂等性与一次性状态消费
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/middleware/idempotency.go, internal/bootstrap/chi.go, web/src/shared/api/http.ts, internal/infra/mysql/idempotency/sql.go, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-018：统一幂等性与一次性状态消费

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留管理面 428 边界并区分领域幂等与 Outbox 至少一次 | 待评审 |

**决策状态：Current**——管理面 Idempotency-Key 中间件、请求指纹、重放响应和双方言存储存在；**Target**——端点级白名单、契约声明与容量监控；**Open**——通用并发控制缺口见 `OPEN-API-103`。

## 背景
网络超时或用户重复点击可能重复创建订单、支付、用户或 Webhook。仅靠前端禁用按钮不能防止并发重试；同键不同体若返回首次成功，又会掩盖客户端错误。OAuth、SCIM 和认证握手还各有标准协议语义，不能统一强加私有请求头。

## 决策
- 管理面 POST/PATCH 写请求缺 `Idempotency-Key` 默认返回 428；PUT/DELETE 可按端点白名单豁免。key 接受规范 UUIDv7/ULID。
- 存储按可信 org、subject、method、规范化 path、具体路由和请求体指纹隔离；同键不同体 409，执行中 409 + Retry-After，成功响应可重放，5xx 标记失败。
- 幂等记录与业务事务的边界必须明确：不能在业务回滚后永久缓存成功，也不能让并发请求同时穿透执行。
- 授权码、device code、nonce、刷新 family、支付回调和 Webhook event 使用各自的条件更新、状态机或去重键，不强制改用通用中间件。
- 认证握手和标准协议端点不挂管理面 428 门；Outbox 消费仍需独立幂等，通用 key 不覆盖消息重复。

## 理由与替代方案
统一中间件覆盖重复 HTTP 写，领域机制处理一次性令牌和外部回调，二者不可互相替代。只在前端防重放可被绕过；只依赖数据库唯一业务键无法返回首次响应，也无法覆盖所有操作；对所有协议强加私有头会破坏标准客户端。

## 后果
客户端必须为可重试写生成并保存 key，请求体变化后不能复用；幂等表需要 TTL、清理和容量监控。响应重放可能包含过期资源状态，应通过头标记并由客户端决定是否刷新。中间件不能替代真正的 revision/CAS。

## 验证证据
- 代码事实：`idempotency.go`、`internal/bootstrap/chi.go`、前端 `http.ts`、PG/MySQL 仓储与清理任务。
- 复验：`go test ./internal/platform/middleware ./internal/bootstrap -run 'Idempotency|Replay|Conflict' -count=1`。
- 隔离真实服务验证：缺键 428、首次 2xx、同键同体响应一致且 `Idempotency-Replayed: true`、同键异体 409、并发仅一次副作用。
- `OPEN-API-100` 的关闭仅覆盖其登记范围；`OPEN-API-103/106` 仍开放，不能据此宣称所有写路径或消息消费已幂等。

## 复审条件
改变强制端点范围、key 格式、指纹算法、响应缓存期限或引入跨区域幂等存储时复审。将 428 扩展到标准协议面属于契约破坏，须单独批准。
