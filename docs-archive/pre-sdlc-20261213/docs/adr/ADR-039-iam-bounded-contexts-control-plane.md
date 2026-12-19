# ADR-039: AI 网关与 Commerce 作为有界上下文（IAM 为控制面）的模块边界

- 状态：[Current]/[Target]
  - [Current]：边界模型、边界门禁（A/B/C/D 四类违规）、IAM UoW 与 AI/Commerce 事务门面拆分、`orders→payments` 与 `providers→aigateway` 两条直连边切断、provider 内核纯净门禁已落地。
  - [Target]：资源服务器拒绝路径的全量用例（P5）与物理拆分（B 档）就绪评审（P6）作为后续决策输入；对外 API 契约、表结构与权限/路由注册表不因本 ADR 改变。
- 日期：2026-12-04

## 背景

GuliangIAM 是模块化单体（[ADR-001](ADR-001-modular-monolith.md)），同时承载 IAM 核心与两个相邻业务域：LLM/AI 网关（`internal/{domain,app,infra,transport}/aigateway`、`agents`、`mcpservers`、`metering`）与商业/支付（`orders`、`payments`、`plans`、`pricings`、`products`、`subscriptions`、`coupons`、`transactions`）。

曾存在两类结构风险：

1. 单一巨型 `domain/uow.UnitOfWork` 聚合约 60 个域仓储，把 AI/Commerce 全簇扇入 IAM 消费方（`app/auth`、`app/b2b`、`platform/auditoutbox`），任何 IAM 包都经依赖传递被拖入 AI/Commerce。
2. 共享 `providers` 内核被 AI 原生明细与支付族明细直接反向依赖，使「统一 provider 注册中心」夹带上下文的业务编排。

需要裁决：AI 网关与 Commerce 应作为独立身份源/插件接入，还是作为有界上下文留在单体；以及共享 provider 内核的依赖方向。

## 决策

### D1. 不插件化身份、不删除；二者是有界上下文

AI 网关与 Commerce **不是独立身份源**，不引入第二套身份存储，也不以插件方式向 IAM 注入身份。它们是模块化单体内的两个**有界上下文**，各自持有事务边界与数据表；IAM 是它们的认证/授权**控制面**（签发令牌、introspection/decision、SCIM 生命周期）。

禁止边（由门禁阻塞）：

- IAM Core 不得反向依赖 AI/Commerce（含经 `uow` 的传递依赖）。
- AI 与 Commerce 之间不得直接或传递依赖。
- `app/orders → domain/payments`、`app/providers → domain/aigateway` 两条直连边必须为 0。

### D2. UnitOfWork 按上下文拆分，共享同一事务设施

`internal/domain/uow` 只定义 IAM 核心的窄接口（`IdentityUoW`/`AuthUoW`/`AuthnUoW`/`AuditUoW`/`InfraUoW`/`AuthzUoW`/`RiskUoW`/`IDVUoW`/`ActionsUoW`/`WorkloadUoW`/`IGAUoW`/`PlatformAdminUoW`），并按需提供 `TenantProvisioningUoW`/`SessionCacheUoW`/`UserNotificationsUoW`/`B2BUoW` 等窄能力。AI 与 Commerce 的事务门面分别在 `internal/app/uow/ai` 与 `internal/app/uow/commerce`，以 IAM 访问器为基础扩展本上下文仓储，**不反向污染** `domain/uow`。三者共享同一事务/连接设施，但不再共享一个巨型接口。

### D3. 共享 provider 内核：连接关注面与业务适配器分离

`domain/providers`（值类型与端口）与 `app/providers`（族中立注册/密钥封存/健康检查/SSRF/状态机）构成 **provider-connection 内核**；每个族实现同一 `ProviderStrategy`（见 [design/infrastructure/providers.md](../design/infrastructure/providers.md) §族内策略）。

- AI 原生明细经 `AIProviderPort`（定义在 `domain/providers`，实现在 `app/aigateway`）委派，组合根注入；未注入时 fail-closed。
- 支付/通知/身份族的明细由统一注册中心按 [ADR-035](ADR-035-payment-channel-spi.md) 与 [ADR-037](ADR-037-provider-registry-boundary.md) 托管：`domain/payments` 是支付族**连接配置**实体，属 provider-connection 关注面，**不算** Commerce 业务编排，因此是内核纯净检查的显式例外。
- 内核不得 import AI 域或 Commerce 业务域（`orders`/`plans`/`pricings`/`products`/`subscriptions`/`coupons`/`transactions`/`pay_recon_items` 及其 app 包）。

