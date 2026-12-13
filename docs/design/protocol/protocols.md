---
doc_id: GL-IAM-DES-004
title: OAuth/OIDC、SAML、CAS、SCIM、LDAP、RADIUS 与 Kerberos
version: 1.0.0
status: draft
owner: 协议技术负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-DES-001
downstream:
- GL-IAM-TST-001
related:
- docs/requirements/functional.md
- docs/architecture/data-flow-and-integration.md
- docs/architecture/security-architecture.md
- docs/generated/database/protocol.md
- docs/generated/database/session.md
- docs/generated/database/identity.md
- docs/generated/database/governance.md
- internal/app/auth
- internal/app/scim
- internal/app/ldapsync
- internal/app/syncers
- internal/app/radius
- internal/infra/saml
- internal/infra/ldap
- internal/infra/radius
- internal/infra/kerberos
- internal/transport/http/api/v1/scim/routes.go
- contracts/registries/grant-types.yaml
- contracts/registries/short-lived-state.yaml
- contracts/registries/outbox.yaml
- contracts/registries/open-items.yaml
- docs/adr/ADR-004-pkce-s256.md
- docs/adr/ADR-026-workload-identity-federation.md
- docs/adr/ADR-028-multi-level-org-domain-federation.md
- docs/adr/ADR-030-scim-outbound-jml-provisioning.md
- docs/design/protocol/protocols.md
- docs/design/protocol/protocols.md
- docs/design/protocol/protocols.md
classification: internal
---

# 协议与目录集成

设计锚点：[DESIGN:protocol/protocols]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 协议技术负责人 | 建立 OAuth/OIDC、SAML、CAS、SCIM、LDAP、RADIUS、Kerberos 与联邦协议的边界和失败设计 | 待评审 |

## 1. 协议域职责与需求映射

协议域把外部标准报文转换为平台的认证、授权、用户供给和票据用例。它复用 IAM 用户/应用/组织、认证会话、审计和 Outbox，但每种协议保留自己的端点、客户端认证、错误响应、重放缓存和状态语义。管理 API 的统一错误映射、POST/PATCH 幂等头和浏览器 CSRF 规则不能机械套到 token、SAML ACS、SCIM 或 RADIUS 报文；这些入口必须在路由声明中显式登记安全链与公开范围。

| 协议/能力 | 主要需求 | 设计章节 |
|---|---|---|
| OAuth2/OIDC 授权码、PKCE、grant、发现、内省、撤销、Device、Token Exchange、DPoP | AUTH-017～033、074、093；WLI-005 | §2～§4 |
| SAML IdP/SP、metadata、SSO/SLO、外部 IdP 联邦 | AUTH-034～038、076、094/095 | §5 |
| CAS 1/2/3、service/proxy ticket、logout | AUTH-039/040；FE-014 | §6 |
| SCIM 2.0 入站与出站调和 | AUTH-072；PROV-010/011；IGA-005 | §7 |
| LDAP 登录、配置、预览、同步及其他目录 syncer | PROV-010/011；INFRA-011～014 | §8 |
| RADIUS 与计费 | SEC-006/007 | §9 |
| Kerberos/SPNEGO | AUTH-073 | §10 |
| 企业域名路由、Workload federation、Actions 边界 | AUTH-094～098；B2B-004/005；WLI-002～006；EXT | §11；治理细节见另一设计 |

协议支持矩阵必须按“配置可见、代码路径存在、单元/一致性测试通过、真实对端互操作通过”分别记录。OIDC 官方套件、SAML 互操作、CAS 客户端、SCIM 厂商、LDAP 目录、KDC 和 NAS 设备的结果不能相互替代。

## 2. OAuth2/OIDC 客户端与授权请求

### 2.1 应用注册和请求校验

OAuth 客户端是 IAM 应用的协议投影。授权端点先解析可信的 org/app/issuer 上下文，再校验 client 状态、response_type、grant 配置、redirect URI、scope、state、PKCE 和登录需求。redirect URI 使用绝对 URL 完整字符串精确匹配，禁止通配符、后缀、正则、fragment 和 userinfo；仅批准的回环 HTTP 例外可用。公开客户端和授权码公共客户端必须使用 PKCE S256，plain 不接受。

`nonce`、state、code challenge、DPoP challenge 和 OIDC issuer 各有用途，不能互相替代。授权请求中的重复参数、非法编码、超大 query、未知 response mode 和不支持的 scope 按协议错误处理；错误重定向只能发往已验证的 redirect URI，避免把授权码或错误详情送到开放重定向目标。

