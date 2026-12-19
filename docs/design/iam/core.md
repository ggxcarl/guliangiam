---
doc_id: GL-IAM-DES-002
title: IAM 核心：组织、身份目录、授权与应用
version: 1.0.0
status: draft
owner: IAM 技术负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-DES-001
downstream:
- GL-IAM-TST-001
related:
- docs/requirements/functional.md
- docs/requirements/data.md
- docs/architecture/data-flow-and-integration.md
- docs/architecture/security-architecture.md
- docs/generated/database/identity.md
- docs/generated/database/authz.md
- docs/generated/database/tenant.md
- internal/app/organizations
- internal/app/users
- internal/app/groups
- internal/app/roles
- internal/app/permissions
- internal/app/applications
- internal/app/providers
- internal/app/invitations
- internal/domain/uow/uow.go
- contracts/schema/10_tenant.yaml
- contracts/schema/20_identity.yaml
- contracts/schema/30_authz.yaml
- contracts/registries/state-machines.yaml
- contracts/registries/tenant-isolation.yaml
- contracts/registries/open-items.yaml
- docs/adr/ADR-003-casbin-tenant-boundary.md
- docs/adr/ADR-028-multi-level-org-domain-federation.md
- docs/adr/ADR-037-provider-registry-boundary.md
classification: internal
---

# IAM 核心：组织、身份目录、授权与应用

设计锚点：[DESIGN:iam/core]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | IAM 技术负责人 | 建立组织、用户、组、角色、权限、应用、Provider 与邀请的域级详细设计 | 待评审 |

## 1. 上下文与需求映射

IAM 核心维护“哪个租户中的哪个主体，对哪个应用或资源具有何种管理能力”的基础事实。它向认证、协议、治理、商业和控制台提供组织、用户、组、角色、应用与 Provider 投影，但不负责 OAuth 令牌签发、MFA ceremony、ReBAC 求值或支付订阅状态。

| 需求组 | 本设计承接的行为 | 详细位置 |
|---|---|---|
| ORG-004/008/009/016/019/020 | 组织隔离、主题与安全策略继承、租户档位、套餐配额映射 | §2 |
| USER-001～005/015～020 | 用户 CRUD、导入导出、模拟登录边界、角色组绑定、交易/同意/会话投影 | §3～§5 |
| USER-006～014/017 | 外部身份、密码与 Access Secret 管理、MFA 管理集合 | §3；认证 ceremony 见 [认证与会话](../auth/authentication.md) |
| APP-001～012 | 应用与客户端、redirect URI、grant、认证方式、Provider 绑定、删除预检和品牌 | §6 |
| PROV-001～009 | Provider 配置、能力元数据、测试连接、密钥状态和轮换 | §7；通知/存储运行适配见 [平台基础设施](../infrastructure/platform.md) |
| PERM-001～012 | 角色、权限、策略、Enforcer、执行 API、热刷新和默认拒绝 | §5 |
| B2B-001～003 | 组织树、策略继承和委派管理 | §2；域名与 SSO 发现见 [身份治理与企业身份](../governance/identity-governance.md) |

需求编号的唯一定义在 [functional.md](../../requirements/functional.md)。上述映射不代表每条需求已有验收证据；尤其模拟登录、批量导入的大数据量、组织移动全矩阵、通用 revision CAS 和 Casbin 投影一致性仍按开放项核验。

## 2. 组织、租户拓扑与策略

### 2.1 职责边界

`internal/app/organizations/` 负责组织创建、更新、移动、删除预检、主题、安全策略、部署区域与配置继承。`internal/domain/organizations/` 定义组织树、密码策略、会话策略和继承规则；`tenant_instances`、`tenant_identities` 是拓扑与身份登记，不等同于 RLS 判定依据。

组织 ID 的权威来源是已验证会话、令牌、tenant scope 或受信系统作业。请求体、query、path 和 `X-Organization-*` 中的组织标识只用于表达目标；普通用户跨租户目标必须被拒绝，不能先按全局 ID 读取再过滤。平台管理员和 scope ticket 的跨租户路径由 ScopeAuthorizer 单独裁决并审计。

### 2.2 组织树与配置状态

