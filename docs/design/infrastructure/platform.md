---
doc_id: GL-IAM-DES-007
title: 平台基础设施：事务、幂等、审计、Outbox、密钥与适配器
version: 1.0.0
status: draft
owner: 平台技术负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-DBD-005
- GL-IAM-DES-001
downstream:
- GL-IAM-TST-001
related:
- docs/requirements/functional.md
- docs/requirements/data.md
- docs/requirements/non-functional.md
- docs/architecture/data-flow-and-integration.md
- docs/architecture/security-architecture.md
- docs/architecture/observability.md
- docs/generated/database/tenant.md
- docs/generated/database/audit.md
- docs/generated/database/platform.md
- docs/generated/database/governance.md
- internal/platform/auditoutbox/embed.go
- internal/platform/middleware/idempotency.go
- internal/platform/outbox
- internal/infra/postgres/uow/uow.go
- internal/infra/mysql/uow/uow.go
- internal/platform/crypto
- internal/platform/ratelimit
- internal/platform/ssrf
- internal/app/webhooks
- internal/app/notifications
- internal/app/resources
- internal/app/dashboard
- cmd/outbox-worker/main.go
- cmd/audit-verify/main.go
- contracts/registries/outbox.yaml
- contracts/registries/cache.yaml
- contracts/registries/crypto.yaml
- contracts/registries/events.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/open-items.yaml
- docs/adr/ADR-008-outbox.md
- docs/adr/ADR-009-kms-vault.md
- docs/adr/ADR-010-redis-cache.md
- docs/adr/ADR-015-key-version-rotation.md
- docs/adr/ADR-017-domain-events.md
- docs/adr/ADR-018-unified-idempotency.md
- docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md
classification: internal
---

# 平台基础设施

设计锚点：[DESIGN:infrastructure/platform]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 平台技术负责人 | 建立 UoW、幂等、审计、Outbox、缓存、密钥、Provider、通知、存储与后台任务设计 | 待评审 |

## 1. 平台职责与需求映射

平台横切层为业务域提供事务边界、可信上下文、错误与时钟、幂等、审计、事件、缓存、限流、加密、HTTP 出口、通知、存储和遥测。它不拥有用户、订单、支付或 AI 路由等业务状态，也不能以“公共能力已存在”推断每个写用例都已接入。

| 需求组 | 平台承接点 |
|---|---|
| DATA-WR/RD/AS/AU/MT | 同事务业务/审计/Outbox、租户读写、事件去重、哈希链和计量事件栈 |
| INFRA-001～006/021/022 | Webhook CRUD、签名、Worker、退避、事件追踪、重放和领域事件单轨扇出 |
| INFRA-007～010 | Dashboard 统计、Provider 分布、MFA 覆盖和登录热力图 |
| INFRA-011～014 | 数据库/LDAP 同步的锁、游标、调度和可靠性；协议细节见协议设计 |
| INFRA-015～018 | Gateway、Agent、MCP、Form 的注册与支撑；AI 部分见 AI 设计 |
| INFRA-019/020 | 审计记录、验证记录查询与脱敏 |
| SEC-001～005/008～012 | IP/WAF、分布式限流、CSRF、密钥、Captcha/通知/Face ID Provider、发送频控 |
| PRIV/DR/EXT | 加密能力、区域辅助、隐私派生数据和 Actions 运行边界 |

平台 SQL 只允许位于 `internal/infra/**` 及明确豁免的 `platform/db`、`platform/outbox`、`platform/crypto` 维护边界。App、Transport、Domain 不写 SQL，不直接依赖 Redis 厂商 SDK 或 KMS HTTP 客户端；端口和组合根负责替换实现。

## 2. UoW、租户上下文与锁

### 2.1 事务模型

`internal/domain/uow` 定义 IAM 核心工作单元，AI 和 Commerce 分别使用 `internal/app/uow/ai`、`internal/app/uow/commerce` 扩展，防止核心 UoW 反向依赖上下文。PostgreSQL `WithinTransaction` 开始事务、设置租户 GUC、用同一 `pgx.Tx` 构造仓储，回调成功才提交，异常或上下文取消触发回滚。MySQL 使用 `database/sql` 和独立 `mysqluow`，嵌套事务采用 SAVEPOINT，不能复用 pgx 事务对象。

