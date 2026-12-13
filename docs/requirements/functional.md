---
doc_id: GL-IAM-REQ-002
title: 功能性需求
version: 1.0.0
status: draft
owner: 产品负责人、测试负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-REQ-001
downstream:
- GL-IAM-ARC-002
related:
- docs/requirements/README.md
- .trae/documents/sdlc-evidence/stable-ids.json
- contracts/registries/state-machines.yaml
classification: internal
---

# 功能性需求

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 产品负责人、测试负责人 | 逐号迁移 266 个功能 REQ，重写域级旅程与验收边界 | 待评审 |

## 功能需求、优先级与异常处理总则

功能需求按业务域分组，P0 为发布阻断能力，P1 为本期应交付能力，P2 为可延期能力。每条需求的验收必须同时考虑合法成功路径、非法输入与权限拒绝、跨租户访问、重复请求、并发冲突、依赖故障和审计结果；只读或无副作用场景可以声明不适用，但必须说明原因。外部协议、支付、身份厂商和 AI 上游的具体互操作结论由独立环境证据关闭，不能由需求条目或静态代码推出。

## 使用说明

本表逐号保留 266 个既有功能编号、原优先级和可验证语义；仅将已漂移的生成文件引用改为当前权威注册表。所有行均为 `[目标设计]`，不是实现状态。每节的“核查入口”使用 `[代码事实]` 或 `[契约事实]`，只说明到哪里验证，不表示测试已通过。通用租户、异常、幂等、审计和前端规则见 [REQ-001 总纲](README.md) §4；每条需求的 AC 链接与定义位置见 [RTM](../traceability-matrix.md)。

## 1. 认证、会话与协议接入（AUTH，92 条）

**核查入口**：`internal/app/auth/`、`internal/transport/http/api/v1/auth/`、`internal/transport/http/api/v1/saml/`、`internal/transport/http/api/v1/cas/`；[契约事实] `contracts/registries/errors.yaml`、`contracts/registries/short-lived-state.yaml`。

