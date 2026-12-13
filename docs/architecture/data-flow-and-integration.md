---
doc_id: GL-IAM-ARC-004
title: 写读路径、事务一致性与外部集成
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ARC-001
downstream:
- GL-IAM-DES-001
related:
- docs/architecture/runtime-and-modules.md
- .trae/documents/sdlc-evidence/backend.md
- internal/bootstrap/chi.go
- internal/platform/middleware/idempotency.go
- internal/platform/auditoutbox/embed.go
- internal/infra/postgres/uow/uow.go
- internal/infra/postgres/outbox/sql.go
- internal/platform/ssrf/ssrf.go
- contracts/registries/outbox.yaml
- docs/adr/ADR-008-outbox.md
- docs/adr/ADR-017-domain-events.md
- docs/adr/ADR-018-unified-idempotency.md
- docs/acceptance-criteria.md
classification: internal
---

# 写读路径、事务一致性与外部集成

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 建立管理写、认证读、Outbox 与外部渠道的事实化数据流 | 待评审 |

## 写路径：鉴权、幂等、事务与审计

管理面写请求不是“handler 直接调仓储”。`[代码事实]` 生产中间件链依次完成基础防护、限流/WAF/请求体限制、会话解析、UUID 校验、拒绝审计、CSRF、可信租户解析、强制改密门禁、APIAuthorization（Casbin，随后 ReBAC）、ScopeAuthorizer、TenantFilter 和特权审计；之后才进入 handler 与应用用例。AI 数据面使用独立 AI API Key 链，不能套用 IAM 会话链。

```mermaid
sequenceDiagram
  participant C as 控制台/客户端
  participant M as 中间件与 PEP
  participant H as Handler/App 用例
  participant I as Idempotency 仓储
  participant U as UoW/数据库
  participant O as Outbox Worker
  participant E as 外部系统

  C->>M: POST/PATCH + 会话/CSRF + Idempotency-Key
  M->>M: 认证、可信租户、Casbin/ReBAC、Scope、RLS 上下文
  M->>H: 已授权主体与单一目标租户
  H->>I: 按 org/subject/path/method/body 指纹领取
  H->>U: Begin + 租户 GUC/显式 org 谓词
  H->>U: 业务写入 + revision/状态谓词
  H->>U: 同事务 records 审计 + outbox_events
  U-->>H: Commit
  H-->>C: 状态/ETag/可重放响应
  O->>U: 租约、SKIP LOCKED、owner+revision fencing
  O->>E: 签名 Webhook/SSF/SCIM/通知等副作用
  O->>U: 成功、重试或死信（校验租约）
```

`[代码事实]` 管理面 POST/PATCH 默认要求 `Idempotency-Key`，缺键返回 428；key 为规范 UUIDv7/ULID，作用域包含可信组织、主体、具体路径、方法和请求指纹。同键异体为 409，执行中为 409 并带 `Retry-After`，成功响应可重放；认证握手和协议端点不挂管理面幂等门。`[契约事实]` 乐观锁与冲突语义关联 AC-DATA-001、AC-API-003、AC-DATA-004；但 OPEN-API-103 明确仍有通用 CRUD 未形成完整原子 CAS，且前端逐实体 412 处理与多实例竞争证据未全部完成，不能宣称所有写入均已闭环。

`[代码事实]` PostgreSQL UoW 在事务开始后设置租户 GUC，普通事务使用成员/目标租户上下文，system/super-admin 仅用于受信内部作业；连接归还后清理，避免跨请求残留。MySQL 无同等 RLS，必须依赖 SQL 中显式 `organization_id`。大量写用例通过 `auditoutbox.EmbedAuditOutboxPlain` 在同一 `pgx.Tx`/扩展 UoW 内写审计与 Outbox，序列化或审计失败会回滚；这不能反向证明每个写路径都已嵌入，仍需逐域核对。

## 读路径：缓存、真源与窄读取

普通管理读由同一认证、授权和租户链保护。`[代码事实]` PostgreSQL 通过 RLS 与显式谓词形成双防线，跨租户资源通常表现为 404；显式跨租户运维经 ScopeAuthorizer 后限定单一 target，无 target 的平台旁路写审计。列表排序使用白名单和稳定 tiebreaker，详情读取必须同时带资源 ID 与可信组织条件，不能先按全局 ID 读出再在前端判断归属。

会话读取可使用 Redis 缓存，但数据库仍是权威活性来源；用户禁用、锁定、删除和会话撤销在数据库及令牌链上复核。`[代码事实]` Redis 故障在不同用途上的策略不同：会话/验证码等可回落真源或进程内状态，分布式限流请求出错可拒绝，DPoP nonce 共享存储故障可 fail-close，AI 额度使用 Redis meter。多副本部署不能把“本地缓存命中”当成用户状态实时一致，OPEN-API-102/110 分别跟踪特殊登录入口和 Casbin 投影一致性。

