---
doc_id: GL-IAM-DES-003
title: 认证、多因素凭据与会话安全
version: 1.0.0
status: draft
owner: 认证技术负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-DES-001
downstream:
- GL-IAM-TST-001
related:
- docs/requirements/functional.md
- docs/requirements/non-functional.md
- docs/requirements/data.md
- docs/architecture/security-architecture.md
- docs/generated/database/identity.md
- docs/generated/database/session.md
- docs/generated/database/protocol.md
- internal/app/auth
- internal/app/users
- internal/app/sessions
- internal/app/verifications
- internal/platform/webauthn
- internal/platform/mfatotp
- contracts/registries/short-lived-state.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/state-machines.yaml
- contracts/registries/limits.yaml
- contracts/registries/errors.yaml
- docs/adr/ADR-013-session-state-machine.md
- docs/adr/ADR-014-token-binding.md
- docs/adr/ADR-027-adaptive-auth-continuous-eval.md
- docs/adr/ADR-033-face-id-provider-spi.md
- docs/adr/ADR-040-session-cookie-credential-hash.md
- docs/design/auth/authentication.md
classification: internal
---

# 认证、多因素凭据与会话安全

设计锚点：[DESIGN:auth/authentication]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 认证技术负责人 | 建立密码、验证码、MFA、Passkey、QR、Face ID、社交登录、步骤增强和会话生命周期设计 | 待评审 |

## 1. 范围与需求映射

本文件描述人与浏览器或原生应用之间的身份核验、登录挑战、MFA、会话和刷新令牌。OAuth/OIDC 的 grant、断言、发现和协议错误，SAML/CAS 联邦与单点登录，以及 LDAP/RADIUS/Kerberos 的协议接入见 [协议与目录集成](../protocol/protocols.md)。用户资料、管理员重置和 MFA 集合的管理授权见 [IAM 核心](../iam/core.md)。

| 能力组 | 需求映射 |
|---|---|
| 密码与注册恢复 | AUTH-001～009、067～071、075；USER-009/017 |
| 验证码与外部登录 | AUTH-010～016、045/046、075；PROV-004/007 |
| MFA、恢复与信任设备 | AUTH-044～051、099～102、104、105；USER-012～014 |
| WebAuthn/Passkey/Web3 | AUTH-041～043、048、063～066、099～102；USER-018 |
| QR 与 Face ID | AUTH-052～062；PROV-008；SEC-011 |
| 会话、令牌与风险 | AUTH-030/031/033、104/105；RISK-007～010、012；USER-020 |
| 明确不在当前实施范围 | AUTH-077～080 的 NCI 规划边界；`client_secret_jwt` 永久非目标；未批准的钱包签名登录 |

所有认证入口共享防账号枚举、来源限频、可信应用/租户解析、一次性挑战、过期、撤销、审计和敏感信息脱敏要求。需求条目存在不等于外部短信、验证码厂商、Face ID 算法、Passkey 同步策略或特殊登录入口均已通过互操作验收。

## 2. 认证上下文与登录裁决

一次登录请求至少涉及以下上下文：规范化登录标识、组织与应用、认证方式、客户端/设备、IP 与 User-Agent、风险信号、验证码结果、当前会话和请求关联 ID。组织 slug、应用 client ID、邮箱域或登录页 URL 可以帮助定位登录范围，但不能单独证明租户归属或应用可信。公开登录投影只返回品牌、可用登录方式和必要策略，不暴露用户是否存在、组织是否存在或内部 IdP 配置细节。