### 2.2 Authorization Code + PKCE 主流程

```mermaid
sequenceDiagram
  participant B as 浏览器
  participant C as 客户端应用
  participant A as Authorization Endpoint
  participant L as 登录/MFA/Consent
  participant T as Token Endpoint
  participant R as Code/Token/Session 仓储
  participant J as JWKS/Keyring

  B->>C: 发起登录
  C-->>B: authorize + client_id + redirect_uri + state + code_challenge
  B->>A: 授权请求
  A->>A: 校验客户端、精确 redirect、response_type、scope、PKCE
  A->>L: 需要时完成认证、step-up 与 consent
  L-->>A: 已认证主体、AAL/amr/auth_time、consent
  A->>R: 保存一次性授权码，绑定 client/user/session/redirect/scope/PKCE/nonce
  A-->>B: 302 redirect_uri?code=...&state=...
  B->>C: 回调 code/state
  C->>T: code + code_verifier + 客户端认证
  T->>R: 原子消费 code 并核对 client/redirect/PKCE/过期
  T->>R: 校验会话、用户、应用与授权仍有效
  T->>J: 按用途和 kid 选择签名/验证密钥
  T-->>C: access token、刷新令牌（如允许）、ID Token
```

授权码必须短期、一次性并绑定客户端、用户、会话、redirect URI、scope、PKCE 和 nonce。消费使用原子状态守卫；重复使用应拒绝、写安全审计，并按策略撤销关联令牌族，而不是再次返回令牌。token endpoint 重新校验 `redirect_uri`、client 认证、应用状态、用户活性、授权范围和 code 过期，不能因为 code 已签名就跳过数据库状态。

ID Token 的 iss、aud、exp、iat、nonce、auth_time、acr/amr、sid 和 subject 按当前 profile 生成。仅授权请求携带 nonce 时要求回显并精确校验；不能把 DPoP nonce 与 OIDC nonce 混用。UserInfo、introspection 和 logout 的主体语义需区分用户、应用和 service account；ADR-038 的 Principal 目标尚未完全落地时，不得宣称所有主体都具有相同的用户 claim 或会话模型。

### 2.3 客户端认证与密钥

token endpoint 支持的 `client_secret_basic`、`client_secret_post`、`none` 以应用配置和注册表为准；私有密钥 JWT、private_key_jwt、mTLS 等按已实现 profile 单独验收。client secret 使用单向哈希，校验采用恒定时间语义并避免通过错误差异枚举 client。JWT 客户端断言校验 issuer/subject/audience、签名算法、`kid`、JWKS/JWKS URI、exp/nbf、jti 重放和客户端状态；JWKS URI 获取受 SSRF、大小、超时、缓存和密钥轮换约束。

`client_secret_jwt`（HS256）是永久非目标：不得注册、宣告或接受，也不得因新增 KMS 能力自动重开。客户端断言只证明客户端身份，不替代 authorization code、JWT bearer grant 或 token exchange 所需的授权许可。

## 3. Grant、令牌端点与发现

### 3.1 各 grant 的独立边界

| Grant/能力 | 设计要点 | 失败与验证重点 |
|---|---|---|
| Client Credentials | 认证客户端并按其自身 scope/权限签发，不伪造用户主体 | 应用与 service account 主体差异、租户、scope、禁用和密钥轮换 |
| Refresh Token | 旋转、family 绑定、重用检测、撤销和会话活性 | 并发刷新、旧 token 重放、client 绑定、撤销传播 |
| Device Authorization（RFC 8628） | device_code/user_code 分离、用户确认、轮询 `authorization_pending`/`slow_down`/`expired_token`/`denied` | 码枚举、频控、并发确认、过期和一次性兑换 |
| JWT Bearer（RFC 7523） | 校验断言签发者、受众、时效、jti、签名和授权映射 | 断言重放、算法混淆、client 认证与 grant 混淆 |
| Token Exchange（RFC 8693） | subject_token 类型白名单、actor/act 链、audience/resource 和 scope 只收敛 | 跨租户委托、越权扩 scope、主体映射和委派链长度 |
| DPoP（RFC 9449） | proof 的 htm/htu/iat/jti、nonce、key 绑定和重放缓存 | 算法降级、nonce 共享存储故障、重放与 access token 绑定 |
| mTLS client authentication | 证书链、客户端证书与应用绑定、指纹/DN 规则 | 可信代理头、证书轮换、吊销和代理信任 |
| Introspection/Revocation | 调用方鉴权、令牌归属、active 语义、撤销和缓存上限 | 跨客户端探测、令牌枚举、撤销优先于缓存 |
| Dynamic Client Registration | 按登记策略认证初始访问、校验 redirect 与元数据、限制可申请 grant | 匿名注册滥用、非法 URI、权限提升和配额 |