父链变更必须在同一用例内检查目标父节点属于允许的授权范围、深度限制、环、孤儿和内置组织保护。`[代码事实]` `parent_move.go`、`tree_validation.go` 和相关 PG 测试包含父链与锁处理；`[待确认]` OPEN-API-107 所跟踪的跨根移动、并发移动、双方言和故障矩阵仍须逐项复验。

策略字段按 `inherit`、`override`、`locked` 等声明处理：子组织可继承或覆盖未锁定值，父级锁定项不能被子级修改。解析结果是运行时策略投影，不能把“保存了继承模式”当成所有登录和会话执行点已经读取同一投影。密码、会话、IP、限流、MFA 和品牌分别由对应执行点消费，新增字段必须同时定义继承、覆盖、锁定和缓存失效语义。

```mermaid
sequenceDiagram
  participant A as 租户/平台管理员
  participant H as OrganizationHandler
  participant S as OrganizationService
  participant T as 树与 Scope 校验
  participant U as UoW/OrganizationRepo
  participant C as 策略缓存与审计

  A->>H: PATCH parentId/securityPolicy + revision
  H->>S: 可信 org、actor、目标字段
  S->>T: 校验目标父节点、深度、环、scope 与锁定项
  T-->>S: 允许或拒绝
  S->>U: Begin，锁定旧祖先/新父链相关行
  S->>U: 条件更新组织与配置，检查 revision/影响行数
  S->>U: 同事务写审计与 Outbox
  U-->>S: Commit
  S->>C: 失效组织树、策略和导航缓存
  S-->>A: 新 revision；冲突返回 409/412 契约错误
```

图中的关键顺序是先裁决再落库，并在事务内复核并发后的树状态。缓存失效发生在提交之后；失效失败或消息延迟时，请求 PEP 和安全执行点不能长期把旧策略当作新授权。跨根、平台运维和区域迁移还需独立票据、审批和审计，不能复用普通父级下拉框的权限。

### 2.3 数据、异常与生命周期

组织主数据对应 `contracts/schema/10_tenant.yaml` 和 [租户字典](../../generated/database/tenant.md)。删除组织前必须检查用户、应用、订阅、支付、域名和活跃会话等关联；软删除不释放所有业务唯一键，也不等于立即擦除个人数据。区域字段和拓扑记录不证明区域驻留已强制，region guard 的 observe/enforce/off 模式及多区域控制面见 ARC-008。

组织读取需覆盖列表、by-id、slug、配置、子树、导出和统计。异常包括父节点不存在、跨租户父节点、成环、超深、锁定字段、revision 冲突、数据库死锁和缓存刷新失败；错误响应不暴露其他租户是否存在。删除、移动、策略变更和跨租户运维均写审计，Outbox 事件只表达已提交事实。

## 3. 用户、身份绑定与凭证管理

### 3.1 用户聚合

`internal/app/users/` 编排用户资料、状态、联系方式、自定义属性、角色、组、身份、MFA、密码、Access Key 和会话等子资源。`users` 与 `user_profiles`、`user_credentials`、`user_identities`、`user_mfa_methods` 等规范子表共同构成用户聚合；完整字段以 [身份字典](../../generated/database/identity.md) 为准。

创建用户时，服务端生成 UUIDv7、初始状态和必要验证记录，按组织策略处理用户名、邮箱、手机号及邀请关系。唯一性必须说明租户、规范化、验证状态和软删除语义；`[待确认]` OPEN-API-109 的邮箱唯一性歧义不能通过前端格式校验解决。禁用、锁定、删除、强制改密和重置密码不仅修改 `users.status` 或凭据字段，还要按安全状态联动会话、刷新令牌、remember-me、信任设备及后续请求活性检查。

### 3.2 外部身份与整体替换

`user_identities` 以 `(provider_id, subject)` 防止重复绑定。外部 IdP 的已验证邮箱、issuer、subject 和租户映射决定自动链接、待合并或拒绝；未验证邮箱不得自动绑定到既有本地账号。整体替换 identities、roles、groups 或 MFA 方法时，必须验证所有目标项属于同一可信授权范围，并保留替换前后差异，不能先删除旧集合再因单个非法 ID 留下半完成状态。

用户模拟登录是独立的高风险用例，不是普通“以该用户更新”。它要求单独权限、目标租户和范围检查、时限、审计及退出路径；不得签发可绕过目标用户状态或 step-up 的无限期会话。`[代码事实]` 存在 `impersonate_user.go`、受限 impersonation 投影和退出用例；`[待确认]` 各特殊登录入口、跨租户票据及敏感操作 AAL2 的完整矩阵见 OPEN-API-102/108。

