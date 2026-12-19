---
doc_id: GL-IAM-DES-006
title: AI 网关、模型路由、用量与 Agent/MCP 接入
version: 1.0.0
status: draft
owner: AI 网关技术负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-DES-001
downstream:
- GL-IAM-TST-001
related:
- docs/requirements/functional.md
- docs/requirements/data.md
- docs/architecture/runtime-and-modules.md
- docs/architecture/data-flow-and-integration.md
- docs/architecture/security-architecture.md
- docs/generated/database/ai_gateway.md
- internal/app/aigateway
- internal/app/agents
- internal/app/mcpservers
- internal/app/models
- internal/app/gateway
- internal/infra/aiupstream
- internal/infra/aigateway/topology_stub.go
- internal/domain/aigateway
- contracts/schema/75_ai_gateway.yaml
- contracts/schema/82_support.yaml
- contracts/registries/outbox.yaml
- contracts/registries/state-machines.yaml
- contracts/registries/open-items.yaml
- docs/adr/ADR-034-aigateway-deployment-topology.md
- docs/adr/ADR-039-iam-bounded-contexts-control-plane.md
- docs/design/ai-gateway/ai-gateway.md
classification: internal
---

# AI 网关、模型路由、用量与 Agent/MCP 接入

设计锚点：[DESIGN:ai-gateway/ai-gateway]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | AI 网关技术负责人 | 建立 Provider、模型路由、密钥、配额、用量、健康、MCP、Agent 与部署拓扑设计 | 待评审 |

## 1. 需求映射与覆盖缺口

AI 网关位于 IAM 控制面、AI 商业计量和外部模型 Provider 之间。管理面维护上游连接、模型和路由策略；数据面校验 AI API Key、解析模型别名、执行配额与健康检查、转换协议、转发请求并记录用量。Agent 和 MCP Server 是独立注册与工具调用能力，不能因共用页面或导航就视为模型网关的同义词。

当前 280 个稳定需求中没有独立的 AI 管理/数据面 REQ。本设计关联 INFRA-016（Agent）、INFRA-017（MCP Server）、METER-001～005（计量与配额）以及 SEC-008（密钥管理），但不通过这些编号扩义出完整的 AI 验收承诺。`[待确认]` 产品负责人须为 Provider/模型/别名/路由/Key、流式响应、超时重试、配额、用量去重和上游错误新增独立需求与 AC；新增前，本章是域设计和验证基线，不宣称既有需求已完整覆盖或验收。

| 模块 | 职责 | 不承担的职责 |
|---|---|---|
| Provider | 上游类型、base URL、协议、凭据、区域和启停 | 模型价格、调用方配额和终端用户登录 |
| Model / Price | 上游模型映射、能力、价格版本和成本计算 | 路由权重和 API Key 认证 |
| Alias / Route | 调用方稳定模型名、候选 Provider、优先级/权重和故障转移 | 伪造上游支持的能力或无限重试 |
| AI API Key | 数据面主体、租户、别名范围、限额和状态 | IAM 会话 Cookie 或管理 API 授权 |
| Quota / Usage | RPM/TPM/预算、请求与 token/成本事实、Outbox | 财务结算、发票和真实渠道回款 |
| Health | 探测、连续失败、熔断和半开恢复 | 证明真实推理结果正确或供应商 SLA |
| MCP / Agent | 工具注册、授权、代理、执行和审计 | 任意代码沙箱、无限制内网访问或自动取得用户全部权限 |

## 2. 管理面模型与配置边界

### 2.1 Provider、模型与价格

`internal/app/aigateway/admin_provider.go`、`admin_model.go`、`admin_core.go` 和 `internal/domain/aigateway/` 承载管理用例；`internal/app/models/` 还存在另一组通用模型管理入口，二者的路由、表和消费关系必须在修改前核对，不能假设它们自动共享同一事实。AI 专用 Provider 类型包括代码注册的 OpenAI、Anthropic、Gemini、DeepSeek、GLM、Kimi、Qwen、Seed、Ollama、vLLM、custom 等，实际支持范围以构造器和 `state-machines.yaml` 为准。

