# 支付域设计（GuliangPay）

> 设计锚点：[DESIGN:commerce/payment]

> 正式设计规范「支付域设计」；写作约束见 [docs/README.md](../../README.md)。

---

## 1. 设计原则

| # | 原则 | 说明 |
|---|------|------|
| 1 | **渠道无关编排** | 编排层不感知任何渠道细节；所有渠道差异收敛在 SPI 适配器内 |
| 2 | **事实源与投影分层** | `orders` 持有应付金额，`payments` 持有支付执行事实与退款并发控制投影，`pay_refunds` 持有逐笔退款事实，渠道机构持有资金事实；退款明细与两个金额投影必须在同一事务维护 |
| 3 | **回调失败闭锁** | 生产回调入口必须装配五阶段管线；存储、验签、归一化、去重或状态迁移事务任一失败，均不得返回成功 ACK，也不得继续兼容路径处理业务 |
| 4 | **单一退款并发协议** | 所有退款请求、回调、主动查询与对账修复必须锁定同一 `payments` 行，在锁内以 `payments.refunded_amount/refunding_amount` 校验额度并原子维护退款明细与投影；数据库必须提供 `ck_payments_refund_limit` 或等效约束 |
| 5 | **UNKNOWN 不推断** | 渠道状态未知时不得推断为成功或失败，必须由查询任务或对账任务收敛 |
| 6 | **配置版本化** | 渠道密钥与配置支持版本化、环境隔离、轮换走状态机 |
| 7 | **默认禁用** | 未完成沙箱验收的渠道保持 disabled，不得保留演示式伪实现 |

---

## 2. 能力验收矩阵

| # | 能力 | 强制契约 | 验收要求 |
|---|------|----------|----------|
| G1 | `ChannelGateway` SPI（8 方法 + 核心类型） | Domain 定义端口，App 只依赖端口，渠道差异封闭在适配器 | 接口契约测试、分层门禁与各启用渠道适配器测试通过 |
| G2 | 五阶段回调管线 | 生产入口唯一装配且失败闭锁，收件状态严格按 `received→verified→normalized→accepted/duplicated` 推进 | 生产组合根接线测试，以及存储、验签、归一化、事务失败注入均无成功 ACK、无越阶段状态 |
| G3 | `pay_callback_receipts` + RLS | 原始收件按租户隔离，哈希与事件键幂等 | 跨租户拒绝、重复投递与并发投递测试通过 |
| G4 | `pay_attempts` 渠道调用留痕 | 每次 Charge/Refund/Query/QueryRefund/Close/回调均有可关联 attempt，敏感载荷脱敏 | attempt 与渠道请求、退款意图及审计可双向关联，脱敏门禁通过 |
| G5 | `pay_refunds` + 部分退款状态 | 逐笔退款事实与支付投影同事务维护；`partially_refunded` 受 §3.4 对齐门禁约束 | Schema、注册表、迁移、PostgreSQL/MySQL 生成物与状态测试同批一致；门禁前不签发该状态 |
| G6 | `pay_channel_configs` 版本化配置 | 密钥版本化、环境隔离，只有 active 配置可执行渠道调用 | 轮换、并发版本、禁用与读侧脱敏测试通过 |
| G7 | `pay_recon_batches` + `pay_recon_items` | 对账差异必须可追溯、可审批，处置与复核分离 | 差异分类、修复幂等、`operator ≠ approvedBy` 与审计测试通过 |
| G8 | `payments` 金额投影与数据库约束 | 两个投影金额非负且合计不超过 `price`，状态与金额必须一致 | `ck_payments_refund_limit` 或等效约束拒绝直接越权写入，双方言重放通过 |
| G9 | 单一退款并发协议 | 锁支付行、锁内校验并维护明细与投影、渠道调用在事务外、UNKNOWN 保留额度 | 并发退款、回调/查询/对账竞争、崩溃与重试测试均无超额或重复退款 |
| G10 | UNKNOWN 收敛 | Charge/Refund 的未知结果不得推断成功或失败，也不得释放处理中额度 | Query Worker 按稳定渠道标识收敛，超次进入对账，全程无重复资金操作 |
| G11 | 对账 Worker + 人工处置 | 自动核对与人工审批闭合，修复必须走 §6 同一并发协议 | 对账批次、差异审批、投影修复与 Outbox/审计一致性测试通过 |
| G12 | 支付页面归入 business 菜单 | 路由、页面与菜单闭合，金额展示不改变 API 数值形状 | 前端覆盖、菜单、精度与 JSON number 契约测试通过 |

---

## 3. 数据模型（声明式 Schema）

> **Schema 文件**：支付域结构声明引用 `contracts/schema/70_commerce.yaml`；`contracts/schema/v3/71_payment.yaml` 的声明归属必须按 §3.4 完成人工裁决。结构校验复现：`python3 scripts/gen_schema.py --check`；正文不复制表结构。

### 3.1 数据模型事实源

表清单（`table_name`）、列、约束、索引、软删除、revision、RLS 与外键声明以 `contracts/schema/70_commerce.yaml` 的支付域声明为准（复现：`python3 scripts/gen_schema.py --check`）；正文不复制表结构与 YAML 示例。

**支付域语义约束**：

- **回调收件租户归属**：`pay_callback_receipts` 必须含 `organization_id` 并按 Schema 声明启用 RLS；租户归属必须由可信支付单/租户解析结果确定，不得采信回调请求中的组织参数。
- **退款上限与投影**：所有授权退款路径必须在 `SELECT ... FOR UPDATE` 锁内读取 `payments.price/refunded_amount/refunding_amount`，以 `price - refunded_amount - refunding_amount` 计算可退余额；`pay_refunds` 是逐笔事实与审计核对依据，不得在请求或回调授权路径从其汇总派生可退余额。退款明细与两个投影金额的变更必须同事务提交，并由 `ck_payments_refund_limit` 或等效数据库约束兜底。
- **支付状态与金额**：支付进入 `refunded` 必须满足 `refunded_amount = price` 且 `refunding_amount = 0`；支付进入 `partially_refunded` 必须满足 `0 < refunded_amount < price`，判定必须使用累计支付投影而非单笔退款请求。UNKNOWN 不落支付状态机，只记录 `pay_attempts.state=unknown`；退款不得进入成功或失败终态，具体非终态与 `channel_refund_no` 必填规则按 §3.4 裁决，相应 `refunding_amount` 必须保留到查询或对账取得确定证据。
- **`config_sealed` 读侧规范**：
  - 必须使用 `shared.NewEncryptedFieldMapper()`（与平台信封加密字段同模式）
  - `config_set` 必须为 JSONB 数组（如 `["app_id", "private_key", "notify_url", "merchant_id", "webhook_secret"]`）
  - `config_fingerprint` 必须为 SHA-256 前 8 字节十六进制
  - 读侧 API 响应**不得包含** `config_sealed`，只含 `config_set` + `config_fingerprint`
