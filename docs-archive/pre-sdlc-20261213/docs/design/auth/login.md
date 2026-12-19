# 登录认证流程

> 设计锚点：[DESIGN:auth/login]

> 设计规范「登录认证流程」；写作约束见 [docs/README.md](../../README.md)。

---

## 登录流程调用链

标准用户名密码登录的四层调用链：

```
前端 → Transport → App → Domain
```

1. 前端 `POST /api/v1/auth/login`
2. Transport 层调用 `Login()`
3. App 层先解析组织/用户并执行凭据前的锁定与策略检查，再由 `resolveLoginContext` 解析应用、挑战与凭据，不能简化为 `GetOrg() → GetUser() → VerifyPwd()`
4. Domain/平台层完成密码或一次性验证码校验
5. 风险引擎 `allow` 继续，`challenge` 可返回 `mfa_required` 并创建/复用 MFA challenge（Challenge 创建逻辑见《design/auth/mfa.md》）；无 step-up 路径时拒绝
6. MFA Challenge 通过后重新绑定请求并复核签发门禁，再执行 pre-login actions 与会话签发（会话模型见《architecture/security-model.md》）

## 登录准入顺序

密码/验证码首次提交、challenge 后续提交及各独立渠道必须遵循以下固定准入与签发顺序。实现锚点为 `internal/app/auth/login_util.go`、`login_flow.go`、`login_context.go`、`account_lockout.go` 及 `checkLoginAdmission`；渠道契约测试必须证明这些门在签发事务内按序完成，不能把解析或凭据校验成功解释为登录准入完成。

### 密码/验证码首次提交（无 `challengeID`）

1. 在系统租户作用域事务内按 slug 解析组织；拒绝服务账号使用本地密码登录。
2. 按登录标识解析用户；用户不存在与密码错误统一返回 401 `invalid username or password`，不暴露账号存在性。
3. 检查账户锁定；锁定账户也返回同一个 401 错误，剩余锁定时间只进入服务端日志/审计。
4. 检查用户状态与 `IsForbidden`；再检查组织 `DisableSignin`。
5. 解析应用并检查应用 `DisableSignin`；按应用策略执行 Captcha；随后检查应用 `Tags` 与用户 `Tag`。
6. `resolveLoginContext` 重新解析并绑定组织、应用、用户，校验密码或绑定用户联系方式的邮箱/手机一次性验证码。
7. 在凭据验证后的同一事务内再次调用 `checkLoginAdmission`，防止前置检查与签发之间状态漂移。
8. 重置登录失败计数；检查 paid-user 订阅权益；验证 RADIUS/MFA 状态与会话并发触发的 MFA 要求。
9. 风险引擎 `deny` 拒绝，`challenge` 对密码渠道创建/复用 MFA challenge，`allow` 继续；评估器未注入时跳过，评估器故障 fail-closed。
10. pre-login actions → 创建会话、撤销旧会话与会话策略收口 → 协议产物。凭据失败计数和审计在主登录事务回滚后由独立事务落库。

带 `challengeID` 的后续提交不重复第 1–5 组的密码前检查，而是从 challenge 读取并重新绑定组织、应用、用户，校验 challenge 有效期/状态及调用方绑定，再执行第 7–10 组。

### 通用准入函数的固定顺序

`checkLoginAdmission` 必须按以下固定顺序执行：

```
accountLockoutStatus → 用户状态/封禁 → organization.DisableSignin
→ application.DisableSignin（存在应用时）→ application.Tags/user.Tag（存在应用时）
```

paid-user 权益不在此函数内：仅 `user.UserType == "paid-user"` 触发检查，订阅必须为 `active` 或 `past_due` 且 `IsEntitled(now)` 为真，否则返回 403 `paid user has no active subscription`。其他用户类型直接通过。

### 锁定策略

| 维度 | 强制契约 |
|------|----------|
| 默认阈值 | 连续 **5 次**失败触发锁定；组织的 `Security.LockoutPolicy.maxAttempts` 正值可覆盖 |
| 观察窗口 | **15 分钟**；窗口内累积失败，窗口过期后下一次失败从 1 重新开始 |
| 首次锁定 | 默认 **30 分钟**；组织的 `lockoutDurationMinutes` 正值可覆盖 |
| 再次锁定 | 锁定结束或观察窗过期后，失败计数从 1 重新开始，但保留 `LockoutLevel`；再次达到阈值时依次 **6 小时 → 24 小时**，第 3 级及以后保持 24 小时 |
| 锁定结束后 | 下一次失败开启新的观察窗口并从 1 开始，不继续叠加旧计数；后退级别不重置，成功登录才删除整行并重置级别 |
| 并发计数 | `LockoutAttempts.RecordFailure` 单条 SQL 原子完成资格检查、递增与锁定升级 |

### 各渠道门禁契约

所有独立渠道必须在会话/令牌签发边界统一复用“锁定 → 用户状态 → 组织禁用 → 应用禁用/tag → paid-user 权益 → 风险 → pre-login actions”，并保留各协议合法的前置检查、专用校验与错误形态。`pre-login actions` 与风险引擎是独立门，不得相互替代。