Grant 配置闭集来自 `contracts/registries/grant-types.yaml`。管理表单可勾选某 grant 只说明配置能力，必须另有 token endpoint 运行期测试才能证明签发。Client Credentials 与 JWT Bearer 的主体限制、Token Exchange 的 ADR-026 委派规则尤其不能从“路由存在”推断完成。

Native SSO（AUTH-032）若对某应用启用，必须绑定原生客户端、设备、用户会话和 refresh 证据，明确 token 交换、受众收敛、撤销和设备丢失处理；不能把 Web refresh token 直接交给另一应用作为免授权单点登录。该能力为 P2，是否进入当前发布以实际端点、配置和互操作证据为准。

### 3.2 Discovery、JWKS 与协议元数据

OIDC Discovery、OAuth authorization server metadata、JWKS 和相关 well-known 文件逐文件公开，禁止使用整前缀匿名白名单。元数据中的 issuer、端点、支持算法、grant、response mode 和 PKCE 方法必须与实际能力一致；不得宣告永久非目标或未实现的扩展。多组织、多应用或自定义域名下的 issuer 必须防止 host header 混淆，签发与验证使用同一受信外部基址。

签名密钥按用途、算法、`kid`、active/retiring/revoked 状态和轮换窗口管理。JWKS 只暴露公钥，缓存不得让已撤销 key 长期被信任；`keys` 管理记录是否实际参与 ID Token 签发受 OPEN-API-96 约束，不能把通用 keys 表直接当成签发 keyring。

## 4. Consent、授权撤销与 Logout

Consent 绑定用户、client、scope、资源和时间，支持 grant/check/revoke。授权页展示的 scope 必须与实际请求及后续 token 一致；拒绝、取消、过期和重复提交不能产生授权码。撤销 consent 后，后续刷新和 introspection 按策略失效，已发 access token 的处理需与短 TTL、会话活性和撤销缓存一致。

Back-channel logout 由平台向已登记客户端发送签名 logout token，校验发送目标、超时、重放和重试；front-channel logout 通过浏览器通知，不能把第三方 Cookie 可用性当作必然成功。Provider logout、SSF 和管理员强制下线经 Outbox 分别追踪，HTTP 200 只代表本次接收结果。CAS logout、SAML SLO 与 OAuth RP-initiated/back-channel logout 的协议语义不同，不能共用一个“已登出”状态而不核对各端会话。

## 5. SAML IdP、SP 与企业联邦

平台同时具有 SAML IdP 和 SP 两侧职责。IdP 侧根据已认证会话、应用配置和 ACS 绑定生成签名 Response/Assertion，校验 Audience、Recipient、Destination、NotBefore/NotOnOrAfter、SubjectConfirmation 和 NameID 格式；metadata 暴露实际证书、实体 ID、绑定和 NameID 能力。SP 侧生成 AuthnRequest、校验外部 IdP Response 的签名、Issuer、Audience、Destination、InResponseTo、时效和断言重放，再映射本地身份。

```mermaid
sequenceDiagram
  participant B as 浏览器
  participant SP as 平台 SP/应用
  participant IDP as 企业 IdP
  participant ACS as SAML ACS
  participant U as 用户/身份映射
  participant S as 会话与审计

  B->>SP: 访问受保护应用
  SP-->>B: AuthnRequest + RelayState
  B->>IDP: SAMLRequest
  IDP-->>B: SAMLResponse
  B->>ACS: POST Response + RelayState
  ACS->>ACS: 大小限制、XML 安全解析、签名/证书/时效/受众/重放校验
  ACS->>U: 按 issuer + subject/已验证属性解析绑定与租户
  alt 映射成功且账号/组织可用
    ACS->>S: 创建或轮换会话，写审计
    ACS-->>B: 回到已验证 RelayState/应用
  else 校验失败、冲突或禁用
    ACS-->>B: 通用协议错误页；记录原因与 request ID
  end
```

XML 解析必须禁用危险外部实体、限制节点数和报文大小，防止签名包装、XML bomb、注释差异和规范化混淆。RelayState 一次性、短期并绑定浏览器/应用，回跳只允许受信内部地址或已登记应用 URL。多 IdP 绑定、证书轮换、签名算法和域名路由按 ADR-028；未验证邮箱属性不得自动绑定本地账号。