### 3.3 密码与 Access Secret 管理

管理员设置密码、重置密码和轮换 Access Secret 与用户自助修改分开授权。密码只写当前批准的哈希和盐；算法白名单、历史比较、 pepper、过期及强制改密由认证安全组件执行，不能在 handler 中自行实现。Access Secret 创建后仅返回一次，数据库只保存哈希或约定的单向材料；旧 secret 的重叠窗口按 lifecycle 清理，读接口只返回 `SecretSet`、前缀或掩码及轮换时间。

批量导入和导出使用独立任务边界：逐行校验组织、角色、组、部门、唯一标识和文件大小，报告成功、跳过、失败行及脱敏原因；部分失败不能返回“全部成功”。导出包含个人数据，需要额外权限、审计、短期下载和租户过滤。Excel 解析公式注入、压缩包膨胀和超大单元格按上传安全规则处理。

### 3.4 数据与验证重点

用户列表采用白名单排序和稳定 `id` tiebreaker；详情、子资源、搜索、导出、批量 IN 和统计都要带租户与对象条件。缓存键包含可信租户、用户/权限版本和用途。删除后的登录标识、邀请、外部身份和唯一索引必须防止“复活”或误绑定；隐私擦除按 [身份治理与企业身份](../governance/identity-governance.md) 的 DSAR 流程处理。

测试至少覆盖两租户同 ID 攻击、伪造组织、软删除后重建、未验证邮箱绑定、整体替换中途失败、禁用后令牌仍被接受、Access Secret 重放与过期、导入部分失败及导出权限。PostgreSQL 验证 RLS 与事务回滚，MySQL 单独验证显式 organization 谓词。

## 4. 组、成员关系与目录树

`internal/app/groups/` 和 `internal/domain/groups/` 管理组资料、树形父子关系、成员关系与批量导入。组可用于角色绑定和 ReBAC 的主体嵌套，但三种关系不能混为一张“权限表”：组树表达目录结构，组成员表达主体集合，角色绑定表达授权，ReBAC 元组表达对象关系。

组移动和删除需检查子组、成员、角色绑定、应用供给及外部目录来源。外部同步器写入的组必须保留来源和外部 ID，避免本地修改在下一次同步时无提示覆盖；删除组前明确成员与授权的级联语义。成员整体替换使用事务和集合差异，单个移除使用独立授权检查，二者都要防止跨租户用户 ID、重复成员和自我提权。

关键异常是组循环、超深父链、并发移动、外部 ID 冲突、部分导入失败和策略同步失败。审计记录 actor、目标组、成员增减和来源；Outbox 可触发 SCIM/LDAP 下游供给。数据生命周期随组织，软删除和清理按 `lifecycle.yaml`，组成员历史若用于治理证据，不能因删组而在审计中丢失必要骨架。

## 5. 角色、权限、Enforcer 与策略执行

### 5.1 模块分工

| 模块 | 职责 | 明确边界 |
|---|---|---|
| `roles` | 角色定义、层级、角色权限集合、用户/组绑定与导入 | 不直接决定单个 API 的全部对象级结果 |
| `permissions` | 权限点、资源/动作、策略 CRUD、enforce/batch-enforce、对象/动作查询 | 不替代 ReBAC 元组求值和 ScopeAuthorizer |
| `enforcers` | Enforcer 配置、模型、适配器和组织/应用隔离 | 不允许把任意模型文本当作无风险代码执行 |
| `platform/scopeauthorizer` | 跨租户 scope、membership、critical/high-risk ticket 与平台运维裁决 | 不替代 API Casbin 或资源状态检查 |
| `rebac` | 关系元组、命名空间、展开和对象级覆盖 | 详见治理设计；本文件只定义执行顺序 |

策略格式为 `r = sub, dom, obj, act`、角色继承为 `g = _, _, _`。多 Enforcer 的域必须映射到可信组织或应用，不能由请求方选择任意 enforcer。权限变更不能允许租户管理员授予自己不存在的权限、把角色绑定到其他租户，或通过修改模型扩大执行面。

### 5.2 授权执行与投影一致性