**旅程与异常规则**：认证必须先判定锁定/禁用等拒绝状态，再执行相应凭据校验；失败响应防枚举，挑战、授权码、nonce 和 state 一次性消费并受 TTL 约束。令牌按用途校验 issuer、audience、签名算法、有效期、key 状态和重放；refresh family 旋转、重用检测与撤销必须生效。外部 IdP、KDC、短信/邮件和官方协议套件的互操作单独验收。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| AUTH-001 | 系统必须支持用户名/密码登录 | P0 |
| AUTH-002 | 系统必须支持邮箱/密码登录 | P0 |
| AUTH-003 | 系统必须支持手机号/密码登录 | P0 |
| AUTH-004 | 系统必须支持组织级密码策略配置 | P0 |
| AUTH-005 | 系统必须支持现代密码哈希算法白名单：argon2id / bcrypt / pbkdf2-salt / sha256-salt / sha512-salt（白名单闭集；plain、md5-user-salt、pbkdf2-django 不在支持范围） | P0 |
| AUTH-006 | 系统必须支持密码盐值（PasswordSalt）机制 | P0 |
| AUTH-007 | 系统必须支持密码过期检查与强制修改流程 | P1 |
| AUTH-008 | 系统必须支持密码历史检查，防止近期密码复用（默认 5 条；历史记录以 Argon2id 存储，`PASSWORD_HISTORY_PEPPER` 参与历史比对，遗留 SHA-256 记录仅兼容校验） | P1 |
| AUTH-009 | 系统必须支持密码泄露检查（Have I Been Pwned k-匿名协议） | P2 |
| AUTH-010 | 系统必须支持邮箱验证码登录 | P0 |
| AUTH-011 | 系统必须支持短信验证码登录 | P0 |
| AUTH-012 | 系统必须支持图形验证码（内置） | P1 |
| AUTH-013 | 系统必须支持 reCAPTCHA v2/v3 | P2 |
| AUTH-014 | 系统必须支持 hCaptcha | P2 |
| AUTH-015 | 系统必须支持 Cloudflare Turnstile | P2 |
| AUTH-016 | 系统必须支持 GeeTest 极验 | P2 |
| AUTH-017 | 系统必须支持 Authorization Code 授权码模式 | P0 |
| AUTH-018 | 系统必须支持 PKCE (S256 only) | P0 |
| AUTH-019 | 系统必须支持 Client Credentials 客户端凭证模式 | P0 |
| AUTH-020 | 系统必须支持 Refresh Token 刷新令牌模式 | P0 |
| AUTH-021 | 系统必须支持 Device Authorization (RFC 8628) | P1 |
| AUTH-022 | 系统必须支持 Token Exchange (RFC 8693) | P1 |
| AUTH-023 | 系统必须支持 JWT Bearer Grant (RFC 7523)；客户端认证支持 `private_key_jwt` 等既有机制，且任何 JWT 客户端断言均不替代授权 grant。`client_secret_jwt`（HS256；B2，2026-12-05）为永久非目标，不得注册、宣告或接受 | P1 |
| AUTH-024 | 系统必须支持 DPoP (RFC 9449) 令牌绑定证明 | P1 |
| AUTH-025 | 系统必须支持 Dynamic Client Registration (RFC 7591) | P1 |
| AUTH-026 | 系统必须支持 Token Introspection (RFC 7662) | P0 |
| AUTH-027 | 系统必须支持 Token Revocation (RFC 7009) | P0 |
| AUTH-028 | 系统必须支持 OIDC Discovery | P0 |
| AUTH-029 | 系统必须支持 JWKS 端点 | P0 |
| AUTH-030 | 系统必须支持 Refresh Token 旋转与重用检测 | P1 |
| AUTH-031 | 系统必须支持 Consent 管理（grant/check/revoke） | P0 |
| AUTH-032 | 系统必须支持 Native SSO | P2 |
| AUTH-033 | 系统必须支持 Back-channel Logout | P1 |
| AUTH-034 | 系统必须支持 SAML IdP（签发 SAML Response） | P0 |
| AUTH-035 | 系统必须支持 SAML SP-Initiated SSO（完整流程） | P1 |
| AUTH-036 | 系统必须支持 SAML IdP Metadata 端点 | P0 |
| AUTH-037 | 系统必须支持 SAML SP Metadata 生成 | P1 |
| AUTH-038 | 系统必须支持 SAML ACS (Assertion Consumer Service) 回调 | P0 |
| AUTH-039 | 系统必须支持 CAS 1/2/3 协议 | P1 |
| AUTH-040 | 系统必须支持 /cas/login、/cas/serviceValidate、/cas/p3/serviceValidate | P1 |
| AUTH-041 | 系统必须支持 WebAuthn 注册（Signup Begin/Finish） | P1 |
| AUTH-042 | 系统必须支持 WebAuthn 登录（Signin Begin/Finish） | P1 |
| AUTH-043 | 系统必须存储 WebAuthn 凭证（credential_id, public_key, sign_count, transports, aaguid） | P1 |
| AUTH-044 | 系统必须支持 TOTP (Time-based OTP) | P0 |
| AUTH-045 | 系统必须支持 SMS 短信验证码 | P0 |
| AUTH-046 | 系统必须支持 Email 邮件验证码 | P0 |
| AUTH-047 | 系统必须支持 Recovery Code 恢复码 | P0 |
| AUTH-048 | 系统必须支持 WebAuthn 硬件密钥 | P1 |
| AUTH-049 | 系统必须支持 Push MFA 推送认证 | P1 |
| AUTH-050 | 系统必须支持 MFA Challenge 状态机 (pending → push_pending → approved/rejected) | P0 |
| AUTH-051 | 系统必须支持 MFA 记住设备（可配置免验证期） | P2 |
| AUTH-052 | 系统必须支持 QR Code 创建 | P1 |
| AUTH-053 | 系统必须支持 QR Code 扫描 | P1 |
| AUTH-054 | 系统必须支持 QR Code 确认 | P1 |
| AUTH-055 | 系统必须支持 QR Code 状态轮询 | P1 |
| AUTH-056 | 系统必须支持 QR Code 令牌交换 | P1 |
| AUTH-057 | QR Code 必须有 5 分钟过期机制 | P1 |
| AUTH-058 | QR Code 状态机严格单向：pending → scanned → confirmed → exchanged | P1 |
| AUTH-059 | 系统必须支持 Face ID 挑战生成（blink/turn_head/nod/open_mouth） | P1 |
| AUTH-060 | 系统必须支持 Face ID 活体响应验证 | P1 |
| AUTH-061 | 系统必须支持 Face ID 登录完成 | P1 |
| AUTH-062 | Face ID 挑战必须有 2 分钟过期和最大 3 次尝试限制（移动端弱网下 60 秒过短，见 design/auth/faceid.md §2.3） | P1 |
| AUTH-063 | 系统必须支持 Passkey 注册 ceremony（WebAuthn create，origin 全等与 challenge 一次性校验） | P1 |
| AUTH-064 | 系统必须支持 Passkey 登录 ceremony（WebAuthn get，assertion 验签与 signCount 单调校验） | P1 |
| AUTH-065 | 注册完成后必须由 Passkey 公钥确定性派生 EVM 地址并写入 `web3_identity_mappings` | P1 |
| AUTH-066 | 注册与认证 challenge 必须一次性消费且 5 分钟过期；不得接受钱包签名登录 | P1 |
| AUTH-067 | 系统必须支持用户自注册（含组织级注册项配置） | P0 |
| AUTH-068 | 系统必须支持密码重置流程（验证码 + 新密码） | P0 |
| AUTH-069 | 系统必须支持密码强度检查 | P1 |
| AUTH-070 | 系统必须支持密码过期前 7 天警告 | P1 |
| AUTH-071 | 系统必须支持账号锁定策略（5次失败/15分钟窗口/锁定30分钟）；认证处理顺序固定为先判锁定状态再校验密码 | P0 |
| AUTH-072 | 系统必须提供 SCIM 2.0 服务端（RFC 7643/7644），全族强制 Bearer 鉴权 | P0 |
| AUTH-073 | 系统必须支持 Kerberos/SPNEGO 协商登录 | P2 |
| AUTH-074 | 系统必须提供 Well-Known 协议发现端点族（逐文件公开，禁止整前缀豁免） | P0 |
| AUTH-075 | 系统必须提供验证码发送/校验/记录服务 | P0 |
| AUTH-076 | 系统必须支持 SAML Single Logout（SLO） | P1 |
| AUTH-077 | NCI 网关不可达、超时、5xx 或时钟偏移超过 3 秒时必须 fail-close：拒绝登录/核验，不建立会话、不回退密码登录，并写入审计 | P0 |
| AUTH-078 | NCI 身份材料必须去标识化：事实源不落明文姓名、证件号、人脸图像或原始报文；审计仅记录 `biz_seq`/`subject_ref`/`verify_result`/`gateway_code` | P0 |
| AUTH-079 | NCI 重复核验必须幂等：同一 `biz_seq` 一次性消费，并发或重放收敛为单条身份记录与单个登录会话，重放返回 `conflict` | P0 |
| AUTH-080 | NCI 登录与实名模式必须隔离：实名不建立会话、不下发 Cookie/令牌；`biz_seq` 绑定组织与应用，跨组织/应用/模式重放返回 `not_found` | P0 |
| AUTH-093 | 系统必须支持 Token Exchange（RFC 8693）委派语义：subject_token 类型白名单、actor/act 链、换发 scope 只能收敛（ADR-026） | P1 |
| AUTH-094 | 系统必须支持入站 OIDC 联邦登录：外部 Issuer 注册、issuer/JWKS/aud 与 subject 白名单校验（ADR-028） | P1 |
| AUTH-095 | 系统必须支持企业 SAML 联邦深化：多 IdP 绑定、签名算法与元数据轮换（ADR-028） | P1 |
| AUTH-096 | 系统必须支持企业邮箱域归属：按已验证域名将用户自动归属组织（design/iam/organizations.md） | P1 |
| AUTH-097 | 系统必须支持邮箱域 SSO 发现：已验证且配置 SSO 的域自动路由到企业 IdP（ADR-028） | P1 |
| AUTH-098 | 系统必须支持多 IdP 联邦的租户级路由与失败回退，发现响应不泄露组织存在性（ADR-028） | P1 |
| AUTH-099 | 系统必须支持 Passkey-first 注册与登录：可同步 WebAuthn 凭据优先（design/auth/webauthn.md） | P1 |
| AUTH-100 | 系统必须支持 Passkey 跨设备与同步凭据策略配置（design/auth/webauthn.md） | P1 |
| AUTH-101 | 系统必须支持按 AAGUID 实施认证器白/黑名单与同步 passkey 策略（开发规范术语 AAGUID） | P1 |
| AUTH-102 | 系统必须支持无密码优先与受控回退：Passkey 不可用时回退 MFA/密码（design/auth/webauthn.md） | P1 |
| AUTH-104 | 系统必须支持信任设备：免 MFA 期可配置，撤销即时失效，设备指纹变化触发再验证并通知 | P1 |
| AUTH-105 | 系统必须支持 step-up 增强认证：敏感操作或风险升高时要求更强因素，令牌携带 acr/amr/auth_time（ADR-027） | P1 |