```mermaid
sequenceDiagram
  participant H as Handler/App Service
  participant U as UoW
  participant T as Tenant Context
  participant R as Repositories
  participant A as Audit/Outbox Embed
  participant DB as PostgreSQL/MySQL

  H->>U: WithinTransaction(ctx, func(tx))
  U->>DB: Begin
  U->>T: 解析可信 org/system 作用域
  alt PostgreSQL 普通租户事务
    U->>DB: set_config 租户 GUC（事务局部）
  else MySQL 或 system 作业
    U->>R: 显式 organization 条件/受控 system 上下文
  end
  H->>R: 业务读写 + revision/from-state/锁
  H->>A: 同事务写 records 与 outbox_events
  alt 任一步失败
    H-->>U: 返回错误
    U->>DB: Rollback
  else 全部成功
    U->>DB: Commit
  end
```

PostgreSQL 普通连接默认空组织/空角色并 fail-closed，事务 GUC 与 FORCE RLS 形成第二道防线；启动还检查数据库角色不是 superuser、不具 bypassrls。MySQL 没有同等 RLS，每个详情、列表、批量、聚合、子查询和关联更新必须显式带 organization 条件。System/super-admin 上下文只给受信内部作业或经批准的跨租户操作，不能由客户端组织字段直接获得。

### 2.2 并发、revision 与提交未知

资源更新可使用 `revision = revision + 1 ... WHERE id = ? AND revision = ? AND organization_id = ?`，状态推进使用 `WHERE from_state` 或行锁。声明 `revision` 列不代表所有 SQL 已守卫；OPEN-API-103 跟踪通用 CRUD 的原子 CAS、前端 412 和多实例竞争缺口。库存、优惠券、退款、JIT 回收和 Outbox 领取等热点必须单独选择行锁、条件更新或原子计数。

事务提交结果未知时，不能盲目重试非幂等外部调用。应用先按幂等键、业务自然键、渠道交易号或查询接口确认状态，再决定继续或补偿。死锁、序列化失败、连接断开、上下文取消和池耗尽按错误类别处理；只有明确可重试的事务才整体重跑，且重跑必须重新读取状态并保持审计相关性。

## 3. 统一请求幂等

管理面 POST/PATCH 默认要求 `Idempotency-Key`，缺键返回 428；PUT/DELETE 可按当前路由契约省略。Key 必须是规范 UUIDv7/ULID，作用域包含可信组织、主体、具体 path、method 和请求体指纹，因此不同租户、用户、端点或请求体不能共享结果。认证握手、OAuth/SAML/SCIM 协议面和 AI 数据面不挂此管理门，各自使用 code、event ID、渠道幂等键或 request/attempt。

```mermaid
stateDiagram-v2
  [*] --> in_progress: 首次请求领取 key
  in_progress --> succeeded: 业务事务成功并保存响应
  in_progress --> failed: 可失败请求结束
  failed --> in_progress: 同键允许新尝试
  succeeded --> succeeded: 同键同体重放首响应
  in_progress --> [*]: 并发同键 409 + Retry-After
  note right of succeeded : 同键异体返回 409，不改变原成功状态
```

实现需原子插入/领取，处理唯一键竞争、执行中租约、响应体大小和状态码。成功响应重放时带 `Idempotency-Replayed: true`，同键不同体返回 409，执行中返回 409 与 `Retry-After`，5xx 按当前策略标为 failed 并允许同键重试。幂等记录与业务结果的写入顺序必须保证“成功响应可重放、失败不会永久卡住”；如果响应保存与业务事务分两步，需要恢复任务处理崩溃窗口。

幂等键 TTL 当前注册为 24 小时，过期清理只删除到期且非进行中的记录。它不能替代支付渠道、Outbox 消费或外部 SCIM 的业务去重，也不保证不同 key 的同一业务请求只执行一次。前端必须生成并保存 key 直到收到明确结果，刷新页面后仍需能查询原操作，不得在每次 axios 重试时换新 key。

## 4. 审计、验证记录与哈希链