请求依次经过会话、可信租户、CSRF、强制改密、APIAuthorization（Casbin，随后适用的 ReBAC）、ScopeAuthorizer 和 TenantFilter。Casbin nil、Enforce 错误、主体不明、enforcer 解析失败均 fail-close；ReBAC 故障返回其协议规定的失败，不得降级为仅 RBAC 放行。Casbin allow 不代表对象归属、组织子树、revision 或业务状态合法。

```mermaid
sequenceDiagram
  participant U as 管理员
  participant R as Role/PermissionService
  participant DB as 业务事务
  participant C as Casbin 投影
  participant P as 请求 PEP

  U->>R: 替换角色权限或用户角色集合
  R->>DB: 校验同租户、可授权范围与自我提权
  R->>DB: 更新绑定/策略、审计、Outbox并提交
  R->>C: 刷新对应域策略与缓存
  alt 刷新成功
    C-->>P: 后续请求使用新策略
  else 刷新失败或延迟
    C-->>P: 可能暂时保留旧投影
    R->>R: 记录失败、重试/告警，不宣称即时一致
  end
```

`[代码事实]` 数据库绑定和 Casbin 投影的同步发生在部分用例提交之后；`[待确认]` OPEN-API-110 跟踪投影一致性及失败恢复。目标是让撤销高风险权限尽快生效并可观测：失败必须重试、暴露滞后版本，必要时使受影响域的授权缓存失效或 fail-close，不能仅返回“刷新成功”。权限查询缓存同样不能成为撤销后的长期旁路。

### 5.3 事务、审计与验证

角色/权限整体替换、策略更新和绑定变更必须在同一事务中完成差异计算、业务写入、审计与 Outbox。策略文件或适配器的外部副作用若不能随数据库回滚，必须明确提交后补偿和对账，不得把“数据库回滚”描述为已撤销所有运行期 Enforcer 状态。

测试覆盖跨租户角色 ID、自我提权、策略模型非法、并发替换、重复请求、Enforcer 不可用、刷新失败、缓存旧域、batch-enforce 混合结果和策略热更新。权限查询和 enforce API 自身也要授权，普通用户不能借 objects/actions/roles 枚举其他租户策略。审计需记录变更前后规则或差异，敏感模型内容脱敏。

## 6. 应用、OAuth 客户端与登录配置

### 6.1 应用聚合与安全配置

`internal/app/applications/` 管理应用基本资料、OAuth Client、SAML/CAS 配置、自定义 scope、Provider M:N 绑定、登录 UI、登出 URL、反向代理主机和证书/JWK 投影。`applications` 与客户端凭据、redirect URI、provider binding、client JWK、证书等子表共同构成聚合；应用 slug 与 org+slug 的解析必须限定可信租户或公开登录所需的最小投影。

Client Secret 仅按当前单向哈希路径写入和校验，旧 legacy 字段不能成为新密钥来源。客户端私钥、JWKS URI、mTLS 证书和 SAML 签名材料按各自用途验证；管理详情只返回公钥、指纹、状态、掩码和时间。`CustomJs` 已废弃，禁止恢复执行租户任意 JavaScript；主题 CSS、自定义登录 URL 和登出跳转也需校验 scheme、主机和应用归属，防止开放重定向与脚本注入。

### 6.2 Redirect URI、grant 与 Provider 绑定

Redirect URI 必须为绝对 URL 并按完整字符串精确匹配：HTTPS，禁止通配符、正则、后缀匹配、fragment 和 userinfo；仅 `127.0.0.1`、`::1` 回环字面量允许规定的明文 HTTP 例外。grant、token endpoint 认证方式、响应类型和 Provider 绑定使用注册表闭集，但“可配置”不等于对应 grant 已通过运行期验收。`client_secret_jwt` 为永久非目标，不得因管理表单或旧数据重新接受。

Provider 绑定整体替换时验证 Provider 与应用属于同一租户、类型适用于该登录方式，并检查冲突的身份映射。删除应用前返回用户授权、令牌、会话、SAML 配置、Provider 绑定及资源关联摘要；删除后客户端认证、授权页、刷新和回调必须失败，已发令牌按撤销策略处理。

### 6.3 导入导出、异常与数据生命周期