- **脱敏规范**：`pay_attempts.request_payload` / `response_payload` 可能含 PII（如收货地址），脱敏规则引用 `internal/platform/logging/sanitizer.go`；支付域敏感字段必须登记于 `contracts/registries/naming.yaml`，并复跑 `python3 scripts/gen_registry_md.py`。

### 3.2 跨方言兼容

| PG 类型 | MySQL 类型 | 涉及字段 | 说明 |
|---------|-----------|---------|------|
| BYTEA | LONGBLOB | `pay_callback_receipts.payload` | PG 二进制列；MySQL 用 LONGBLOB。由 `gen_schema.py` 按 DB_DRIVER 生成 |
| JSONB | JSON | 所有 JSONB 字段 | PG JSONB 支持 GIN 索引 + 键路径查询；MySQL JSON 只支持 JSON 函数。**MySQL 降级**：Headers/RawEvent/ConfigSet 在 MySQL 用 JSON + 业务层反序列化，不依赖 GIN 索引。Repository 接口返回 `map[string]interface{}` 或结构体，PG/MySQL mapper 各自处理 |
| DECIMAL(19,4) | DECIMAL(19,4) | 所有金额 | 无差异 |

### 3.3 金额精度与序列化边界

- 金额语义为 `DECIMAL(19,4)`，数据库读写与业务加减、退款余额、回调及对账比较统一使用万分之一单位整数（`domain.Amount`），不使用二进制浮点容差；SQL 参数绑定规范十进制文本，避免驱动把 `float64` 的近似值写入金额列。
- Domain/App/Transport DTO 与前端 API 类型必须投影为 `float64` / `number`，JSON 必须保持数值形状（如 `12.34`、`5`），不得改变 API 路径、权限点或字段形状。输入必须为有限值且最多 4 位小数。
- 为保证 4 位小数经 JSON number 与 JavaScript Number 往返时不丢失单位，支付输入及内部精确运算的安全上限必须为 `9999999999.9999`；超限值必须显式拒绝，不静默舍入。数据库列的理论容量更大，超限记录必须先核定币种/金额语义，不得直接降级继续计算。
- 支付页创建入口必须限制相同精度与范围；展示必须统一按十进制定点 half-up 格式化为 2 位，不得使用 `Number.prototype.toFixed`。渠道侧按各自能力量化（部分渠道以分为最小单位），渠道实际收取金额与本地 4 位金额不一致时必须由严格回调/对账拒绝并进入差异处置。
- 本文不引入或裁决新币种。支付、退款、回调与对账必须沿用支付单已确定的币种并做严格一致性校验；币种缺失、冲突或渠道量化无法精确表达时，必须拒绝并进入人工处置，不得猜测、换算或静默舍入。

### 3.4 验收前置条件与人工裁决

以下是回调与退款契约通过验收、部分退款状态启用的前置条件。架构负责人必须对声明分叉形成明确裁决并同批落地；本文不代替裁决，也不推定任一声明已经与另一声明一致。

| 分叉 | 权威声明 | 必须满足的验收前置条件 |
|------|----------|------------------------|
| 回调收件状态序列 | `contracts/registries/state-machines.yaml` 的 `pay_callback_receipts` 与 `contracts/schema/70_commerce.yaml` 的 `ck_receipts_process_state` | 必须统一为 §5 的 `received→verified→normalized→accepted/duplicated`，并允许非终态按明确规则转 `rejected`；不得保留 `received→normalized` 直达边，不得把 `verified` 定义为不产生的兼容态。注册表、Schema、Domain 状态机与生成物同批对齐 |
| 回调重复投递语义 | `contracts/registries/state-machines.yaml` 的 `pay_callback_receipts` 终态定义、`contracts/schema/70_commerce.yaml` 的收件唯一约束与 AC-PAY-003 | 必须裁决同报文重投与异报文同 `event_key` 的收件终态及响应语义，并保持终态不可变。AC-PAY-003 中“第二次 POST 即 `duplicated`”的表述不得绕过该裁决；裁决前不得通过改写原终态的方式证明幂等 |
| 部分退款支付状态 | `contracts/registries/state-machines.yaml` 的 `payments` 与 `contracts/schema/70_commerce.yaml` 的 `ck_payments_status` | 必须裁决状态集合、合法源状态、转移边与触发条件：注册表含 `partially_refunded` 而 Schema CHECK 未含；注册表允许 `processing` 直达退款态且以单笔 `Refund.Amount < AvailableForRefund` 描述触发条件，本文要求按累计支付投影判定。架构必须裁决并同批对齐 Schema、注册表、版本化迁移与配对回滚、PostgreSQL/MySQL 双方言生成物，并通过重放与状态迁移测试。对齐门禁完成前，部分退款入口必须关闭，任何路径不得写入或签发 `partially_refunded`；若存在部分退款数据，其状态回填与差额处置必须另行裁决 |
| 退款金额上限约束 | `contracts/registries/state-machines.yaml` 的 `payments` 不变量与 `contracts/schema/70_commerce.yaml` 的约束声明 | 注册表声明了 `ck_payments_refund_limit`，Schema 必须同批声明该约束或等效约束；必须确定非负、合计不超过 `price` 且与支付状态一致的最终表达式。声明、迁移、双方言生成物及数据库拒绝测试必须同批通过 |
| UNKNOWN 退款的非终态与渠道编号 | `contracts/registries/state-machines.yaml` 的 `pay_refunds` 不变量与 `contracts/schema/70_commerce.yaml` 的 `ck_pay_refunds_state` | 必须裁决 UNKNOWN、超时或渠道已受理但本地未确认时使用的非终态，以及 `channel_refund_no` 的必填条件。注册表要求 `ChannelRefundNo 非空 ⟺ state IN (processing, succeeded)`，而渠道结果未知时可能尚无渠道退款号；不得通过伪造编号、提前置成功或释放 `refunding_amount` 消除冲突。无论裁决为何，UNKNOWN 均须保留额度并由 `QueryRefund` 或对账收敛 |
| 支付域 Schema 声明归属 | `contracts/schema/70_commerce.yaml` 与 `contracts/schema/v3/71_payment.yaml` | 必须裁决并行声明的归属、合并或退役方式；在裁决前不得以并行声明替代唯一事实源，也不得据其宣称 Schema、迁移与生成物已经对齐 |
| 支付跨域事件映射 | `contracts/registries/events.yaml` 与 `contracts/registries/state-machines.yaml` 的 `orders` | 必须为支付成功、明确失败、全额退款与部分退款确定已登记事件或显式映射；未登记的语义不得签发 Outbox。部分退款不得直接联动 `orders.refunded`，订单状态必须由订单状态机允许 |

上述前置条件的复核命令为 `python3 scripts/gen_schema.py --check`、`python3 scripts/gen_registry_md.py --check`、`bash scripts/check-migrations.sh` 与 `bash scripts/check-generated-zero-diff.sh`；结构重放必须使用隔离数据库。人工裁决必须明确最终状态集合、转移边、触发条件、约束表达式与数据回填策略，不得仅以文档措辞替代声明层变更。