| 渠道 | 通用准入与 paid-user 权益 | 风险契约 | 必须保留的渠道门禁 |
|------|---------------------------|----------|--------------------|
| 密码 / 邮箱或手机验证码 | 凭据前检查 + 签发事务复核；paid-user 必须校验 | 必须调用 `evaluateLoginRisk` 并传实际登录通道；`challenge` 可转 MFA | 服务账号禁用密码；应用 Captcha/tag 在密码验证前 |
| RADIUS MFA 续登 | 签发事务复核；paid-user 必须校验 | 沿用 `Login` 风险门 | RADIUS 方法快照、MFA 状态、attempt 预留与 revision |
| WebAuthn/Passkey | finish 事务复核；paid-user 必须校验 | finish 必须调用 `evaluateLoginRisk`（通道 `webauthn`），`deny`/`challenge` 拒绝 | begin/finish 前置检查；`fido2` 是会话兼容标签，不等于只接受硬件认证器 |
| Face ID | complete 事务复核；paid-user 必须校验 | 调用 FaceID 风险门；`challenge` 按拒绝 | 实名、底图与统一 challenge/session/score 契约，见 `faceid.md` |
| QR exchange | exchange 事务复核；paid-user 必须校验 | exchange 与匿名扫码端会话签发均调用 `evaluateLoginRisk`（通道 `qrcode`），`challenge` 按拒绝 | 匿名扫码端已评估不得替代 exchange 评估；pre-login actions 必须保留 |
| 社交 / SAML 联邦 | 签发事务复核；paid-user 必须校验 | 必须以实际通道调用 `evaluateLoginRisk`；`challenge` 按拒绝 | 用户状态与自动注册分支的 `DisableSignup`/`DisableSignin`；协议校验不得被通用门替代 |
| Kerberos | 签发事务复核；paid-user 必须校验 | 必须以 `kerberos` 通道调用 `evaluateLoginRisk`；`challenge` 按拒绝 | 组织 `DisableSignin`、用户状态与应用 TTL |
| CAS | 签发事务复核；paid-user 必须校验 | 调用统一风险门；`challenge` 按拒绝 | 本地密码与协议票据校验；代理链边界见 SAML/CAS 文档 |
| LDAP | 签发事务复核；paid-user 必须校验 | 必须以 `ldap` 通道调用 `evaluateLoginRisk`；`challenge` 按拒绝 | 组织/应用 `DisableSignin`、Captcha、用户状态与应用 tag |
| Device Flow token 交换 | 签发事务复核 paid-user 权益 | 调用统一风险门；`challenge` 按拒绝 | 浏览器授权后的 pre-login/pre-token actions 与设备授权状态机 |

风险结果 `deny`、无 step-up 路径的 `challenge` 以及评估器故障均拒绝签发；未注入评估器时的兼容跳过分支不得作为生产装配依据。验收锚点为 `internal/app/auth/login_flow.go`、`login_test.go`、`risk_signals_test.go` 及各渠道契约测试，复现命令为 `go test ./internal/app/auth -run 'Login|EvaluateLoginRisk|WebAuthn|QRCode|SAML|LDAP|CAS|Kerberos'`。

## 涉及的登录路径

| 路径 | 状态机/规格位置 |
|------|----------------|
| 用户名密码 | 本文件 §调用链 |
| QR Code 扫码 | 《design/auth/qrcode.md》 |
| WebAuthn/Passkey | 《design/auth/webauthn.md》 |
| OAuth2 授权码 | 《design/protocol/oauth2.md》§14.6 |
| SAML | 《design/auth/saml.md》 |
| Face ID | 《design/auth/faceid.md》 |
| 国家网络身份认证 | 《design/auth/network-identity.md》 |

## 国家网络身份认证

> **批准前置约束**：登录页 NCI 方法、提供商配置卡片与实名入口的外部准入、端口/适配器、Schema/迁移、注册表和前端实现均须等待外部依赖与同批批准；未批准前，登录页不得声称存在 NCI 入口，也不得创建 Go 端口、Schema 声明、迁移或测试骨架。批准前只允许本设计文档与契约讨论。

交互契约见《[network-identity.md](network-identity.md)》：NCI 方法与密码登录并列展示，网关不可用时停留在本方法并展示 `unavailable`，不自动切换到密码。本文不复制领域端口、表结构与数字信封细节。

## 会话 Cookie 属性

会话 Cookie 为 opaque 会话 ID + 仓库查行模式（非 JWT）。属性矩阵：

| Cookie | 属性 | 值 |
|--------|------|-----|
| `session` | HttpOnly | ✓ |
| | Secure | 跟随 `COOKIE_SECURE` |
| | SameSite | 安全模式 **Strict**；HTTP 开发模式 **Lax** |
| | Path | `/` |
| | Max-Age | 30d（与服务端 idle 超时/`expires_at` 是独立维度，服务端双超时为准，见《design/auth/webauthn.md》§双超时默认值） |
| | 名称 | 安全模式下 `__Host-session`（Path=/、无 Domain、Secure 三条件同时满足）；HTTP 开发模式下 `session_id` |
| `trusted_device` | HttpOnly | ✓ |
| | Secure | 跟随 `COOKIE_SECURE`（与 `session` 同一开关） |
| | SameSite | 继承会话策略：安全模式 **Strict**；HTTP 开发模式 **Lax** |
| | Path | `/api/v1/auth`（仅随认证端点携带） |
| | Max-Age | 30d（与 `trusted_devices.expires_at` 同值；服务端仍以库内到期/吊销为准） |
| | 名称 | 安全模式下 `__Secure-trusted_device`；HTTP 开发模式下 `trusted_device` |

信任设备 Cookie 由注册端点应答下发，浏览器只承担传递职责；登录端点**只从该 Cookie 读取**信任设备凭据（`TrustedDeviceCredentialFromRequest`），请求体不接受该凭据、无回退分支（Cookie-only 口径，OPEN-API-50）。`__Secure-` 前缀只要求 `Secure`，不要求 `Path=/` 或 `SameSite=Strict`；本 Cookie 的 Strict 与会话策略一致，Path 收窄到认证端点。

