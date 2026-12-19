# SAML/CAS 协议规格

> 设计锚点：[DESIGN:auth/saml]

> 设计规范「SAML/CAS 协议规格」；写作约束见 [docs/README.md](../../README.md)。

---

## 双角色端点总览

系统同时承担 **IdP 角色**（对企业 SP 签发断言）与 **SP 角色**（联邦外部 IdP 登录）。

| 角色 | 端点 |
|------|------|
| IdP | `GET /api/v1/saml/sso/{applicationId}`（HTTP-Redirect）、`POST`（HTTP-POST） |
| IdP（旧路由） | `GET /api/v1/auth/saml/metadata/{organizationSlug}/{applicationId}` |
| IdP（新路由） | `GET /api/v1/saml/metadata/{applicationId}` |
| IdP | `GET /api/v1/saml/slo/{applicationId}`、`GET\|POST /api/v1/saml/slo` |
| IdP | `GET /api/v1/auth/saml/redirect/{organizationSlug}/{applicationSlug}`（接收外部 SP 的 AuthnRequest） |
| IdP | `POST /api/v1/auth/saml/acs`（已登录后生成 SAML Response，供前端回投外部 SP） |
| SP | `POST /api/v1/auth/saml/acs/{organizationSlug}/{providerId}`（外部 IdP 浏览器表单回调） |

> **信任边界**：IdP 接收 AuthnRequest 的 redirect/SSO 路径必须执行下述七项请求安全校验；`ParseSamlRequest` 只负责解码与 XML 解析，其成功返回不得解释为请求已获信任。SP 消费外部 IdP 断言必须独立验签、绑定被签名元素并执行重放与有效期校验，两条路径不得相互归并能力。

## CAS 票据类型

| 票据类型 | 前缀 | TTL | 备注 |
|----------|------|-----|------|
| Ticket Granting Ticket | `TGT-` | = 用户 SSO 会话 TTL | CAS 服务端登录态票据 |
| Service Ticket | `ST-` | **5 分钟** | 单次使用，访问特定服务 |
| Proxy-Granting Ticket | `PGT-` | **30 分钟** | 授权代理访问的凭证 |
| Proxy-Granting Ticket IOU | `PGTIOU-` | 一次性，回调完成即失效 | serviceValidate 返回 PGTIOU，IdP 经 pgtUrl 回调投递 PGT |
| Proxy Ticket | `PT-` | **5 分钟** | 单次使用，代理访问目标服务 |

## CAS Proxy Ticket 流程（PGT → PT）

用户 → SP1（首次 ST 验证，serviceValidate 返回 PGTIOU）→ IdP 回调 pgtUrl 投递 PGT → SP1 用 PGT 兑换 PT → 代理访问 SP2（proxyValidate 回显代理链）→ SP2 代理访问 SP3。代理链深度必须限制为最多 5 层；实现与验证锚点为 `internal/app/auth/cas.go` 及 CAS 契约测试（复现：`grep -n -i 'depth' internal/app/auth/cas.go`）。该建设边界登记于 `OPEN-API-82`，不得将票据校验逻辑存在解释为深度限制已经生效。

## SAML SLO 流程

### SP-Initiated SLO

SP1 发起注销 → 用户浏览器跳转 IdP SLO 端点（携带 SAMLRequest）→ IdP Back-Channel 异步通知其他所有已登录 SP（SOAP POST LogoutRequest）→ IdP 清理会话与令牌 → 302 回跳发起 SP 的 SLO 回调

### IdP-Initiated SLO

IdP 侧触发 → Back-Channel 通知所有已登录 SP → 清理 IdP 侧会话 → 返回注销完成

**SLO 安全约束**：

| 设计项 | 说明 |
|--------|------|
| 签名要求 | 所有 LogoutRequest/LogoutResponse 必须签名（RSA-SHA256 或 ECDSA-SHA256，禁用 SHA1） |
| 重放防护 | LogoutRequest ID 缓存 5 分钟 |
| 超时处理 | Back-Channel 请求超时 10s，超时后继续通知其他 SP |
| 部分失败 | 不阻塞全局注销流程，记录审计日志 |
| Session 索引 | LogoutRequest 中携带 SessionIndex，精确匹配会话 |
| Front-Channel 回退 | SP 不支持 Back-Channel 时通过 iframe/重定向执行 |

## AuthnRequest 解析与校验（IdP 角色）

### 解析契约

`internal/app/auth/saml_idp.go` 的 `ParseSamlRequest` 必须只执行解码与 XML 解析：

1. 接受标准或 URL-safe Base64；支持明文 XML 与 HTTP-Redirect raw deflate。
2. 对解码/解压结果施加 512 KiB 上限。
3. `xml.Unmarshal` 到 AuthnRequest 结构，返回 `ID`、`IssueInstant`、`Version`、`Issuer`、`ACSURL`、`Destination`，并提取 NameIDPolicy 供七项校验使用。