SAML SLO 需处理 IdP/SP 发起、NameID/SessionIndex、RelayState、签名和部分失败。单个客户端 logout 成功不代表所有应用会话均失效。真实 IdP 的 metadata、证书、属性和 binding 互操作逐厂商验证；历史单元测试不能替代外部联调。

## 6. CAS 协议与票据

CAS 路由覆盖 login/logout、validate、serviceValidate、p3/serviceValidate、proxyValidate、proxy 和适用的 samlValidate。Service ticket、proxy-granting ticket、proxy ticket 与 Kerberos ticket 属于不同状态，按 `castickets`、`kerberostickets` 和 short-lived registry 管理。

每个 ticket 绑定 service、用户、会话、签发/过期和使用状态；验证时精确匹配 service，原子消费，防止跨 service 重放。`pgtUrl` 回调属于外部网络输入，需校验 scheme、证书、SSRF、响应和 PGT 绑定；不能把回调可达当作票据验证成功。CAS 1/2/3 的成功和失败 XML 模板、状态码及属性格式分别符合对应协议，不能复用 OAuth JSON 错误。

单点登出需按已登记 service 和 ticket 关联发送 logout 请求，并记录部分失败；控制台 CAS 登出入口只发起受支持流程，不表示所有 CAS 客户端已完成全局登出。真实 CAS 客户端、代理链和 XML 解析需互操作测试。

## 7. SCIM 2.0 入站与出站

### 7.1 入站服务端

`internal/transport/http/api/v1/scim/` 提供 Users、Groups、ServiceProviderConfig、ResourceTypes 和 Schemas，以及适用的 CRUD、PATCH、filter、sort、pagination。整个 `/scim/v2` 族强制 Bearer 鉴权，禁止因发现端点或某资源只读而加入匿名前缀。Bearer token 绑定租户、允许的资源/操作和过期；不能使用普通管理 API 的会话 Cookie/CSRF 替代。

SCIM filter 属性映射使用白名单，禁止把属性名、排序字段或过滤表达式直接拼接 SQL。分页必须稳定并处理 `startIndex`、`count`、总数和大页限制；PATCH 按路径和操作语义原子应用，不能忽略不支持的 op 后返回成功。UserName、邮箱、手机号、externalId 和组成员映射保留来源与外部 ID，冲突、未验证属性和跨租户引用返回符合 SCIM 的错误。

```mermaid
sequenceDiagram
  participant IDP as 企业 IdP/SCIM Client
  participant E as SCIM Endpoint
  participant A as SCIM App/UserService
  participant G as SoD/策略与租户校验
  participant U as UoW
  participant W as Outbox/下游 Worker

  IDP->>E: POST/PATCH/DELETE /Users 或 /Groups + Bearer
  E->>E: Bearer、租户、资源权限、Body 限制与协议解析
  E->>A: 规范化 SCIM 操作与 externalId
  A->>G: 校验属性、组/角色、SoD、账号状态与目标租户
  A->>U: 事务更新用户/组/身份绑定、审计、Outbox
  alt 删除/停用/离职
    A->>U: 联动会话、refresh family 和适用令牌失效
  end
  U-->>A: 提交结果与资源 version
  A-->>IDP: SCIM Resource/ETag 或协议错误
  U->>W: 已提交变更供出站供给/通知使用
```

SCIM DELETE 的语义可能是停用、软删或硬删，必须按资源和组织策略明确；无论采用哪种，都要处理会话/令牌吊销、外部身份绑定、组成员和审计。SCIM 写入不能绕过角色变更、组织移动和 SoD 校验。重复 POST、并发 PATCH、ETag/version 冲突、分页中断和远端重试不得产生重复用户或越权扩权。

### 7.2 出站连接器与调和

出站 SCIM 通过 Provider/连接器配置、事件订阅、Outbox Worker 和 `cmd/scim-reconcile` 实现。投递目标、OAuth/Bearer、证书和私网地址均按不可信外部端点处理；请求签名或令牌不得入日志。Consumer 以事件 ID、外部 ID 和操作版本去重，处理限流、5xx、409、404 和部分成功。