CSRF Cookie：安全模式下 `__Host-csrf`，HTTP 开发模式下 `csrf_token`；值为服务端生成的 256-bit 随机双提交令牌，不使用会话 HMAC。`COOKIE_SECURE` 未设置时 production 默认启用 Secure，其他环境默认关闭。

## 控制台登录的默认应用解析

控制台登录请求不带 `applicationId` 且无协议 `responseType` 时，按以下顺序解析并绑定会话应用：

1. 组织配置的 `organization_settings.default_application_id`；
2. 缺失时回退 `app-<organizationSlug>`；
3. 解析来源记录在 `default application resolved` 日志（`organization_default_application` / `legacy_app_slug`）。

带 `responseType` 的协议登录必须显式提供 `applicationId`，缺省返回 400 `invalid_argument`。会话表 `sessions.application_id` 为 NOT NULL 外键，解析失败不得创建匿名/空应用会话。

## 控制台实时事件流（SSE）

> **协议契约**：控制台会话/审计事件流采用 SSE；实现必须提供 `text/event-stream` 路由并纳入 `route.Definition` 声明，以 `grep -rn 'text/event-stream' internal/transport/` 与路由契约测试验证。AI 网关流式响应命中不能替代本端点存在的证据。

协议选型：**Server-Sent Events (SSE)**，不采用 WebSocket。IAM 实时需求以单向推送为主（会话事件、审计通知、风险告警），SSE 复用 HTTP 认证与 CORS 且客户端自带断线重连；仅当出现真实双向需求（如交互式权限决策）时再按需引入 WebSocket。

稳定契约规则：

| 维度 | 规则 |
|------|------|
| 传输 | `Content-Type: text/event-stream`，事件类别以 `event:` 字段区分 |
| 认证 | 与同面 API 一致；令牌不得置于 URL 查询串（避免日志与 Referer 泄露） |
| 租户隔离 | 事件流受 RLS 约束，仅推送当前租户可见事件 |
| 续传 | 事件携带 `id:`，客户端以 `Last-Event-ID` 从版本点续传 |
| 心跳 | 空闲期定期发送 `event: ping`，防止中间设备超时断链 |
| 过滤 | 按事件类型的过滤与权限校验都在服务端执行，客户端过滤不可作为授权手段 |

**事实源**：具体路径、方法与事件名一律以 `internal/transport/http/**/routes.go` 的 `route.Definition` 声明为准，并由 `python3 scripts/gen_openapi.py` 生成到 `openapi/openapi.yaml`；本节刻意不列举端点清单，避免与生成物构成第二事实源。

## CSRF 双提交与豁免边界

- 安全方法补发 cookie；mutating 方法校验 `X-CSRF-Token` 头 == cookie 值
- 仅当 `Authorization: Bearer` 或 `X-Access-Token` 中的 JWT 已被 `SessionContextMiddleware` 验签并建立请求头会话时才豁免；原始请求头本身、无效令牌和 Cookie 会话仍必须校验双提交令牌
- 客户端认证协议端点按 `auth_paths.go` 的 `clientAuthenticatedProtocolPaths` **精确 POST 清单**豁免（与 PEP 匿名门共用同一谓词，单一事实源）；SAML SP ACS 走保护链外公开路由、CAS 校验端点为安全方法，均不属于「豁免登记」。完整四分类见《design/auth/webauthn.md》§CSRF 豁免边界

## 强制改密门禁（Password Gate）

- 档位：`AUTH_PASSWORD_CHANGE_ENFORCEMENT=off|warn|enforce`，**未设置或非法值一律回落 `enforce`**（`DefaultPasswordGateMode`）；三处默认值（`contracts/registries/env.yaml`、`.env.example`、`docs/generated/env-registry.md`）必须同进同退。
- 位置：`SessionContext` → `TenantResolution` → 路由级限流 → **PasswordGate** → `APIAuthorization` → `ScopeAuthorizer` → `TenantFilter`。门禁必须早于授权：gated 用户的 landing 接口通常没有权限，若先走 Casbin 只会得到 `insufficient permissions`，`password_change_required` 永远到不了客户端。门禁自身需要的 RLS 租户作用域由 `PasswordGate` 用会话组织钉住（`tenantctx`），不依赖 `TenantFilter` 先执行。
- 两条**相互独立**的自救通道（去掉任一条，另一条仍成立）：
  1. 服务端：任意非豁免请求返回 403 `password_change_required`/`password_expired`（`details.changePasswordUrl=/account`），非浏览器客户端与旧版前端同样可用；
  2. 前端：登录响应/`GET /api/v1/auth/account` 的 `needUpdatePassword` 为真时首屏直达 `/account`，不依赖先拿到 403。403 → event → `navigate` 保留为兜底。
- 豁免路由以 `contracts/registries/password-change-exempt-routes.yaml` 为准（生成 `password_change_exempt_gen.go`）；**产品裁定：不因 `/account` 页签 403 扩豁免表**。

### 预期行为（非缺陷，不接受按缺陷重报）