### 4.1 业务审计写入

审计覆盖认证成功/失败、授权拒绝、跨租户操作、用户与权限变更、密钥/凭据操作、支付退款、审批、导出和其他登记事件。`auditoutbox.EmbedAuditOutboxPlain` 在同一事务创建 `records` 和 Outbox，JSON 序列化失败会使业务回滚；这保证已接入路径不会出现“业务提交但审计丢失”，但不能证明所有写路径均已接入。

每条记录包含可信组织、actor、surface、动作、目标、结果、request/trace ID、来源、时间和必要前后差异。敏感值在进入 diff、事件和日志前脱敏：密码、哈希、恢复码、Access Secret、Client Secret、API Key、Provider 可逆密钥、令牌、完整支付材料和生物特征不得出现。审计查询、导出和验证记录读取需要独立权限、租户过滤、分页和导出审计；审计员只读不代表可以跨租户或读取敏感载荷。

### 4.2 哈希链、锚定与验证

PostgreSQL 审计链维护 `prev_hash`、`entry_hash`、`chain_seq` 和链状态，后台 Worker 负责 pending → chained → anchored，校验失败进入 broken。锚定只确认已存在记录，不是业务审计补写队列；链段未闭环前不得因保留期清理删除。Chain worker 每 5 分钟锚定、15 分钟验证是当前运行节奏，具体以装配和配置为准。

`cmd/audit-verify` 独立重算链和锚点，`cmd/audit-export` 输出 NDJSON 与清单供离线验证，`cmd/audit-rechain` 默认 dry-run，`-apply` 还要求显式环境开关。重链只用于经批准的历史修复，必须保留原证据、原因、操作者、审批和前后差异，不能作为绕过不可篡改要求的日常维护。WORM、对象存储锁定、独立锚定和外部时间戳需按归档环境实际配置；数据库中的哈希链能发现单点篡改，不等于已具备不可删除的 WORM 副本。

MySQL 审计链、UoW 失败回滚和并发证据不能直接继承 PostgreSQL 结论，按 ADR-031 与 OPEN-API-105 独立验证。日志外发 Syslog/OTLP 也不替代本地审计链；外发失败与业务审计写入失败必须分别告警。

## 5. Outbox、Worker 与 Webhook

### 5.1 单轨投递

所有需要异步副作用的领域事件优先在业务事务写 `outbox_events`/`outbox`，由统一 Worker 投递。DomainEventOutboxHandler 将领域事件扇出为 WebhookEvent，再由 Outbox 投递，避免业务代码直接启动 goroutine 发 Webhook 形成第二可靠通道。事件名、版本、载荷和 owner 以 `contracts/registries/events.yaml`、`outbox.yaml` 为准。

Worker 使用 `FOR UPDATE SKIP LOCKED`、批量领取、租约、owner+revision fencing、指数退避和抖动。注册基线包括 500ms 轮询、批 100、30 秒租约、最多 12 次和 2^n 秒（上限 300 秒）；这些数值的唯一源是注册表，部署覆盖只允许其声明的环境变量。成功、失败、重试和 dead 状态按状态机迁移，dead 保留证据并告警，人工修复通过新行重放而不是改写历史。

```mermaid
sequenceDiagram
  participant W as Outbox Worker
  participant DB as Outbox DB
  participant H as Handler
  participant E as Webhook/SCIM/SSF/Notification
  participant M as Metrics/Alert

  W->>DB: 领取 pending 且到期的一批事件（SKIP LOCKED）
  DB-->>W: 行 + lease owner/revision
  W->>H: 按 aggregate/event 类型分发
  H->>E: 签名请求/通知/状态同步，带超时
  alt 成功
    H->>DB: 校验 owner/revision 后 succeeded
  else 可重试失败/超时
    H->>DB: failed/pending + available_at + attempts
  else 超过上限或永久失败
    H->>DB: dead + 死信/审计
    H->>M: 告警并保留人工处置入口
  end
```