定期 diff 比较期望用户/组与远端状态，区分缺失、多余、属性漂移、禁用失败和分页不完整。`dry-run` 只产生报告，不修改远端；修复按单项执行并记录结果，不能把整批报告标记为全部修复。同步锁防止同一连接器并发全量调和，游标/分页支持中断续跑。真实 IdP 的删除语义、组成员嵌套、PATCH 支持、限流和字段扩展逐厂商验收。

## 8. LDAP 与目录同步

LDAP 域包含 LDAP 登录、服务器配置和测试连接、用户预览、手动/调度同步。配置保存 host/port、TLS/STARTTLS、bind DN、Base DN、过滤、属性映射、UUID 属性和选择范围；bind password 可逆加密且读接口脱敏。连接测试只证明本次 bind/search 的限定结果，不证明全部用户同步正确。

登录时使用服务账号或批准的绑定方式定位用户，校验用户名过滤、Base DN、账号状态和密码 bind；不能把 LDAP 搜索命中等同于密码验证成功。外部 UUID 是稳定身份键，DN 可能随组织移动改变，不能作为唯一不可变标识。LDAP 无本地密码的用户在 RADIUS 等只读本地哈希路径中必须失败关闭，不能回退为空密码或本地默认密码。

全量/增量同步使用 advisory lock 或等效互斥、稳定游标、分页、重试和检查点，按 external UUID 创建/更新/禁用本地用户及组。同步中的角色、组织和 SoD 规则与 SCIM 写入一致；远端删除或失联不得在一次分页失败后批量禁用全部用户。预览显示本地存在状态和差异，但不暴露其他租户或目录的敏感属性。

数据库、Active Directory、Azure AD、Okta、Google、Keycloak、钉钉、飞书、企业微信等 syncer 属于独立适配器，按各自 API、限流、分页和删除语义验收。通用调度器存在不代表所有连接器在所有方言和部署拓扑可用；`[代码事实]` LDAP scheduler 与部分同步 worker 仅在 PostgreSQL 分支启动，MySQL 下会告警跳过，必须在运维文档明确并由 OPEN-API-105 跟踪。

## 9. RADIUS 认证与计费边界

RADIUS 管理面维护配置、共享 secret、NAS/客户端限制和计费记录。共享 secret 加密存储、读接口脱敏；UDP 报文使用共享密钥验证和 authenticator 校验，来源限制、重试、超时和报文大小按 RADIUS 协议处理。认证请求中的 `orgSlug/username` 只用于在明确的 system scope 中定位目标租户，随后仍需校验用户、组织、应用/NAS 权限和本地凭据；它不是普通管理 API 的可信租户绕过。

`[代码事实]` 管理面启动路径存在解析租户并读取本地密码哈希的认证 handler，计费 handler 也有真实服务；但 `RADIUS_ENABLED=true` 的主进程自启动分支注入恒返回 `false` 的认证回调，只接入计费。因此当前不能把环境变量打开 UDP 1812 描述为完整 RADIUS 认证可用。除非后续修改装配并有真实 UDP 测试，部署应对外关闭认证宣传或将该能力标为不可用；不能用管理面测试推断自启动路径。

计费记录按 NAS、会话、用户名摘要、租户、收发字节、时间和状态保存，重复 Accounting-Request 通过包标识/会话键去重，Acct-Start/Stop/Interim-Update 的乱序和重复不产生重复汇总。真实 NAS、EAP 类型、CoA、计费包和高并发 UDP 需单独验证；SEC-006/007 的需求状态不因配置页存在而关闭。

## 10. Kerberos/SPNEGO 的 ready 条件

Kerberos 路由提供 negotiate/login。成功加载有效 keytab 并完成装配时，`internal/infra/kerberos/authenticator.go` 执行 AP-REQ 解密和验证；但未 ready 时保留的默认 `validateSPNEGOToken` 仅按 `@` 拆分字符串。后者不能证明票据经过 KDC、密钥、时效、replay 或受众校验，因此未配置有效 keytab/KDC 时必须把该入口视为不可用，不能接受字符串形式的“Kerberos 身份”。

```mermaid
flowchart TD
  R[收到 SPNEGO/AP-REQ] --> C{Keytab 与验证器 ready?}
  C -->|否| D[拒绝外部 Kerberos 登录/关闭入口]
  C -->|是| V[解密并验证 AP-REQ、服务主体、时效与重放]
  V -->|失败| X[按协议拒绝并审计]
  V -->|成功| M[映射 Kerberos principal 到可信租户身份]
  M --> U{本地用户/绑定/组织可用?}
  U -->|否| X
  U -->|是| S[建立会话并写审计]
```