1. enforce 下 `/account` 仅“改密”页签可用；其余页签的接口会被门禁拦截（403 `password_change_required`），改密成功后其余页签恢复。
2. gated 用户访问不存在的受保护路径得到 **403 而非 404**：路由存在性不对 gated 用户暴露，方向是收紧；仅影响 gated 用户，非 gated 用户的 404 语义不变。
3. gated 用户的授权拒绝审计事件（`EventAuthzDeny`）不再产生——请求在到达授权中间件之前已被门禁拦下。门禁自身以结构化日志记录拦截原因；`password.changed` 等状态变更审计不受影响。**结论：接受该代价，不需要约束方案**；若合规后续要求逐请求归因，新增专用门禁审计事件，而不是把门禁移回授权之后。
4. 带 gated 会话调用客户端认证协议端点（`POST /api/v1/auth/oauth2/revoke`、`POST /api/v1/auth/oauth2/introspect`）会被密码门禁挡成 403 `password_change_required`；无会话的标准 OAuth2 客户端走同一端点不受影响（门禁只对已建立的浏览器会话生效）。
5. `/api/v1/auth/me` 不在改密豁免表（豁免的是 `GET /api/v1/auth/account`），gated 下返回 403 `password_change_required`；前端按错误 `code` 跳转改密即可，不需为它单独加豁免。

### 密码策略与口令历史（PasswordHistoryCount）

- 字段：`organization_security_policies.password_policy` 的 JSONB 键 `passwordHistoryCount`（结构声明见 `contracts/schema/10_tenant.yaml`）；接口字段为 `passwordPolicy.passwordHistoryCount`（`PUT /api/v1/organizations/{id}/security-policy`，`UpdateOrganizationSecurityPolicy`）。
- 默认值与下限：未配置时历史为 `5`、过期为 `90` 天；组织只能加严，历史取值 `5–24` 的整数、过期取值 `1–90` 的整数。`0`、负数、小数、缺省或非数字不能关闭平台基线，历史弱配置由 `EffectivePasswordPolicy` 归一化。`built-in` 种子的历史弱值（最小长度 `8`、过期 `0`）仅作为兼容数据保留，运行期同样按平台基线生效；不得将其解释为豁免。
- 配置入口：组织详情 → 登录与密码 → 密码规则 → “历史检查次数”标准输入框（`OrganizationPasswordFields.tsx`）；扩展 JSON 仅承载 `passwordHistoryCount` 等 10 个标准键之外的策略。平台设置页的安全策略表单未单独暴露该字段。
- 语义：历史至少检查 `5` 条；突破基线的配置在写入口返回 422，历史数据在运行期归一化，不提供“关闭历史校验”选项。
- 可用性降级（fail-open）：仅自助改密的复用检查读阶段，在历史读取失败（查询错误、数据库抖动）时跳过复用检查并继续后续流程，同时 `password_history_fail_open_total` 计数器 +1 并输出 `event=password_history_fail_open` 结构化日志。PostgreSQL 查询错误会使当前事务进入 aborted 状态，因此该读取必须位于嵌套事务/SAVEPOINT 内，并把读取错误返回内层回调以回滚保存点；外层读事务只对该已恢复的历史读取错误应用 fail-open，不得直接提交 aborted 事务。管理员重置、找回重置和显式历史校验入口的历史读取失败仍返回错误；显式校验使用事务级租户作用域。自助改密后续的历史写入或凭据写入失败也照常回滚，不承诺数据库不可用时一定改密成功。该降级不掩盖单条历史数据的损坏。
- 单条校验失败（fail-close）：历史已读取，但某条哈希为空、格式损坏、算法不支持或校验返回错误时，结果不可判定为“未复用”；必须完成全部条目的可判定性校验后再返回结果，任何损坏条目均使检查返回 500 `internal`，不得因前序条目命中复用而掩盖后续损坏，也不得写入新口令/历史、吊销会话/令牌/受信设备或产生审计/Outbox/通知。该路径不触发历史读取 fail-open 计数，错误响应不得泄露哈希、算法细节或用户数据。合法 legacy 历史仅接受 64 位十六进制 SHA-256 或 `$argon2id$` 格式；未知算法标记按不可判定处理。Argon2id 必须在 base64 解码前限制编码总长度不超过 256 字节、参数段长度及 salt/key 编码段长度，参数段须严格匹配 `m=<十进制>,t=<十进制>,p=<十进制>` 且数字使用规范十进制写法，再约束成本与材料边界：迭代 1–10、并行度 1–32、内存不超过 256 MiB 且至少为 `8 × parallelism` KiB、salt 8–64 字节、key 16–64 字节，防止损坏数据在拒绝前触发无界分配、panic 或资源耗尽。
- 重置流写入口令，不写旧口令：管理员重置与找回口令拿不到旧明文，历史中记录的是**新口令**。因此“管理员重置后用户又把口令改回旧值”无法被历史拦截——这是已知取舍，端点描述不得声称可以拦截。

### 找回密码的防枚举响应与时序边界

- 组织 Captcha、密码策略和泄露检查通过后，用户不存在、标识无法解析到联系方式、验证码错误/过期均返回同一 `200 {"status":"reset"}`，不设置新会话 Cookie，也不写密码、历史、审计或安全通知。两条匿名路由 `POST /api/v1/auth/password/reset` 与 `POST /api/v1/auth/reset-password` 共用该语义。
- 未知用户和无联系方式用户使用由组织 ID 与请求标识派生的独立 `reset-dummy:v1:` recipient 执行同一验证码查询/摘要回退路径与 Argon2id 哈希，不提前返回。该伪主体**不读取、不写入真实联系方式的失败预算**；真实 recipient 的错码仍按既有三次失败预算计数，耗尽后返回 429，请求级 IP 限流同样保留。
- 通过前置检查后，响应距进入用户解析/伪校验阶段至少 750ms（`defaultResetResponseDelay`）；这是最短服务端处理时间，不是跨地域网络到达时间的严格常量。请求 context 取消时立即结束等待。数据库/摘要配置等内部故障不得被转换为通用成功；只有明确的验证码不存在/无效分支被折叠为通用结果。
- 弱密码/泄露检查 422、Captcha 失败、组织不存在时的通用成功等前置行为保持原契约，避免为了统一响应而把参数/策略错误变成成功。真实网络时序仍受数据库、邮件/短信前置流程、TLS、代理与客户端位置影响；可观察的跨网络时序残余需由部署侧监测，不宣称已被 750ms 完全消除。

