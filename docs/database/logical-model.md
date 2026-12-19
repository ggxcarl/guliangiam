---
doc_id: GL-IAM-DBD-003
title: 逻辑数据模型、键、不变量、引用、生命周期与敏感分级
version: 1.0.0
status: draft
owner: DBA/架构
approver: null
baseline: b90e114
upstream:
- GL-IAM-DBD-001
downstream: []
related:
- docs/database/conceptual-model.md
- docs/database/physical-model.md
- docs/generated/database/identity.md
- docs/generated/database/authz.md
- docs/generated/database/session.md
- docs/generated/database/audit.md
- contracts/schema
- contracts/registries/referential-integrity.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/state-machines.yaml
- contracts/registries/tenant-isolation.yaml
- contracts/registries/crypto.yaml
- internal/platform/auditoutbox/embed.go
- internal/infra/postgres/pgerror/pgerror.go
- .trae/documents/sdlc-evidence/database.md
classification: internal
---

# 逻辑数据模型、键、不变量、引用、生命周期与敏感分级

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | DBA/架构 | 建立逻辑实体键、完整性规则、并发与生命周期语义、敏感数据控制分级 | 待评审 |

## 逻辑实体与标识

逻辑实体是领域聚合在持久化层的表或表族，不要求与微服务或 Go 包一一对应。下表只列需要跨域理解的主干实体；全部业务表的主键、列和约束以[按域生成字典](README.md#13-个域的字典索引)为准。

| 逻辑实体/表族 | 逻辑主键或键 | 外部/业务唯一键 | 主要不变量 |
|---|---|---|---|
| `organizations` | `id` | `slug` 等声明唯一键 | 租户是多数资源的所有权边界；`parent_id` 自引用不能形成环，父链变更需应用裁决 |
| `tenant_identities`、`tenant_instances` | `id`；身份以 `organization_id` 对齐组织 | 每租户有效主拓扑的部分唯一规则 | 租户身份 ID 不另造第二租户源；主区域与退役状态遵循拓扑注册表 |
| `users` | `id` | 组织内用户名/邮箱等活跃唯一规则 | 必须属组织；软删除后的唯一值由部分唯一索引释放或保留，具体以声明为准 |
| `user_credentials` | `user_id` | 无独立用户外键代理键 | 与用户一对一；保存口令哈希及更新策略，不保存明文口令 |
| `user_profiles`、MFA、外部身份、自定义属性等子表 | 多数为 `user_id`，部分有独立 `id` | 按 provider/subject、身份类型等声明 | 通过用户继承租户边界；规范化拆分后的读写须保持同一用例语义 |
| `applications` 及协议配置族 | 应用 `id`；配置子表常以 `application_id` 为 PK | 组织内 `slug`、客户端标识等 | 应用属组织；OAuth/SAML/表单/网络配置不能脱离应用独立成为租户资源 |
| `app_client_secrets`、证书、JWKS | 各自 `id`；部分按应用 + fingerprint/kid 唯一 | 哈希、指纹或公钥标识 | 密钥只存哈希或公开材料；轮换状态、有效窗口和活跃唯一索引共同约束 |
| `roles`、`permissions`、`groups` | 各自 `id`；绑定表常用复合 PK | 组织内角色/组名称等 | 角色、权限、组及绑定必须在同一租户授权域；Casbin 策略与 ReBAC 元数据分别解释 |
| `user_role_bindings` | `(user_id, role_id)` | 另含可选 `lifecycle_id` 逻辑引用 | 两个物理 FK 只证明对象存在，不证明用户与角色同组织；JIT 生命周期与永久绑定共表时不得误删历史 |
| `user_group_memberships` | `(user_id, group_id)` | 以声明为准 | 用户与组必须同租户；嵌套组的父子关系不能替代成员环检测 |
| `sessions`、`session_credentials` | 会话 `id`；凭证按声明 | `sid`、凭证哈希等 | 会话关联用户和应用；撤销、过期、强制下线及凭证轮换由应用与条件更新共同保证 |
| `access_tokens`、`refresh_tokens` | 各自 `id` | `token_hash` 全局唯一；刷新令牌另有家族索引 | 哈希查找；过期/撤销不等于物理删除；刷新家族、访问令牌和轮换并发需保持一致 |
| `authorization_codes`、设备码、挑战、票据 | 各自 `id` | code/hash、device code、ticket 等 | 短时一次性状态；消费必须原子化，不能只依赖“先查后改” |
| `orders`、`payments`、`subscriptions`、退款/对账 | 各自 `id` | 组织内名称、外部交易/回调标识、幂等键等 | 金额用 DECIMAL，币种与状态受控；支付回调、订单状态、交易流水和审计不能相互替代 |
| `products`、`plans`、`pricings`、`coupons` | 各自 `id` | 组织内名称或活动唯一规则 | 价格、套餐和优惠券保留售卖时点语义；JSON 中的计划/商品关联需应用校验，不是物理 FK |
| `llm_providers/models/aliases/routes` | 各自 `id` | 组织内名称、alias、Provider 外部标识等 | 路由的 alias/model 与组织必须一致；模型和 Provider、价格版本与用量之间保留历史语义 |
| `llm_api_keys`、`llm_usage_logs`、计量事件 | 各自 `id`；事件另有幂等/事件键 | key hash/fingerprint、provider event id 等 | 密钥不明文回显；用量与事件可重试写入，金额/token/配额口径由应用保证 |
| `records`、`audit_chain_anchors` | `id`；链序号有 `(organization_id, chain_id, chain_seq)` 唯一约束 | 链段、请求/事件相关索引 | 审计主体可置空，但租户、链序号、摘要和时间必须保持；链锚点不得被普通业务更新覆盖 |
| `outbox`、`outbox_dead_letters` | 各自 `id` | `event_id` 等声明键 | 聚合引用多态；状态、租约、owner、attempts、可用时间与死信共同驱动投递，至少一次语义 |
| `idempotency_keys` | `id` | 可信租户/主体/路径/方法/请求指纹维度的唯一约束 | 同键不同请求体冲突；执行中与完成响应可恢复；过期清理不替代业务唯一约束 |
| `identity_pools`、`federation_trusts`、`service_accounts` | 各自 `id` | 组织内名称；服务账号 `client_id` 全局唯一 | 信任与身份池同租户；服务账号密钥仅存哈希；外部 issuer/subject 的验证不属于表约束 |
| `tickets`、`access_lifecycle` | 各自 `id` | 审批、JIT 授权及回收相关键 | 审批与授权是不同聚合；requester/role/ticket/enforcer/policy 等历史引用按注册表保留 |

## 键与标识规则

1. **代理主键**：多数表使用 `id UUID NOT NULL`，由应用生成 UUIDv7 并显式写入，不依赖数据库序列或 UUID 函数。主键无库函数默认值是 ADR-022 的约定；声明中的例外必须逐表核对，不能据此推断所有历史表完全同构。[契约事实]
2. **复合主键**：绑定、成员关系及部分一对一子表使用 `(user_id, role_id)`、`(user_id, group_id)` 或 `user_id`。复合 PK 防止重复绑定，但不自动包含 `organization_id`，因此不能代替跨父表租户校验。
3. **外部标识**：OAuth `client_id`、第三方支付流水、外部 issuer、SCIM externalId 等可能是文本而非 UUID。它们不满足 UUID FK 覆盖规则，不代表无需校验；格式、长度、唯一性与租户范围由领域和声明共同约束。
4. **唯一键范围**：常见资源名采用 `(organization_id, name)`；平台级标识如服务账号 `client_id` 可能全局唯一；令牌哈希用于全局查找。设计评审必须区分全局唯一、租户内唯一和活跃行唯一。
5. **外键列类型**：FK 与被引用列的逻辑类型必须一致，生成器和 parity 检查负责静态发现；真实库中的隐式转换、字符集和排序规则仍需执行计划与实机验证。

## 核心数据不变量

### 租户与跨父表关系

- direct 表必须具有非空 `organization_id` 和指向组织的物理 FK；indirect 表必须能通过声明的父链到达租户，不能只凭列名推断。
- 对包含多个父对象的表，数据库通常只分别验证 FK。订单的 `user_id`、支付的 `order_id/user_id`、订阅的 `plan_id/pricing_id/user_id`、路由的 `alias_id/model_id`、组的父子关系等，必须由用例确认所有父对象与当前组织一致，或明确允许平台共享。
- `WITH CHECK` 防止受限角色插入或更新出当前租户；仅有 USING 过滤只能限制可见行，不能完整阻止把行移动到其他租户。全局 `rls.force: true` 与表级策略共同生成 ENABLE/FORCE 语义，真实行为仍须双租户攻击用例验证。
- 平台管理员和 system 旁路只能来自可信服务端裁决。请求中的组织 ID、角色或 `super_admin` 声明不能直接成为数据库 GUC。

### 状态、软删除与乐观并发

- `status` 的合法字符串通常由 CHECK 闭集限制；允许的状态迁移、迁移前置条件和副作用由 `state-machines.yaml` 及应用状态机负责。CHECK 不能证明 `paid → pending` 等非法迁移已被阻止。
- `soft_delete: true` 隐式补 `deleted_at`、`updated_at`；软删除不代表所有读取自动过滤，也不代表唯一键自动忽略已删除行。需要“仅活跃行唯一”时，声明使用 `unique_partial` 及与查询一致的谓词。
- `revision: true` 隐式补 `revision`、`updated_at`。部分仓储在 UPDATE 的 `WHERE` 中带旧 revision 并递增，影响行数为零时映射冲突；不能推广为所有实体、所有写路径均已使用乐观锁。
- 令牌消费、刷新轮换、Outbox 领取、配额扣减、支付回调等还需要条件 UPDATE、行锁、唯一约束或事务边界。乐观锁只是其中一种机制。

### 金额、时间、JSON 与二进制

- 金额使用 `DECIMAL(19,4)` 等声明精度，禁止用二进制浮点进行账务计算；币种、金额符号、精度和退款累计上限由领域规则与 CHECK/用例共同保证。
- 时间使用 `TIMESTAMPTZ`，应用统一以 UTC 语义处理；数据库会话时区、显示时区和 MySQL `TIMESTAMP(6)` 映射不能混为同一保证。过期判断使用明确时刻，不依赖本地日期字符串。
- JSON/JSONB 用于快照、扩展属性和半结构化配置，不替代需要 FK、唯一约束或高频过滤的正式关系。对 JSON 内字段的表达式索引只覆盖已声明路径，不能假设整个文档可高效检索。
- `BYTEA`、文本大对象、证书 PEM、加密信封和哈希具有不同语义。密文、哈希、公开证书和可展示前缀必须分开命名与审查，不能统一当作“敏感字符串”处理。

## 引用完整性与删除语义

引用分为三类，权威裁决在 `referential-integrity.yaml`：

| 类别 | 数据库保证 | 应用与运维责任 |
|---|---|---|
| 物理 FK | 存在性、被引用键及声明的 `ON DELETE/ON UPDATE` | 正确处理 `CASCADE`、`SET NULL`、`RESTRICT`；跨租户父对象、复合一致性和删除后的业务影响仍由用例负责 |
| 永久逻辑引用 | 无单一 FK；注册表记录 `polymorphic`、`lifecycle`、`audit_trail`、`workflow` 等理由 | 写入时校验目标存在、类型和租户；历史证据在源对象删除后保持可读或可归档 |
| 待补物理 FK | 当前缺失，但已登记目标态缺口 | 未关闭前不得宣称数据库已强制；关闭必须有声明、迁移、门禁和真实升级证据 |

注册表当前记录的典型逻辑引用包括：

- `outbox.aggregate_id` 与 `llm_metering_events.aggregate_id`：目标由聚合类型决定。
- `authorization_audit_records.actor_id`、`dsar_requests.subject_id`、`consent_records.subject_id`：主体多态。
- `access_lifecycle`、`tickets`、`sessions`、`user_role_bindings` 之间的审批、策略和生命周期引用：需在配置、角色或策略删除后保留历史。
- `pay_recon_items.local_payment_id`、`llm_metering_events.outbox_id`：财务或计量审计证据独立于源对象清理周期。

物理 FK 必须显式声明删除/更新动作，不能依赖数据库默认隐式行为。生成器会处理前向引用及方言限制；删除类结构变更仍需数据保留、备份和回滚方案，不能以“生成器拒绝”替代评审。

## 事务、审计与 Outbox 一致性

- 应用用例通过 UoW 开启事务，仓储共享同一事务 DBTX。PG 在事务开始后设置局部租户 GUC；MySQL 没有同等 RLS，需依赖显式条件。
- 大量管理写路径通过 `auditoutbox.EmbedAuditOutboxPlain` 在同一事务写入业务数据、审计 `records` 和 `outbox_events`。序列化或数据库错误应使事务回滚；是否所有写路径都已覆盖仍需逐域核对，不能由共享函数推断全覆盖。
- Outbox 的“业务与事件同事务”和“worker 领取不重复”是两个问题。至少一次投递允许重复，消费端需以事件 ID、业务唯一键或幂等处理降低副作用；fencing/owner/revision 不能消除 handler 已成功但确认丢失造成的重复副作用。
- 审计链要求记录体、前序哈希和当前摘要连续；并发写链、锚定和验证需要独立锁与失败处理。数据库唯一约束可阻止部分重复链序号，但不能单独证明哈希算法、规范化编码和重链操作正确。

## 数据生命周期

`lifecycle.yaml` 是保留策略的唯一注册表；字典显示表命中的策略族，但不复制全部天数和 cron 数值。逻辑设计需区分：

| 机制 | 语义 | 不能据此声称的内容 |
|---|---|---|
| 软删除 `deleted_at` | 业务上隐藏或标记删除，行通常仍在库 | 不等于隐私擦除、归档或磁盘空间释放 |
| `expires_at` / 过期列 | 允许按明确时刻清理、撤销或拒绝使用 | 不等于已有 worker 在所有方言、所有表执行删除 |
| 追加型日志/审计/历史 | 保留安全、财务或协议证据，限制普通更新和删除 | 不等于不可变存储、WORM 或已完成冷归档 |
| Outbox 状态与租约 | pending、processing、succeeded、dead 等状态驱动重试、回收和人工处置 | 不等于 pending 有固定 TTL，也不等于死信可自动删除 |
| 隐私擦除策略 | 在批准请求后匿名化或删除个人数据，保留必要审计骨架 | 不等于备份、对象存储、外部 Provider 和搜索索引已同步擦除 |
| 租户删除 | 按 FK、财务/法务保留和隐私策略组合处理 | 不等于对所有表统一 CASCADE，也不等于区域备份立即清除 |

新增 `deleted_at`、过期列或命中追加型命名规则时，必须同步生命周期登记。清理任务必须分批、可重入、可观测，并在真实目标库验证锁、副本延迟和大事务影响；具体保留期限以注册表及合规批准为准。

## 敏感数据分级与控制

下表是数据库设计审查使用的控制分级，用于确定最小权限、日志、展示和加密要求，不替代组织正式的数据分类制度，也不表示已完成逐字段扫描。`[待确认]` 安全负责人需把该映射并入正式数据分类与合规清单。

| 级别 | 典型数据 | 存储与访问要求 | 展示与审计要求 |
|---|---|---|---|
| 公开/低敏 | 区域字典、公开应用元数据、公开 issuer/JWKS、非敏感显示名称 | 仍需租户边界和完整性校验；公开只读路径不得顺带读取凭据列 | 防止通过详情接口扩大字段暴露 |
| 内部 | 组织设置、角色/组名称、资源配置、订单状态、用量与配额、一般通知 | 最小权限、可信租户过滤、管理面授权、变更审计 | 列表与日志避免无关个人信息；导出需授权 |
| 敏感个人/业务数据 | 用户档案、联系方式、地址、IP/User-Agent、登录记录、支付与账单信息、DSAR、风险信号、工单内容 | 按用途最小化；必要时字段加密或令牌化；严格租户与导出权限；保留和擦除策略 | API 按需脱敏，日志禁止记录完整载荷；访问、导出和删除应审计 |
| 高敏凭据与密钥材料 | 口令哈希、MFA secret/恢复码、session/refresh/access token、客户端密钥、API Key、私钥、Provider access secret、WebAuthn 凭证、设备证明、完整加密信封 | 只存设计要求的哈希、密文或公开材料；密钥由 KMS/KEK 体系管理；禁止明文落日志、快照和前端构建产物；轮换、撤销和重加密可追踪 | 读接口只返回 `XxxSet`/前缀/掩码；不得回显完整 secret；异常与审计元数据不得携带原文 |

### 已声明的具体控制及边界

- 令牌和客户端密钥多以 `token_hash`、`secret_hash`、`client_secret_hash` 等形式保存；哈希不等于可公开，仍须按高敏数据限制访问。
- AI Provider 存在 `api_key_sealed` 与指纹；部分身份、通知、LDAP、Key 等表仍有 secret、private key 或配置载荷列。是否已全部经字段加密器处理，必须沿写入/读取代码逐列确认，不能凭列名或 `crypto.yaml` 推断。
- `encryption_keys` 保存密钥元数据与状态，主密钥/KEK 的外部托管和访问策略不属于表结构本身。密钥用途、版本、租户范围和轮换状态需与实际 KMS、启动探测及重加密 worker 一致。
- 证书公钥 PEM、JWKS 和非敏感 secret 前缀可以用于展示或验签；私钥、完整令牌和明文恢复码不在此列。
- 审计记录可能包含请求 IP、User-Agent、主体和资源元数据，应按敏感个人/业务数据处理；截断必须可识别，不能因截断破坏审计链语义。
- PostgreSQL RLS 是纵深防御的一层，不是字段级加密或列脱敏。拥有超级用户、BYPASSRLS、备份读取或应用高权限的主体仍可能看到敏感列，需独立的权限、密钥和审计控制。

## 逻辑到物理的评审检查

每次结构或领域模型变更至少回答：

1. 主键、业务键、全局/租户内/活跃唯一键是否明确，是否与 `ON CONFLICT` 或幂等查询匹配。
2. 每个 UUID `*_id` 是物理 FK、已登记逻辑引用还是待补缺口；删除动作是否符合历史保留要求。
3. 多父对象是否需要同租户校验，间接表的 RLS 父链是否完整，`WITH CHECK` 是否覆盖写入。
4. 状态闭集、状态迁移、软删除唯一性、revision 和一次性消费是否由正确层强制。
5. 生命周期是否登记，清理由哪个进程执行，在目标方言是否已验证。
6. 新字段属于哪一级，是否需要加密、脱敏、审计、保留或隐私擦除，是否会进入日志和导出。
7. 变更在 PostgreSQL 增量链、其他方言当前态 V1、回滚、字典和测试中是否一致。