```mermaid
sequenceDiagram
  participant C as 浏览器/客户端
  participant H as AuthHandler
  participant L as LoginService
  participant V as 锁定/验证码/风险
  participant U as 用户与凭据仓储
  participant M as MFA/step-up
  participant S as Session/Token UoW
  participant A as 审计与通知

  C->>H: 标识 + 密码/OTP + org/app 上下文
  H->>L: 协议无关的登录命令与请求元数据
  L->>V: 先查锁定/禁用/频控，再校验验证码与风险
  L->>U: 按可信范围读取用户和凭据
  L->>L: 恒定时间语义下校验凭据与密码状态
  alt 需要 MFA 或 step-up
    L->>S: 创建短期 login_challenge，绑定用户/应用/会话/策略
    L-->>C: challenge + 可用因素，不建立完整会话
    C->>M: 提交因素证明与 challenge
    M->>S: 原子消费/更新挑战并校验因素
    M->>L: 因素、AAL、amr/auth_time 与风险结论
  end
  L->>S: 轮换会话 ID，创建会话凭据及必要令牌
  L->>A: 同事务写登录/认证审计与 Outbox
  S-->>C: 受信 Cookie/令牌与下一步（改密、consent、授权码）
```

处理顺序固定为：请求防护和频控、账号锁定/禁用等拒绝状态、验证码与风险准入、凭据校验、密码过期/强制改密、MFA/step-up、组织和应用状态、会话创建。先判锁定再验密可避免锁定窗口内继续消耗高成本哈希；但无论用户是否存在，响应和时序都应尽量减少枚举。失败次数、锁定窗口和时长按 `contracts/registries/limits.yaml`、组织策略与当前代码执行，不能在文档另立统一数值。

认证成功后还要检查用户状态、邮箱/手机验证要求、组织状态、应用登录方式、IP/时段策略、同意和密码更新要求。任何一步拒绝都不得提前下发可访问业务 API 的完整会话。登录失败、锁定、MFA 失败、风险拒绝、密码重置和会话撤销按事件契约审计，记录脱敏后的登录标识摘要、来源、应用、原因和 request ID；不得记录密码、OTP、完整令牌、恢复码或生物特征原图。

## 3. 密码、验证码与自助恢复

### 3.1 密码校验和策略

`internal/domain/users/credentials.go` 与 `internal/infra/cred/` 承载密码哈希；当前白名单包括 argon2id、bcrypt、pbkdf2-salt、sha256-salt、sha512-salt，plain、md5-user-salt、pbkdf2-django 不属于支持范围。遗留哈希只允许按明确兼容路径校验，并在成功登录后按批准算法升级；不能把“可校验旧算法”误写成“允许新设弱算法”。盐、pepper 和参数来源必须与数据版本匹配，`PASSWORD_HISTORY_PEPPER` 等秘密不得进入日志。

组织密码策略控制最小长度和复杂度、过期、历史、泄露检查及强制改密。密码历史默认数量按 AUTH-008 与生命周期注册表执行；新历史使用 Argon2id 和 pepper，遗留 SHA-256 只用于兼容比较。HIBP 使用 k-匿名查询，不得把完整密码或可直接识别的哈希发送给第三方；网络失败按该可选能力的策略处理，不能在未批准时把外部服务故障变成全站登录故障。

密码过期前警告、过期后限制和 `need_update_password` 是三个相关但不同的状态。允许的改密、登出和必要验证端点走精确白名单，其他管理和业务 API 在密码更新完成前拒绝。改密成功后按安全策略撤销其他会话、刷新令牌、remember-me 和信任设备，并保留当前会话的必要连续性；当前会话是否保留必须由统一策略决定，不能各 handler 自行处理。

### 3.2 邮箱、短信和图形验证码

验证码发送与校验由 `internal/app/verifications/` 统一编排。发送侧按目标、IP、租户及场景执行频控、间隔和图形/行为验证码，使用分布式计数；邮件/短信 Provider 的失败不得被记录为“已送达”。验证码具备用途、组织/用户或目标标识、挑战 ID、过期、尝试次数、消费状态和重发限制；校验时同时匹配用途和绑定上下文，不能把密码重置码用于登录或把 A 租户的码用于 B 应用。

图形验证码、reCAPTCHA、hCaptcha、Turnstile、极验等按 Provider 能力和注册配置接入。测试环境的固定码或绕过开关只能在显式非生产配置中生效，生产启动必须拒绝危险默认值。短信/邮件登录、重置、邀请和 MFA 是不同用途，即使使用同一发送通道也不能共享可互换的验证码。

### 3.3 注册、邀请与密码重置