---

## 4. ChannelGateway SPI 定义（Domain 层）

> **SPI 位置裁决**：决策依据 ADR-035。`ChannelGateway` 定义在 `internal/domain/payments/channel.go`（Domain 层）。编排层（App）只依赖 Domain Port，不感知渠道细节。ADR-035 记录完整决策。

### 4.1 接口

```go
// internal/domain/payments/channel.go

type ChannelGateway interface {
    Metadata() ChannelMetadata
    Charge(ctx context.Context, req ChargeRequest) (*ChargeResult, error)
    Query(ctx context.Context, req QueryRequest) (*QueryResult, error)
    Refund(ctx context.Context, req RefundRequest) (*RefundResult, error)
    QueryRefund(ctx context.Context, req QueryRefundRequest) (*QueryRefundResult, error)
    Close(ctx context.Context, req CloseRequest) (*CloseResult, error)
    ParseCallback(ctx context.Context, req CallbackRequest) (*CallbackEvent, error)
    VerifyConfig(ctx context.Context, config ChannelConfig) error
}
```

端口核心类型必须覆盖 `ChannelMetadata`、Charge/Query/Refund/QueryRefund/Close/Callback 请求与结果、`AttemptState`、`ChannelError` 与 `ErrorCategory`；字段、错误分类与渠道映射以 Domain 声明和接口契约测试为准，本文不复述完整结构。

### 4.2 注册表（`internal/bootstrap/payment_registry.go`）

Bootstrap 必须按渠道配置构造显式 `ChannelRegistry`，只注册已启用且通过配置校验的适配器；Registry 必须拒绝重复键、未知渠道与空实现：

```go
func Init(cfg *config.PaymentChannels) *ChannelRegistry {
    reg := &ChannelRegistry{gateways: make(map[string]payments.ChannelGateway)}
    if cfg.Balance.Enabled   { reg.Register("balance",   balance.NewGateway()) }
    if cfg.Alipay.Enabled    { reg.Register("alipay",    alipay.NewGateway()) }
    // ... 其余渠道
    return reg
}
```

### 4.3 渠道适配器验收契约

渠道适配器清单以 `internal/infra/payment/channel_catalog.go` 与 `internal/infra/payment/` 目录为准，本文不复制渠道清单。每个启用渠道必须实现完整 SPI，并通过以下验收：

- `Charge`/`Query`/`Refund`/`QueryRefund`/`Close` 的请求、响应、错误分类与稳定渠道编号契约测试；
- `ParseCallback` 的原始报文验签、解密、事件规范化与幂等键测试；
- `VerifyConfig` 对必填配置、环境隔离、密钥版本和沙箱参数的拒绝测试；
- 超时、限流、5xx、未知结果与重复结果的分类测试；未知结果不得被适配器伪造成确定终态。

---

## 5. 五阶段回调管线

### 5.1 生产装配与失败闭锁契约

- 生产组合根必须为每个启用的回调渠道构造并注入 `CallbackPipeline`、`GatewayRegistry`、收件仓储、事务适配器、Outbox 与审计能力；`NotifyHandler.CallbackPipeline` 不得是可选旁路。缺少任一依赖时，相关渠道必须拒绝启动。
- `NotifyHandler` 必须把原始请求字节、头、客户端 IP 与服务端裁决的租户上下文一次性交给管线，不得在 Transport 中先走另一套验签/订单更新路径。管线错误必须映射为渠道失败响应；只记录告警后继续处理并返回成功 ACK 的行为被禁止。
- 成功 ACK 只能发生在阶段 5 事务提交后、新收件的 `duplicated` 终态持久化后，或已确认既有收件处于 `accepted/duplicated` 终态后。阶段 1 限流/限幅通过不等于业务 ACK；存储、验签、归一化、去重、状态迁移、Outbox 或审计任一失败，均不得返回成功 ACK。
- 租户归属必须由服务端渠道配置、商户路由或可信支付单解析确定；不得采信回调 URL、query、body 或 header 中的组织参数。无法可信确定租户时拒绝请求且不返回成功 ACK。

### 5.2 强制流程与状态一致性

```
阶段 1 · 接收限制（public 端点，无会话认证）
  ├─ 全局限流（按 channel + IP）
  ├─ 请求体上限（按 channel 配置，默认 64KB）
  └─ 仅通过接入校验，不返回业务成功 ACK
  ▼
阶段 2 · 原始收件（幂等落库）
  ├─ 计算 payload_sha256，解析可信 organization_id
  ├─ INSERT pay_callback_receipts(..., process_state='received')
  ├─ 唯一键冲突 → 读取既有收件；仅 accepted/duplicated 可成功 ACK
  │               非终态按断点续处理或返回可重试失败，不得提前 ACK
  └─ DB INSERT/读取失败 → 返回渠道非成功响应
  ▼
阶段 3 · 验签解密（ChannelGateway.ParseCallback）
  ├─ 按 channel 加载 pay_channel_configs（active + production）
  ├─ 调用 gateway.ParseCallback(ctx, CallbackRequest{...})
  ├─ 验签失败 → 持久化 process_state='rejected' + 返回渠道非成功响应
  └─ 验签成功 → 持久化 process_state='verified'；写库失败则失败返回
  ▼
阶段 4 · 事件规范化 + 去重
  ├─ 校验并规范化 event_key/out_trade_no/金额/币种/商户/状态
  ├─ 原子占用 (channel, event_key)；唯一冲突且原事件已 accepted/duplicated
  │   → 按 §3.4 裁决将本收件置 'duplicated' 或返回原终态；可靠持久化/读取后 ACK
  ├─ 唯一冲突但原事件未终结 → 返回可重试失败，不提前 ACK
  └─ 占用成功 → 持久化 process_state='normalized'；失败则失败返回
  ▼
阶段 5 · 单事务状态迁移（同一 UoW）
  ├─ SELECT payments WHERE out_trade_no = ? FOR UPDATE
  ├─ 校验租户、金额、币种、商户号与渠道关联
  ├─ INSERT pay_attempts(attempt_type='callback', ...)
  ├─ UPDATE payments SET status=?, channel_order_no=?, attempt_count=attempt_count+1, ...
  │   （按 TransitionTo 状态机校验，非法迁移拒绝）
  ├─ 若事件类型含 refund.* → 按 §6 协议维护 pay_refunds 与两个金额投影
  ├─ UPDATE pay_callback_receipts SET process_state='accepted'
  │   （业务已处于请求对应状态时，按 §3.4 幂等语义同事务写 'duplicated' 或保留 'accepted'）
  ├─ OUTBOX: 同事务写支付/退款领域事件
  ├─ 审计: records 同事务写
  └─ 提交事务 → 返回渠道成功 ACK；任一写入失败则回滚且失败返回
```