解析函数不得承担 Issuer 归属、Destination、ACS 白名单、IssueInstant、ID 重放、NameIDPolicy 或请求签名裁决。`GET /api/v1/auth/saml/redirect/{organizationSlug}/{applicationSlug}` 与 `GET\|POST /api/v1/saml/sso/{applicationId}` 必须在解析后、登录或签发前执行完整七项校验；`RelayState` 在 IdP redirect 路径原样回传。

`GenerateSAMLResponse` 是另一道边界：它要求解析出的请求 ID 非空，并在签发时按应用注册的 redirect URI 精确校验 ACS。请求阶段与签发阶段的 ACS 校验必须同时存在，签发阶段校验不得替代请求阶段校验。

### 七项请求安全校验

| # | 校验 | 强制规则 | 验证锚点 |
|---|------|----------|----------|
| 1 | Issuer ↔ 应用 entityID | 精确等于该 application 的注册 entityID | `ValidateSPAuthnRequest` 与 IdP redirect/SSO 契约测试 |
| 2 | ACS 精确匹配 | AssertionConsumerServiceURL 必须命中该应用注册 ACS 白名单 | 请求阶段与 `GenerateSAMLResponse` 双侧测试 |
| 3 | Destination | 等于本 IdP 实际 SSO 端点绝对 URL | `ValidateSPAuthnRequest` 与端点路由测试 |
| 4 | IssueInstant 窗口 | 请求 MaxAge 5min，未来时间仅容忍 ClockSkew 5min | 过去/未来/越界请求测试 |
| 5 | ID 重放 | AuthnRequest ID 入共享重放缓存，一次性消费；存储不可用 fail-closed | ReplayStore 并发消费测试 |
| 6 | NameIDPolicy | Format 必须在应用宣告集合内；缺失或越界均拒绝 | AuthnRequest 解析与策略校验测试 |
| 7 | 签名（可选强制） | 应用级开关升级为 true 时必须校验 HTTP-Redirect 请求签名；未启用时按应用策略裁决 | 签名元素绑定、错误签名与开关矩阵测试 |

`internal/infra/saml/validate.go` 的通用 `ValidateSPAuthnRequest` 覆盖 Version、ID 约定、Issuer、Destination、ACS、ProtocolBinding 与 IssueInstant，默认请求 MaxAge 为 5min、ClockSkew 为 5min。IdP redirect/SSO 必须调用该校验器，并额外接入共享 ID 重放、NameIDPolicy 与应用级签名策略。验收命令为 `go test ./internal/infra/saml ./internal/app/auth -run 'SAML|AuthnRequest'`；通用校验器测试不得替代 IdP 端点接入测试。

## Response/Assertion 生成规格

| # | 项 | 强制规格 |
|---|---|--------|
| 1 | 统一签名 | Response + Assertion 双重签名（RSA-SHA256 起步、ECDSA-SHA256 可选，禁 SHA1） |
| 2 | EncryptedAssertion | 应用级开关：SP 注册证书存在时以 AES-128-CBC + RSA-OAEP 封装 |
| 3 | Audience/entityID | 收敛为持久 URI（`{issuer-base}/saml/{applicationId}`），弃用 slug |
| 4 | AuthnContextClassRef | 按 amr 映射：密码 → PasswordProtectedTransport；MFA → MobileTwoFactor；passkey → FIDO |
| 5 | SessionIndex | 绑定 IdP 会话标识（与 WebAuthn `sid` 同源），SLO 才能精确匹配会话 |
| 6 | NameID persistent | 按 (user, sp) 对生成不可关联稳定 ID 并持久化映射表 |

`AuthnContextClassRef=FIDO` 只是协议分类，不表示已核验 FIDO2 硬件因子；WebAuthn/Passkey 的强度边界见《design/auth/webauthn.md》。

## SP 侧断言校验清单

`HandleSPInitiatedACS` 与外部 IdP provider 的 `ValidateSAMLResponse` 都必须执行以下校验；实现锚点为 `internal/app/auth/saml_sp.go` 与 `internal/infra/saml/validate.go`。验证必须覆盖两个消费入口，不得以其中一个入口通过替代另一个入口的契约测试。