Fencing 防止失去租约的旧 Worker 继续确认他人已接管的行，但不能撤销已经发出的外部请求。Webhook、SCIM、通知等接收方必须以 event ID 或业务幂等键去重；至少一次投递允许重复，不承诺全局顺序，只按 aggregate 分区声明局部顺序。独立 `cmd/outbox-worker` 只装配部分 handler，不是主进程等价副本；部署独立 Worker 前必须逐项核对事件覆盖，避免某些事件只在主进程被处理。

### 5.2 Webhook 端点与安全

Webhook 配置包括 URL、事件订阅、secret、状态、超时和可选 ContentType/CustomBody。secret 加密保存、读接口只显示状态/掩码，创建或轮换时按批准流程返回一次。投递签名使用 `GuliangIAM-Signature: t=<unix>,v1=<hmac>`，对时间戳和原始请求体计算 HMAC-SHA256；接收方应校验 ±5 分钟窗口、事件 ID、重放和签名。

出站 URL 经过 SSRF scheme、端口、DNS 全部地址、私网/环回/链路本地/元数据段和重定向检查，连接固定到已验证 IP 防 rebinding。4xx（除 408/429）通常不重试，410 视为永久放弃，5xx/429/网络超时退避重试；最终 dead 可查看脱敏错误、手动重放。CustomBody 只能使用登记的模板变量，不能执行任意脚本或读取其他租户数据。

Webhook Event 页面和重放 API 需要 `webhook:read`/管理或等价权限及租户过滤。重放生成新的投递尝试并保留原事件关联，操作者和原因审计。清理成功事件不得影响未消费的业务审计、dead 事件或法律保全数据。

## 6. 缓存、限流与短状态

Redis 用于会话/权限等短期缓存、分布式限流、验证码/nonce、AI 配额和部分 Provider 投影；数据库仍是业务与安全状态真源。缓存键至少包含用途、可信租户和资源/版本，跨租户通用 key 必须显式使用不可混淆的前缀。禁止把整个用户对象、权限集合或 Provider secret 无版本地长期缓存。

不同用途的故障策略不同：会话/验证码可回源数据库或受控进程内状态；分布式限流出错可按安全策略拒绝；DPoP nonce 共享存储故障可 fail-close；AI 配额已启用 Meter 时失败拒绝。Redis 缺失时允许开发环境回落进程内实现，但多副本会失去共享撤销、公平限流和配额语义，不能把单实例测试外推到生产。

权限、组织策略、Provider 和路由缓存需在更新后主动失效，并设置可接受的最大陈旧时间。撤销用户、角色、应用、Key 或租户切换后，旧缓存不能继续扩大访问。缓存穿透、击穿和雪崩通过负缓存、singleflight、TTL 抖动和容量控制处理；不得把数据库异常缓存成“无权限”之外的长期允许结果。

限流按 IP、用户/主体、租户、端点和三维发送目标执行，参数唯一源为 `contracts/registries/limits.yaml`。IP 黑白名单遵循 Allow 优先于 Block，CIDR/精确/范围匹配需覆盖 IPv4/IPv6；可信代理头只从批准 CIDR 采信。验证码/OTP 发送同时按手机号/邮箱、来源 IP 和租户限频，计数使用 Redis/Lua 保持原子性。WAF 规则、UA、地理和风险信号不得绕过可信租户与对象级授权。

## 7. 密钥、字段加密与签名材料

### 7.1 密钥分层和启动裁决

平台区分用户口令/Client Secret 的单向哈希、Access Secret/API Key 的摘要、Provider/支付/LDAP/Webhook 等可逆 secret 的信封加密，以及 JWT/SAML 签名密钥。不能为了统一“加密”而把密码哈希改为可逆，也不能用同一数据密钥保护所有租户和用途。

`internal/platform/crypto`、KMS/Vault 端口和 `cmd/reencrypt-worker` 构成当前密钥机制。启动时校验 KMS/软件 KEK 策略、环境变量、算法能力和字段加密器；生产默认拒绝未显式逃生的软件 KEK，显式逃生必须告警并只在 `/readyz`/系统信息投影 provider 姿态。能力缺失、国密能力位不满足或未知 key version 应 fail-fast 或拒绝对应操作，不能静默降级到弱算法。

### 7.2 轮换、重加密和 BYOK 边界