> AUTH-077～080 是国家网络身份认证（NCI）的规划态目标，保留原 P0 语义。除非另行显式批准外部网关、数据处理与同批实现，否则不进入当前实施或发布承诺；当前代码盘点未发现 NCI 实现。边界见 `docs/design/auth/authentication.md`，该说明不改变四条编号的含义。

## 2. 组织、租户与隔离策略（ORG，6 条）

**核查入口**：`internal/app/organizations/`、`internal/transport/http/middleware/tenant_resolution.go`；[契约事实] `contracts/schema/10_tenant.yaml`、`contracts/registries/lifecycle.yaml`。

**旅程与异常规则**：组织 ID 由服务端上下文和授权 scope 裁决，请求体不能指定归属。策略继承、覆盖和锁定须按字段验证；组织移动、父链变化和套餐调整不得改变既有资源的租户归属，跨子树访问须显式授权并审计。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| ORG-004 | 组织是租户隔离边界：租户资源一律按 `organization_id` 行过滤，树关系不改变数据面隔离（ADR-028） | P0 |
| ORG-008 | 系统必须支持组织级主题配置，并可声明子组织继承/覆盖/锁定（ADR-028） | P1 |
| ORG-009 | 系统必须支持组织级安全策略（会话 idle/absolute、密码、IP、限流），并可声明继承/覆盖/锁定（ADR-028） | P1 |
| ORG-016 | 系统必须支持 shared / bridged / dedicated 三档租户分级，dedicated 可指定区域（ADR-031） | P1 |
| ORG-019 | 系统必须支持套餐档位与隔离强度、限流配额、备份频率的映射（design/iam/organizations.md） | P1 |
| ORG-020 | 系统必须支持租户配额绑定套餐/计划，超限按显式声明策略处置（AC-METER-002） | P1 |

## 3. 用户、身份、凭证与组织关系（USER，21 条）

**核查入口**：`internal/app/users/`；[契约事实] `contracts/schema/20_identity.yaml`。

**旅程与异常规则**：用户名/邮箱/手机号的唯一性按租户和已验证状态处理；身份绑定不得绕过 `(provider_id, subject)` 唯一约束。角色、组、MFA 和身份的整体替换须校验同租户资源并防止越权提权。Access Secret、恢复码和初始密码只在允许的时机返回一次，读接口脱敏；禁用、删除、撤销会话和强制改密的联动按安全状态验收。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| USER-001 | 系统必须支持用户 CRUD（含分页、搜索、排序） | P0 |
| USER-002 | 系统必须支持用户按组织过滤 | P0 |
| USER-003 | 系统必须支持用户 Excel 批量导入（excelize） | P1 |
| USER-004 | 系统必须支持用户 Excel 批量导出 | P1 |
| USER-005 | 系统必须支持用户模拟登录（Impersonate） | P2 |
| USER-021 | 系统必须支持邀请码注册（一次性/有效期/发送侧防护） | P0 |
| USER-006 | 系统必须支持多身份绑定（OAuth/SAML/WebAuthn/Metamask/Kerberos） | P0 |
| USER-007 | 身份必须满足 (provider_id, subject) 唯一约束 | P0 |
| USER-008 | 系统必须支持身份整体替换 | P1 |
| USER-009 | 系统必须支持密码凭证管理（哈希、盐值、算法、更新时间） | P0 |
| USER-010 | 系统必须支持 Access Key / Access Secret 轮换 | P1 |
| USER-011 | Access Secret 创建后仅返回一次，数据库只保存 hash | P0 |
| USER-012 | 系统必须支持 MFA 方法列表管理（initiate/verify/enable） | P0 |
| USER-013 | 系统必须支持首选 MFA 设置 | P0 |
| USER-014 | 系统必须支持 MFA 方法整体替换 | P1 |
| USER-015 | 系统必须支持用户角色绑定（多角色，整体替换） | P0 |
| USER-016 | 系统必须支持用户组成员（多组，整体替换和单个移除） | P0 |
| USER-017 | 系统必须支持管理员设置用户密码（独立端点） | P1 |
| USER-018 | 系统必须支持用户 WebAuthn 凭证列表和删除 | P1 |
| USER-019 | 系统必须支持用户交易记录查询 | P1 |
| USER-020 | 系统必须支持用户 OAuth 授权同意记录查询 | P1 |