自注册、邀请注册和管理员创建采用不同的身份验证路径。自注册需按组织配置验证联系方式、同意条款和防滥用；邀请必须校验一次性、有效期、撤销状态、目标邮箱/手机和组织角色，接受时不能信任客户端提交的角色。密码重置从发起、发送、校验到设置新密码形成绑定流程：重置令牌一次性、短期、与账号和验证记录关联，新密码需通过策略与历史检查。

重置响应避免泄露账号是否存在；发送频率和目标枚举由限流、统一响应及监测共同控制。重置成功后使重置凭证、既有刷新族和其他会话失效，并发送安全通知。邀请接受与密码重置的事务需处理重复提交、并发使用和外部通知结果；通知“已接受发送”只代表 Provider 接受请求，不代表用户收到。

## 4. MFA、挑战与恢复因素

### 4.1 因素注册和登录

MFA 方法包括 TOTP、短信/邮件验证码、恢复码、WebAuthn/Passkey 和推送等。注册时先创建未验证方法，完成首次有效挑战后才转为可用；用户首选因素不能指向未验证、已撤销或不适用于当前组织策略的方法。管理员代用户重置、替换或删除 MFA 是高风险操作，需要独立权限、step-up/票据和审计，不能只凭用户管理写权限静默绕过第二因素。

TOTP 校验使用当前时间窗和经批准的前后窗口，记录最近成功使用的 counter/time step，防止同一验证码在多个挑战中重放。设备时间漂移时允许受控重同步，但不能通过反复尝试无限扩大窗口；恢复码、短信/邮件 OTP 和 TOTP 的尝试次数分别计入挑战与账号维度。

登录挑战 `mfa_challenges` 绑定用户、组织、应用、登录会话、允许因素、风险等级、过期、尝试次数和消费状态。验证失败增加计数并在达到上限后失效；成功必须原子更新，防止并发请求重复换取多个完整会话。挑战不能通过修改用户 ID、组织或应用字段被另一会话接管。

```mermaid
stateDiagram-v2
  [*] --> pending: 首因素通过/需第二因素
  pending --> push_pending: 选择推送并创建通知
  push_pending --> approved: 受信设备确认且绑定一致
  push_pending --> rejected: 用户拒绝/签名无效/过期
  pending --> approved: TOTP/OTP/Passkey/恢复码通过
  pending --> rejected: 失败超限/过期/撤销
  approved --> consumed: 建立会话或签发授权码
  consumed --> [*]
  rejected --> [*]
```

状态迁移以代码和注册表为准；上图表达必须存在的单向安全语义，不要求所有因素都经过 `push_pending`。`approved` 但未 `consumed` 的挑战仍受短 TTL 和单次兑换约束。推送通知只包含必要的请求元数据，批准操作必须验证设备凭据、挑战 ID、用户和租户；push bearer 与普通会话权限隔离，不能用作通用管理 API 令牌。

### 4.2 恢复码、记住设备和 step-up

恢复码只在生成时展示一次，服务端保存单向哈希并记录使用状态；批量重新生成使旧恢复码失效。恢复码成功使用后应提示剩余数量，并按策略触发通知或额外风险复核。不得在列表、导出或日志中恢复明文。

Remember-me 与 trusted device 是两种不同能力：前者延长登录状态并维护轮换 family，后者在有效期内减少重复 MFA。二者都必须绑定用户、设备凭据、过期和撤销状态；设备指纹变化、异地或风险升高应要求重新验证，撤销后立即失效。OPEN-API-90 所记录的设备绑定和 recovered 降级缺口未关闭前，不得把“存在记住设备表”描述为完整风险能力。

Step-up 在敏感操作前要求更强因素，并签发包含 AAL、`amr`、`auth_time`、session/user/org 和 operation scope 的证明。业务执行点必须再次消费精确 scope、一次性或短时效证明及资源绑定；仅在前端弹出 MFA 页面或只在登录时写入 AAL2 不等于完成。OPEN-API-108 跟踪敏感操作尚未消费 AAL2/scope 的缺口，改密、MFA 整体替换、WebAuthn 删除、模拟登录和高风险授权变更应优先纳入。