密钥状态 pending、active、retiring、retired、revoked 按状态机迁移。轮换允许旧令牌验签或旧密文解密的重叠窗口，当前注册的 overlap 和 retired 删除延迟均为 60 天，实际需满足最大 token TTL、未完成重加密和恢复需求。删除旧版本前检查零引用、备份恢复窗口和双人审批；泄露密钥可优先吊销，但必须评估现有会话、令牌和密文可用性。

`cmd/reencrypt-worker` 支持显式批次、间隔、上限和 checkpoint，不从主服务隐式启动。重加密按租户/表分批、幂等、可暂停续跑，记录进度和失败；旧密文与新密文并存期间，读路径按 key version 选择，写路径使用当前版本。完成后校验抽样解密、行数、审计和旧版本引用，再进入 retired。

`encryption_keys` 表和只读仓储不代表 BYOK/HYOK 已接通；OPEN-API-39 跟踪写入方、管理面和区域 KMS 缺口。通用 `keys` 管理页也不等于 ID Token 签发使用同一记录，OPEN-API-96 需单独核对。DR-003 的租户自持密钥和跨区域路由仍是目标设计，不能从表名推断已交付。

## 8. Provider 注册、通知、存储与 HTTP 出口

### 8.1 统一 Provider 边界

Provider 注册表管理类型、能力、配置字段、secret 方式和测试连接元数据；身份、通知、存储、支付、Captcha、Face ID、IDV 与 AI 专用 Provider 按 ADR-037 分域适配。通用管理面不理解的 AI 模型、路由或支付结算字段由对应专用域负责，避免同一配置在两张表中形成冲突事实。

Provider 缓存按租户、类型和配置版本隔离；一致性 Worker 处理提交后缓存/外部状态差异，失败可重试。测试连接必须限定副作用、超时和目标，不发送真实营销消息、不产生真实支付，也不把任意成功响应视为认证通过。Secret 轮换、禁用和删除需检查引用中的应用、通知事件、支付渠道、同步器和 AI 路由。

### 8.2 通知与站内信

通知 Provider 包括邮件、短信和 IM 推送，通知模板和事件按 `notification-events.yaml` 与当前注册表管理。业务用例只创建通知事实/Outbox，Worker 解析租户 Provider、模板、语言、收件人和频控后发送。收件人地址、验证码和安全链接属于敏感数据，日志只保留脱敏目标和 Provider 消息 ID。

重试需使用通知事件 ID 和 Provider 幂等能力（若支持），避免重复发送验证码、重置链接或支付通知。模板渲染对变量做转义，链接使用可信基址和短期 token；模板修改需版本、审计和测试。站内信/Inbox 与外部推送是不同投递渠道，站内信写入成功不代表邮件/短信已送达；统一通知中心的产品边界和 OPEN-FE-09 不能由一个列表页替代。

### 8.3 文件与对象存储

`internal/app/resources/` 与 `internal/infra/storage/` 提供头像、资源、导入导出和其他文件能力。上传校验扩展名与 MIME、大小、像素/解压限制、恶意内容和租户配额；服务端生成对象 key，禁止路径穿越、覆盖其他租户对象或直接信任客户端 URL。私有对象通过授权后的短期签名 URL 或受控下载端点访问，每次下载重新检查权限和租户。

存储 Provider 的 endpoint、bucket、凭证和区域属于配置秘密，测试连接与重定向受 SSRF 和证书校验约束。删除源文件时同步处理缩略图、导出包、缓存和搜索派生副本；隐私擦除、法律保全和备份恢复按数据生命周期执行。对象存储版本化、WORM、跨区域复制和 CDN 行为需要目标环境证据，不能从适配器存在推断已启用。

### 8.4 Actions 与其他扩展执行

Identity Actions 的触发器、WASM 执行器、资源限制、代理白名单和密钥注入位于 `internal/app/actions/`。安全类触发点默认 fail-close，非安全类按批准配置 fail-open 但必须审计、告警；Action 超时、内存/CPU 超限、出站违规和重复执行不得破坏主事务一致性。MCP 工具、Agent 工具和通用 Webhook 不自动继承 Actions 沙箱保证。

## 9. 统计、表单、工单与其他支撑模块