## 4. 应用、OAuth 客户端与登录体验（APP，12 条）

**核查入口**：`internal/app/applications/`；[契约事实] `contracts/schema/20_identity.yaml`、`contracts/registries/grant-types.yaml`。

**旅程与异常规则**：redirect URI 按绝对 URL 和完整字符串精确校验，禁止通配符、后缀匹配、fragment 和 userinfo；仅规定的回环字面量允许 HTTP 例外。Client Secret 只走当前单向哈希写入路径，legacy 字段不得成为新密钥来源。grant、认证方式和 Provider 绑定的配置能力必须与运行期签发能力分别测试；已废弃的自定义 JavaScript 不得恢复执行。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| APP-001 | 系统必须支持应用 CRUD | P0 |
| APP-002 | 系统必须支持 OAuth Client ID / Client Secret 管理 | P0 |
| APP-003 | 系统必须支持应用 by-client-id 查询 | P0 |
| APP-004 | 系统必须支持应用 org+app slug 解析 | P1 |
| APP-005 | 系统必须支持 Redirect URI 配置与安全校验：HTTPS 精确匹配；仅 `127.0.0.1` / `::1` 回环字面量适用 RFC 8252 明文 HTTP 例外；禁止通配符、正则、后缀匹配、fragment 与 userinfo | P0 |
| APP-006 | 系统必须支持 Grant Types 配置；可选闭集以 `contracts/registries/grant-types.yaml` 为准。配置能力不等于签发能力；Client Credentials 与 JWT Bearer 的签发必须由对应验收条件与 token endpoint 运行期测试单独证明 | P0 |
| APP-007 | 系统必须支持 Token Endpoint Auth Method（client_secret_basic, client_secret_post, none） | P0 |
| APP-008 | 系统必须支持自定义 Scope 定义 | P1 |
| APP-009 | 系统必须支持 Provider 绑定（M:N 关系，整体替换） | P0 |
| APP-010 | 系统必须支持应用删除预检（返回关联资源摘要） | P1 |
| APP-011 | 系统必须支持应用登录页主题 CSS 定制；自定义 JavaScript 注入（`CustomJs`）已废弃，禁止恢复执行租户任意脚本 | P1 |
| APP-012 | 系统必须支持应用自定义登录页 URL | P1 |

## 5. Provider、外部身份与供给连接器（PROV，11 条）

**核查入口**：`internal/app/providers/`、`internal/app/scim/`；[代码事实] `internal/infra/syncer/`、`cmd/scim-reconcile/`。

**旅程与异常规则**：Provider 类型、能力和密钥字段按注册契约校验；测试连接不得把任意外部响应视为认证成功，也不得泄露 secret。出站事件经统一 Outbox/Worker，调和须区分远端漂移、局部失败和修复结果；真实厂商 API、限流、分页和删除语义逐端验证。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| PROV-001 | 系统必须支持 Provider CRUD + 配置管理 | P0 |
| PROV-002 | 系统必须支持原生 IdP 集成（具名厂商/平台构造器 + `custom` 通用 OAuth；清单以代码构造器注册为准） | P0 |
| PROV-003 | 系统必须支持 Goth 通用 OAuth2 框架（供应商清单以代码注册为准） | P1 |
| PROV-004 | 系统必须支持验证码 Provider | P1 |
| PROV-005 | 系统必须支持存储 Provider（多后端适配器，清单以代码适配器注册为准） | P1 |
| PROV-006 | 系统必须支持支付 Provider（网关类型清单以代码适配器注册为准） | P1 |
| PROV-007 | 系统必须支持通知 Provider：邮件/短信/IM 推送 | P1 |
| PROV-008 | 系统必须支持 Face ID Provider 接口 | P1 |
| PROV-009 | 系统必须支持 Provider Secret 状态追踪与轮换 | P2 |
| PROV-010 | 系统必须支持 SCIM 出站连接器框架（连接器配置 + 事件订阅 + Outbox/Worker 统一投递） | P1 |
| PROV-011 | 系统必须支持 SCIM 出站调和（定期 diff + 漂移报告 + 一键修复） | P1 |

## 6. RBAC、ABAC、策略执行与公开端点（PERM，12 条）

**核查入口**：`internal/app/permissions/`、`internal/app/roles/`、`internal/bootstrap/chi.go`；[代码事实] `internal/platform/scopeauthorizer/`。

**旅程与异常规则**：认证、租户解析、CSRF、API 授权、ReBAC 和 scope 按中间件链执行；Casbin nil、Enforce 错误、主体不明和解析失败均 fail-close。角色/权限替换须防止跨租户 ID 和自我提权，策略刷新失败不得返回虚假成功。公开白名单逐项核查，SCIM 全族及其他非公开协议不得匿名暴露。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| PERM-001 | 系统必须支持 Casbin v3 RBAC/ABAC 权限模型 | P0 |
| PERM-002 | 系统必须支持多 Enforcer 架构（全局/组织/应用级隔离） | P0 |
| PERM-003 | 系统必须支持三层角色体系（admin/editor/viewer） | P0 |
| PERM-004 | 系统必须支持域隔离（每个组织独立策略空间） | P0 |
| PERM-005 | 系统必须支持策略热刷新（无需重启服务） | P0 |
| PERM-006 | 系统必须支持 Permission/Role/Model/Adapter/Enforcer 全链路 CRUD | P0 |
| PERM-007 | 系统必须支持权限执行 API（enforce, batch-enforce） | P0 |
| PERM-008 | 系统必须支持权限查询 API（objects, actions, roles） | P1 |
| PERM-009 | 系统必须支持策略管理 API（policies, update-policy, refresh-engines） | P1 |
| PERM-010 | 系统必须支持 API 级授权中间件（默认拒绝，白名单豁免，Casbin 评估失败时 Fail-Close） | P0 |
| PERM-011 | 策略格式：`r = sub, dom, obj, act`，角色继承 `g = _, _, _` | P0 |
| PERM-012 | 公开端点白名单实行两层规则（精确匹配 + 受控通配例外清单）；Well-Known 逐文件公开；匿名暴露禁令：SCIM 全族必须 Bearer 认证 | P0 |