**状态不变量**：

- 正常链必须是 `received→verified→normalized→accepted/duplicated`；`verified` 必须在验签成功后、归一化落库前持久化，禁止 `received→normalized` 直达。
- `received/verified/normalized` 均可按明确错误类别转 `rejected`；`accepted/duplicated/rejected` 为终态，不得回退或被重复投递改写。
- `accepted` 必须与支付/退款状态、attempt、Outbox、审计同事务提交；`duplicated` 必须能关联到已终结的哈希收件、事件键或幂等业务结果。仅“告警”或“内存判定重复”不得签发终态。
- 验签/规范化等确定性失败持久化 `rejected`；事务提交失败保留可重试的非终态。无论失败状态能否落库，Transport 都必须返回非成功响应。
- `contracts/registries/state-machines.yaml` 的 `pay_callback_receipts` 转移与 `contracts/schema/70_commerce.yaml` 的 `ck_receipts_process_state` 必须按 §3.4 同批对齐；状态机注册表是状态与转移的事实源，Schema 是数据库允许值的兜底。

### 5.3 幂等键设计

| 阶段 | 幂等键 | 唯一约束 |
|------|--------|---------|
| 原始收件 | `(channel, payload_sha256)` | `uq_receipts_channel_sha256` |
| 事件去重 | `(channel, event_key)` | `uq_receipts_channel_event_key`（partial：`event_key IS NOT NULL`） |
| 支付幂等 | `Idempotency-Key`（请求级） | `uq_payments_idempotency_key`（partial unique）；回调按 `out_trade_no` 定位支付单 |
| 退款幂等 | 客户端幂等键 + 稳定 `(channel, out_refund_no)` | `uq_pay_refunds_channel_out_no`（partial：`deleted_at IS NULL`）；重试不得生成新的退款意图 |

完全相同报文重投必须读取原收件，已终结收件不得被重复投递改写；成功响应及 `process_state` 语义按 §3.4 与 AC-PAY-003 同批裁决。不同报文携带相同 `event_key` 时，按 §3.4 裁决处理，只有能关联已终结结果时才可成功 ACK。原事件仍在处理中时，重复请求必须等待或返回可重试失败，不得提前成功 ACK。

---

## 6. 并发退款控制

### 6.1 单一协议与不变量

退款请求、退款回调、`QueryRefund` 结果、Outbox 重试与对账修复必须进入同一套退款状态协议，不得各自直接累加金额或各自创建退款意图。

- **授权事实源**：`payments.refunded_amount` 与 `payments.refunding_amount` 是退款额度判断的唯一实时投影；`pay_refunds` 保存逐笔意图与结果。请求、回调、查询和修复均不得从 `pay_refunds` 汇总派生可退余额。
- **并发互斥**：任何额度校验或投影变更必须先锁定对应 `payments` 行；同一事务内再锁定 `pay_refunds` 行，所有路径采用相同加锁顺序。
- **原子一致性**：创建意图时同时插入退款明细、增加处理中投影、写 attempt、Outbox 与审计；终结时同时迁移退款状态、在两个投影金额间转移额度、写 attempt、Outbox 与审计。
- **稳定意图**：客户端幂等键必须通过统一幂等账本映射到稳定 `out_refund_no`；同键同体重放返回既有退款，同键异体返回冲突。重试、回调与查询不得生成新的退款意图。
- **精确金额**：渠道请求与回调必须与已提交退款意图的金额、币种、支付单和渠道严格一致；部分成功、金额不符或状态冲突必须拒绝并进入差异处置，不得按比例推定成功。

### 6.2 事务边界与执行协议

**A. 创建退款意图（本地事务）**

1. 使用可信 `organization_id` 与 `payment_id` 执行 `SELECT ... FOR UPDATE` 锁定支付行。
2. 校验支付状态、金额精度与正数约束，并读取该行的 `price/refunded_amount/refunding_amount`。
3. 查询统一幂等账本与稳定 `out_refund_no`；已存在时按同键同体/异体规则返回，不再占用额度。
4. 在锁内计算 `available = price - refunded_amount - refunding_amount`；`amount > available` 返回 `payment_refund_exceeds_balance`，不得写任何退款事实。
5. 插入 `pay_refunds(state='requested')`，将 `payments.refunding_amount` 增加 `amount`，写 `pay_attempts(state='pending')`、Outbox 退款派发项与审计，提交事务。

**B. 渠道调用（事务外）**

1. Worker 以 Outbox 租约领取同一退款意图，租约必须防止并发派发；退款非终态迁移与 `channel_refund_no` 必填规则按 §3.4 裁决执行。
2. 提交本地事务后调用 `ChannelGateway.Refund`，请求必须复用稳定 `out_refund_no` 与渠道幂等键。调用期间不得持有数据库事务或支付行锁。
3. 渠道返回、超时或连接中断都必须形成可关联的 attempt；不得因超时释放 `refunding_amount`，也不得另建退款意图。

**C. 结果收敛（本地事务）**

1. 先锁 `payments`，再锁对应 `pay_refunds`，校验租户、支付关联、金额、币种与退款所处状态。
2. `succeeded`：仅当退款未终结时，执行 `refunding_amount -= amount`、`refunded_amount += amount`，将退款置为 `succeeded`。
3. `failed`（含渠道明确拒绝且确认未收款）：仅在渠道明确未收款时执行 `refunding_amount -= amount`，将退款置为 `failed`；UNKNOWN 不得走此分支。
4. `pending`：保持非终态；`unknown`：attempt 记 `unknown`，退款保持非终态，两个支付投影均不变并保留额度。具体退款状态与 `channel_refund_no` 必填规则按 §3.4 裁决，不得伪造编号或提前置为成功/失败。
5. 成功退款后根据累计投影判定支付状态：`refunded_amount = price` 且 `refunding_amount = 0` → `refunded`；`0 < refunded_amount < price` → `partially_refunded`。`partially_refunded` 还受 §3.4 启用门禁约束；未发生成功退款时不得仅凭失败或 UNKNOWN 结果改写支付状态。
6. 同事务写 attempt、Outbox 与审计后提交。重复回调或重复查询命中已终结退款时不得再次转移金额；终态结果相互冲突时拒绝并登记对账差异。

**D. 重试、崩溃与对账**

- 渠道调用前崩溃：Outbox 按稳定意图重试，不重复占用额度。
- 渠道已收款但本地结果未提交：Worker 必须先以同一 `out_refund_no/channel_refund_no` 执行 `QueryRefund`。只有渠道明确保证幂等且查询确认未收款时，才允许复用原意图重发；否则禁止自动重发，转对账/人工处置。
- UNKNOWN 额度一直保留到查询或对账取得确定证据；不得以“超时”推断失败并释放额度。
- 对账修复必须复用 C 的锁内状态守卫与金额转移协议，不得绕过投影直接从明细重算并覆盖。发现投影与逐笔事实不一致时，先冻结该支付的新退款意图，再以渠道证据和审计修复。