### 泄露口令检查（AUTH-009）

- 开关：`PASSWORD_BREACH_CHECK_ENABLED`（默认 `false`，进程不出域；拼错的布尔值在启动校验失败）。基地址 `PASSWORD_BREACH_CHECK_BASE_URL`（默认 `https://api.pwnedpasswords.com`，覆盖用于自建镜像/隔离测试）。
- 协议与隐私边界：HIBP k-匿名 range 查询——本地计算 SHA-1（大写 hex），**仅前 5 位前缀出域**，明文与完整哈希不离开进程；请求带 `Add-Padding: true`，填充行（count=0）不判命中；响应体上限 2MiB、超时固定 2s。
- 位置：自助改密、注册、找回/重置三条路径均在**事务之外**执行（出域 HTTP 不得持数据库连接）。改密路径位于策略与历史校验之后；注册与找回路径位于策略校验之后（历史校验在各自写事务内完成，事务内的二次策略校验不重复出域）。找回路径在**用户解析之前**执行：策略/泄露 422 与用户存在性无关，防用户名枚举。命中泄露库返回 422。
- 失败姿态（fail-open，用户裁定）：range 查询或缓存故障时放行并输出结构化 Warn，同时在对应审计事件 payload 标记 `breachCheck=unverified`。泄露检查是策略加分项，不是可用性边界——与口令历史 fail-open 同一取舍方向。
- 缓存：range 响应（公共哈希后缀列表，按前缀键控，不含用户派生秘密）缓存 24h；复用 session-cache Redis 跨副本共享（键前缀 `guliangiam:breach:range:v1:`，登记 `short-lived-state.yaml` `breach_range_cache`），未配置 Redis 回退进程内缓存（容量 4096，启动 Warn 宣告不跨副本共享）。

## 登录页面前端架构（配置驱动 + 统一 Shell）

### 架构概览

登录页面的**方法可用性完全由配置驱动**（`applications.signin_items` JSONB + `providers` 表 + 浏览器能力检测），前端组件树只负责渲染当前启用的方法，不硬编码任何登录路径。

```
┌─────────────────────────────────────────────────────────────────┐
│ LoginShellLayout（统一外壳 + 应用级自定义渲染分支，见下节）       │
│ ┌─────────────────────────────────────────────────────────────┐ │
│ │ LoginOverlaySection（品牌、语言切换、logo、版权）             │ │
│ └─────────────────────────────────────────────────────────────┘ │
│ ┌─────────────────────────────────────────────────────────────┐ │
│ │ LoginPanelSection（方法区；split 布局含 formSideHtml 侧栏）  │ │
│ │ ┌─────────────────────────────────────────────────────────┐ │ │
│ │ │ LoginSigninContent（方法 Tab + 动态方法面板）              │ │ │
│ │ │  ┌───────────────────────────────────────────────────┐ │ │ │
│ │ │  │ MethodTabs（配置驱动 + 浏览器能力检测禁用）           │ │ │ │
│ │ │  │ [密码] [验证码] [WebAuthn] [扫码] [Face ID] [LDAP]  │ │ │ │
│ │ │  └───────────────────────────────────────────────────┘ │ │ │
│ │ │  ┌───────────────────────────────────────────────────┐ │ │ │
│ │ │  │ MethodPanel（方法面板切换；XState 状态机契约）         │ │ │ │
│ │ │  │  password          → LoginSigninForm                │ │ │ │
│ │ │  │  verificationCode  → 邮箱/手机验证码表单              │ │ │ │
│ │ │  │  webauthn          → Web3LoginPanel                  │ │ │ │
│ │ │  │  qrcode            → LoginQrcodeCard                 │ │ │ │
│ │ │  │  faceId            → FaceIdCard                      │ │ │ │
│ │ │  │  ldap              → LDAP 表单                        │ │ │ │
│ │ │  └───────────────────────────────────────────────────┘ │ │ │
│ │ └─────────────────────────────────────────────────────────┘ │ │
│ └─────────────────────────────────────────────────────────────┘ │
│ ┌─────────────────────────────────────────────────────────────┐ │
│ │ LoginAuxiliarySigninItems（第三方 Provider 区 + 忘记密码 +   │ │
│ │  注册链接 + CaptchaWidget + 协议法律条款模态）                │ │
│ └─────────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────────┘
```

### 应用级登录页自定义渲染

`LoginShellLayout`（`web/src/pages/auth/LoginShellLayout.tsx`）消费应用级自定义字段（声明层 `contracts/schema/20_identity.yaml` 的 `signin_html` / `custom_css` / `form_css` / `form_css_mobile` / `form_side_html` / `header_html` / `footer_html` / `form_background_url_mobile` 等列），渲染规则：

- **整页覆盖优先级最高**：`customSigninHtml` 非空时经 `sanitizeHtml` 净化后替代整个登录页，其余装饰不再叠加。
- **CSS 叠加顺序**（同特异性后者覆盖前者）：`customCss`（整壳通用）→ `formCss`（桌面表单）→ `formCssMobile`（移动覆盖）；全部经 `sanitizeCss` 净化并加 `.login-content` 作用域，租户 CSS 不波及壳外（portal/body）。
- **净化边界**：HTML 走 `sanitizeHtml`、CSS 走 `sanitizeCss`（`web/src/shared/lib/dom-purify.ts`）；移动端背景图走内联样式（CSSOM 赋值，无 HTML 注入面），不经 `sanitizeCss` 的 url() 过滤。
- **headerHtml / footerHtml**：净化后注入壳顶/壳底。
- **split 布局与预览**：`formSideHtml` 渲染分栏侧；预览面板以同一份输入构造渲染，`previewBreakpoint` 模拟桌面/移动断点，保证「预览」与真实登录页走同一套逻辑。