### D4. 边界以 `go list` 导入图为唯一事实源，接入 CI 阻断

边界判定只读真实导入图（`go list` 的 `.Deps`/`.Imports`），不读声明或文档。`scripts/check-module-boundaries.sh` 计算 A/B/C/D 四类违规，`--strict` 有违规即退出非零，在 CI `gates` 作业与 [AGENTS.md](../../AGENTS.md) §6 验证矩阵中阻断合并。

## 理由与后果

- **正面**：依赖方向单向、可被门禁复现；IAM 消费方不再经 `uow` 被动拖入 AI/Commerce；AI/支付的原生明细各自归位；provider 内核对 AI/Commerce 业务域零依赖，新增族只需实现 `ProviderStrategy` 或端口。
- **负面/约束**：跨上下文不再共享同一事务，跨域写需以领域事件/Outbox 表达原子性（[ADR-008](ADR-008-outbox.md)、[ADR-017](ADR-017-domain-events.md)），不得回退为共享事务；`domain/payments` 例外必须保持为「连接配置」，若支付族开始承载订单/结算等业务编排，须改走端口委派并复审本 ADR。
- **不改契约**：不新增/修改表结构与 OpenAPI；不改变路由、权限与错误码注册表。

## 替代方案

| 方案 | 内容 | 否决/暂缓理由 |
| --- | --- | --- |
| **插件化身份接入** | AI/Commerce 以插件身份向 IAM 注入第二套身份存储 | 引入双身份源，破坏 SSO/审计/租户隔离单一事实源；插件边界无法用静态导入图强约束 |
| **直接删除** | 移除 AI 网关与 Commerce 模块 | 已交付功能与数据；删除属破坏性且非本 ADR 目标 |
| **维持巨型 UoW** | 保留单一 `UnitOfWork` 聚合全部仓储 | 反向依赖持续存在，IAM 与 AI/Commerce 无法独立演进、无法物理拆分 |
| **本 ADR（有界上下文 + 控制面 + 内核端口）** | 采纳 | 以最小契约变更换取可强制的依赖方向与可演进的上下文边界 |

## 验证证据

| 检查点 | 命令 | 当前结论 |
| --- | --- | --- |
| 边界门禁（A/B/C/D 全零） | `bash scripts/check-module-boundaries.sh --strict` | A=0 / B=0 / C=0 / D=0，退出码 0 |
| IAM UoW 已脱离 AI/Commerce | `go list -f '{{join .Imports "\n"}}' ./internal/domain/uow` | 不含 `aigateway/agents/mcpservers/metering/llm_api_keys` 与 Commerce 业务域 |
| 上下文事务门面存在 | `ls internal/app/uow/ai internal/app/uow/commerce` | 两个门面包存在，`app/uow` 不重导出它们 |
| `orders→payments` 已切断 | `internal/app/orders/payment_port.go`、`internal/app/payments/order_port.go` | 经 `PaymentPort` 由组合根注入 |
| `providers→aigateway` 已切断 | `internal/app/providers/ai_port.go`、`internal/domain/providers/ai_detail_port.go` | 经 `AIProviderPort` 委派，fail-closed |
| 内核不 import AI/Commerce 业务域 | `bash scripts/check-module-boundaries.sh --strict`（检查 D） | 违规 0；`domain/payments` 为显式连接配置例外 |
| 凭据脱敏 | `python3 scripts/check-credential-masking.py` | PASS |
| 连接测试与 SSRF | `go test ./internal/app/providers/... ./internal/domain/providers/... ./internal/platform/ssrf/...` | `ok` |

## 复审条件

出现以下任一情况时复审本 ADR：

1. 支付族开始承载订单/结算/退款等业务编排（而非连接配置）→ 该逻辑必须改经端口委派，不得继续由 `app/providers` 直依赖 `domain/payments`。
2. 需要对 AI 或 Commerce 做物理拆分（B 档）→ 先完成就绪评审（数据表归属、SPI 稳定性、部署拓扑、可观测性），并以新 ADR 记录。
3. 新增业务族或新增向共享内核注入的原生明细 → 同步 `ProviderStrategy`/端口与边界门禁；任一处不一致以 `check-module-boundaries.sh --strict` 失败为准，不得静默放宽。
4. 资源服务器契约（令牌校验、introspection/decision、SCIM）扩展 → 同步拒绝路径用例与契约登记，保持无第二身份存储。