Provider 配置包含组织、名称、类型、base URL、首选协议、加密凭据、状态和超时等。只有 active 且通过必要配置校验的 Provider 可进入生产路由；testing 状态用于受控验证，不能因“测试连接成功”自动转为全量可用。上游 base URL、自定义 headers、JWKS 或代理地址均按 SSRF 和凭据泄露风险处理，私网模型服务需要显式网络区域和审批，不能简单关闭全部校验。

Model 将平台模型名映射到具体上游模型，声明上下文、输入/输出能力和状态。价格版本按模型、币种、输入/输出 token 单价、生效时间和版本保存；历史用量绑定当时价格版本或可重算的快照，不能因管理员改价改写历史成本。价格与真实供应商账单可能不同，页面和导出必须标明是平台估算成本还是已核对账单。

### 2.2 Alias 与 Route

Alias 是调用方请求的稳定名称，可指向一个逻辑模型及路由集合。Route 定义候选 Provider/模型、优先级、权重、启用状态和必要的故障转移条件。路由选择必须限定 `organization_id`，禁止跨租户回退扫描其他组织的 Provider；源码中 org 为空的慢路径只能用于受信内部维护，不能由外部请求触发。

配置变更需校验：引用的 Provider、Model、Alias 和价格属于同一租户；权重和优先级合法；至少存在可用候选；模型协议和 endpoint 能力匹配；删除被 Alias/API Key/Route 引用的对象时给出关联预检。并发更新使用 revision 和事务，发布后使对应租户的路由缓存失效；缓存失败时不能让已删除 Provider 或已撤销 Key 长期继续服务。

### 2.3 AI API Key

AI API Key 只在创建或轮换时返回完整值，数据库保存 key hash、前缀、租户、名称、允许别名、RPM/TPM/月度预算、过期和状态。读接口返回掩码、前缀、状态和最近使用信息，不返回原 key；日志和上游错误也必须脱敏。`llm_api_keys` 的 active、revoked、expired 状态及 revoked_at 一致性按注册表执行。

Key 认证失败、过期、撤销、别名越权和租户不匹配返回数据面约定的 401/403，不与 IAM 管理面的 428/412 或 OAuth token 错误混用。撤销后在下一次请求或缓存有效期内失效，缓存 TTL 必须短于安全容忍窗口并支持主动失效。Key 的限额变更不影响其主体身份，也不把该 Key 变成平台管理员。

## 3. 数据面请求流程

AI 数据面挂在独立公共路由组，使用 AI API Key 而非 IAM 会话链。`internal/transport/http/api/v1/aigateway/routes.go` 声明 OpenAI chat/embeddings/models、Anthropic messages 和 Gemini 兼容路径；`gateway_exec.go`、`conv_openai.go`、`conv_anthropic.go`、`conv_gemini.go` 负责 canonical 请求/响应和协议转换。支持某条路径不代表所有参数、工具调用、多模态和流式事件均已完整互操作。

```mermaid
sequenceDiagram
  participant C as 调用方
  participant E as AI Data Plane
  participant K as APIKey/Quota
  participant R as Router/Health/Cache
  participant U as Upstream Provider
  participant D as Usage UoW/Outbox
  participant M as Metering/Notification

  C->>E: OpenAI/Anthropic/Gemini 请求 + AI Key
  E->>K: 校验 key、租户、状态、别名权限与请求大小
  K->>K: RPM 原子预扣；TPM/预算前置检查
  E->>R: org + alias + canonical 请求解析路由
  R-->>E: 候选 Provider/Model、健康状态、attempt
  E->>U: 按上游协议转发（超时/取消/流式限制）
  alt 上游成功且响应有效
    U-->>E: JSON 或 SSE/流式事件 + usage
    E-->>C: 同协议响应/流
    E->>D: 保存 usage/价格版本/request_id/attempt 与 Outbox
    D->>M: 异步计量、成本和配额后计数
  else 可重试上游故障且策略允许
    U-->>E: 超时/限流/5xx/连接错误
    E->>R: 记录失败、熔断/故障转移，使用新 attempt
    E->>D: 按 attempt 记录失败，不重复成功计费
  else 不可重试/配额耗尽/无可用路由
    E-->>C: 明确数据面错误与 Retry-After/request ID
    E->>D: 按状态记录失败/超时及必要告警
  end
```