目标修复是移除或严格封闭未 ready 的不安全默认：启动时明确 readiness，未 ready 的 negotiate/login 返回受控不可用或 401，而不是继续字符串解析。真实 KDC 测试必须覆盖有效/无效票据、时钟偏移、重放、错误服务主体、跨域 principal、用户映射和 keytab 轮换。在这些证据出现前，AUTH-073 保持 P2 规划/验证状态，不宣传完整 Kerberos 支持。

## 11. 联邦、域名发现与工作负载协议边界

入站 OIDC 企业联邦校验 issuer、JWKS、audience、subject 白名单和域名归属；SAML 多 IdP 使用相同的租户路由与账号链接规则。邮箱域只有完成 TXT/DNS 验证且绑定 SSO 配置后才能用于自动路由，发现响应统一、限流且不泄露组织是否存在。详细域名状态机、Vanity 主机和证书见治理设计。

Workload 的 OIDC federation trust 复用 issuer/JWKS/audience/时效/subject 校验，但主体是服务账号或身份池，不创建普通用户会话。Token Exchange 保留 actor/act 链并收敛 scope；SPIFFE 命名映射只是契约预留，不等于已验证 SVID。具体生命周期、双审和短期凭据见治理设计。

## 12. 数据、事务、重放与生命周期

协议状态按类型分别落在授权码、设备码、CAS/Kerberos ticket、挑战、nonce、consent、外部身份和同步报告等表，完整字典见 [协议状态](../../generated/database/protocol.md) 与 [治理数据](../../generated/database/governance.md)。一次性凭证必须原子消费并同时判断过期、撤销、用途、client/资源绑定和重放；不能只依赖定时删除。

认证成功、授权码签发/消费、令牌撤销、SCIM 用户写入和目录禁用按各自事务嵌入审计与 Outbox。协议回调的“本地事务提交成功、外部响应未知”通过重试、查询或对账恢复；重放缓存和唯一外部 ID 防止重复副作用。外部 IdP 的 JWKS、metadata 和 provider 缓存按租户、issuer 和用途隔离，撤销或轮换后主动失效。

短期状态 TTL、清理批次和保留期以 `short-lived-state.yaml`、`lifecycle.yaml` 与代码为准。重放防护记录至少覆盖 proof/断言最大时效，不能在攻击窗口结束前提前清理；审计、支付/治理关联记录和法律保全不被普通清理删除。

## 13. 异常、可观测性与验证矩阵

所有外部协议调用设置连接/读取/总超时、响应大小、有限重试和取消；JWKS、metadata、pgtUrl、SCIM/LDAP/ syncer 目标复用 SSRF 防护并逐适配器核查。DNS、证书、时钟、限流和网络分区错误必须映射为对应协议错误，不泄漏内部地址、堆栈、SQL、client secret 或用户是否存在。

指标按协议、端点、租户（受控基数）、client、错误类别和上游状态统计，覆盖授权码重放、断言失败、SAML 签名失败、SCIM 冲突、LDAP 同步漂移、RADIUS 丢弃、Kerberos not-ready 和 Outbox 积压。日志记录 request/correlation ID、协议 message ID、issuer/client 和脱敏 subject，不记录完整断言、密码、令牌、共享 secret 或私钥。

| 验证层 | 必测场景 |
|---|---|
| 单元/协议一致性 | 参数编码、签名与算法、精确 redirect、PKCE、nonce/state、XML 攻击、filter/PATCH、票据状态 |
| 并发与隔离 | code/ticket/challenge 重放、refresh 并发、SCIM 重试、跨租户 Bearer、同步锁、Outbox 重复 |
| 真实数据库 | 原子消费、行锁、会话/令牌联动、RLS/显式 org 谓词、事务审计回滚、MySQL 能力差异 |
| 浏览器与客户端 | 授权码+PKCE、consent、SAML ACS/SLO、CAS service 回调、登出和错误页 |
| 外部互操作 | 指定版本的 OIDC/SAML/CAS 套件或客户端、SCIM 厂商、LDAP/AD、KDC、NAS、企业 IdP |
| 故障注入 | IdP/JWKS/KDC/LDAP 超时、证书轮换、时钟偏移、分页中断、限流、重复/乱序回调和未知提交结果 |

本轮未执行上述外部互操作或真实数据库验证。部署和验收报告必须记录协议、RFC/版本、对端产品版本、租户/应用配置、证书与时钟条件、用例及原始结果；不能以“路由已注册”或历史文档中的支持矩阵代替。