## 事务、锁与一致性分类

| 场景 | 当前机制 | 必须避免的推断 |
|---|---|---|
| 普通业务写 | UoW 事务、租户上下文、部分实体 revision CAS | 有 `revision` 列不等于 WHERE 已守卫，也不等于全实体支持 412 |
| 管理请求重试 | 幂等键、请求指纹、响应重放 | 不能替代支付/渠道自身幂等，也不覆盖未挂中间件的协议握手 |
| Outbox 领取 | 租约、`FOR UPDATE SKIP LOCKED`、owner+revision fencing | fencing 只保护 worker 状态，不撤销已发生的外部副作用 |
| 支付状态 | 渠道回调验签、金额/订单校验、from-state 条件推进、主动查询与对账 | 回调成功不等于结算/退款完成；迟到结果不得覆盖较新终态 |
| 组织树变更 | 事务内树锁、旧根/祖先 lock/scope 复核、成环与深度检查 | 应用校验不能替代并发锁；跨根运维仍是高风险路径 |
| 角色与策略 | 角色绑定落库后同步 Casbin，权限查询另有短期缓存 | 提交后同步失败会造成 DB 与执行面短暂或持续不一致，见 OPEN-API-110 |
| 审计链 | 业务审计与业务数据同事务，后台锚定/验证 | 锚定 worker 不是补写队列，不能把失败审计暂缓后提交业务 |

## 外部集成与事件流

| 集成 | 入/出方向 | 数据流与安全/一致性要求 |
|---|---|---|
| OAuth2/OIDC/SAML/CAS | 入站协议、部分出站 IdP | 校验 state/nonce/PKCE/redirect/audience/签名/时效/重放；浏览器会话与客户端认证分开，错误按协议契约返回 |
| SCIM/LDAP/ syncer | 入站 SCIM；出站或目录同步 | 入站写复用用户停用、会话/令牌吊销和审计；出站调和需 expected-state、游标/分页、失败重试与漂移报告 |
| Webhook/SSF/通知 | Outbox 出站 | 签名、时间戳、重放窗口、目标租户隔离、超时和死信；接收方必须按事件 ID/幂等键去重 |
| 支付渠道 | 同步发起 + 异步回调 + 查询/对账 | 渠道密钥按租户解析并脱敏；回调验签、订单金额与商户绑定、状态机和渠道幂等；真实渠道 E2E 见 OPEN-API-71/75 |
| AI 上游 | 同步代理、流式响应、用量异步落库 | AI Key 鉴权、模型/路由/配额/价格、租户用量与 provider 密钥隔离；流式连接不能套用普通 JSON 响应假设 |
| KMS/Vault/字段加密 | 启动或加解密时调用 | 根密钥与数据密钥分层，缺钥/未知 provider 失败关闭；BYOK/HYOK 未接入运行链，见 OPEN-API-39 |
| 邮件/短信/Captcha/IP 情报 | 登录、验证、风险或通知 | 凭据按 provider 管理，超时/失败策略按业务区分；缺失风险信号不得伪造，见 OPEN-API-77 |
| Prometheus/OTLP/Sentry/Syslog | 遥测与审计外发 | 只发脱敏元数据；审计外发失败与业务审计落库失败不是同一语义 |

`[代码事实]` 出站 HTTP 可经 `internal/platform/ssrf` 的 scheme 白名单、重定向检查、私网/保留地址阻断和“校验后直接拨 numeric IP”防 DNS rebinding；元数据网段不允许进入常规 allowlist。该能力必须由每个新适配器实际复用，不能因存在公共包就推断所有 provider、SCIM、JWKS、Webhook 或 CAS 回调均已覆盖。相关验收为 AC-SEC-003，协议特有风险另见 ARC-006。

`[目标设计]` 新增事件应优先表达已提交的业务事实，携带稳定 event ID、组织、聚合版本、发生时间和 trace/request correlation；消费者按 event ID 与聚合版本幂等处理，禁止把 Outbox 当成跨域强一致分布式事务。事件 schema、 owner、重试与死信策略以 `contracts/registries/outbox.yaml` 和 ADR-017 为准。跨域物理拆库前还需解决跨域 FK、异步支付/计量边界与网络契约，不能仅把 Go package 分开。

## 未验证边界

本轮未执行真实数据库、消息投递、渠道、模型或浏览器测试。OPEN-API-105/106 跟踪 MySQL 组合根、后台任务与 Outbox 故障矩阵；OPEN-API-103 跟踪 CAS 与前端冲突处理；OPEN-API-110 跟踪 Casbin 投影；OPEN-API-71/75 跟踪支付与 provider 真实联调；OPEN-API-70 跟踪 Anthropic SDK 直连。架构验收应分别提供事务回滚、并发、重复投递、乱序、断连、未知提交结果和外部超时证据，不能只验证 HTTP 200。