## 7. 商品、订单、优惠券、计划、订阅、支付与交易（COMM，13 条）

**核查入口**：`internal/app/products/`、`internal/app/orders/`、`internal/app/coupons/`、`internal/app/plans/`、`internal/app/subscriptions/`、`internal/app/payments/`、`internal/app/transactions/`；[契约事实] `contracts/registries/state-machines.yaml`、`contracts/schema/70_commerce.yaml`。

**旅程与异常规则**：金额、币种、优惠、库存/套餐和订单归属在服务端重算，不信任客户端价格。状态推进只允许注册的合法迁移并处理重复通知和并发 revision；支付回调验签、核对商户/金额/订单并幂等。退款、对账和渠道不支持的操作必须显式失败；测试/模拟网关不能用于生产成功结论。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| COMM-001 | 系统必须支持产品 CRUD | P1 |
| COMM-002 | 系统必须支持订单 CRUD + 业务操作 | P1 |
| COMM-003 | 订单状态机唯一口径见 `contracts/registries/state-machines.yaml` 中订单状态定义 | P1 |
| COMM-004 | 系统必须支持优惠券 CRUD + 验证 + 使用计数 | P1 |
| COMM-005 | 系统必须支持用户订单查询 | P1 |
| COMM-006 | 系统必须支持计划 CRUD（Monthly/Yearly，独占标记） | P1 |
| COMM-007 | 系统必须支持定价 CRUD（关联应用和计划列表） | P1 |
| COMM-008 | 系统必须支持订阅 CRUD；状态机唯一口径见 `contracts/registries/state-machines.yaml` 中订阅状态定义 | P1 |
| COMM-009 | 订阅必须包含开始/结束时间 | P1 |
| COMM-010 | 系统必须支持支付 CRUD + 异步通知 | P1 |
| COMM-011 | 系统必须支持交易 CRUD + 退款 | P1 |
| COMM-012 | 交易类型与状态唯一口径见 `contracts/registries/state-machines.yaml` 中交易状态定义 | P1 |
| COMM-013 | 交易状态唯一口径见 `contracts/registries/state-machines.yaml` 中交易状态定义 | P1 |

## 8. 用量采集、聚合与配额（METER，5 条）

**核查入口**：[契约事实] `contracts/schema/90_metering.yaml`、`contracts/schema/75_ai_gateway.yaml`；[代码事实] `internal/app/aigateway/`、`internal/app/subscriptions/`。

**旅程与异常规则**：计量以已确认业务事实为源，失败、取消或未执行的调用不得计费；事件带租户、主体、时段、业务类型和去重键。重复投递、乱序、迟到事件、聚合重跑和流中断不得重复计量。配额超限、宽限和降级策略必须显式配置并可审计，跨区域只允许不可逆的去标识聚合。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| METER-001 | 系统必须按租户/时段采集并聚合用量事件（MAU、认证次数、令牌签发数等 ≥3 项） | P1 |
| METER-002 | 计量口径以实际业务事实为准，失败执行不产生计量事件（ADR-029） | P1 |
| METER-003 | 计量事件必须去重，去重口径显式声明，事件不丢不重（Outbox/幂等同栈） | P1 |
| METER-004 | 系统必须按套餐/计划执行配额校验，超限按显式声明策略处置（AC-METER-002） | P1 |
| METER-005 | 计量事件跨区域汇聚必须去标识且不可逆（[data.md](data.md) 的区域规则） | P1 |

## 9. Webhook、统计、目录同步、网关与审计查询（INFRA，22 条）

**核查入口**：`internal/app/entries/`、`internal/app/ldapsync/`、`internal/app/syncers/`、`internal/app/mcpservers/`；[代码事实] `cmd/outbox-worker/`；[契约事实] `contracts/registries/outbox.yaml`、`contracts/schema/82_support.yaml`。