## 5. WebAuthn 与 Passkey

`internal/app/auth/webauthn*.go` 与 `internal/platform/webauthn/` 实现注册和认证 ceremony，`webauthn_credentials` 保存 credential ID、公钥、签名计数、transports、AAGUID、状态及设备元数据。具体表字段以 [会话与协议状态字典](../../generated/database/session.md) 和 [身份字典](../../generated/database/identity.md) 为准；不得从旧文档复制字段清单。

注册 begin 生成随机会话挑战，绑定用户、组织、应用/RP ID、origin、允许的认证器和过期；finish 校验 attestation 或注册响应、origin 全等、RP ID、challenge 一次性、用户验证要求和 credential ID 唯一性。认证 begin 的 allowCredentials 只包含该用户或允许的 discoverable credential 范围；finish 校验断言签名、origin、RP ID、challenge、user handle、credential 状态和 signCount 单调规则。克隆或计数异常按安全策略拒绝、告警或触发额外验证，不能简单把计数改大后放行。

Passkey-first、同步 Passkey、跨设备使用和 AAGUID 白/黑名单是组织策略，不是浏览器可自报的可信属性。策略必须明确是否允许同步认证器、是否要求 user verification、哪些 AAGUID 被允许以及不可用时的受控回退。回退不能让攻击者通过选择“其他登录方式”绕过组织强制的强因素；无密码优先也不等于所有账号只能使用 Passkey。

挑战一次性消费且短期有效，注册与认证分别绑定正确的用途和会话。凭证列表只返回名称、AAGUID、transports、创建/最近使用时间和状态；删除、停用和重命名需要授权，删除后断言立即拒绝并审计。OPEN-API-108 同样适用于凭证恢复和删除等敏感操作。真实平台认证器、浏览器、跨设备同步和 origin 部署组合需要 Playwright 与人工/设备矩阵验证，单元测试不能覆盖全部 CTAP 行为。

AUTH-065 要求由 Passkey 公钥确定性派生 EVM 地址并写入 `web3_identity_mappings`，该地址映射是附加身份投影，不把 Passkey 变成钱包签名登录。任何钱包登录、自签 nonce 绕过或未批准的 Web3 提权均不得新增。

## 6. QR 扫码登录

QR 登录由 `qrcode_sessions`、公开创建/状态轮询端点、受信移动端扫描/确认端点和令牌交换端点组成。二维码只携带高熵会话标识或等价一次性材料，不携带密码、访问令牌或用户个人信息。创建时绑定组织、应用、redirect/state 上下文、创建设备、IP/UA 风险和过期；默认 5 分钟 TTL 以 `short-lived-state.yaml` 与代码为准。

```mermaid
stateDiagram-v2
  [*] --> pending: 创建二维码
  pending --> scanned: 已登录设备扫码并绑定用户
  scanned --> confirmed: 用户确认登录
  scanned --> rejected: 用户拒绝/风险拒绝
  confirmed --> exchanged: 客户端一次性换取授权码/会话
  exchanged --> [*]
  rejected --> [*]
  pending --> expired: 超时
  scanned --> expired: 超时
  expired --> [*]
```

状态只允许单向前进；`pending → scanned → confirmed → exchanged` 是主路径，重复 scan、重复 confirm、跨用户确认、过期后确认和并发 exchange 必须拒绝。扫描端必须已有有效会话和相应确认权限，不能仅凭二维码 ID 获取用户信息；轮询响应避免泄露确认者身份和敏感账号信息。交换时原子消费 `confirmed` 状态，校验应用、组织、state/PKCE 和浏览器创建上下文，再进入正常授权码或会话建立流程。

异常包括二维码枚举、轮询过载、截图转发、扫码后替换应用、确认重放和移动端会话被吊销。创建与轮询需限频，状态变更和交换写审计，扫码/确认通知不包含敏感内容。测试需覆盖两个浏览器、两个用户、并发兑换、TTL 边界、拒绝、过期和撤销移动会话。

## 7. Face ID 与身份核验边界