请求进入后先完成认证、模型权限、请求体大小、配额和路由，再连接上游。超时包括连接、响应头、整体非流式请求和流式空闲窗口；客户端断开会取消上游上下文，但已产生的 token 和供应商费用仍需按事实记录。重试只对幂等安全的连接错误或明确可重试状态进行，并限制次数、总时长和候选；不能对已经开始向客户端发送的流式响应无缝重试，否则可能重复输出或重复执行工具。

### 3.1 Canonical 与协议转换

Canonical 模型统一消息、工具、响应、token usage、finish reason 和错误类别。转换器必须保留各协议必要语义：system 消息、tool call/result、多模态内容、流式增量、usage 字段和停止原因。无法映射的参数应拒绝或按明确策略忽略并返回警告，不能静默改变模型行为；上游不支持的能力不能因 OpenAI 兼容入口接受了字段就宣称支持。

响应头和错误体需过滤上游秘密、内部地址、堆栈和无关供应商信息，保留可追踪 request ID、上游请求 ID（如安全）、错误类别和 Retry-After。提示词、响应正文、工具参数和 Authorization 默认不写普通日志或用量表；若未来启用内容审计，必须独立评估隐私、加密、保留和访问权限。

## 4. 健康检查、熔断与故障转移

Provider 健康状态为 healthy、degraded、open、half_open。注册口径包括连续 3 次失败进入 degraded、5 次进入 open、open 30 秒后允许一个 half-open 探测；degraded 仍接受生产流量，open 快速失败，half_open 只允许单个探测，成功恢复 healthy、失败回到 open。具体阈值和时钟以 `state-machines.yaml`、代码和配置为准，修改需同步注册表与测试。

```mermaid
stateDiagram-v2
  [*] --> healthy
  healthy --> degraded: 连续失败达到 degraded 阈值
  degraded --> healthy: 成功
  degraded --> open: 失败达到熔断阈值
  healthy --> open: 连续失败达到熔断阈值
  open --> half_open: 打开窗口到期
  half_open --> healthy: 单次探测成功
  half_open --> open: 探测失败
```

健康探测可来自后台主动请求和真实调用结果，但两者要区分：模型列表或轻量探测成功不代表指定模型推理、工具调用或流式输出可用；真实调用的 4xx 鉴权/参数错误、429、5xx、超时和客户端取消应按不同规则计入，不能把所有 4xx 都算作 Provider 故障，也不能把客户端主动断开算成上游不可用。

多实例健康状态若只保存在内存，各副本可能不同步；数据库/共享探测用于持久状态，缓存只做短期路由投影。故障转移需避免在同一失效 Provider 上放大重试，也不能跨租户选择备用凭据。手动重置健康状态必须审计，并保留失败原因；重置不等于供应商故障已修复。

## 5. 配额、预算与跨副本一致性

`gateway_quota.go` 在 upstream 前执行 Key RPM 原子预扣、TPM 粗估、月度预算检查和适用的组织/Key/Alias QuotaPolicy。RPM 使用 Redis `TryIncr`，TPM 在调用前根据请求内容估算并做明显超限拦截，调用后按实际 token 增加；月度成本按价格版本和分为单位累计。Policy 的 organization、api_key、alias scope 只匹配本租户 active 策略，空 scopeRef 的“全部 Key/Alias”语义必须与管理 UI 一致。

Meter 未配置表示开发环境显式关闭配额，不能在生产被当作默认安全值。Meter 已配置时，读取或递增错误 fail-close，返回 503/不可用而不是绕过限额；这与仅做统计的异步聚合不同。预扣成功后若请求未执行，是否返还 RPM/预算需按固定规则处理；至少不能因重试同一逻辑请求反复占用不可恢复的额度而没有指标。