| # | 强制校验项 | 验收规则 |
|---|-----------|---------|
| 1 | Response 与嵌套 Assertion 的签名覆盖，至少覆盖 Assertion | 必须拒绝未签名 Assertion、签名 Reference 不匹配与被签名元素替换；消费侧接受 Response 签名覆盖嵌套 Assertion 或 Assertion 自身签名，但必须证明实际被验签元素就是后续取值元素；签发侧按 §Response/Assertion 生成规格执行双层签名 |
| 2 | Reference URI 指向校验 | 签名 Reference URI 必须解析到 Response ID 或 Assertion ID，且使用验签上下文返回的被签名元素；不得从同 XML 另取未签名节点 |
| 3 | InResponseTo = 本端 AuthnRequest ID | 从签名 RelayState 或 provider 请求上下文绑定并精确校验；SP 发起的 ACS 不得缺失该绑定 |
| 4 | Audience 含本端 entityID；Recipient = 本端 ACS 绝对 URL | Response 已签名时同时校验 Destination；Assertion-only 签名不得把 Response 属性当作信任绑定 |
| 5 | NotBefore/NotOnOrAfter 窗口判定 | 按 `Conditions` 与 `SubjectConfirmationData` 分别检查所有有效期边界；ClockSkew、MaxAge 与实际有效期不得混用 |
| 6 | `(issuer, assertionID)` 入共享存储，重复即拒绝 | **每个 SP 消费路径**都必须在信任断言前一次性消费 assertion ID；`HandleSPInitiatedACS` 与 `ValidateSAMLResponse` 均须有并发重放测试。Redis 会话缓存存在时使用 Redis `SET NX`（`internal/bootstrap/wire_saml_replay.go`），否则回退进程内 `saml.MemoryReplayStore`（`internal/infra/saml/replay.go`）；进程内存储仅对单副本正确，多副本必须配置 Redis。ReplayStore 为 nil 时 fail-closed |
| 7 | SubjectConfirmationData NotOnOrAfter/InResponseTo 同步校验 | 必须从被签名 Assertion 解析 `SubjectConfirmationData`，校验 `NotOnOrAfter` 且 InResponseTo 与请求绑定一致；过期或缺失必须拒绝，不得只依赖 Conditions 时间窗 |

重放命中、断言 ID 缺失、SubjectConfirmationData 缺失/过期与重放存储不可用都必须拒绝并留审计；审计载荷不得回显断言原文。复现：`go test ./internal/infra/saml ./internal/app/auth -run 'SAML|ACS|Assertion|Replay'`。

## 时间语义：ClockSkew、MaxAge 与有效期

ClockSkew 只容忍双方时钟偏差，不延长业务有效期；MaxAge 限制 `IssueInstant` 的新鲜度；`NotBefore` / `NotOnOrAfter` 则声明断言实际有效区间。IdP 生成断言的 5 分钟 `NotOnOrAfter` 是**有效期**，不是 ClockSkew。

| 角色与对象 | ClockSkew | MaxAge / 有效期 | 强制语义 |
|-----------|-----------|----------------|----------|
| IdP 接收 AuthnRequest（redirect/SSO） | 5min | 请求 MaxAge 5min | 过去请求允许到 `MaxAge + ClockSkew`（10min）；未来请求只允许 5min |
| 通用 AuthnRequest 校验器 | 5min | 5min | 与 IdP 端点共用同一窗口常量与边界测试 |
| SP `HandleSPInitiatedACS` 消费断言 | 5min | `MaxAssertionAge=15min` | `IssueInstant` 最旧可到 20min；`NotBefore` / `NotOnOrAfter` 分别容忍 ±5min，并检查 SubjectConfirmationData |
| SP 外部 IdP provider 消费 Response/Assertion | 5min | `MaxAge=15min` | 同样按 `MaxAge + ClockSkew` 检查 `IssueInstant`，并独立检查所有已解析的有效期边界 |
| IdP 生成 Response/Assertion | 不适用 | `NotOnOrAfter = now + 5min` | 这是签发时固定的断言有效期，不是可配 skew |
| SLO LogoutRequest | ±60s | 未规定 | 实现锚点 `internal/app/auth/saml_slo.go`；该容忍值不得套用到上述请求/断言 |

`ValidateSAMLAssertion` 的 24h 通用兜底仅适用于未显式传策略的通用调用，不得用于登录消费。SP 两个入口都必须显式传 15min，并以时间边界测试证明 24h 不会进入登录路径。JWT/OIDC 的 `nbf` / `exp` 容忍策略属于 OAuth2/OIDC 协议域，不在本 SAML 时间表内。

## RelayState 规范