Face ID 能力通过 Provider SPI 接入，领域会话保存挑战类型、动作序列、状态、尝试次数、过期和 Provider 结果引用。begin 生成 blink、turn_head、nod、open_mouth 等动作组合及一次性挑战；客户端提交的视频、图像或活体响应不能直接被视为通过。finish/verify 必须把挑战、用户/应用/组织、随机动作、时效和 Provider 结果绑定，complete 仅在验证成功且未消费时建立登录或绑定流程。

挑战 TTL 为 2 分钟、最大 3 次尝试是 AUTH-062 的需求口径；具体实现以 `short-lived-state.yaml` 和当前代码为准，调整需同步需求与契约。Provider 超时、网络错误、低分、无法判断、重复回调和缺失配置均失败关闭或进入明确的人工/恢复路径，不得在 Provider 不可用时默认“活体通过”。

人脸图像、视频、原始报文和模板属于高度敏感数据。平台默认只保存必要结果、Provider 引用和审计摘要；若 Provider 或特定客户确需保留，必须由隐私/生物识别合规意见、保留期、加密和删除流程明确批准。日志、事件、URL 和错误响应不得包含图像内容或可直接复用的生物特征材料。账号绑定和管理端录入与登录 ceremony 分开授权，删除用户或撤回同意时按 Provider 能力删除派生数据。

`internal/app/idv/` 的证件/实名流程与 Face ID 登录不是同一用途；实名核验不应自动建立会话。NCI 的 AUTH-077～080 仍是规划态目标，当前未发现实现；除非另行明确批准，不得新增 NCI 端口、路由、表或前端入口，也不得以 Face ID Provider 代替 NCI 网关。

## 8. 外部身份、社交登录与账号链接

OAuth/OIDC 社交登录和企业联邦先校验 state、nonce、PKCE、issuer、audience、签名、时效、邮箱验证和授权码一次性，再解析 `(provider_id, subject)`。Provider 配置中的租户、应用绑定、域名和自动链接策略决定登录与账号合并；未验证邮箱、冲突 subject、停用本地账号和组织策略不允许通过自动创建绕过。

登录开始时生成并持久化 state/nonce 及 return URI，回调时原子消费；外部回调错误按对应协议页面或错误契约处理，不能把授权码、access token 或 provider secret 放入前端日志。外部 IdP 不可达、证书错误、时钟偏移、JWKS 轮换失败和响应过大均有超时、大小限制和明确失败页。真实厂商和企业 IdP 的互操作见协议设计。

账号链接、解绑和合并需要本地认证或 step-up，防止攻击者用外部身份劫持邮箱相同的本地账号。链接状态 `auto_linked`、`merge_pending`、`linked`、`rejected` 的迁移按注册表执行；待合并期间不得授予超出既有账号的权限。解绑后至少保留一种可用认证方式，或按组织策略进入恢复流程。

## 9. 会话、令牌与撤销传播

### 9.1 会话模型和 Cookie

ADR-040 后浏览器会话使用数据库支撑的高熵 `gl_sess_` 凭据，`session_credentials` 仅保存 SHA-256，内部会话 UUID 与 OIDC `sid` 分离。生产 Cookie 使用 `__Host-` 前缀、Secure、Path=/、无 Domain 和 SameSite=Strict；开发 HTTP 的降级不能外推到生产。登录成功必须轮换 SessionID，防止会话固定；权限、租户、应用、认证时间、AAL、设备和 idle/absolute 过期保存在受信会话记录或服务端可验证投影中。

会话状态包含 active、idle、expired、revoked。idle 可在活动后恢复，超过绝对期限、主动登出、管理员强制下线、风险吊销或用户禁用后进入不可用状态。每次敏感请求不能只信任 Cookie 签名，还要按当前路径校验会话行、凭据哈希、过期、撤销、用户活性和必要的 CSRF。历史无会话行 HMAC Cookie 已删除，不能恢复为兼容旁路。

### 9.2 Access/refresh token 与刷新族

不透明 access/refresh token 的摘要、存储和 TTL 以代码及 `lifecycle.yaml` 为准；JWT 只在其适用 profile 中校验签名、算法、`kid`、issuer、audience、exp/nbf、key 状态和重放。不能把所有名称为 token 的字符串都按 JWT 解析，也不能仅验签而忽略会话撤销、客户端状态和资源范围。