TPM 前置估算与实际 usage 有差异，不能宣称严格的 token 硬上限；需要硬预算时，还需后核对账、超额策略和并发预留。Redis 计数在副本、重启和密钥过期后的语义要通过故障注入验证。月度 key 的 TTL 必须覆盖自然月和延迟事件，不能用固定 30 天导致 31 天月份提前清零。配额超限写 `ai.quota.exceeded` Outbox 事件并记录指标，通知失败不影响拒绝决策。

## 6. 用量、流式响应与成本事实

每次调用以 `request_id + attempt_no` 或等价业务幂等键去重，保存组织、Key、Alias、Provider、Model、价格版本、输入/输出/总 token、估算成本/币种、状态、上游 request ID、开始/结束时间和错误类别。`ai.usage.recorded` 与 usage 记录在同一本地事务写入 Outbox；事件载荷按 `outbox.yaml`，不包含提示词和响应正文。

非流式响应优先使用上游返回的 usage。流式响应若供应商在末尾提供 usage，则以最终事件为准；若不提供，只能使用经批准的 tokenizer/估算规则并明确标记估算，不能把已发送 chunk 数当 token 数。客户端断开、上游中断、超时和重试分别记录：

- 成功且 usage 完整：生成一次成功用量和成本事实。
- 上游已处理但连接中断：按可获得的最终 usage、供应商记录或明确估算规则记录，不把整个请求简单记为零。
- 本地参数/配额/认证拒绝：不产生上游成功用量；若需记录失败请求数，使用独立指标。
- 网关重试：每个 attempt 有独立上游事实，但逻辑请求的计费/成本汇总规则必须防止重复向调用方收费；供应商实际成本可按 attempt 保留。
- 异步计量重复/乱序：按事件 UID 和业务窗口去重，聚合重跑不重复累加。

计量原始记录和 LLM 用量按 lifecycle 保留，当前注册表为 1095 天；实际财务/合同年限需另行确认。用量查询强制租户和权限，支持按时间、Key、Alias、Model、Provider 和状态过滤；当前页合计不能标成服务端全量汇总，成本估算也不能冒充实收或供应商结算。

## 7. MCP Server 与 Agent

### 7.1 MCP Server

`internal/app/mcpservers/` 管理 MCP Server 注册、访问 token、工具同步、在线 registry、代理和上游错误。配置需区分服务地址、传输协议、认证方式、允许工具、租户和启用状态；访问 token 只保存哈希并仅展示一次，缓存键包含租户、server、权限版本和工具范围。

工具列表同步要限制响应大小、超时和 schema 复杂度，工具描述与参数来自外部 server，不能被当作可信系统指令自动执行。调用代理重新校验调用方、租户、server 状态、工具白名单和参数；每次调用记录 request ID、工具名、耗时、结果状态和必要的参数摘要，秘密和敏感参数脱敏。内网地址扫描/allowlist 是独立安全边界，元数据地址不得因“内部 MCP”被默认放行。

### 7.2 Agent 与工具执行

`internal/app/agents/` 提供 Agent CRUD 和配置，`mcpToolExecutor` 可将 MCP 工具接入 AI 执行链。Agent 的模型、系统提示、工具、最大步数、超时和网络范围应版本化；Agent 不自动继承创建者的全部 IAM 权限，工具调用使用受限服务身份或经批准的用户委托，并在每次调用时检查资源范围。

多步执行必须限制总轮次、总 token、墙钟时间、并发工具和外部副作用。支付、用户修改、权限授予、数据导出等高风险工具需要额外授权、审批或人工确认，不能仅凭模型决定。超时、循环、工具异常和部分完成需返回可理解的失败状态，已产生的外部副作用通过审计和查询对账；Agent 执行记录与 Identity Actions 的 WASM 沙箱不是同一执行机制，不能互相宣称已提供沙箱隔离。

## 8. 事务、异常与数据生命周期