**旅程与异常规则**：Webhook 校验目标、事件签名、超时、重试上限和重放权限，最终失败进入 dead 并可告警/人工处置。统计须标明时间范围、租户、时区和是否全量，当前页合计不得冒充服务端汇总。LDAP/数据库同步须使用锁、游标/稳定标识和断点重试；审计与验证记录查询强制租户、权限、分页和脱敏。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| INFRA-001 | 系统必须支持 Webhook CRUD（URL、事件订阅、密钥签名） | P0 |
| INFRA-002 | 系统必须支持 Webhook 投递工作器（后台 goroutine） | P1 |
| INFRA-003 | 系统必须支持 HMAC-SHA256 签名验证 | P1 |
| INFRA-004 | 系统必须支持指数退避重试（重试上限与退避参数以 `contracts/registries/outbox.yaml` 为唯一源） | P1 |
| INFRA-005 | 系统必须支持 Webhook Event 生命周期追踪 | P1 |
| INFRA-006 | 系统必须支持 Webhook Event 重放 | P1 |
| INFRA-021 | 系统必须支持 Webhook ContentType 和 CustomBody 自定义请求体 | P2 |
| INFRA-022 | 领域事件扇出（DomainEventOutboxHandler）必须通过创建 WebhookEvent 记录统一由 Outbox Worker 投递（ADR-008 outbox 单轨） | P1 |
| INFRA-007 | 系统必须支持 Dashboard 统计（专用 SQL COUNT） | P1 |
| INFRA-008 | 系统必须支持 Provider 分布统计（SQL GROUP BY） | P2 |
| INFRA-009 | 系统必须支持 MFA 覆盖率统计（SQL FILTER） | P2 |
| INFRA-010 | 系统必须支持登录热力图统计（按小时聚合） | P2 |
| INFRA-011 | 系统必须支持数据库同步器 CRUD + 运行 + 测试连接 | P1 |
| INFRA-012 | 系统必须支持 LDAP 配置 CRUD + 内置 LDAP 服务器 | P1 |
| INFRA-013 | 系统必须支持 LDAP 用户预览（含本地存在状态） | P1 |
| INFRA-014 | 系统必须支持 LDAP 同步（UUID-based + 选择性 + 自动调度） | P1 |
| INFRA-015 | 系统必须支持 Gateway Server/Site CRUD | P2 |
| INFRA-016 | 系统必须支持 Agent CRUD | P2 |
| INFRA-017 | 系统必须支持 MCP Server CRUD | P2 |
| INFRA-018 | 系统必须支持 Form CRUD | P2 |
| INFRA-019 | 系统必须支持审计记录查询与搜索 | P0 |
| INFRA-020 | 系统必须支持验证记录查询 | P1 |

## 10. 网络、限流、CSRF、RADIUS、密钥与通知配置（SEC，12 条）

**核查入口**：`internal/platform/middleware/`、`internal/app/verifications/`、`internal/app/radius/`、`internal/bootstrap/chi.go`；[契约事实] `contracts/registries/limits.yaml`、`contracts/registries/env.yaml`。

**旅程与异常规则**：IP 规则、限流和验证码发送限制须在对应请求路径实际生效，分布式计数不可用时的降级按安全策略处理。密钥、Provider secret 和通知凭据不明文回显；轮换、过期和缺失能力必须可观测。RADIUS 条目仅覆盖声明的可选服务，当前主进程自启动注入恒 false 认证回调的路径不得被描述为完整认证可用，除非后续实现与真实 UDP 测试改变该事实。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| SEC-001 | 系统必须支持 IP 黑白名单（Allow 优先于 Block） | P0 |
| SEC-002 | 系统必须支持 CIDR 匹配、精确匹配、范围匹配 | P0 |
| SEC-003 | 系统必须支持分层速率限制；限流计数必须分布式一致（Redis/Lua，ADR-010）；限流参数唯一口径见 `contracts/registries/limits.yaml` | P0 |
| SEC-004 | 系统必须支持 CSRF 双提交 Cookie 防护 | P0 |
| SEC-005 | 系统必须支持 WAF/Rule Engine（IP/UA/Rate/WAF 规则类型） | P1 |
| SEC-006 | 系统必须支持 RADIUS 服务器（可选，:1812） | P2 |
| SEC-007 | 系统必须支持 RADIUS 计费配置 | P2 |
| SEC-008 | 系统必须支持 Key 管理（OAuth/API/Encryption/Signing 类型，加密存储，过期时间） | P1 |
| SEC-009 | 系统必须支持 Captcha Provider 配置管理 | P1 |
| SEC-010 | 系统必须支持 Notification Provider 配置管理 | P1 |
| SEC-011 | 系统必须支持 Face ID Provider 配置管理 | P1 |
| SEC-012 | 系统必须对验证码/OTP 发送侧实施频率限制：按手机号/邮箱、来源 IP、租户三维度；计数采用分布式实现（Redis/Lua），与 SEC-003 共用 ADR-010 设施 | P0 |

## 11. 管理控制台、认证组件与交互一致性（FE，17 条）

**核查入口**：[代码事实] `web/src/app/router/router.tsx`、`web/src/pages/`、`web/src/shared/api/http.ts`、`web/src/shared/i18n/`；本批未复跑前端门禁，历史静态计数不作为本次结果。

**旅程与异常规则**：路由懒加载、菜单和按钮权限只是前端体验控制，不能替代 API 授权。401、并发刷新、强制改密、409/412、428、429 和网络错误须有一致反馈；切换租户、筛选、分页和语言后清除或刷新不匹配数据。14 个语言目录不代表全部人工翻译，未翻译内容按当前 i18n 回退规则标识；写操作必须可提交、可反馈、可刷新。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| FE-001 | 系统必须提供管理页面覆盖所有后端域 | P0 |
| FE-002 | 系统必须支持暗色模式（light/dark/system） | P1 |
| FE-003 | 系统必须支持 i18n（14 种语言，含独立 auth 命名空间） | P1 |
| FE-004 | 系统必须支持前端权限控制（usePermissions + PermissionGuard） | P0 |
| FE-005 | 系统必须支持会话空闲（idle）超时提醒（默认 30 分钟，组织可覆盖） | P1 |
| FE-006 | 系统必须支持 401 全局拦截 + 并发去重 | P0 |
| FE-007 | 系统必须支持主题编辑器 | P2 |
| FE-008 | 系统必须支持个人中心页面 | P1 |
| FE-009 | 系统必须支持系统信息页面 | P2 |
| FE-010 | 系统必须支持所有登录方式的前端组件 | P0 |
| FE-011 | 系统必须支持文件上传功能（头像、资源） | P1 |
| FE-012 | 系统必须支持可折叠侧边栏导航 | P1 |
| FE-013 | 系统必须支持统一的全局样式规范 | P2 |
| FE-014 | 系统必须提供 CAS 单点登出控制台入口 | P1 |
| FE-015 | 系统必须提供会话 transcript 查看器（服务端脱敏） | P2 |
| FE-016 | 系统必须提供独立支付二维码页 | P1 |
| FE-017 | 系统必须支持密码重置接受应用上下文（品牌与展示策略） | P1 |