### 6.3 数据库约束

Schema 必须声明 `ck_payments_refund_limit` 或等效数据库约束，最低表达式为：

```sql
refunded_amount >= 0
AND refunding_amount >= 0
AND refunded_amount + refunding_amount <= price
```

同一约束组或等效约束还必须保证：`status='refunded'` 当且仅当 `refunded_amount=price AND refunding_amount=0`；`status='partially_refunded'` 当且仅当 `0 < refunded_amount < price`。其他支付状态是否允许持有退款投影，以及 UNKNOWN 非终态的约束表达，必须按 §3.4 裁决并同批声明；约束表达式与 `contracts/registries/state-machines.yaml` 的不变量必须完成裁决和对齐。

### 6.4 退款验收要求

- 并发请求总额超过 `price` 时，所有成功意图的 `refunded_amount + refunding_amount` 不得超过 `price`；超额请求返回 422，数据库直接越权写入必须被约束拒绝。
- 同键同体重试只产生一个退款意图与一次额度占用，同键异体返回冲突；不同幂等键的并发竞争由支付行锁收敛。
- 回调、主动查询与对账并发终结同一退款时，两个投影金额只转移一次；重复或乱序结果不得重复退款。
- 注入渠道超时、进程崩溃与本地提交失败，UNKNOWN 必须保留额度；自动重试不得产生第二笔渠道退款。
- PostgreSQL/MySQL 必须分别通过迁移重放、约束拒绝与并发协议测试；任一方言缺少等价约束或锁语义时不得宣称退款协议验收通过。

---

## 7. UNKNOWN 状态收敛

### 7.1 触发场景

| 场景 | 处理 |
|------|------|
| Charge 返回 `state=unknown` | `pay_attempts.state=unknown`；`payments.status` 保持 `processing`，不得推断成功或失败 |
| Refund 返回 UNKNOWN、Pending 或调用超时 | attempt 记录未知或处理中结果；退款保持非终态，`refunding_amount` 不变，具体状态与渠道编号规则按 §3.4 裁决 |
| 支付 24h 未回调 | Query Worker 按稳定渠道支付标识调用 `Query` |
| 退款已派发但结果未确定 | Query Worker 按稳定 `out_refund_no/channel_refund_no` 调用 `QueryRefund`，不得盲目重发 `Refund` |
| 回调无法解析 | `process_state=rejected`；不得成功 ACK，后续由对账任务核对渠道事实 |

### 7.2 Query Worker 流程

```
每 5 分钟定时
  ├─ 支付轨道：扫描 payments.status='processing'
  │   └─ 最近 attempt 为 unknown / 无 attempt 超 30min
  │       ├─ 事务外按 channel 调用 ChannelGateway.Query
  │       ├─ succeeded → 锁内迁移 payments='succeeded' + 同事务 Outbox/审计
  │       ├─ failed    → 锁内迁移 payments='failed' + 同事务 Outbox/审计
  │       └─ unknown   → 保持 processing；最多查询 5 次，超次进入对账差异
  ├─ 退款轨道：扫描具有 UNKNOWN/Pending 或派发结果不确定的非终态退款
  │   ├─ 事务外按稳定退款标识调用 ChannelGateway.QueryRefund
  │   ├─ 确定结果 → 按 §6.2 C 的锁内协议收敛，额度只转移一次
  │   └─ unknown/not-found/冲突 → 保留 refunding_amount；超次进入对账
  └─ 每次查询写 pay_attempts 与审计
```

UNKNOWN 查询禁止自动重发 `Refund`。只有在渠道明确保证幂等且 `QueryRefund` 确认未收款时，才可按 §6.2 D 复用原意图重发；否则转对账/人工处置。支付查询与退款查询必须使用各自端口，不得以 `Query` 替代 `QueryRefund`。

---

## 8. 对账机制

### 8.1 对账流程

```
每日 02:00 UTC（定时任务）
  ├─ 对每个 enabled 渠道：
  │   ├─ 拉取前一日渠道账单
  │   ├─ 创建 pay_recon_batches(status='pending', batch_date=前一日)
  │   ├─ 逐笔与本地 payments/pay_refunds 对比
  │   ├─ 分类差异（missing_local / missing_channel / amount_mismatch / state_mismatch / refund_mismatch）
  │   ├─ 差异 → 人工处置队列
  │   └─ 批次状态 → completed / failed
  └─ 对账差异超阈值 → 告警通知
```

### 8.2 人工处置（需审批）

对账差异处置走统一审批流：
- 权限点：以路由声明（`internal/transport/http/api/v1/payments/routes.go`）与 `contracts/registries/permissions.yaml` 的 payments 域条目为准（`pay-recon-items` 登记 write/approve 动作；处置与复核分端点），本文不手写权限点变体
- 约束：`operator ≠ approvedBy`（处置人与审批人必须不同）
- 最终操作人和审批人均写入 `records` 审计
- 发现支付投影与逐笔退款事实不一致时，必须先冻结该支付的新退款意图，再核对渠道账单、attempt 与审计证据；不得从 `pay_refunds` 汇总直接覆盖两个投影。
- 对账修复必须复用 §6.2 C 的“先锁支付行、再锁退款行”协议与额度转移守卫，同事务写修复结果、Outbox 与审计；重复执行同一修复必须幂等。

---

## 9. 跨域 Outbox 联动

支付状态迁移通过 Outbox 实现最终一致性。事件名、严重级别与 payload 字段以 `contracts/registries/events.yaml` 为准，本文不复制事件码表；支付成功、明确失败、全额退款与部分退款必须具有已登记事件或显式映射，未登记语义不得签发 Outbox。

```
payments 域事务
  ├─ SELECT payments WHERE id = ? FOR UPDATE
  ├─ UPDATE payments SET status=<已登记语义对应的支付状态>
  ├─ UPDATE pay_attempts SET state=<确定结果> WHERE id = ?
  ├─ INSERT outbox (
  │     event_type=<已登记的支付领域事件>,
  │     aggregate_type='payment',
  │     aggregate_id=?,
  │     payload=<符合事件注册表的字段>
  │   )
  └─ COMMIT
       │
       ▼ Outbox Worker
       ▼ Consumer: orders 域幂等消费
       ├─ SELECT orders WHERE id = ? FOR UPDATE
       ├─ 按 orders 状态机校验并执行允许的迁移
       └─ COMMIT
```

- 支付成功仅允许将 `payment_pending` 订单迁移为 `paid`；非法迁移必须拒绝并留下可追溯消费结果。
- 全额退款允许在订单状态机许可时联动 `orders.refunded`；部分退款不得直接把订单改成 `refunded`，其跨域语义按 §3.4 的事件映射前置条件验收。
- Outbox 与支付/退款业务事实、attempt、审计必须在同一事务提交；消费者必须按事件标识幂等，重复投递不得重复变更订单或退款投影。

### metering 对接裁决

