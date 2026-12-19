---
doc_id: GL-IAM-DBD-002
title: 概念数据模型、核心实体与租户所有权
version: 1.0.0
status: draft
owner: DBA/架构
approver: null
baseline: b90e114
upstream:
- GL-IAM-DBD-001
downstream: []
related:
- docs/database/README.md
- docs/database/logical-model.md
- docs/generated/database/tenant.md
- docs/generated/database/identity.md
- docs/generated/database/authz.md
- docs/generated/database/session.md
- docs/generated/database/commerce.md
- docs/generated/database/ai_gateway.md
- contracts/schema/10_tenant.yaml
- contracts/schema/20_identity.yaml
- contracts/schema/30_authz.yaml
- contracts/schema/40_session.yaml
- contracts/registries/tenant-isolation.yaml
- contracts/registries/referential-integrity.yaml
- .trae/documents/sdlc-evidence/database.md
classification: internal
---

# 概念数据模型、核心实体与租户所有权

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | DBA/架构 | 建立核心实体、关系基数、租户所有权和逻辑引用边界 | 待评审 |

## 建模口径

概念模型以业务聚合为单位，不逐表复制字段，也不把所有规范化子表、历史表和平台表塞入一张图。图中实线表示声明中可定位的物理外键关系；虚线表示多态、跨聚合或需保留历史证据的逻辑引用。Mermaid 标签用于解释业务语义，最终基数和删除行为以声明式 Schema 及[域字典](README.md#13-个域的字典索引)为准。

以下是当前结构的概念抽象，不是重新设计的目标模型。`[契约事实]` 表示关系已在 YAML 声明；“应用层必须校验”表示数据库无法用单一外键保证该引用。

## 核心实体关系：租户与身份 ER

```mermaid
erDiagram
    ORGANIZATIONS ||--o{ ORGANIZATIONS : "parent_id / 下级组织"
    ORGANIZATIONS ||--o| TENANT_IDENTITIES : "租户身份"
    ORGANIZATIONS ||--o{ TENANT_INSTANCES : "部署拓扑"
    ORGANIZATIONS ||--o{ ORGANIZATION_DOMAINS : "域名"
    ORGANIZATIONS ||--o{ USERS : "拥有"
    ORGANIZATIONS ||--o{ APPLICATIONS : "拥有"
    ORGANIZATIONS ||--o{ ROLES : "定义"
    ORGANIZATIONS ||--o{ GROUPS : "定义"

    USERS ||--o| USER_CREDENTIALS : "user_id 一对一"
    USERS ||--o| USER_PROFILES : "user_id 一对一"
    USERS ||--o{ USER_MFA_METHODS : "拥有"
    USERS ||--o{ USER_IDENTITIES : "外部身份绑定"
    USERS ||--o{ USER_ROLE_BINDINGS : "直接授权"
    ROLES ||--o{ USER_ROLE_BINDINGS : "被授予"
    USERS ||--o{ USER_GROUP_MEMBERSHIPS : "组成员"
    GROUPS ||--o{ USER_GROUP_MEMBERSHIPS : "包含"
    ROLES }o..o{ PERMISSIONS : "授权语义关联，无 role_id 物理 FK"

    APPLICATIONS ||--o| APP_OAUTH_CONFIG : "application_id 一对一"
    APPLICATIONS ||--o{ APP_CLIENT_SECRETS : "密钥轮换历史"
    APPLICATIONS ||--o{ APP_CLIENT_CERTIFICATES : "客户端证书"
    APPLICATIONS ||--o{ SESSIONS : "登录会话"
    USERS ||--o{ SESSIONS : "建立"
    APPLICATIONS ||--o{ ACCESS_TOKENS : "签发"
    USERS ||--o{ ACCESS_TOKENS : "持有"
    ACCESS_TOKENS ||--o{ REFRESH_TOKENS : "access_token_id"
    REFRESH_TOKENS ||--o{ REFRESH_TOKENS : "family_id 自引用"
    USERS ||--o{ AUDIT_RECORDS : "actor_id 可置空"
```

### 基数与聚合说明

| 关系 | 基数 | 关键规则 |
|---|---|---|
| 组织到自身 | 一个上级组织可有多个下级；每个组织至多一个 `parent_id` | 物理自引用 `ON DELETE RESTRICT`，组织树移动还需应用层防止环与跨租户越权；单靠 FK 不能证明无环 |
| 组织到用户、应用、角色、组 | 一对多 | 核心资源均有直接 `organization_id`；组织删除策略并不完全相同，用户/应用/角色的关键 FK 可能为 `RESTRICT`，不能统一假设级联清空 |
| 用户到凭据、档案及配置子表 | 对 `user_id` 主键的一对一或一对零/一 | 子表通过用户归属间接获得租户边界；用户主表与子表写入应由同一用例事务保证 |
| 用户、角色与绑定 | 用户与角色多对多，由 `user_role_bindings` 承载 | 复合主键为 `(user_id, role_id)`；另有逻辑 `lifecycle_id` 指向访问生命周期，不建物理 FK |
| 用户、组与成员关系 | 用户与组多对多，由 `user_group_memberships` 承载 | 复合主键为 `(user_id, group_id)`；同租户约束不能只依赖两列各自 FK，写入时须校验用户与组属于同一组织 |
| 角色与权限 | 概念上一对多/权限集合 | `permissions` 的具体唯一范围、角色关联方式以授权域声明为准；Casbin 规则是另一套策略存储，不应与 `permissions` 表误当同一事实 |
| 应用到协议配置 | 一个应用可关联若干配置或轮换记录 | 多数配置子表以 `application_id` 为键；不同配置的一对一约束、活跃唯一索引和轮换窗口需逐表查看 |
| 会话与令牌 | 用户、应用一对多；刷新令牌可关联访问令牌及同家族令牌 | 哈希唯一、过期、撤销、轮换和复用检测共同成立；`family_id` 自引用不能替代应用层的并发轮换裁决 |

## 商业、AI 与工作负载 ER

```mermaid
erDiagram
    ORGANIZATIONS ||--o{ PRODUCTS : "商品"
    ORGANIZATIONS ||--o{ PLANS : "套餐"
    PLANS }o..o{ PRICINGS : "pricings.plans JSON 语义关联"
    PRODUCTS }o..o{ ORDERS : "订单 JSON 快照，无 product_id FK"
    USERS ||--o{ ORDERS : "下单人可空"
    ORDERS ||--o{ PAYMENTS : "支付尝试/记录"
    ORDERS }o..o{ SUBSCRIPTIONS : "订单到订阅无 order_id FK"
    PLANS ||--o{ SUBSCRIPTIONS : "plan_id 可置空"
    PRICINGS ||--o{ SUBSCRIPTIONS : "价格"
    ORDERS ||--o{ COUPON_USAGE : "核销"
    COUPONS ||--o{ COUPON_USAGE : "被使用"

    ORGANIZATIONS ||--o{ LLM_PROVIDERS : "上游配置"
    LLM_PROVIDERS ||--o{ LLM_MODELS : "物理模型"
    LLM_MODEL_ALIASES ||--o{ LLM_ROUTES : "别名路由"
    LLM_MODELS ||--o{ LLM_ROUTES : "候选模型"
    ORGANIZATIONS ||--o{ LLM_API_KEYS : "数据面密钥"
    LLM_PROVIDERS ||--o{ LLM_USAGE_LOGS : "用量"
    LLM_MODELS ||--o{ LLM_USAGE_LOGS : "实际模型"
    LLM_API_KEYS ||--o{ LLM_USAGE_LOGS : "调用密钥可置空"

    ORGANIZATIONS ||--o{ IDENTITY_POOLS : "身份池"
    IDENTITY_POOLS ||--o{ FEDERATION_TRUSTS : "联邦信任"
    IDENTITY_POOLS ||--o{ SERVICE_ACCOUNTS : "服务账号可置空"

    ORGANIZATIONS ||--o{ TICKETS : "审批请求"
    ORGANIZATIONS ||--o{ ACCESS_LIFECYCLE : "JIT/生命周期"
    ACCESS_LIFECYCLES ||..o{ SESSIONS : "lifecycle_id 逻辑引用"
    TICKETS ||..o{ ACCESS_LIFECYCLE : "ticket_id 逻辑引用"
```

> 图中 `ACCESS_LIFECYCLES` 仅为 Mermaid 实体显示名，对应表 `access_lifecycle`。`PRODUCTS` 与 `ORDERS` 的概念关系不等同于存在一个永远不变的物理 `product_id` 外键；订单还以 JSON 快照保存购买时明细，具体列与 FK 以商业域字典为准。

### 商业与计量边界

- 订单、支付、订阅、退款、对账和交易是不同聚合，不应合并成一张“支付状态表”。支付回调回执、支付尝试和对账明细分别保留外部流水、回调证据与内部账务差异。
- `pay_recon_items.local_payment_id` 是指向 `payments.id` 的逻辑引用，用于在支付后续变化或删除时保留对账历史；没有物理 FK 不代表可以写入任意不存在的支付，创建时仍需应用校验。
- `coupon_usage` 无直接 `organization_id`，通过优惠券、订单和用户等父表形成间接租户边界。跨父表一致性必须由用例和事务保证。
- AI Provider、模型、别名、路由、密钥、价格版本、健康和用量是不同生命周期对象。用量日志保留 provider/model/alias 等历史引用，部分 FK 使用 `RESTRICT` 或 `SET NULL`，不能按普通配置删除理解。
- `llm_metering_events.aggregate_id` 是由 `aggregate_type` 决定目标的多态逻辑引用；`outbox_id` 为长期保留计量审计而指向 Outbox，不随 Outbox 清理做物理级联。

### 工作负载身份边界

身份池属于组织；联邦信任必须属于同一组织的身份池；服务账号可选择关联身份池，池删除时关联置空。服务账号 `client_id` 全局唯一，而组织内名称唯一。上述唯一性范围不同，不能把 `client_id` 改成仅租户内唯一，也不能把服务账号与人类用户混成同一实体。

## 审计、Outbox 与跨域逻辑引用

```mermaid
erDiagram
    ORGANIZATIONS ||--o{ AUDIT_RECORDS : "租户审计"
    AUDIT_CHAIN_ANCHORS ||..o{ AUDIT_RECORDS : "按 chain_id 锚定链段"
    ORGANIZATIONS ||--o{ OUTBOX : "事务内事件"
    OUTBOX ||--o{ OUTBOX_DEAD_LETTERS : "死信处置"
    ORGANIZATIONS ||--o{ IDEMPOTENCY_KEYS : "可信组织范围"
    OUTBOX }o..o{ ANY_AGGREGATE : "aggregate_type + aggregate_id 多态引用"
    AUTHORIZATION_AUDIT_RECORDS }o..o{ ANY_ACTOR : "actor_type + actor_id 多态主体"
    DSAR_REQUESTS }o..o{ ANY_SUBJECT : "subject_type + subject_id"
```

- **审计记录**：`records` 有直接 `organization_id`，`actor_id` 指向用户且删除时可置空。审计链的 `chain_id`、`chain_seq`、`prev_hash`、`entry_hash` 与链锚点共同提供防篡改和连续性证据；链锚点与记录的关系不能只用一个普通外键表达。
- **Outbox**：业务写入与事件应在同一事务内完成；`aggregate_id` 指向何种表由 `aggregate_type` 决定，因此登记为永久多态逻辑引用。事件投递至少一次，不代表消费侧恰好一次。
- **幂等键**：按可信组织、主体、方法、路径和请求指纹隔离。它不是业务聚合的永久唯一约束，过期清理与业务键的唯一约束分别承担不同职责。
- **平台与跨租户证据**：平台管理员、scope、跨租户票据、授权链状态和授权审计记录属于平台作用域，不能套用普通成员的“当前组织 equals organization_id”模型。
- **隐私与同意**：DSAR 和同意记录的 `subject_type + subject_id` 可以指向不同主体类型，采用逻辑引用；应用必须校验主体存在、类型匹配且属于同一可信租户。

## 租户所有权分类

`contracts/registries/tenant-isolation.yaml` 要求每张表归入 direct、indirect、self_scoped、platform_scoped 或 global 之一。概念层应先判断数据归谁所有，再选择物理隔离路径。

| 分类 | 判定方式 | 典型实体 | 完整性责任 |
|---|---|---|---|
| direct | 表含 `organization_id` | organizations 之外的多数业务主表、订单、支付、审计记录、AI 配置、Outbox | 外键保证组织存在；应用与数据库策略保证读写范围；复合资源关系还须防止跨组织父对象 |
| indirect | 无该列，经父表 EXISTS/IN 谓词继承 | 用户凭据与档案、会话、访问/刷新令牌、绑定关系、协议子状态、部分工单消息 | 父链必须稳定可达；父表删除策略与 RLS 子查询共同决定可见性，不能仅因“有 user_id”认定安全 |
| self_scoped | 以自身 `id` 对齐当前组织 | organizations | 普通成员只能看到当前组织；平台管理路径需要显式特权上下文 |
| platform_scoped | 仅平台超管可达 | 平台管理员、管理员 scope、跨租户操作、授权链状态、授权审计记录 | 平台授权、审批票据和审计前置；不能把平台表暴露成普通租户资源 |
| global | 无租户归属且登记理由 | 区域字典、DPoP 重放键、加密密钥及重加密进度、受信 adapter 作用域下的 Casbin 规则 | 必须确实不含租户私有内容；全局密钥或重放键不能通过“global”分类获得普通租户写权限 |

### 跨租户与跨聚合不变量

1. 请求中的组织字段不是可信租户来源。可信租户由已认证会话/令牌、tenant scope 和授权链裁决；只有特权模式可按审批范围采用目标组织。
2. 两个各自存在的父对象不一定属于同一租户。订单与用户、应用与身份提供方、模型与 Provider、角色与用户等组合，写入时必须校验同组织或明确的平台共享语义。
3. 多态引用无法由数据库外键验证目标表、目标行或租户一致性，必须由应用在写入事务中校验；历史证据通常选择保留而不是随源对象级联删除。
4. 逻辑引用不等于“无约束”。其存在性、类型、租户、保留期和删除后的显示语义由领域用例、注册表和测试共同承担。
5. 组织删除不是统一的 `CASCADE`。需要区分业务主数据、财务与审计证据、密钥与平台配置、活跃会话和异步事件，并按各表 FK 与隐私擦除策略执行。

## 未在概念图中展开的内容

通知、LDAP/SCIM、风险、IGA、连接器、表单、配额、计量聚合、区域部署等仍属于完整模型，可从[README 域索引](README.md#13-个域的字典索引)进入对应字典。未展开不代表这些表是辅助或可选；其键、RLS 谓词、生命周期和引用登记同样受声明与门禁约束。

真实数据量、父子分布、组织层级深度、热点租户、实体增长速率和保留存储量均无实测输入。`[待确认]` DBA 与 SRE 需在容量评审中提供生产或等效压测数据，本文不据此编造分区数、表空间大小或容量承诺。