- **服务端信封上限 4096 字节**（`infra/saml.RelayStateSigner` 超长拒绝）；IdP 兼容建议控制在 **80 字节**以内，Okta/ADFS 等外部 IdP 对 RelayState 长度的实际限制未验证。
- SP 发起的外部 IdP 登录使用服务端生成的签名 RelayState：payload 携带本端 AuthnRequest ID、SP entityID、ACS URL 与一次性 nonce，信封绑定 `organizationSlug` / `applicationSlug`，TTL 10 分钟；ACS 消费时校验签名、TTL、组织/应用绑定与请求字段，并把 nonce 放入共享 ReplayStore 一次性消费（`internal/app/auth/saml_sp.go` 的 `encodeSPRelayState` / `decodeSPRelayState`）。
- 外部 IdP provider 发起的登录使用另一条 SP 状态信封：payload 携带 `organizationSlug` / `providerId` / 一次性 nonce，信封绑定 `organizationSlug` / `providerId`，TTL 10 分钟；ACS 消费时校验签名、TTL、org/provider 绑定并一次性消费 nonce（`internal/app/auth/saml_sp_acs.go` 的 `signSAMLSPState` / `consumeSAMLSPState`）。两种信封的绑定维度不得混用。
- 禁止把业务回跳 URL 直接放 RelayState（走服务端映射）
- **签名只在后端**：SP 发起时由 `infra/saml.RelayStateSigner` 签发
  `v1.<issuedAtUnix>.<hexHMAC>.<originalRelayState>`；签名绑定的组织/应用或组织/provider 维度必须与 payload 和消费路径一致，TTL 10 分钟（时钟回拨容忍 60 秒）；SP 消费时（ACS）校验签名、TTL 与绑定关系。
- **前端不持有密钥**：浏览器只透传 RelayState，不得注入任何 `VITE_` 签名密钥；
  本地剥离信封仅用于展示与请求构造，不构成安全校验。
- **IdP 角色原样回传**：`GET /api/v1/auth/saml/redirect/{org}/{app}` 与登录签发路径
  必须把外部 SP 的 RelayState 原字节返回（SAML 2.0 §3.4），不得重签或改写。

## 元数据发布

### 元数据路由与兼容契约

| 路由 | 用途 | 应用定位 |
|------|------|---------|
| `GET /api/v1/auth/saml/metadata/{organizationSlug}/{applicationId}` | 旧路由，发布 IdP metadata | 组织 slug + applicationId |
| `GET /api/v1/saml/metadata/{applicationId}` | 新路由，同样发布 IdP metadata | 仅 applicationId |

两个路由都必须调用 IdP metadata 生成路径并输出 `IDPSSODescriptor`。新路由的 OperationID 摘要虽称其为 SP metadata，输出不得是 SP metadata；不得据名称向外部 IdP 发布本端 SP 描述。兼容期内两路由必须保持同一 metadata 语义，路由职责与弃用顺序以路由声明和迁移记录为准。

### 元数据生成契约

- Location 使用配置的 `IssuerURL` 生成绝对 SSO URL；issuer 基址为空时 fail-closed。
- entityID 在迁移窗口内兼容应用 `Slug` 与持久 URI；`validUntil` 为生成时间 + 365 天。
- 有可用应用签名证书时发布 `KeyDescriptor use=signing` 与 X509 证书；`WantAuthnRequestsSigned` 必须与应用级请求签名策略一致。
- 发布 HTTP-Redirect / HTTP-POST 两种 `SingleSignOnService`。

### 元数据演进约束

- entityID/Audience 收敛为持久 URI（`{issuer-base}/saml/{applicationId}`），弃用 slug；迁移时必须保持旧 entityID 的验证/解析兼容窗口。
- 应用启用加密时增加 `use=encryption` KeyDescriptor 与加密材料发布策略。
- 发布 `SingleLogoutService`（Redirect+POST）指向实际 SLO 端点，并以 metadata 契约测试证明节点存在。
- 新旧路由的职责、弃用顺序与兼容策略必须显式登记；不得以注释或 OperationID 代替路由和输出契约。

## SLO 投递与统一后通道设施

Back-Channel LogoutRequest 投递复用 **《design/infrastructure/outbox.md》** 统一 Outbox → Worker → 重试 → 死信设施（与 OIDC Back-Channel Logout、SCIM 出站、Webhook 同栈），SOAP 载荷为投递编码的一种。


## 失败与拒绝审计

| 场景 | 事件 | 处置 |
|------|------|------|
| 断言签名/摘要校验失败 | `protocol.saml.assertion_rejected` | 拒绝并写 `records`；不向 RP 泄露具体校验项 |
| AuthnRequest/Assertion ID 重放 | `protocol.saml.assertion_rejected` | 拒绝并审计；共享重放缓存命中同样留痕 |
| 断言被正常消费 | `protocol.saml.assertion_consumed` | 记录 IdP、应用、NameID 类型与结果 |
| IdP 签发拒绝（ACS 不在应用注册白名单） | `protocol.saml.response_rejected` | 拒绝签发并写 `records`（reason=acs_url_not_registered；best-effort 写入，失败仅告警不阻断拒绝） |

失败路径与成功路径使用同一 `records` 写入点（同事务 + 哈希链），不得只写结构化日志。

## 协议域声明

完整 OAuth2/OIDC 协议扩展见《design/protocol/oauth2.md》。