应用导入导出是高风险批量路径：导出不得包含明文 secret、私钥或访问令牌；导入需区分新建、更新、冲突和跳过，校验全部 URL、scope、grant、外部 ID 与租户归属。预检通过不代表逐条写入一定成功，响应必须含逐项结果和可恢复的错误摘要。

常见异常包括 client ID 冲突、非法 redirect、无效 JWKS、URI 不可达、Provider 类型不匹配、删除关联阻止、并发 revision 和公开投影泄露配置。应用创建、更新、密钥轮换、绑定变更、删除和导入均审计；密钥操作不记录明文。应用软删除后的唯一 client ID、域名和 slug 处理按 Schema 与生命周期执行，财务/审计关联不得被级联物理删除破坏。

## 7. Provider 与外部连接配置

`internal/app/providers/` 统一维护身份 OAuth/OIDC、验证码、通知、存储、支付、Face ID、IDV 和 AI 相关配置的管理入口；身份 Provider 包括具名厂商/平台构造器与 `custom` 通用 OAuth，Goth 供应商清单以代码注册为准。AI Provider 的专用模型、路由和密钥由 AI 网关域负责，两者不能重复定义同一运行时事实。ADR-037 划定统一注册与分域适配边界，具体 provider 类型以 `contracts/registries/provider-kinds.yaml` 和代码构造器为准。

配置按类型校验必填字段、回调 URL、issuer/JWKS、client 认证方式、区域与能力。测试连接只能证明本次探测的限定结果，不能把任意 HTTP 200、HTML 或重定向当作认证成功；探测目标必须经过 SSRF、DNS rebinding、重定向和端口控制，响应大小、超时和错误正文受限。测试不得使用生产秘密向非批准环境发送真实消息，也不得在错误中回显 secret。

可逆 Provider secret 使用当前批准的信封加密；读接口返回 `SecretSet`、掩码、版本和轮换状态，“掩码原样回写”解释为保留原值而不是把掩码再次加密。轮换支持新旧版本重叠、验证和撤销，一致性 Worker 处理缓存及外部状态差异；删除前检查应用绑定、支付通道、通知事件和同步任务。真实厂商互操作、限流、分页与证书轮换分别验证，不能由 test-connection 单测替代。

## 8. 邀请、资源及关联目录能力

邀请用例生成一次性、短期、绑定组织/角色/邮箱或手机号的凭证。创建、重发、撤销、接受和过期使用注册状态；接受时原子消费并重新校验邀请、用户、组织策略和租户，不能仅凭邀请中的角色字段直接提权。发送侧受频控和验证码保护，响应防账号枚举；过期、撤销、重放和跨组织使用均拒绝并审计。

`internal/app/resources/`、`forms/`、`certs/`、`gateway/` 等提供资源、上传、表单、证书和网关站点等周边管理能力。它们复用同一可信租户、权限、文件校验、审计与生命周期规则；对象存储 key 不能只由客户端文件名或 URL 决定，下载和导出必须重新做权限判定。证书私钥属于机密材料，列表和导出不得返回私钥；ACME、域名续验和实际 HTTPS 生效是不同验证结论。

## 9. 跨模块测试、可观测性与运维

每个写用例至少验证：正常创建/更新、非法字段、跨租户 ID、无权限、对象不属于当前状态、重复幂等键、revision 冲突、事务中审计或 Outbox 失败、提交后缓存/策略刷新失败。列表和导出另测 by-id、批量 IN、排序、分页 tiebreaker、软删除、缓存切换租户和统计口径。

日志记录 request ID、可信租户、actor、资源类型/ID、动作和结果；不得记录密码、Client Secret、Access Secret、完整令牌、恢复码或 Provider 明文配置。重点指标包括写入冲突、跨租户拒绝、Provider 探测失败、策略刷新滞后、邀请接受失败、导入逐行失败和清理任务剩余量。告警应按域和错误类型聚合，避免把用户输错密码或普通 404 当作系统故障。

运维操作包括组织策略变更、角色修复、Provider 轮换、邀请撤销、应用删除预检和缓存/Enforcer 刷新。生产数据修复必须走独立授权、备份或事务预检和审计，不能通过修改请求中的 organizationId 跨租户操作。MySQL 调度器、跨租户矩阵和通用 CAS 的缺口分别跟随 OPEN-API-105/103；组织移动与 Casbin 投影分别跟随 OPEN-API-107/110，直至对应 close_condition 有可复验证据。