### 配置驱动数据流

```
后端事实源                               前端消费层
─────────────                           ──────────

applications.signin_items (JSONB)  ─────▶  getSigninItems(application)
  {name, visible, rule, isCustom}                                    ↓
                                                                  getSigninMethodTabs(application, capabilities)
                                                                    → [{ key, label, disabled }]
                                                                         ↓

providers 表                        ─────▶  providers 列表（按 geo 策略排序）
  wechat / github / dingtalk / ...                                   ↓

organization_auth_config             ─────▶  resolveFaceIdProvider → hasFaceIdProvider
  password_obfuscator_type / ldap / ...                              ↓

useBrowserCapabilities()            ─────▶  { supportsWebAuthn,
  navigator.credentials?.create/get          hasMediaDevices,
                                             isSecureContext, ... }
                                                       ↓
                                              getSigninMethodTabs disabled 判定矩阵
```

### 登录方法 Tab 禁用判定矩阵

| 方法 Tab | 禁用条件（任一） | 实现位置 |
|----------|----------------|---------|
| 密码 | `signin_items` 里 "Password" 不可见 | `getSigninMethodTabs` |
| 验证码 | "Verification code" 不可见 | 同上 |
| WebAuthn | "Password" 不可见（共用密码路径的入口能力判定）或 `supportsWebAuthn === false` 或 `isSecureContext === false` | 同上 + 浏览器能力检测 |
| 扫码 | 缺少 `application.id` 或 `organizationId`（`canUseQrLogin`） | 同上 |
| Face ID | `!hasFaceIdProvider`（配置级）或 `hasMediaDevices === false` 或 `isSecureContext === false`（浏览器级；`getUserMedia` 与 WebAuthn 同样要求安全上下文） | `getSigninMethodTabs` + 浏览器 hook |
| LDAP | "Password" 不可见（与密码 Tab 同源，无组织 LDAP 配置检查） | 同上 |

事实源：`web/src/shared/lib/auth-signin-items.ts` 的 `getSigninMethodTabs`（复现：`grep -n 'webAuthnDisabled\|faceIdDisabled' web/src/shared/lib/auth-signin-items.ts`）。Face ID 与 WebAuthn 一致，均在 `isSecureContext === false` 时禁用（`getUserMedia` 仅在安全上下文可用）。

**禁止项**：前端 Tab 渲染层**不得**根据客户端 OS / UA 做额外禁用判定。所有禁用条件必须上收为 `getSigninMethodTabs` 返回的 `disabled: boolean` —— 这与"注册表驱动一切可枚举事实"（系统不变量 §2）一致。

### XState 登录方法切换状态机

> **状态机契约**：登录、MFA 与 OAuth 授权的异步流程采用 XState；实现与依赖声明必须以 `web/package.json`、`web/src/pages/auth/` 和对应测试为准。下列方法切换状态机是强制行为契约，验收不得以字符串分支渲染替代状态转换、guard 与表单值隔离断言。

前端技术栈选择 **XState** 管理登录/MFA/OAuth 授权等异步流程状态机。登录方法切换使用轻量状态机，核心职责是：在不重新装载整个 `LoginShellLayout` 的情况下平滑切换方法面板，保证 Tab 激活状态与表单值独立。

```typescript
// 登录方法切换状态机（XState）
import { createMachine, assign } from "xstate";

// 与 LoginMethodKey 闭集对齐（web/src/shared/lib/auth-signin-items.ts）：
// verificationCode 为邮箱/手机验证码的父键，两个子键独立可切换。
export type LoginMethod =
  | "password"
  | "verificationCode"
  | "verificationCodeEmail"
  | "verificationCodePhone"
  | "webauthn"
  | "qrcode"
  | "faceId"
  | "ldap";

interface LoginMethodContext {
  currentMethod: LoginMethod;
  availableMethods: LoginMethod[];  // 从 getSigninMethodTabs 过滤 disabled
}

const methodMachine = createMachine({
  id: "login-method-switch",
  initial: "idle",
  context: {
    currentMethod: "password",
    availableMethods: ["password", "verificationCode", "webauthn", "qrcode", "faceId", "ldap"],
  } as LoginMethodContext,
  states: {
    idle: {
      on: { INIT: "initialized" },
    },
    initialized: {
      initial: "password",
      states: {
        password: {
          on: { SWITCH: [{ target: "verificationCode", guard: "verificationAvailable" }] },
        },
        verificationCode: {
          on: { SWITCH: [{ target: "password", guard: "passwordAvailable" }] },
        },
        webauthn: {
          on: { SWITCH: [{ target: "password", guard: "passwordAvailable" }] },
        },
        qrcode: { type: "final" },
        faceId: { type: "final" },
        ldap: {
          on: { SWITCH: [{ target: "password" }] },
        },
      },
      on: {
        INIT_MACHINE: {
          target: ".password",
          actions: assign({
            availableMethods: ({ event }) => event.data as LoginMethod[],
          }),
        },
      },
    },
  },
  guards: {
    verificationAvailable: ({ context }) =>
      context.availableMethods.includes("verificationCode"),
    passwordAvailable: ({ context }) => context.availableMethods.includes("password"),
  },
});
```