>
> **裁决**：支付金额**不写入** metering。metering 是商业计量域（`contracts/schema/90_metering.yaml`，见《[metering.md](metering.md)》），承载可计费业务事件与配额账期，不是支付流水管道；AI 网关用量计量（`ai.usage.*` 事件与 aigateway quotas/prices）归 AI 网关域（见《[design/ai-gateway/README.md](../ai-gateway/README.md)》）。支付事件写 `records`（审计），不写 `metering_events`。

---

## 10. Clean Architecture 四层映射

### 10.1 Domain 层（`internal/domain/payments/`）

Domain 层必须只定义支付聚合、状态机、端口与核心类型，不依赖 App/Infra/Transport：

```
internal/domain/payments/
├── payment.go              // Payment 聚合与状态机；partially_refunded 受 §3.4 门禁约束
├── gateway.go              // 渠道状态归一化契约
├── repository.go           // CallbackReceipts / Attempts / Refunds / Recon 端口
├── channel.go              // ChannelGateway SPI 与 Charge / Callback 核心类型
├── refund.go               // Refund 聚合与状态机
├── callback_receipt.go     // CallbackReceipt 实体与 §5 状态机
├── attempt.go              // PayAttempt 实体
├── channel_config.go       // PayChannelConfig 实体与版本化状态机
├── recon.go                // ReconBatch / ReconItem 实体
└── state_generated.go      // 状态声明生成物，禁手改
```

### 10.2 App 层（`internal/app/payments/`）

App 层必须承担用例编排、事务边界、幂等、审计与 Outbox 嵌入，只依赖 Domain 端口：

```
internal/app/payments/
├── service.go              // 编排总入口
├── charge.go               // 发起支付编排（鉴权→路由渠道→Charge→attempts）
├── refund.go               // §6 退款编排（并发控制 + 事务外渠道调用 + 状态迁移）
├── query.go                // Query / QueryRefund 与 UNKNOWN 收敛
├── callback_pipeline.go    // §5 五阶段回调管线
├── reconcile.go            // 对账编排与差异处置
├── channel_config.go       // 渠道配置版本化与沙箱验收
└── new.go                  // 注入 registry、事务与 reconcile worker 依赖
```

### 10.3 Infra 层

Infra 层必须实现 Domain 端口与渠道 SPI；SQL 仅限 Infra，双方言必须保持等价并发语义：

```
internal/infra/
├── postgres/payments/          // PostgreSQL Repository 与 SQL
│   ├── sql.go
│   ├── mapper.go
│   └── repository.go
├── mysql/payments/             // MySQL Repository 与等价 SQL
│   ├── sql.go                 // BYTEA → LONGBLOB、JSONB → JSON
│   ├── mapper.go
│   └── repository.go
└── payment/                    // 渠道注册表与 SPI 适配器
    ├── registry.go
    ├── channel_catalog.go      // 渠道目录事实源
    └── <channel>.go            // 每个目录渠道的完整 SPI 适配器
```

### 10.4 Transport 层（`internal/transport/http/api/v1/payments/`）

**路由声明**：

支付域路由以 `internal/transport/http/api/v1/payments/routes.go` 的 `route.Definition`（方法、路径、权限点、API 面）为准；生成物为 `openapi/openapi.yaml` 的 `management: payments` tag（复现：`python3 scripts/gen_openapi.py --check`）。正文不复制路由清单。
---

## 11. 前端设计（business 菜单分组）

### 11.1 路由分组：`web/src/app/router/commerce-routes.tsx`

支付页面与订单/商品/套餐等商业页面必须由 `commerce-routes.tsx` 组装，菜单必须挂 **business** 分组（`web/src/features/navigation/menu.tsx`）；不得引入独立的 `pay-routes.tsx` 或顶级 `/pay` 菜单。路由与菜单的唯一事实源为 `docs/design/frontend/registry.md` 生成块（复现：`python3 scripts/gen_frontend_registry.py --check`），本文不复制路由清单。支付页面族：支付单列表/创建/详情/结果、渠道配置、对账、回单调据（路径以 `commerce-routes.tsx` 为准）。

### 11.2 前端文件契约

| 文件/模块 | 职责 | 门禁 |
|-----------|------|------|
| `web/src/app/router/commerce-routes.tsx` | 商业域（含支付）路由组装 | `check-frontend-coverage.py` |
| `web/src/app/router/router.tsx` | 聚合 `...commerceRoutes` | `check-ui-wiring.py` |
| `web/src/features/navigation/menu.tsx` | business 分组 + 支付子菜单 | `menu.test.ts` |
| `docs/design/frontend/README.md` | 菜单树契约 | `check-frontend-coverage.py` |

### 11.3 菜单树

支付子菜单位于 business 分组下（支付单 / 渠道配置 / 对账 / 回单调据）；菜单结构与计数以 `docs/design/frontend/registry.md` 生成块为唯一事实源，本文不复制。

---

## 12. 错误码登记

支付域错误码（`payment_*` 前缀）唯一事实源为 `contracts/registries/errors.yaml` 的 application 节（渲染层 `docs/generated/errors-registry.md`；复现：`python3 scripts/gen_registry_md.py && python3 scripts/check-registry-sync.py --strict`），本文不复制码表。

### 12.1 错误码登记与拒绝路径契约

| 错误码 | HTTP | 触发条件 | 重试语义 | 审计 |
|---|---|---|---|---|
| `payment_refund_exceeds_balance` | 422 | 退款金额超出可退余额 | 不重试（客户端修正） | 写 `records` + 拒绝原因 |
| `payment_refund_required` | 422 | 已支付订单直接取消 | 不重试 | 写 `records` |
| `payment_channel_not_activated` | 422 | 渠道配置未激活 | 不重试 | 写 `records` |
| `payment_consistency_mismatch` | 400 | 回调金额/币种/商户不一致 | 不重试，进对账队列 | 写 `records` + 告警 |
| `payment_receipt_storage_failed` | 500 | 回执落库失败 | 回调方按幂等键重试 | 写 `records` |
| `payment_verification_failed` | 400 | 回调验签失败 | 不重试 | 写 `records` + 安全告警 |
| `payment_channel_unavailable` | 503 | 渠道不可用 | 可重试（`Retry-After`） | 写 `records` |
| `payment_channel_config_invalid` | 400 | 渠道配置非法 | 不重试 | 写 `records` |
| `payment_invalid_transition` | 400 | 非法状态迁移 | 不重试 | 写 `records` |

登记纪律：上述错误码必须先登记 `contracts/registries/errors.yaml` 的 application 节、并在 `internal/platform/errors/errors.go` 有同名常量，端点方可返回；登记与实现同批交付，由 `check-registry-sync.py --strict` 双向断言。

错误归属与拒绝路径契约：

