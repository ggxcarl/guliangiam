# Outbox 一致性投递

> 设计锚点：[DESIGN:infrastructure/outbox]

> 目标态规范「Outbox 一致性投递」；写作约束见 [docs/README.md](../../README.md)。

---

## 定位

`outbox` 是 GuliangIAM **唯一**的异步投递设施。Webhook 投递、Outbox 事件扇出、SCIM 出站、SAML SLO Back-Channel Logout、计量聚合等**全部**复用本设施，不新建投递栈。

物理载体：`guliangiam.outbox` 表 + `guliangiam.idempotency_keys` 表。

## 依赖失败的处置原则

| 依赖 | 安全行为 |
|------|---------|
| PostgreSQL | 核心读写失败返回结构化错误 |
| Casbin | 授权不确定时 fail-close |
| Redis | 不得丢失事实状态；分布式限流失败时保守本地限流 |
| 外部 IdP | 熔断并允许其他认证方式 |
| 邮件/短信 | 不阻塞主事务；Outbox、重试、死信 |
| KMS/Vault | 无法解包时拒绝敏感操作 |

**统一规则**：事务内不执行不可控网络调用；外部副作用使用 Outbox、幂等键、指数退避、最大重试和死信。

## 领域事件清单

事件实现 `DomainEvent` 接口：`EventID`、`EventType`、`AggregateID`、`AggregateType`、`OrganizationID`、`OccurredAt`、`Payload`、`Version`。

核心事件：`user.created/updated/deleted/verified`、`organization.created/updated`、`application.created`、`session.created/revoked`、`token.issued/revoked/reused`、`policy.changed`、`key.rotated`。事件 schema 版本化（`outbox.event_version`），消费者必须幂等。

## Outbox 状态机

状态值受 `ck_outbox_status` 约束，允许 `pending`、`processing`、`succeeded`、`failed`、`dead`。当前 Worker 只产生以下正常迁移：

| 转换 | 触发条件 |
|------|---------|
| `pending → processing` | Worker 领取到期事件，或回收租约已过期的 `processing` 事件 |
| `processing → succeeded` | Handler 成功且终态落库成功 |
| `processing → pending` | 可重试失败，递增 `attempts`，按退避设置 `available_at` |
| `processing → dead` | 永久失败、缺少 Handler，或领取时 `attempts >= max_attempts` |

`failed` 是数据库兼容终态，当前领域状态机和 Worker 不主动写入；可重试失败统一回到 `pending`，不存在 `failed → pending`。`succeeded`、`failed`、`dead` 均不再被 Worker 领取。

投递是 **at-least-once**：租约过期、进程在外部副作用成功后但终态落库前崩溃，都可能导致重复调用 Handler。消费方必须使用稳定的事件标识幂等；Outbox 行主键只防止同一行重复入队，不提供“同聚合同类型事件只允许一个”的业务去重。

人工重放创建新的 Outbox 行，并在 `headers` 中保留原事件标识；不得改写历史 `dead` 行来伪造新的投递尝试。

## Worker 参数与投递语义

运行期默认值由 `internal/platform/outbox.NewWorker` 与 `internal/bootstrap/wire_outbox.go` 的装配决定：

| 参数 | 当前值 |
|------|--------|
| 轮询间隔 | 5s |
| 批大小 | 10 |
| 租约时长 | 30s |
| 单项超时 | 租约时长除以批大小；默认 3s，显式配置超过该值也会被收紧 |
| 退避 | 从 1s 起指数增长，上限 32s，不加入随机抖动 |
| 最大尝试次数 | 由每条事件的 `max_attempts` 决定 |

Worker 在调用 Handler **之前**检查重试预算；预算耗尽时直接死信，不得产生额外外部副作用。可重试失败才递增 `attempts`，永久失败立即死信且不消耗重试预算。终态写入使用脱离请求取消的独立超时上下文。

- 死信处置：`MarkDead` 在同一数据库事务中复制到 `outbox_dead_letters` 并将原 Outbox 行置为 `dead`，原行保留供追溯。
- 租约回收：`LockBatch` 同时扫描已到期的 `pending` 行和 `locked_at` 超过租约时长的 `processing` 行，不依赖额外回收扫描器。
- 调度唯一来源：`outbox.status` 与 `outbox.available_at`；消费者台账中的时间字段不参与调度。

> **跨方言约束（ADR-023）**：PostgreSQL 与 MySQL 的 `LockBatch` 均使用短事务和 `FOR UPDATE SKIP LOCKED` 语义。多 Worker 不重复领取同一可用行，但租约回收与外部副作用之间仍只保证 at-least-once；Handler 和消费方必须幂等。

## Webhook 投递参数

运行期投递语义由 `internal/app/webhooks/delivery_outbox.go` 与 `internal/infra/webhook/http_sender.go` 决定；`contracts/registries/outbox.yaml` 登记对应契约键，其参数值尚未与运行期配置完全对齐（见审查报告 `OUTBOX-01`）。

| 参数 | 运行期语义 |
|------|---------|
| 签名头 | `GuliangIAM-Signature: t=<unix_sec>,v1=<hex_hmac_sha256>`；HMAC-SHA256 密钥为解密后的 `webhooks.secret`，签名输入为 `t + "." + body`，时间戳同时写入 `GuliangIAM-Timestamp` |
| 防重放 | 出站方生成签名和时间戳；接收方负责校验 ±5 分钟时间窗及 `(t, v1)` 是否已消费。出站方不维护重放记录，也没有该时间窗的环境变量消费链 |
| 状态码重试分类 | 408、425、429、5xx 和网络错误按退避重试；其余非 2xx（含 410）为永久失败并直接 `dead` |
| 顺序保证 | 不提供全局顺序或分区内严格顺序；失败重试与多 Worker 调度都可能改变观察顺序 |
| 出站超时 | Handler 默认 10 秒，`webhooks.timeout_ms` 可覆盖；实际有效期限取 Worker、Handler 与 sender 的最早到期值，默认装配下 Worker 的 3 秒最先到期 |