**轻量状态机验收规则**：
1. Tab 点击 → `send({ type: "SWITCH" })` 一次 action，Tab 激活与方法面板切换必须原子化
2. `availableMethods` 初始值由 `useLoginPageController` 从 `getSigninMethodTabs` 计算好传入，Tab disabled 与状态机 guard 语义必须一致
3. 扩展新方法（如 Magic Link / Apple / Google One Tap 独立 Tab）必须同时加入 `LoginMethod` 闭集、状态机与配置驱动渲染，不得保留不可达分支
4. 验收锚点为 `web/src/pages/auth/LoginSigninItems.tsx`、`web/src/features/auth/login-flow.test.tsx`、`web/src/shared/hooks/useLoginTransitionFlow.test.tsx` 与 `web/src/shared/lib/auth-login-transitions.test.ts`；复现：`pnpm --dir web test --run Login`。

**迁移约束**：auth 组件清单以 `web/src/pages/auth/` 目录为准（复现：`find web/src/pages/auth -name '*.tsx' ! -name '*.test.tsx'`）；状态机改造必须先覆盖 Tab 切换层，再按相同事件、guard、失败与重试契约下沉到 MFA / OAuth 授权码流程，不得以迁移过程放松任一道门禁。

### 浏览器能力检测 Hook

```typescript
// web/src/shared/hooks/useBrowserCapabilities.ts
type BrowserCapabilities = {
  isSecureContext: boolean;      // window.isSecureContext（同步检测）
  supportsWebAuthn: boolean;     // navigator.credentials?.create/get 存在
  supportsPlatformAuth: boolean; // 系统级 passkey（isUserVerifyingPlatformAuthenticatorAvailable，异步回填）
  hasMediaDevices: boolean;      // navigator.mediaDevices?.getUserMedia（Face ID 前置）
  hasFaceDetector: boolean;      // FaceDetector API 原生支持
};
```

| 检测项 | 时机 | 用途 |
|--------|------|------|
| `isSecureContext` | 页面加载立即同步 | WebAuthn Tab 前置守卫 |
| `supportsWebAuthn` | mount 时同步检测 | WebAuthn Tab 禁用判定 |
| `supportsPlatformAuth` | mount 后 Promise 异步回填 | 平台认证器可用性提示 |
| `hasMediaDevices` | mount 时同步检测 | Face ID Tab 禁用判定 |

Conditional UI（`mediation:'conditional'`）属于能力增强；启用时必须扩展 `BrowserCapabilities` 并以 Hook 契约测试验证，接口字段以 Hook 事实源为准（复现：`grep -n 'BrowserCapabilities' web/src/shared/hooks/useBrowserCapabilities.ts`）。

检测失败的处置：**不降级功能**（fail-close，《security-model》§2.8），只禁用对应 Tab 并在 Tab 上悬浮 tooltip 说明原因（i18n 键 `auth:signin.tab.disabledReason.*`）。

### 第三方 Provider 动态渲染

Provider 列表取自 `providers` 表 + `providers.category = "social" | "OAuth"`，前端排序策略：

| 策略 | 实现 | 优先级 |
|------|------|--------|
| geo-based | IP → 国家代码；CN 优先微信/QQ/微博，US 优先 Google/Apple | 1 |
| admin-pinned | 管理员在应用设置里显式置顶的 Provider | 2 |
| frequency | 本地存储 `gl:login:provider-frequency:{app}` | 3 |

渲染尺寸：
- `displayMode="big"` → 大按钮（block large），主登录路径
- `displayMode="small"` → 小按钮网格（`grid auto-fit minmax(160px, 1fr)`），辅助登录

点击处理：`socialAuthorize({ providerId })` → 后端返回安全的 `redirectUrl` → `isSafeRedirectUrl` 校验 → `window.location.assign`。Google One Tap 使用 `GoogleOneTapVirtualButton` 独立嵌入。

### Captcha Widget 降级链

Captcha 是全局组件，嵌入在 password / verificationCode / ldap 三种方法下（qrcode 自动豁免）：

| Captcha 类型 | 前端渲染 | 后端校验 |
|-------------|---------|---------|
| Default（内置图形） | `<Input addonAfter={<img base64 />}>` | captchaToken 比对 |
| reCAPTCHA v2/v3 | Suspense + Google script 懒加载 | token 校验 + score |
| hCaptcha | Suspense + hCaptcha widget | token 校验 |
| Turnstile | Suspense + Cloudflare script | token 校验 |
| GeeTest | Suspense + GeeTest SDK | token 校验 |

Captcha 的“应用策略”与“组织能力”是两个独立事实源，实际挑战必须同时满足两者：

| 配置层 | 权威字段 | 语义 |
|--------|----------|------|
| 应用策略 | 登录 `application.signin_items`、注册 `application.signup_items` 的 `Captcha` 项 | 有覆盖项时，`visible=false` 或 `rule="None"` 表示该应用明确关闭；无覆盖项时默认可见 |
| 组织能力 | `captcha_providers` 中启用行与 `captcha-status.required` | 没有可用 Provider 时不渲染、不强制，不因缺少组件而阻断登录或注册 |

前端只在实际挑战同时满足“应用策略可见”和“组织能力可用”时渲染组件并携带 `captchaToken` / `captchaId`；后端密码登录、LDAP 登录和注册先解析应用，再按上述应用策略决定是否调用组织级 `EnforceCaptcha`。因此“组织有 Provider、应用隐藏 Captcha”和“应用显示 Captcha、组织无 Provider”均不得阻断提交。找回密码请求没有应用标识，继续使用组织级门禁，不套用应用策略。