| 错误码 | 必须归属的用例/端口 | 拒绝条件 |
|---|---|---|
| `payment_refund_exceeds_balance` | App 退款授权 | 锁内可退余额不足，不写退款事实 |
| `payment_refund_required` | Order `CancelOrder` | 已支付订单未完成所需退款，不执行取消 |
| `payment_invalid_transition` | Domain 状态机守卫 | Charge/Refund/Transition 违反已裁决状态边 |
| `payment_verification_failed` | CallbackPipeline `ParseCallback` | 验签或解密失败，持久化可写时记 `rejected`，返回非成功响应 |
| `payment_receipt_storage_failed` | 收件仓储或事务提交 | 回执无法可靠落库，返回非成功响应并记录安全日志 |
| `payment_consistency_mismatch` | CallbackPipeline 一致性守卫 | 租户、金额、币种、商户或渠道关联不一致，不更新支付状态 |
| `payment_channel_config_invalid` | 渠道配置校验 | 必填配置、环境或密钥版本非法 |
| `payment_channel_unavailable` | ChannelGateway 错误映射 | 渠道网络、5xx 或限流导致不可用 |

`payment_channel_not_activated`：Charge 路由必须解析 active 且环境匹配的渠道配置；非 active、环境不匹配或配置缺失时返回 422，不得调用渠道。Charge 结果必须在事务内重读支付单后提交状态，`records` 与 Outbox 同事务写入；事件语义按 §9 登记，渠道失败不得伪造成功事件。

---

## 13. 权限点登记

权限点唯一声明点为 `route.Definition.Permission`（`internal/transport/http/api/v1/payments/routes.go`）；资源/动作注册表为 `contracts/registries/permissions.yaml` 的 payments 域条目（payments / pay-recon / pay-recon-items / pay-channel-configs）。本文不手写资源名与动作清单（复现：`python3 scripts/gen_registry_md.py && python3 scripts/check-registry-sync.py --strict`）。

---

## 14. 状态机登记

状态机唯一事实源为 `contracts/registries/state-machines.yaml`（渲染层 `docs/generated/state-machine-registry.md`；复现：`python3 scripts/gen_registry_md.py`），本文不复制转移表：

| 状态机 | 注册表条目 / 声明 |
|--------|------------------|
| Payment 支付状态（`payments.status`） | `payments` 条目；CHECK `ck_payments_status`；`partially_refunded` 仅按 §3.4 门禁启用 |
| Refund 退款状态（`pay_refunds.state`） | `pay_refunds` 条目；CHECK `ck_pay_refunds_state`；UNKNOWN 非终态与渠道编号规则按 §3.4 裁决 |
| PayChannelConfig 版本化状态（draft/testing/active/disabled） | `contracts/schema/70_commerce.yaml` 的 `ck_pay_channel_configs_status` |
| CallbackReceipt process_state | `contracts/schema/70_commerce.yaml` 的 `ck_receipts_process_state`；状态序列按 §5，声明对齐按 §3.4 |

状态判定契约：成功退款累计达到 `price` 且无处理中额度时进入 `refunded`；部分退款进入 `partially_refunded` 必须通过 §3.4 对齐门禁，未通过时部分退款入口关闭。UNKNOWN 不落支付状态机，只记录 `pay_attempts.state=unknown`，退款保持按 §3.4 裁决的非终态并由 Query Worker 收敛。

---

## 15. 命名空间登记


渠道闭集唯一事实源：`contracts/schema/20_identity.yaml` 的 `ck_providers_kind` payment 族（含 square/checkout）与渠道目录 `internal/infra/payment/channel_catalog.go`；适配器清单以 `internal/infra/payment/` 目录为准（复现：`python3 scripts/check-provider-kinds.py`）。本文不复制渠道清单。

- `wxpay` 仅可作为回调/数据兼容别名；API、UI、工厂注册键与新建数据统一用 `wechat_pay`。
- `attempt_state` / `recon_diff_type` 枚举以 `contracts/schema/70_commerce.yaml` 的 CHECK 声明与 domain 常量为准。
- 支付域敏感字段（银行卡号/CVV/有效期/持卡人等）脱敏规则引用 `internal/platform/logging/sanitizer.go`，敏感字段必须登记 `contracts/registries/naming.yaml`。

---

## 16. 渠道错误码映射


| 渠道 | 原始错误码 | 映射结果 | 分类 | 可重试 |
|------|-----------|---------|------|--------|
| Alipay | `ACQ.TRADE_NOT_EXIST` | `payment_channel_order_not_found` | NonRetryable | ❌ |
| Alipay | `ACQ.TRADE_STATUS_ERROR` | `payment_invalid_transition` | NonRetryable | ❌ |
| Alipay | `ACQ.SYSTEM_ERROR` | `payment_channel_unavailable` | Retryable | ✅ |
| Alipay | `ACQ.PRIVILEGE_ERROR` | `payment_balance_insufficient` | NonRetryable | ❌ |
| WeChat Pay | `ORDERNOTEXIST` | `payment_channel_order_not_found` | NonRetryable | ❌ |
| WeChat Pay | `TRADE_STATE_ERROR` | `payment_invalid_transition` | NonRetryable | ❌ |
| WeChat Pay | `SYSTEMERROR` | `payment_channel_unavailable` | Retryable | ✅ |
| Stripe | `resource_missing` (charge) | `payment_channel_order_not_found` | NonRetryable | ❌ |
| Stripe | `card_declined` | `payment_balance_insufficient` | NonRetryable | ❌ |
| Stripe | `rate_limit_exceeded` | `payment_channel_rate_limited` | Retryable | ✅ |
| Stripe | `api_connection_error` | `payment_channel_unavailable` | Retryable | ✅ |

**映射规则**：
- Retryable（网络超时、5xx、限流）→ 可重试 / 可换渠道
- NonRetryable（参数错误、签名失败、余额不足）→ 不可重试，直接返回
- Unknown（状态未知、渠道侧 IN_PROGRESS）→ `ErrorCategoryUnknown`，进入 UNKNOWN 收敛流程

---

## 17. 可观测性与告警

### 17.1 指标

| 指标 | 类型 | 标签 |
|------|------|------|
| `guliangpay_charge_total` | Counter | `channel`, `environment`, `state` |
| `guliangpay_refund_total` | Counter | `channel`, `state` |
| `guliangpay_callback_verified_total` | Counter | `channel`, `result` |

### 17.2 告警

| 告警 | 条件 | 级别 |
|------|------|------|
| 支付成功率下降 | 5min 内 succeeded/(succeeded+failed) < 95% | 高 |
| 回调验签失败率突增 | 5min 内 rejected/(verified+rejected) > 10% | 高 |
| UNKNOWN 堆积 | unknown > 10 且持续 30min | 中 |
| 对账差异超阈值 | 单日差异金额 > 10000 或 diff_items > 100 | 中 |
| Outbox 积压 | pending > 1000 持续 10min | 高 |

---

## 18. 验收条件（AC-PAY-001~010）