Refresh token 绑定 client、用户/主体、会话、family、scope 和过期。每次成功刷新旋转 token，旧 token 原子标记 used；检测到已使用 token 再次出现时，按重用策略撤销整个 family 并告警。并发刷新、网络重试和响应丢失需要区分“旧 token 的合法并发一次重试”与真正重用，具体宽限和幂等语义必须由测试固定，不能以“最后写入获胜”处理。

```mermaid
sequenceDiagram
  participant C as 客户端
  participant T as TokenEndpoint
  participant R as RefreshRepository
  participant S as Session/UserLiveness
  participant O as Audit/Outbox

  C->>T: grant_type=refresh_token + 客户端认证
  T->>R: 按 token 哈希与 client/事务读取并加锁
  T->>S: 校验会话、用户、应用、scope 与撤销状态
  alt 有效且未使用
    T->>R: 原子消费旧 token，创建新 token，推进 family
    T->>O: 同事务写必要审计/事件
    T-->>C: 新 access/refresh
  else 已使用或疑似重用
    T->>R: 撤销 family，保留安全证据
    T->>O: 写重用告警/审计与 SSF 事件
    T-->>C: invalid_grant，不下发新令牌
  else 过期/撤销/主体不活跃
    T-->>C: 按 OAuth 错误契约拒绝
  end
```

登出、修改密码、禁用/删除用户、管理员强制下线、风险降级和 family 重用必须联动适用的 access token、refresh family、会话、remember-me、信任设备、授权码和协议 logout。Access token 无法逐个即时撤回时，通过 introspection、会话活性、短 TTL 和吊销版本实现；`RISK-012` 要求测量跨副本传播时延。Redis 缓存不是权威活性源，缓存失效或故障不能让已撤销会话重新长期有效。

### 9.3 并发、异常和清理

会话并发策略在登录或刷新时按组织限制处理，不能在请求高峰通过无锁 count + insert 产生超额。管理员强制下线需返回实际撤销范围，跨副本通过数据库、版本号和缓存失效传播；SSF/CAEP 事件经 Outbox 投递，失败可重试但不能伪报接收方已处理。

过期 challenge、验证码、授权码、WebAuthn challenge、remember-me、trusted device 和会话由分批任务清理。读路径必须自行判断过期、使用和撤销，不能等清理任务运行后才失效；清理任务不能删除仍在法律保全、安全调查或审计闭环中的必要证据。完整保留期见 [数据需求](../../requirements/data.md) 与 `lifecycle.yaml`。

## 10. 测试、观测与运维边界

认证测试按层组织：纯函数覆盖标识规范化、密码策略、挑战状态和 TTL；应用测试覆盖用户/应用/租户绑定、锁定、重复消费、family 重用和事务回滚；PG/MySQL 集成测试覆盖行锁、并发刷新、会话撤销和显式租户条件；浏览器测试覆盖登录、MFA、Passkey、QR、改密、过期和错误提示。真实短信/邮件、验证码、人脸 Provider、厂商 IdP、平台认证器和 KMS 需要独立沙箱证据。

关键指标包括登录成功/失败、锁定、MFA 成功/失败、挑战过期、推送确认延迟、Passkey  ceremonies、QR 兑换、refresh 重用、会话吊销传播、通知发送失败和清理任务剩余量。日志以 request ID、会话内部 ID 的安全摘要、应用、组织、因素类型和失败类别关联；不得记录可重放凭据、验证码、生物特征、完整 IP 或不必要的个人信息。

运维可执行用户会话查询、强制下线、MFA 重置审批、Passkey 凭证撤销、密钥/JWKS 轮换和通知故障排查。任何绕过 MFA、解锁账号或模拟登录的操作都需授权、时限和审计。RADIUS/Kerberos 的特殊装配缺口、特殊登录入口活性、step-up 消费、记住设备和 Casbin 缓存问题分别以 OPEN 当前记录为准；本设计不把历史 PASS 或静态实现视为本轮验收。