> FE-001 的“覆盖所有后端域”以全部已发布后端业务域的可操作页面为验收范围；实验性适配器、未开放配置或内部运维端点是否豁免，须由产品负责人逐项书面裁决，不能仅以导航白名单或技术实现困难自行缩减。

## 12. 关系型对象授权（REBAC，9 条）

**核查入口**：`internal/app/rebac/`；[契约事实] `contracts/schema/30_authz.yaml`、`contracts/registries/` 中授权相关声明。

**旅程与异常规则**：元组和命名空间变更校验租户、主体、对象与关系；展开限制深度、检测环并拒绝非法输入。决策按 Casbin 后叠加 ReBAC 的顺序，deny 覆盖 allow，引擎/namespace 故障 fail-close。Zookie、Watch、ListObjects 和通配符等能力必须分别验证，不能由当前内存 BFS 求值推断完整 OpenFGA 兼容或大规模性能。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| REBAC-001 | 系统必须支持关系元组 `(user, relation, object)` 的对象级授权（ADR-024） | P1 |
| REBAC-002 | 系统必须提供 OpenFGA 兼容 API：check / write / expand / batch check / list-objects | P1 |
| REBAC-003 | 系统必须支持对象树继承，展开深度受控并进行环检测 | P1 |
| REBAC-004 | 组嵌套复用既有 `groups` 表作为主体来源，元组侧只存 `subject_relation` | P1 |
| REBAC-005 | 系统必须提供 Zookie 一致性令牌，保证写后读快照一致 | P1 |
| REBAC-006 | 系统必须提供 Why 溯源，解释授权路径与命中关系 | P1 |
| REBAC-007 | 系统必须支持 Watch 实时元组变更订阅（进程内事件流，不新增中间件） | P1 |
| REBAC-008 | 决策顺序固定：Casbin 先行 → ReBAC 叠加，ReBAC deny 覆盖 allow，不可用时 fail-close | P1 |
| REBAC-010 | 授权模型（命名空间与关系定义）必须 JSON 化、版本化，变更走迁移门禁 | P1 |

## 13. 访问评审、审批、JIT、SoD 与 PAM（IGA，8 条）

**核查入口**：`internal/app/iga/`、`internal/app/jml/`；[契约事实] `contracts/schema/80_governance.yaml`、`contracts/registries/state-machines.yaml`。

**旅程与异常规则**：申请、审批、授权、使用、撤销和到期形成可追踪生命周期；SoD 在申请、角色变更及 SCIM/同步器写入时执行。多级审批须防止自审、越权审批和重复决定，回收任务幂等、分批、可重试并报告部分失败。PAM 凭据柜、会话隔离/录制和 Impersonate 分别验收，不得相互替代。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| IGA-001 | 系统必须支持访问评审 Campaign：scope 模板、评审人、due_at、逾期处置与审计联动 | P1 |
| IGA-002 | 系统必须支持访问请求多级审批矩阵，复用平台既有审批/通知设施 | P1 |
| IGA-003 | 系统必须支持 JIT/JEA 时间窗授权，令牌/会话可区分常态与临时权限 | P1 |
| IGA-004 | 系统必须提供到期自动回收 Worker：幂等、分批、失败重试并告警 | P1 |
| IGA-005 | 系统必须支持 SoD 互斥校验：申请时与角色变更时双时机，覆盖 SCIM/同步器写入路径 | P1 |
| IGA-007 | 系统必须提供审计员只读视角与可独立验证的证据包导出 | P1 |
| IGA-008 | 系统必须支持特权凭据保险柜与审批式提权（PAM），与 Impersonate 分域 | P1 |
| IGA-010 | 系统必须支持特权会话隔离与录制，提权限时且到期自动回收 | P1 |

## 14. 风险决策、会话控制、SSF 与审计链（RISK，10 条）

**核查入口**：`internal/app/auth/risk_signals.go`、`internal/app/sessions/`、`internal/app/records/`；[代码事实] `cmd/audit-verify/`、`internal/platform/auditoutbox/`。

**旅程与异常规则**：风险等级到放行、step-up、加固或拒绝的映射须可配置、可解释并保留版本；信号不可用时不得默认放行高风险操作。会话吊销须覆盖适用的 access token、refresh family 和跨副本传播。审计追加写并维护前序哈希、序号和链锚；篡改、断链、锚定失败和导出校验失败必须可发现，WORM 与独立验证按归档环境验收。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| RISK-001 | 系统必须采集设备指纹、IP 信誉、地理速度与撞库信号，并生成可解释的风险决策 | P1 |
| RISK-005 | 系统必须按 low/medium/high/critical 四级映射放行/step-up/MFA 加固/拒绝并通知 | P1 |
| RISK-006 | 风险规则必须版本化、可灰度、可回滚，规则变更全程审计 | P1 |
| RISK-007 | 系统必须支持会话并发策略，并在超限时按声明策略处置 | P1 |
| RISK-008 | 系统必须支持管理员强制下线并即时吊销会话与 refresh family | P1 |
| RISK-009 | 系统必须支持会话内持续访问评估，结果可降级或吊销会话 | P1 |
| RISK-010 | 系统必须支持 CAEP/SSF 事件下推（RFC 8935/8936）至已注册接收方 | P1 |
| RISK-012 | 系统必须提供吊销传播时延指标并纳入 SLO 监控 | P1 |
| RISK-013 | 审计记录必须构建哈希链（prev_hash/entry_hash/chain_seq），可发现单点篡改（ADR-031） | P0 |
| RISK-014 | 系统必须支持链锚定与 WORM 归档，证据包可独立验证（ADR-031） | P0 |