| AC 编号 | Given | When | Then | 门禁 |
|--------|-------|------|------|------|
| **AC-PAY-001** | Alipay 渠道配置（active + production） | 发起支付 Charge | 调用 Alipay SDK 返回 charge result（含 channel_order_no） | 集成测试 |
| **AC-PAY-002** | 生产回调路由与完整 pipeline 依赖 | 合法回调到达，并分别注入存储、验签、归一化与事务失败 | 合法回调按 `received→verified→normalized→accepted` 推进，支付状态、attempt、Outbox 与审计同事务提交后 ACK；任一失败均返回非成功响应，无越阶段状态 | 生产接线、集成与故障注入测试 |
| **AC-PAY-003** | 已 `accepted` 的相同报文，以及不同报文携带相同 `event_key` | 重复投递 | 已终结收件不得被改写；同报文重投与异报文同键的 `accepted/duplicated` 响应语义按 §3.4 与 AC-PAY-003 同批裁决；仅能关联已终结结果时 ACK，原事件未终结时返回可重试失败 | 幂等与并发投递测试 |
| **AC-PAY-004** | 同一 payment 的并发退款总额超过 `price`，并有回调、查询与对账竞争 | 全部同时发起 | 锁内校验拒绝超额；投影非负且合计不超过 `price`；同键只产生一个意图、额度只转移一次；直接越权 SQL 被 PostgreSQL/MySQL 约束拒绝；§3.4 门禁完成前不得出现 `partially_refunded` | 并发、崩溃重试与双方言约束测试 |
| **AC-PAY-005** | Charge 或 Refund 返回 UNKNOWN/Pending，或渠道调用超时 | Query Worker 收敛 | Charge 保持 `processing`；Refund 保持非终态且保留 `refunding_amount`；分别使用 `Query`/`QueryRefund`，禁止盲目重发 `Refund`，超次转对账且无重复资金操作 | UNKNOWN 收敛测试 |
| **AC-PAY-006** | 渠道配置 `draft` 状态 | 尝试 Charge | 返回 `payment_channel_not_activated` | 集成测试 |
| **AC-PAY-007** | 渠道密钥轮换产生新版本 | 用新密钥调用渠道 | 解密成功 + `config_sealed.key_version` 更新 | 密钥轮换测试 |
| **AC-PAY-008** | 对账批次创建 + 差异分类 | 人工处置差异 | 差异标记 resolved + records 审计写入 + operator ≠ approvedBy；修复复用 §6 锁内协议 | 集成与修复幂等测试 |
| **AC-PAY-009** | 回调金额不匹配（渠道报的 amount ≠ payments.price） | 回调管线 | 可持久化时收件置 `rejected`，返回非成功响应；支付状态不变，无成功领域 Outbox | 集成与故障注入测试 |
| **AC-PAY-010** | 已支付订单需取消 | 尝试 cancel | 返回 `payment_refund_required`，所需退款完成前不执行取消 | 集成测试 |

---

## 19. 门禁对接清单


| 门禁 | 触发点 | 对接方式 |
|------|--------|---------|
| `check-schema.sh` | 支付域 Schema 结构或字段变更 | 完整 YAML 声明 + 版本化结构迁移 |
| `check-db-conventions.sh` | 表结构或约束变更 | UUIDv7 PK、外键索引、RLS ENABLE+FORCE、CHECK 约束命名 `ck_{table}_{column}` |
| `check-openapi-contract.sh` | 支付域路由变更 | 路由定义含 operationId + permission |
| `check-api-contract.sh` | API 契约变更 | 所有管理面路由有 OpenAPI 声明 |
| `check-layers.sh` | 支付域代码变更 | Domain 只 import Platform；App 只 import Domain+Platform；Infra 只 import Domain+Platform |
| `check-i18n-keys.py` | i18n 键变更 | 菜单分组 + 状态枚举 + 渠道枚举在全部语言包一致 |
| `check-frontend-coverage.py` | 前端覆盖闭合 | commerce-routes.tsx 路由 ↔ 页面 ↔ menu.tsx 菜单闭合 |
| `check-ui-wiring.py` | 路由注释一致性 | commerce-routes.tsx 文件头 JSDoc 与实际路由一致 |
| `check-ac-traceability.py` | AC 追溯 | 全部 AC-PAY-* 由追溯门禁校验（矩阵见 `docs/traceability-matrix.md`） |
| `check-registry-sync.py` | 注册表同步 | 错误码/权限点/状态机/命名空间/审计事件与代码一致 |
| `check-naming.sh` | 命名规范 | channel 前缀统一；禁用拼写为零 |
| `check-sql-portability.sh` | SQL 可移植性 | Repository 层 PG/MySQL mapper 分离；BYTEA/LONGBLOB + JSONB/JSON 必须具备等价映射与测试 |

---



## 20. 关键设计裁决摘要

| 议题 | 设计契约 | 验收理由 | ADR |
|------|------|------|-----|
| SPI 接口位置 | Domain 层 `payments/channel.go` | 编排层只依赖 Domain Port | ADR-035 |
| 回调策略 | 生产入口强制装配先收件后验签的五阶段 pipeline | 存储、验签、归一化或事务失败均不得成功 ACK | — |
| 并发退款 | 锁支付行、明细与两个投影同事务维护、数据库金额约束、渠道调用在事务外 | 以单一并发协议防止超额与重复退款 | — |
| UNKNOWN | attempt 记录未知结果，由 Query/QueryRefund 与对账收敛 | 不得推断成功/失败或释放处理中额度 | — |
| 部分退款状态 | `partially_refunded` 按 §3.4 对齐门禁条件启用 | 防止 Schema、状态机、迁移与双方言生成物分叉 | — |
| 渠道配置 | 版本化 + 环境隔离 + 4 状态状态机 | 支持密钥轮换、沙箱/生产隔离 | — |
| 对账 | 每日 02:00 UTC + 人工处置（需审批） | 自动核对与人工审批闭合，差异可追溯 | — |
| `config_sealed` 读侧 | EncryptedFieldMapper + ConfigSet + ConfigFingerprint | 与平台信封加密字段模式一致 | — |
| `pay_callback_receipts` RLS | **启用** | 含 `organization_id`，必须按租户隔离 | — |
| Schema 声明归属 | 支付域必须保持唯一声明源；并行声明按 §3.4 裁决 | 声明归属未裁决前不得宣称 Schema、迁移与生成物对齐 | — |
| metering 对接 | 不写 metering | metering 是商业计量域（90_metering），不是支付流水管道；AI 用量归 ai-gateway 域 | — |
| Outbox 跨域联动 | payments → orders 通过 Outbox 最终一致 | 业务事实与事件同事务，消费幂等 | — |
| 渠道错误码映射 | 独立于 AI 网关（`payment_` 前缀） | 避免跨域错误码冲突 | — |

## 互链

- 订单状态机 → [order.md](order.md)
- Outbox 投递 → [outbox.md](../infrastructure/outbox.md)
- 审计 → [audit.md](../infrastructure/audit.md)