## SSRF 出口管控

`internal/platform/ssrf` 的出站保护边界为：

1. 拒绝回环、私网、链路本地、云元数据、CGNAT、组播和保留地址；LDAP 等非 HTTP 连接也按同一规则校验。
2. DNS 解析后按已校验的 numeric IP 直接拨号，避免解析与连接之间发生 DNS rebinding。
3. `http` 与 `https` 均允许，当前不按运行环境切换 scheme 白名单，也不限制非 HTTP 端口。
4. 最多跟随 10 次 HTTP/HTTPS 重定向；每跳执行 scheme 校验，连接建立时重新校验目标 IP。
5. `SafeProxyHTTPClient` 仅在管理员按 provider 显式启用时使用；代理连接目标时不由本地 transport 校验目标主机名，不得作为默认安全边界。

**覆盖范围**：已接入该边界的 Webhook、SSF、LDAP/Syncer、消息发送方、IdP、Captcha、IDV、部分支付与存储适配器使用这些防护。SCIM 在 `SCIM_ALLOW_PRIVATE_TARGETS` 显式开启时绕过默认阻断；其他未接入的出站实现必须在新增或改造调用点时逐项核验，不能把存在公共组件视为全仓覆盖。

## 统一幂等

`idempotency_keys` 以 `(scope, idempotency_key)` 唯一，`request_hash` 是对完整请求语义的 SHA-256 指纹。

### 适用方法与键格式

| 方法 | 管理面规则 |
|------|-----------|
| `POST`、`PATCH` | 必须携带 `Idempotency-Key`，缺失返回 `428 precondition_required` |
| `PUT`、`DELETE` | 可省略；一旦携带，仍按统一规则校验、获取和记录 |
| 其他方法 | 中间件不介入 |

键必须是规范小写 UUIDv7 或合法 ULID，最长 36 字符；非法键返回 `422 unprocessable_entity`。带键请求体上限为 1 MiB，超限返回 `413 request_entity_too_large`，不得截断后继续执行。认证面与协议面不挂载该强制门。

### 获取、冲突与重放

| 场景 | 行为 |
|------|------|
| 首次获取 | 写入 `in_progress` 记录后执行一次业务请求 |
| 同键、同指纹、`in_progress` | 返回 `409 conflict` 与 `Retry-After: 2` |
| 同键、同指纹、`succeeded` | 返回首次状态码和响应体，并设置 `Idempotency-Replayed: true` |
| 同键、不同指纹 | 返回 `409 conflict`，不执行请求 |
| 同键、同指纹、`failed` | 重新获取该记录并执行新尝试 |
| 仓储获取或完成失败 | 获取失败时拒绝执行；完成后台写入失败会告警，不能把业务失败误报为成功 |

`succeeded` 表示已捕获并持久化首个终态 HTTP 响应，不表示业务状态一定成功；当前中间件只把 5xx 记录为 `failed`。PostgreSQL 使用 `INSERT ... ON CONFLICT DO NOTHING RETURNING` 原子获取，MySQL 使用写入结果加后续查询，二者都不得以非原子的“先查后插”替代。

### 请求指纹

指纹按顺序覆盖：HTTP 方法、完整 `RequestURI`（含查询参数）、`Content-Type`、`If-Match`、`If-None-Match`、原始请求体。指纹不做 JSON 规范化；相同语义但字节顺序不同的 JSON 被视为不同请求。

### scope 构造

`internal/domain/idempotency/repository.go` 的 `ScopeFor(resource, organizationID, subject)` 输出：

```text
<resource>:<trusted-organization-id>:<authenticated-subject>
```

`resource` 同时包含面/资源名和具体请求路径，例如 `orders:/api/v1/orders`；`organizationId` 必须来自可信认证上下文，`subject` 是已认证用户或客户端 ID。空组织或空主体必须拒绝，不能退化为平台级共享 scope，也不能使用组织 slug 作为租户边界。

### 与版本前提的组合

判定顺序固定为：认证与授权 → 幂等键获取及指纹判定 → 业务层 `If-Match`/revision 前提 → 业务执行。已完成的同键同体重放直接返回首响应，不再次校验当前 revision；同键异体在版本校验之前返回 409。首次请求的版本前提不匹配由业务用例返回标准 `412 precondition_failed`，重放本身不递增 revision。`If-Match: *` 的语义由具体业务契约决定，中间件不把它转换为无条件更新。

记录 `expires_at` 为获取时间后 24 小时，由后台有界批量清理；请求路径不执行删除。统一 HTTP 幂等不替代支付、Webhook 消费等领域的业务幂等，两者按各自边界保留。

## 失败场景

| 场景 | 处置 |
|------|------|
| Worker 崩溃 | 已领取事件等待租约过期，由 `LockBatch` 回收为 `processing` 后重新投递 |
| 同一行被两个 Worker 领取 | 短事务 `FOR UPDATE SKIP LOCKED` 避免并发领取；租约回收仍要求消费侧幂等 |
| 死信堆积 | 保留原行与死信副本，运维修复后以新行重放并复用稳定事件标识 |
| 幂等记录膨胀 | 按 `idempotency_keys.expires_at` 执行有界批量清理，TTL 为 24 小时 |