AI 管理写使用 IAM/AI UoW 和统一审计/Outbox；调用日志与 Outbox 在本地事务一致，Redis 配额和上游调用不参与该事务。若 usage 写入失败，不能向调用方伪报“计量已完成”：非流式可返回明确的服务错误（但上游可能已经产生费用），流式一旦开始响应则记录计量失败并告警，由补偿任务从请求日志/上游证据恢复，不能重复响应或重复扣款。

| 异常 | 处理 |
|---|---|
| Key 无效/过期/撤销 | 数据面拒绝，不调用上游；记录安全指标 |
| 别名/模型/路由不存在或跨租户 | 拒绝，不回退到其他组织配置 |
| 配额 Redis 故障 | 已启用 Meter 时 fail-close；未启用是显式开发配置 |
| 上游 401/403 | 不盲目重试，标记 Provider 凭据/权限问题并告警，脱敏返回 |
| 上游 429/5xx/超时 | 按有限重试和健康策略处理，避免放大；映射 Retry-After |
| 流中断/客户端取消 | 取消上游，保留已知用量和 attempt 状态，不重复成功计费 |
| 计量数据库/Outbox 故障 | 本地事务回滚或记录待恢复；告警，不宣称事件已投递 |
| MCP/Agent 工具超时或越权 | 拒绝该工具调用，终止或降级执行并审计 |

AI 数据按配置、密钥、调用用量、成本、健康和执行日志分类。Provider/Key 秘密按密钥生命周期轮换和撤销，用量与审计按各自注册表保留；提示词和正文默认不落库，未来若启用需新增分级、保留、删除和区域规则。删除 Provider/Model 采用停用或软删除以保留历史用量引用，不能因删除配置破坏成本和审计证据。

## 9. 可观测性、拓扑与运维

核心指标包括请求量、首 token 延迟、总延迟、流式中断、上游错误与限流、重试次数、熔断状态、路由命中率、配额拒绝、token/成本、usage 写入失败、Outbox 积压和 MCP 工具调用。日志通过 request ID、组织、Key 前缀、Alias、Provider/Model 和 attempt 关联，避免高基数主体 ID 标签和敏感正文。告警覆盖 Provider 凭据失效、熔断长时间 open、预算异常、计量积压和 MCP 内网探测违规。

`[代码事实]` ADR-034 定义 embedded、sidecar、standalone 三种目标部署模式；`topology_stub.go` 的 `StubPolicy` 固定 embedded，`Evaluate()` 永远返回未触发，没有 Prometheus 或真实拓扑探测。因此不能声称系统会依据 SLO、吞吐或数据驻留自动建议/触发独立部署。独立 AI 进程、mTLS、网络策略、独立迁移所有权和跨区域数据面需要另行实现与演练。

日常运维包括 Key 轮换、Provider 凭据更新、模型下架、权重调整、健康重置、配额审批、用量差异调查和死信重放。生产配置变更需审计，不得通过直接改库绕过校验；人工重放计量事件必须使用同一幂等键并保留操作者、原因和前后差异。

## 10. 测试与未验证边界

测试分层覆盖：协议转换和流式 chunk 单测；Key/租户/别名越权；路由权重、健康状态和故障转移；Redis RPM 并发、TPM 估算、月窗口和故障 fail-close；usage 幂等、价格版本、流中断、客户端断开和计量事务回滚；MCP 工具授权、SSRF、响应大小和 Agent 步数限制；PG/MySQL 的 AI UoW、跨租户查询和 Outbox。

真实上游需按 Provider、模型、协议和区域验证聊天、工具、embedding、多模态（若宣告）、流式 usage、429/5xx、超时和取消；Anthropic SDK 直连等特定缺口按 OPEN-API-70 当前状态跟踪。跨副本配额、故障转移、双实例 Worker、MySQL 全矩阵和独立部署拓扑不能由单进程测试推断。

本轮未调用真实模型、未压测 token/流式并发、未验证供应商账单，也未执行 MySQL/Redis 故障注入。验收必须记录上游 API/模型版本、请求样本类型、是否流式、usage 来源、重试次数、Redis 拓扑和数据库隔离环境；估算成本、健康探测成功和页面统计均不能替代真实调用与计量对账。