Dashboard 使用专用 SQL COUNT/GROUP BY/FILTER 统计，必须带可信租户、时间范围、时区和权限。Provider 分布、MFA 覆盖率和登录热力图分别说明分母、去重主体、时间窗口和数据延迟；当前页合计不能冒充服务端全量汇总。统计查询避免在大表上无索引实时扫描，必要时使用预聚合或明确标注近似/延迟。

Forms 管理表单定义、版本和提交，字段校验、文件上传、个人数据和公开提交端点分别授权；公开表单需限流、验证码、大小限制和滥用防护，不能因匿名提交而注入任意 HTML/脚本。Tickets 与消息支持租户内工单状态、通知和审计，closed 不可重开，重开创建新单。Gateway Server/Site、证书和资源配置复用租户、secret、域名和审计规则；这些管理记录不代表真实流量已切换、证书已受信任或站点已通过外部验证。

## 10. 数据生命周期与运维操作

各表按 `lifecycle.yaml` 覆盖软删除、过期和追加型记录。清理任务按主键/时间索引分批、有限 LIMIT、幂等、可续跑，禁止无 LIMIT 删除；执行前检查法律保全、未处置 dead letter、未闭环审计链、财务冻结和 DSAR。Outbox pending 无固定 TTL，dead 未人工处置不得删除；幂等键、短期挑战、会话和信任设备由读路径先判失效，再由清理任务删除。

关键运维操作及证据如下：

| 操作 | 前置条件 | 验证与回退 |
|---|---|---|
| Outbox 积压/死信处置 | 核对事件类型、租户、错误和外部副作用 | 小批重放、按 event ID 去重、观察 succeeded；保留死信和审计 |
| 审计验证/导出/修复 | 独立权限、只读副本或维护窗口、保留原链 | verify/export 清单；rechain 先 dry-run，批准后 apply |
| KEK 轮换/重加密 | KMS 可用、备份、旧版本保留、checkpoint | 分批重加密、抽样解密、零旧版引用后退役；可暂停/回退到旧读路径 |
| Redis 故障恢复 | 明确哪些能力 fail-close、哪些回源 | 验证撤销、限流、nonce、AI 预算和多副本行为；不得清空共享键作为首选修复 |
| Provider 密钥轮换 | 新 secret 在受控环境验证、引用清单 | 新旧重叠、探测、逐步切换、撤销旧 secret；失败恢复旧版本但不回滚审计 |
| 数据库/迁移维护 | 隔离演练、备份、账本和校验和核对 | 按迁移与回滚 SOP；禁止手改已应用迁移或在共享开发库清表 |

平台遥测统一使用 request/trace ID、结构化日志和受控指标标签。核心告警包括 DB 连接/事务失败、RLS/角色异常、审计写入失败、链断裂、Outbox 最老 pending 年龄/dead、幂等卡住、Redis 故障、限流异常、KMS 解密失败、证书/Provider 过期和通知大面积失败。日志脱敏并避免把租户、用户或 route 作为无限基数标签。

## 11. 测试与未验证边界

平台测试必须覆盖：业务/审计/Outbox 任一步失败的事务回滚；幂等并发、同键异体、崩溃和响应重放；PG RLS 双租户与 MySQL 显式谓词；Outbox 重复、乱序、租约过期、worker 崩溃、断连和 dead 重放；审计篡改、断链、导出验证和受控重链；Redis 不可用与多实例；KMS 不可用、旧 key 解密和重加密 checkpoint；Webhook SSRF、签名、重放和重试；通知重复与存储越权下载。

`[代码事实]` 本轮只核查静态证据，未运行上述测试。OPEN-API-105/106 仍跟踪 MySQL 组合根/调度与 Outbox 故障矩阵，OPEN-API-103/110 分别跟踪 CAS 和 Casbin 投影，OPEN-API-39/96 跟踪密钥主权与签发钥匙，OPEN-API-94 跟踪跨租户票据闭环。GaussDB/KingbaseES 的能力声明未完整接入生产 Dialect/UoW，不能把 `RLS=false` 当成已安全降级。真实 KMS、WORM、对象存储、短信/邮件、Webhook 接收方和多实例故障注入需按目标环境另行验收。