### 发码前的人机校验（fail-close）

验证码投递是机器重放的唯一入口（短信/邮件轰炸与配额耗尽），因此**发码门与登录门是两条独立门**：

| 项 | 口径 |
|----|------|
| 服务端裁决 | `POST /api/v1/auth/verification-code/send` 无条件走 `EnforceCaptchaForCodeDelivery`（`internal/app/auth/captcha_enforce.go`），与组织的 `captcha-status.required` 无关；登录/注册提交仍走可选的 `EnforceCaptcha`（fail-open） |
| 出题来源 | 组织未配置任何 Provider 时回退内置 `default` provider（`internal/bootstrap/runtime_captcha.go` 始终注册），保证任何组织都能出题、用户都能作答，不形成死锁 |
| 客户端呈现 | 发码题以**弹框**出现在点击「发送验证码」之后，不再内联占位：`useCaptchaSendGate(organization, { enabled, force: true })` + `CaptchaChallengeModal`。点击只出题（`requestSend` 挂起投递回调），确认答案后 `confirm` 才把请求提交给服务商；取消则一次投递都不发生，不消耗发送次数与配额 |
| 客户端覆盖入口 | 登录页验证码方式（`useLoginPageFormFlows` 的 `codeSendGate` → `useVerificationCodeFlow` → `VerificationCodeSigninItem`）、注册页（`useSignupPageController`）、MFA 绑定（`useMfaSetupPageController`）、MFA 二次验证（`MfaVerifyCard`）、找回密码（`ForgotPasswordPage`）、账户联系方式绑定（`AccountContactBindingSection`）、联系方式重置弹框（`ResetContactModal`）全部走同一发码门；任何入口未通过该门均为缺陷 |
| 与登录题的边界 | 登录/注册**提交**时的 `Captcha` 登录项（含第三方 widget）仍按应用配置内联渲染，它守的是认证而非服务商配额，不改为弹框；应用把该项配成不可见 / `rule="None"` 只关闭这道提交题，不得关闭发码题 |
| 最小发送间隔 | 服务端 `enforceResendInterval`（`internal/app/verifications/send_verify.go:101`）对同一接收方同一类型强制 ≥60 秒（`minSendIntervalSeconds`），未到期即返回 429 + `Retry-After` 且不联系服务商；该判定排在图形码裁决（`:91`）之后，答错不消耗窗口。客户端按钮由门内倒计时锁定（默认 60 秒，收到 429 时按 `Retry-After` 回写），前端不再叠第二套计时 |
| token 生命周期 | 图形码 token 单次有效：投递成功后门内 `startCooldown` 并作废旧题；请求已发出但被服务商/服务端拒绝时清空答案并重新出题、保留弹框，用户无需重开 |
| 面归属 | 发码与验码两个 POST 属**认证面**（`verifications.RegisterAuthChiRoutes`），只读的 `GET /api/v1/auth/captcha*` 属管理面；认证面不挂载 428 幂等门（规范 4.9.1），挂错面会让匿名/登录态发码直接收到「请求缺少版本前提」 |
| 管理端复验 | 联系方式落库后的二次验证入口 `POST /api/v1/users/{id}/contact-verification/send` 复用同一个 `verifications.Service`，因而同样被发码门与最小间隔拦下；答案由 `ContactVerificationSendRequest` 的 `captchaId`/`captchaToken` 经 `ContactVerificationGateway.Send` → `bootstrap.contactVerificationAdapter` → `SendVerificationCommand` 逐层透传，前端把该入口放在同一个弹框门之后 |

专用 `captcha_providers` 行不属于统一 `application_provider_bindings`：应用 ProviderItems 编辑器不得再将其列为新增候选，也不得把其 ID 写入统一 Provider 外键。历史 `providerItems` 行保持原样，可随应用配置继续保存；不删除、不静默迁移。登录与注册前端不得再读取历史 `providerItems.rule` 的 `Always` / `Dynamic` / `Internet-Only` 作为 Captcha 裁决依据。


## 二次验证（step-up）与信任设备

| 项 | 规范 |
|----|------|
| 触发 | 风险分级 medium 或敏感操作要求 step-up；已完成更高认证等级（mfa/fido2）的会话在有效期内不重复挑战 |
| 权限点 | step-up 与信任设备端点归属 `auth` 资源域，权限点须在 `contracts/registries/permissions.yaml` 登记（资源 `auth`，动作 `step_up` / `trusted_device`），并由默认角色授予 |
| 信任设备 | 信任期由组织策略给出；撤销后该设备下一次请求立即要求重新认证 |
| 凭据存储 | `trusted_devices.device_credential_id` 只存客户端凭据的 **SHA-256 摘要（64 位小写 hex）**，明文不落库；存量明文行由启动期一次性撤销（回退 MFA 并引导重新注册），声明层注释与 DDL 已同步 |
| 客户端生成 | 客户端凭据必须由 ≥128 bit CSPRNG 生成（推荐 32 字节随机）；服务端下限（hex-64 或 base64url ≥32 字符）只做输入校验，不能替代客户端熵要求 |
| 审计 | `auth.step_up.completed` / `auth.trusted_device.registered` / `auth.trusted_device.revoked`，记录认证方式与风险等级 |

端点归属与鉴权矩阵以 `docs/architecture/api-surfaces.md` 与 `internal/transport/http/api/v1/auth/routes.go` 为准；权限注册表登记属注册表变更，须走确认。

## 协议域声明

完整 OAuth2/OIDC 协议扩展见《design/protocol/oauth2.md》。SAML/CAS 规格见《design/auth/saml.md》。