## 15. 组织树、委派、企业域名与托管登录域（B2B，6 条）

**核查入口**：`internal/app/b2b/`、`internal/app/organizations/`；[契约事实] `contracts/schema/10_tenant.yaml`。

**旅程与异常规则**：组织树限制深度并拒绝环、孤儿和非法父节点；委派权限按子树 scope 且不突破租户隔离。域名认领使用一次性、可过期的 TXT 值，全局唯一并周期续验；未验证域名不得用于自动路由。发现接口须限流且不泄露组织存在性，Vanity 主机头和证书绑定须防止域名混淆。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| B2B-001 | 系统必须支持多级组织树：`organizations.parent_id` 自引用、深度受控、环与孤儿节点被拒 | P1 |
| B2B-002 | 系统必须支持策略继承三模式：子组织继承/覆盖/锁定，父级锁定项不可修改 | P1 |
| B2B-003 | 系统必须支持委派管理员：权限按子树作用域过滤，授予/收回审计，跨子树越权被拒 | P1 |
| B2B-004 | 系统必须支持企业域名认领：一次性 TXT 值、DNS 校验状态机、全局唯一归属与续验 | P1 |
| B2B-005 | 系统必须支持邮箱域 SSO 发现：已验证域自动路由企业 IdP，响应不泄露组织存在性并限流 | P1 |
| B2B-006 | 系统必须支持 Vanity 托管登录域名：先认领、ACME 证书自动化、主机头校验防混淆 | P1 |

## 16. 服务账号、身份池、联邦信任与短期凭据（WLI，6 条）

**核查入口**：`internal/app/workload/`、`internal/app/auth/rfc8693_federation.go`；[契约事实] `contracts/schema/85_workload.yaml`。

**旅程与异常规则**：服务账号是非人主体，不写入普通用户目录；属主、角色、scope、密钥状态和审计可区分。联邦验证 issuer、JWKS、audience、subject 白名单、签名、时效和状态，配置变更须双审。令牌换发只能收敛 scope 并保留 actor/act 链；删除、禁用、轮换和吊销联动须实测，SPIFFE 命名映射不等于已完成 SVID 标准认证。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| WLI-001 | 系统必须将 Service Account 作为非人主体一等公民：独立生命周期、属主、可绑定角色与组、审计可区分 | P1 |
| WLI-002 | 系统必须支持 OIDC 联邦信任：issuer/JWKS/aud 与 subject 白名单校验，配置变更双审 | P1 |
| WLI-003 | 系统必须支持短期凭据：联邦换发令牌默认 ≤ 1 小时，静态 key 仅审批保留并强制轮换 | P1 |
| WLI-004 | 系统必须支持身份池：外部联邦身份映射到平台角色/权限集并作为授权出口 | P1 |
| WLI-005 | 系统必须支持 Token Exchange（RFC 8693）作为联邦换发通道，subject 类型白名单与 actor/act 链 | P1 |
| WLI-006 | 系统必须采用可映射 `spiffe://` 的命名构造并文档化映射规则（SVID 验证为契约预留） | P1 |

## 17. Identity Actions 与扩展执行（EXT，4 条）

**核查入口**：`internal/app/actions/`；[代码事实] `internal/app/auth/actions_hooks.go`。

**旅程与异常规则**：触发器、版本、输入输出和失败策略须显式配置；安全类触发点默认 fail-close，非安全类 fail-open 也必须审计和告警。Action 在沙箱中执行并受 CPU、内存、时长和出站白名单限制，密钥只在运行时注入；超时、越界网络、资源耗尽和重复执行不得影响主链路事务一致性。

| 需求编号 | 可验证需求 | 优先级 |
|---|---|---|
| EXT-001 | 系统必须提供五类同步触发点（pre-login/pre-token/post-registration/consent/MFA），可返回 continue/deny/modify | P1 |
| EXT-002 | 系统必须对 Action 实施资源限额（CPU/内存/执行时长），超限按触发点失败策略处置 | P1 |
| EXT-003 | Action 出站调用必须经代理白名单，密钥运行时注入，越界阻断并审计（ADR-029） | P1 |
| EXT-004 | 安全类触发点默认 fail-close；非安全类可 fail-open，但失败必须留审计与告警 | P1 |

## 18. 跨域扩展能力的需求边界

AI 网关已有 Provider、模型、别名、路由、API Key、配额、价格、用量和健康检查的代码入口，见 [代码事实] `internal/app/aigateway/`、`internal/transport/http/api/v1/aigateway/routes.go`；Agent 与 MCP 分别对应 INFRA-016/017。当前 280 个稳定编号中没有独立的 AI 管理/数据面 REQ，因此不得借 METER 或 INFRA 编号 silently 扩大其原有定义。若将 AI 网关纳入正式发布，产品负责人须新增独立编号，覆盖密钥脱敏、模型路由、流式响应、超时/重试、配额、用量去重和上游错误；在新增前，AI 旅程只作为风险分析与验证场景，不宣称已有完整需求覆盖，也不得借用既有编号默认扩义。

## 19. 角色与数据访问基线

平台管理员、租户管理员、应用管理员、普通用户、审计员、运维、审批人和服务账号的权限由实际角色、scope 与策略共同决定。角色名称不是越权依据：租户管理员不能跨租户，应用管理员不能访问本应用之外的全部租户资源，审计员默认只读，运维的跨租户能力受 critical scope ticket 约束，普通用户只能管理本人被允许的会话、MFA、资料、订单或授权。模拟登录、JIT、PAM 和跨租户 emergency access 均须单独授权、限时并审计；权限矩阵的实际投影以 `contracts/registries/`、路由权限声明和运行期策略为准。
