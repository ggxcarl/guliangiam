---
doc_id: GL-IAM-REQ-005
title: 验收条件
version: 1.0.0
status: draft
owner: 测试负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-REQ-001
downstream: []
related:
- docs/requirements/functional.md
classification: internal
---

# 验收条件

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 测试负责人 | 逐号重建既有 AC，压缩重复叙述并标注需求映射与验证入口 | 待评审 |

## 验收使用方式

本文是目标态验收规格，不是测试报告；**验收规格不等于执行通过**。所有条目在取得对应版本、环境和执行记录前均为“待验证”，不得把代码存在、历史测试名称或本次文档核对写成运行通过。

- **Given / When / Then**：Given 描述隔离数据、身份、租户、配置和依赖前置；When 描述正常、拒绝、重放、并发或故障动作；Then 描述可观察的响应、数据库状态、副作用、审计与事件。测试报告还应记录精确版本、隔离库、数据集、命令、退出码和证据位置。
- **七子句**：按成功、拒绝、越权、重复、并发、依赖不可用、审计逐项判定。本条 Then 直接承载主断言，其余子句可由同域 AC 或明确引用的补充 AC 承载；确属 N/A 时必须在测试记录中写明理由，例如只读查询无重复副作用、纯 fail-close 无成功路径。P0/P1 不得用“未测”冒充 N/A。
- **错误码事实源**：管理面与认证面应用错误以 `contracts/registries/errors.yaml` 为准；OAuth/OIDC、SAML、SCIM、CAS 等使用各自协议错误契约，不得套用管理信封。配额、策略、权限、CSRF 等明确拒绝与依赖不可用、容量故障不得混同；跨租户资源存在性按防枚举要求处理。
- **阈值与契约**：密码、锁定、令牌、会话、挑战、限流、保留、RTO/RPO、分页和状态值优先引用 [functional.md](requirements/functional.md)、[non-functional.md](requirements/non-functional.md)、[data.md](requirements/data.md) 及 `contracts/registries/` 中对应注册表。旧 AC 中的具体数值仅在其与当前契约一致或作为待测设计口径时保留，不构成新的统一承诺。
- **证据等级**：静态核查只能证明约束存在；单元测试证明指定函数和模拟边界；真实数据库测试还须记录数据库版本、迁移起点和隔离库；浏览器 E2E 证明页面旅程与交互；外部系统联调证明指定厂商、版本和账户下的互操作；生产或灾备演练证明指定拓扑、窗口和恢复结果。低等级证据不得外推为高等级结论。
- **验证锚点与需求映射**：锚点给出真实包目录、测试入口或门禁；未确认具体测试函数时只给可执行验证方式或登记 OPEN，不编造函数名。`需求映射` 来自旧附录显式映射、原标题/需求锚点及本次可直接判定的同域关系；`无直接逐号 REQ` 表示该条承载通用安全、数据、性能、AI 或架构约束，不强行关联不存在的编号；此类 AC 保留为独立风险验收，RTM 不为其虚构 REQ 链接。280 个逐号 REQ 均至少由一个 AC 覆盖。

## 1. 认证、OAuth 与会话令牌

**测试重点**：先验证账号状态、防枚举和一次性挑战，再验证授权码、refresh family、令牌声明、客户端认证与撤销；所有外部协议结果不得由单元测试外推。

### AC-AUTH-001 密码登录

**Given** 组织允许所选标识方式登录，用户存在且状态可用。

**When** 提交正确的用户名、邮箱或手机号密码。

**Then** 创建安全会话；Cookie 的 HttpOnly、Secure、SameSite 及路径/域属性按当前安全模式生效，响应不返回密码、Secret 或堆栈。失败、禁用和跨租户路径不得泄露账号存在性，认证事件按注册表审计。

**需求映射**：AUTH-001、AUTH-002、AUTH-003

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-002 账号锁定

**Given** 组织启用账号锁定，锁定状态以共享持久化记录为准。

**When** 在观察窗内连续失败并达到 AUTH-071 阈值，随后再次提交。

**Then** 达到阈值后持久化锁定并写唯一锁定审计；锁定期先短路且不进入密码哈希，失败计数不递增，登录响应与凭证错误不可区分。反复触发按组织策略和既有退避规则增加锁定时长，成功登录按契约重置。管理/状态面的锁定错误与登录防枚举不得混用；窗口、时长和退避按 AUTH-071 与组织策略验证。

**需求映射**：AUTH-071

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-OAUTH-001 PKCE 授权码

**Given** 客户端已注册且 redirect URI 精确匹配，授权请求使用 Authorization Code + PKCE。

**When** 完成授权、兑换 code，并重放错误 verifier、过期或已用 code。

**Then** code 一次性消费，TTL 以短期状态/代码契约为准且随机熵至少 128 bit（实现可更高，不得使用 UUIDv7 形态）；PKCE 对全部客户端强制 S256，错误 verifier、过期和重复兑换返回协议 `invalid_grant`。重复兑换撤销该 code 已签发的全部令牌；`openid` 流程签发 ID Token，成功、拒绝和撤销均审计。

**需求映射**：AUTH-017、AUTH-018

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-001 令牌轮换

**Given** refresh token 属于有效 family。

**When** 刷新令牌，随后重放旧 token。

**Then** 旧 token 失效并签发新 token；检测到已撤销 token 重用时撤销整个 family、写安全审计并拒绝后续刷新，不得产生并行有效分支。

**需求映射**：AUTH-020、AUTH-030

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-003 密码策略

**Given** 组织配置密码策略、历史和有效期，覆盖自助、管理员重置及找回入口。

**When** 提交弱密码、历史密码、过期或损坏历史，并验证 Argon2id 边界。

**Then** 长度、字符、用户名等策略在保存前拒绝且不泄露密码；历史条数、有效期和强制改密按 AUTH-007/008/069 执行。自助改密读历史失败仅在保存点回滚后按既定 fail-open 计数告警；管理员重置、找回和显式校验失败必须拒绝。历史任一损坏或不可判定时零写入、零吊销、零通知；损坏哈希和超长 Argon2id 材料不得引发无界分配。强制改密优先于密码超龄，SSO/LDAP 无本地密码者豁免。 密码到期前提醒窗口按 AUTH-070 与组织策略验证，提醒不得泄露密码或绕过强制改密。

**需求映射**：AUTH-004、AUTH-005、AUTH-006、AUTH-007、AUTH-008、AUTH-069、AUTH-070

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-004 MFA

**Given** 用户已绑定 TOTP、WebAuthn 或其他已登记 MFA 因素，challenge 处于有效状态。

**When** 提交正确、错误、过期、跨 ceremony 或重复使用的二次认证。

**Then** 仅有效挑战创建会话；错误、过期、重用和跨归属挑战拒绝并审计，同一 challenge 并发提交恰好一次成功。TOTP 时钟容忍按当前 MFA 契约，不得通过放宽窗口或重放已用 code 通过。 Push MFA 的 pending/push_pending/approved/rejected 状态、挑战归属、过期和重放按同一状态机校验；管理侧注册缺口另见 OPEN-API-99。

**需求映射**：AUTH-044、AUTH-050、AUTH-049

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-005 DPoP 重放（ADR-014）

**Given** DPoP 绑定生效，proof `jti` 去重状态可用。

**When** 重放相同 proof，或令去重存储不可用。

**Then** 返回 `invalid_dpop_proof`，不签发或刷新令牌；去重跨实例共享且 TTL 以 `short-lived-state.yaml` 为准，存储不可用时 fail-close，多区域隔离按区域数据面验证。

**需求映射**：AUTH-024

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-012 ID Token claims 与校验基线（[14.9](../docs/design/protocol/protocols.md#149-userinfo-端点)）

**Given** 应用以 `openid` scope 完成授权码换令牌，部署 issuer 已正确配置。

**When** 校验 ID Token/UserInfo，并检查不同 scope 和签名密钥。

**Then** iss、discovery 与 logout token 的 issuer 一致；auth_time 是真实认证/MFA 或更早会话时刻；profile/email/phone claim 仅在对应 scope 授予时出现，未授予省略；at_hash 按 access token 左半 SHA-256 生成。验签拒绝 `none`、禁用/对称算法、非空 crit、缺失或未知 kid，未知 kid 不得回落当前密钥；无 `openid` 的 UserInfo 返回 403。

**需求映射**：AUTH-017

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-002 Introspection

**Given** access token 分别处于有效、过期、撤销状态。

**When** 资源服务器调用 introspection。

**Then** 有效令牌返回 `active=true`，过期、撤销或无效令牌返回 `active=false`；响应不泄露令牌哈希、内部 ID 或无关主体资料。缓存缺失或故障不得使已撤销令牌变为有效。

**需求映射**：AUTH-026

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-006 锁定计数并发原子性（并发子句补齐）

**Given** 同一账号在观察窗内并发提交失败认证。

**When** 达到或未达到锁定阈值的请求全部结束。

**Then** 阈值以下失败计数原子递增且不丢失；达到阈值后计数饱和并恰好触发一次锁定事件，锁定后的请求短路且不再计数。最终计数以阈值饱和值为准，不把并发 N 次误断言为 N；审计仅一个锁定事件。

**需求映射**：AUTH-071

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-007 WebAuthn 注册 ceremony（14 项校验，AUTH-041/043，[webauthn](../docs/design/auth/authentication.md)）

**Given** 已认证用户或管理员发起 WebAuthn/Passkey 注册，会话用户与 user handle 一致。

**When** 提交 attestation 和challenge。

**Then** challenge 一次性、TTL、origin/RP ID、算法白名单、credentialId 唯一性、signCount、备份标志和 AAGUID 等注册校验全部通过才落库；冲突返回明确 `credentialExcluded`/`conflict`，任一失败拒绝并审计。私钥、MFA secret、恢复码和原始敏感材料不落日志。 注册与认证 challenge 均一次性消费并按当前协议 TTL 过期，不得接受钱包签名替代 WebAuthn/Passkey ceremony。

**需求映射**：AUTH-041、AUTH-043、AUTH-063、AUTH-048、AUTH-101、AUTH-066

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-008 WebAuthn 认证闭环与克隆检测（AUTH-042，[webauthn](../docs/design/auth/authentication.md) / [webauthn](../docs/design/auth/authentication.md)）

**Given** 已注册凭据发起认证 assertion。

**When** 提交合法、重放、跨 origin、signCount 回退或同步 Passkey 例外场景。

**Then** challenge、origin/RP ID、签名和单调计数全部通过才建会话；符合既定例外的双零/同步 passkey 不得误判，其他回退或持平按克隆风险撤销凭据、产生 critical 事件并通知。匿名 challenge 配额按当前安全契约执行。 Passkey-first、跨设备/同步凭据及不可用时的受控 MFA/密码回退按组织策略生效，回退不得降低既有静态安全强度。

**需求映射**：AUTH-042、AUTH-064、AUTH-099、AUTH-100、AUTH-102

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-009 WebAuthn 凭证删除联动强制下线（[webauthn](../docs/design/auth/authentication.md)）

**Given** 管理员或本人具备相应权限，目标用户存在活跃会话和派生令牌。

**When** 删除 WebAuthn 凭据、完成密码修改或调用会话撤销端点。

**Then** 撤销该用户全部适用活跃会话及 refresh family，内省/权限缓存按契约失效并记录撤销者、原因和来源 IP。会话列表、单会话删除和全部撤销使用独立权限与对象级授权；跨用户操作不得仅凭前端入口。

**需求映射**：RISK-008、USER-018

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-010 会话恢复令牌（remember-me，[webauthn](../docs/design/auth/authentication.md)）

**Given** 用户显式选择记住设备并取得 remember-me 恢复令牌。

**When** 以恢复令牌换新并再次重放旧令牌，或使用过期、撤销、跨租户令牌。

**Then** 令牌仅哈希入库、一次性使用并轮换；旧令牌重用撤销整个 family 并告警，过期、撤销和跨租户令牌按无效 401 拒绝。交换端点本身不建立会话，TTL 以 `lifecycle.yaml` 为准。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-011 TOTP 失步与重同步

**Given** TOTP 已因时钟漂移进入连续失败，独立重同步计数达到阈值。

**When** 提交早于/晚于最后失败时间步的 code，或由管理员重绑。

**Then** 进入受控重同步后只接受晚于最后失败时间步的有效码，不因失败放宽窗口；进入与重绑写审计，管理员重绑重新执行注册 ceremony。该计数与账号锁定独立，不得互相重置或放大。

**需求映射**：AUTH-044

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-012 OTP 通道安全（SMS/Email，SEC-012，[functional §9](requirements/functional.md)）

**Given** 用户请求短信或邮件验证码，发送侧和校验侧配置生效。

**When** 超频发送、输错、重放、以新码顶替旧码，并探测不存在的接收方。

**Then** 验证码 TTL、失败次数和一次性语义按 AUTH-075 与实现契约执行；发送侧手机/邮箱、IP、租户维度按 SEC-012 和 `limits.yaml` 限流，超限返回协议/管理契约的 429 与 Retry-After。成功后旧码失效，错误响应不泄露接收方是否存在；真实投递失败不得存为已发送成功。

**需求映射**：AUTH-010、AUTH-011、AUTH-045、AUTH-046、AUTH-075、SEC-012

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-013 Recovery Code（AUTH-047）

**Given** 用户持有恢复码集合，数据库仅存哈希且明文仅展示一次。

**When** 使用恢复码登录并重放，或耗尽全部恢复码。

**Then** 单码一次性消费，重放拒绝并触发安全通知；耗尽后进入强制重新生成流程并审计。恢复码不得写日志、事件载荷或前端持久化明文。

**需求映射**：AUTH-047

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-014 MFA 记住设备与撤销（AUTH-051/104）

**Given** 用户选择信任设备，租户免 MFA 期与设备指纹策略已配置。

**When** 免验证期内同设备登录、撤销设备、改变指纹或超过有效期。

**Then** 有效期内仅指纹匹配的可信设备可跳过 MFA，信任记录可审计；用户删除或管理员撤销后下一次登录立即要求完整 MFA，指纹变化触发再验证和通知。设备列表不暴露私钥或可复用秘密。

**需求映射**：AUTH-051、AUTH-104

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-015 step-up 二次验证（AUTH-105）

**Given** 会话认证层级不足，敏感操作或风险策略要求 step-up。

**When** 开始并完成/拒绝/重放 step-up，再执行改密、换绑或强制下线等目标操作。

**Then** 挑战绑定用户、会话、操作和有效期，一次性消费；成功仅提升当前会话的 authentication level，失败、过期和未完成均不产生目标副作用。成功/失败及目标操作写审计，令牌 acr/amr/auth_time 按 ADR-027 与 profile 输出。

**需求映射**：AUTH-105

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-AUTH-016 用户自注册与密码重置（AUTH-067/068）

**Given** 组织允许自注册或密码重置，验证码、邀请和注册策略有效。

**When** 提交注册/重置，重放验证码，重复用户名，或对不存在账号和基础设施故障分别重试。

**Then** 注册校验开关、唯一性与密码策略；重置成功吊销全部既有会话和 refresh family。重复标识返回 409 `conflict`；不存在用户、无联系方式和无效/重放验证码的找回响应保持一致且无账号相关副作用，真实主体的限流、预算和基础设施错误不得被伪装成通用成功。

**需求映射**：AUTH-067、AUTH-068

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-005 Refresh Token 并发轮换（并发子句补齐）

**Given** 同一 refresh token 有至少两个并发刷新请求。

**When** 全部请求完成并检查 token family、审计与后续刷新。

**Then** 服务端串行化仲裁至多一个 winner，不产生分支 family；其余按端点实际协议返回无效/未授权，若竞态被判定为重用则撤销整个 family 并审计。不得把管理刷新端点的错误误写成 OAuth `invalid_grant`；winner 被连带撤销的影响须以当前实现及 OPEN-API-47 的关闭证据复验，不沿用旧风险结论。

**需求映射**：AUTH-020、AUTH-030

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-006 Token Revocation（RFC 7009，AUTH-027，[14.1](../docs/design/protocol/protocols.md#141-rfc-7009-token-revocation)）

**Given** 已签发 access/refresh token 和已认证客户端存在。

**When** 调用 RFC 7009 撤销端点，再内省或使用 refresh。

**Then** 有效与无效 token 的成功撤销均按 RFC 返回，不泄露 token 状态；未认证客户端返回 `invalid_client`。撤销后 refresh family 联动失效，内省在注册的缓存/传播上界内为 `active=false`，审计记录撤销者、client 和结果。

**需求映射**：AUTH-027

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-007 Discovery 与 JWKS（OIDC Discovery 1.0 / RFC 8414，[14.14](../docs/design/protocol/protocols.md#1414-密钥版本与轮换) / [observability](../docs/architecture/observability.md)）

**Given** RP 获取 OIDC/OAuth discovery 和 JWKS。

**When** 解析必备字段、核对实际路由与认证方法，并在轮换期间处理未知 kid。

**Then** discovery 在 issuer、端点、scope、grant 和认证方法上与运行时一致；不得宣告或接受永久非目标 `client_secret_jwt`。JWKS 发布重叠期内公钥，未知 kid 只按契约单次回源，回源失败拒绝验签且不使用未知密钥；私钥材料不公开。

**需求映射**：AUTH-028、AUTH-029、AUTH-074

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-008 Consent 管理（AUTH-031）

**Given** 用户尚未对应用授予所需 scope，或曾撤销 consent。

**When** 同意、拒绝、重复授权、撤销后再次访问。

**Then** 未决策或拒绝不得签发超出授权的令牌；grant/deny/revoke 写 consent 与审计。已授权 scope 可静默通过；撤销后重新要求同意，并按 AC 要求吊销该应用相关 access/refresh token 与活跃会话，避免旧令牌在 TTL 内继续访问。

**需求映射**：AUTH-031

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-009 Client Credentials（[14.7](../docs/design/protocol/protocols.md#147-客户端模式与刷新令牌边界)）

**Given** 客户端类型、grant 白名单和主体模型已明确。

**When** 调用 client_credentials，覆盖公开客户端、未启用 grant、认证失败和已启用目标态。

**Then** 当前主体模型未宣告时返回 `unsupported_grant_type`，不签发、不写审计/Outbox；认证失败不得回退到其他客户端主体，返回 `invalid_client`。仅在该 grant 正式纳入后，才签发无 refresh、无用户上下文且 scope/audience 受限的 access token，并记录 client 维度审计。

**需求映射**：AUTH-019

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-010 Device Flow（RFC 8628，[14.23](../docs/design/protocol/protocols.md#1423-device-authorization-grant-补全rfc-8628)）

**Given** 客户端已发起 device authorization。

**When** 用户授权后按 interval 轮询，并测试 pending、slow_down、expired、denied、错误 client 和连续违规。

**Then** device/user code 的 TTL、字符集、absolute verification URI 和轮询错误符合 RFC 8628；`authorization_pending`、`slow_down`、`expired_token`、`access_denied` 不混用。连续过快轮询按契约终止授权，错误 client 不得换取令牌，成功后设备码一次性消费并审计。

**需求映射**：AUTH-021

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-011 Token Exchange（RFC 8693，[14.24](../docs/design/protocol/protocols.md#1424-oauth-20-token-exchangerfc-8693)）

**Given** 调用方已认证并持有有效 subject/actor token。

**When** 执行 RFC 8693 交换，测试外部 subject、越界 audience/scope、重放、无效签名和跨租户。

**Then** subject token 必须归属调用方应用；actor token 先验真且 actor_token_type 必填，`act` 链和深度受控；scope/audience 只能收敛，issued_token_type 返回实际类型。越界 target、无效 grant 和跨租户按协议/防枚举契约拒绝，链路审计 subject、actor、client 和目标。

**需求映射**：AUTH-022、AUTH-093

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-013 DCR 管理凭据与防枚举（RFC 7591 §3.2.1 / RFC 7592，[14.28](../docs/design/protocol/protocols.md#1428-dynamic-client-registration-管理rfc-75917592)）

**Given** 客户端已通过 DCR 注册并取得 registration_access_token。

**When** 使用缺失、错误、有效凭据及不存在/非 DCR client 调用 GET/PUT/DELETE 管理端点。

**Then** 注册响应一次性返回与 client 绑定的管理令牌和 URI，库中仅存哈希，明文不入日志。三个管理操作均强制校验；缺失/错误凭据、client 不存在和非 DCR 类别使用一致的 401 响应并采用常量时间比较，防止枚举。

**需求映射**：AUTH-025

**验证锚点**：`go test ./internal/app/applications ./internal/domain/applications -count=1`；HTTP 契约执行 `go test ./internal/transport/http/api/v1/applications -count=1`。

### AC-TOKEN-014 redirect_uri 精确匹配与 loopback 例外（OAuth 2.1 I-D §1.4 / RFC 8252 §7，[14.6.3](../docs/design/protocol/protocols.md#1463-redirect_uri-精确匹配与不可重定向错误决策表)）

**Given** 应用通过管理面或 DCR 维护 redirect_uris。

**When** 在授权、发码和注册阶段提交等值、额外 query、通配、fragment、userinfo、http loopback 和 localhost 等值。

**Then** 仅完整字符串精确匹配；无通配、正则、后缀、子串或空集合放行。请求必须为绝对 URI 且无 fragment/userinfo，默认 HTTPS；仅 `127.0.0.1`/`[::1]` 按 RFC 8252 允许 HTTP 与可变端口，path/query 仍精确，localhost 不享受例外。注册期与运行期使用同一校验。

**需求映射**：APP-005

**验证锚点**：`go test ./internal/app/applications ./internal/domain/applications -count=1`；HTTP 契约执行 `go test ./internal/transport/http/api/v1/applications -count=1`。

### AC-TOKEN-015 DPoP 证明绑定、算法白名单与重放防护（RFC 9449，[14.27](../docs/design/protocol/protocols.md#1427-dpop-服务端-nonce-与共享重放防护rfc-9449)）

**Given** 应用要求 DPoP，客户端提交 proof。

**When** 验证 htu、alg/JWK、iat、jti、绑定和错误响应。

**Then** htu 与实际绝对 URL 一致且比较基址不得为空；生产路径只接受登记的非对称算法、曲线和签名格式，iat 时间窗按 RFC 9449/当前契约；jti 重放拒绝且缓存有界。令牌写入 `cnf.jkt`/tokenBinding，内省按 profile 返回；失败为 401 `invalid_dpop_proof`，不得降级 Bearer。

**需求映射**：AUTH-024

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-TOKEN-016 会话 sid 与双令牌一致（OIDC Back-Channel Logout 1.0 §2.4，[14.12.3](../docs/design/protocol/protocols.md#14123-sessionssid-列与双令牌一致)）

**Given** 一次登录建立会话并产生 ID Token，随后触发 back-channel logout。

**When** 比较两个令牌的 sid，检查会话隔离、缺失 sid 和 URL/日志泄露。

**Then** ID Token 与 logout token 的 sid 逐字符相同且不等于内部 session ID；sid 随机熵至少 128 bit，仅在令牌中出现。登出按单个会话和应用 fan-out，不使用共享值通知所有 RP；存量缺失 sid 时省略声明，不下发内部 ID 或占位值。

**需求映射**：AUTH-033

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-PROTO-007 协议面错误的状态分类与挑战头（RFC 6749 §5.2 / RFC 6750 §3 / RFC 9110 §11.6.1，[14.16](../docs/design/protocol/protocols.md#1416-协议错误体)）

**Given** OAuth、OIDC、SAML、SCIM 或其他协议端点收到非法请求、无效令牌或被限流。

**When** 触发 4xx、401、429 和内部 5xx，比较状态、媒体类型、错误体与响应头。

**Then** 客户端错误不得落成 500；OAuth 使用 `error`/`error_description`，SCIM 使用 SCIM Error，错误码均来自协议事实源。401 在写体前设置符合 RFC 的 WWW-Authenticate，429 带 Retry-After；5xx 使用通用描述，不泄露堆栈、SQL 或内部路径。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens ./internal/transport/http/api/v1/auth -count=1`；协议一致性按对应包执行，外部 IdP/协议套件另做联调。

### AC-JWKS-001 签名密钥持久化与多 kid 重叠窗口（ADR-015，[observability](../docs/architecture/observability.md)）

**Given** 签名密钥由批准的密钥库承载并存在多个 kid。

**When** 轮换密钥并检查新旧签名、JWKS、私钥材料和状态迁移。

**Then** 重叠窗口以 `lifecycle.yaml` 和 max token TTL 共同核定，期间旧 kid 可验、新签发只用当前 kid；私钥不落库、日志或公开 JWKS。kid 唯一、算法族和时间序校验失败时 fail-close，密钥状态迁移满足 ADR-015。

**需求映射**：AUTH-029、SEC-008

**验证锚点**：`go test ./internal/platform/jwks ./internal/bootstrap -run "KeyRing|JWKS|NewJWKS" -count=1`；轮换窗口另需部署演练。

### AC-JWKS-002 轮换期间 JWKS 发布与令牌验证

**Given** 签名密钥处于轮换重叠期，部分旧 kid 已从 JWKS 移除。

**When** RP 拉取 JWKS、验证新旧令牌并请求未知 kid。

**Then** JWKS 发布重叠期内全部公钥；移除后的已退役 key 仅在允许验证窗口和未过期令牌范围内经缓存/回源验证。未知 kid 单次回源，失败拒绝，不回落当前密钥；并发回源与按 issuer 限流不得造成密钥混淆或验证绕过。

**需求映射**：AUTH-029、SEC-008

**验证锚点**：`go test ./internal/platform/jwks -count=1`；外部 RP 互操作另做联调。

### AC-COV-001 密码泄露检查

**Given** 组织启用 HIBP k-匿名密码泄露检查，查询与失败策略已配置。

**When** 设置或重置密码时触发命中、未命中、超时、限流和响应异常。

**Then** 已泄露密码在保存前拒绝且不回显密码或完整哈希；k-匿名请求不得发送完整密码/哈希。依赖故障按组织登记的失败策略处理并审计、告警，不得把查询失败记为检查通过；重复提交不产生额外写入或通知。

**状态说明**：目标验收，未执行。

**需求映射**：AUTH-009

**验证锚点**：`go test ./internal/app/auth -run "Breach|Password" -count=1`；HIBP 外部联调记录 API 版本、网络、限流和命中样本。

### AC-COV-002 验证码多 Provider 与失败边界

**Given** 内置图形验证码及 reCAPTCHA、hCaptcha、Turnstile、GeeTest 已按 kind 配置，用途明确。

**When** 提交有效、过期、重放、低分、伪造 token、厂商超时和跨用途挑战。

**Then** 仅当前用途、会话/挑战且未消费的验证可通过，成功后立即失效；失败不建立会话、不发码或执行业务写入。secret 不明文回显，厂商错误不泄露秘密，重复/超频按 SEC-012 与 limits 契约处理；依赖不可用 fail-close 并审计。真实厂商端到端差距关联 OPEN-API-75。

**状态说明**：目标验收，未执行。

**需求映射**：AUTH-012、AUTH-013、AUTH-014、AUTH-015、AUTH-016

**验证锚点**：`go test ./internal/app/auth ./internal/app/captchaproviders -run "Captcha" -count=1`；逐厂商沙箱浏览器 E2E，OPEN-API-75。

### AC-COV-003 JWT Bearer Grant 与客户端断言边界

**Given** 调用方持有登记的 issuer、subject、audience、JWKS 和有效期策略。

**When** 提交合法 JWT Bearer grant、错误 aud/iss/exp、重放 jti，以及 private_key_jwt/mTLS 客户端认证和 client_secret_jwt。

**Then** 验签、时效、audience、主体和 jti 防重放通过后才按授权 grant 换发受限令牌；客户端断言不替代授权 grant。重放、无效签名和越权 scope 返回 OAuth 错误并审计；`client_secret_jwt`（HS256）永久非目标，不得注册、发现、宣告或接受。

**状态说明**：目标验收，未执行。

**需求映射**：AUTH-023

**验证锚点**：`go test ./internal/app/auth -run "JWT|ClientAssertion|ClientAuth" -count=1`；token 端点 HTTP 矩阵与外部 IdP 断言联调。

### AC-COV-004 Native SSO 设备与会话交换

**Given** 两个原生应用属于同一信任域，用户已取得 Native SSO 设备/会话材料。

**When** 执行授权、token 交换、重复/过期/跨客户端/跨租户重放及用户撤销后的交换。

**Then** 仅登记客户端、匹配设备绑定和有效用户可完成 SSO；令牌不超出原 scope/audience，设备证明一次性消费，重放与跨租户拒绝且不建立异常会话。用户、会话或客户端撤销后 fail-close，成功和拒绝审计。真实协议与特殊入口证据见 OPEN-API-102。

**状态说明**：目标验收，未执行。

**需求映射**：AUTH-032

**验证锚点**：`go test ./internal/app/auth -run "NativeSSO|Native" -count=1`；双客户端/设备 E2E，OPEN-API-102。

### AC-COV-005 QR 扫码登录状态机与有效期

**Given** 匿名登录页创建二维码，扫码者已有可信会话或符合匿名自动注册条件。

**When** 创建、扫描、确认、轮询、交换，覆盖跳步、回退、重复确认、过期、跨组织和并发交换。

**Then** 状态只能 pending→scanned→confirmed→exchanged，二维码在 AUTH-057 的 5 分钟后失效。扫码身份只取可信会话或受控匿名注册，不能由请求体绑定既有用户；confirm 校验同一主体，exchange 一次性消费。轮询错误符合等待/过期/拒绝语义，并发交换至多一个成功并审计。完整浏览器证据见 OPEN-API-102。

**状态说明**：目标验收，未执行。

**需求映射**：AUTH-052、AUTH-053、AUTH-054、AUTH-055、AUTH-056、AUTH-057、AUTH-058

**验证锚点**：`go test ./internal/app/auth -run "QRCode|Qr" -count=1`；双端浏览器与并发交换 E2E，OPEN-API-102。

### AC-COV-006 Face ID 挑战、活体与登录闭环

**Given** Face ID Provider 已配置，用户已登记认证方式，挑战含已声明的活体动作。

**When** 发起、响应、重试、过期、重放和跨用户提交，并注入 Provider 不可用。

**Then** 挑战在 AUTH-062 的 2 分钟内有效且最多 3 次尝试；超限、过期、重放拒绝。活体结果、用户绑定和动作序列通过后才登录，不接受客户端自报 verified；Provider 超时、5xx 或结果未知不得降级成功，人脸原图不进入普通日志/审计。真机联调未执行，特殊入口证据见 OPEN-API-102。

**状态说明**：目标验收，未执行。

**需求映射**：AUTH-059、AUTH-060、AUTH-061、AUTH-062

**验证锚点**：`go test ./internal/app/auth ./internal/app/faceidproviders -run "FaceID|Face" -count=1`；真机/Provider 沙箱联调，OPEN-API-102。

### AC-COV-007 Passkey 公钥派生 EVM 身份映射

**Given** Passkey 注册成功，公钥与用户、租户绑定，Web3 映射策略已启用。

**When** 首次注册、重复注册、相同公钥并发映射及跨租户尝试。

**Then** 由同一公钥按确定性规则派生 EVM 地址并写入 `web3_identity_mappings`；重复事件收敛到唯一映射，不产生冲突地址。该映射不替代 WebAuthn 验签，也不接受钱包签名登录；跨租户或公钥归属冲突拒绝并审计，唯一约束和事务回滚可核验。

**状态说明**：目标验收，未执行。

**需求映射**：AUTH-065

**验证锚点**：`go test ./internal/app/auth ./internal/app/users -run "Web3|Passkey|WebAuthn" -count=1`；隔离 PG 唯一约束与并发映射测试。

## 2. NCI 规划态验收边界

**测试重点**：以下编号保留 AUTH-077～080 的原 P0 安全语义，但不表示允许当前实施或外部网关已准入；规划、目标表和未来测试必须同批批准。

### AC-NCIDAS-001 网关不可达 fail-close

**Given** NCI 登录或实名核验已发起，网关不可达、超时或返回 5xx。

**When** 继续请求并检查会话、令牌、实名标记、密码回退和审计。

**Then** 返回协议/管理面规定的 503 `unavailable`，不建会话、不发令牌、不写实名标记；不得自动回退密码登录或复用上次成功结果，审计记录允许的 gateway_code。

**需求映射**：AUTH-077

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

### AC-NCIDAS-002 无明文个人数据

**Given** NCI 认证或实名核验成功并写入身份与审计事实。

**When** 扫描目标表、日志、事件和导出载荷。

**Then** 不得出现明文姓名、证件号、人脸图像或原始报文；身份材料仅保存批准的去标识化 subject_ref，列清单和审计字段均须断言。

**需求映射**：AUTH-078

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

### AC-NCIDAS-003 时钟偏移自检拒绝启用

**Given** NCI 适配器启用及每次认证前执行网关时钟自检。

**When** 注入超过批准阈值的时钟偏移、时钟源不可用和边界内偏移。

**Then** 超过网关契约允许的偏移（旧 AC 口径为绝对值 3 秒，实施前须与外部契约核对）时拒绝启用或返回 unavailable，不发起认证；时钟源不可用同样 fail-close，拒绝事件审计。

**需求映射**：AUTH-077

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

### AC-NCIDAS-004 重复核验幂等收敛

**Given** 同一 `biz_seq` 或 subject_ref 的登录/实名核验重复或并发到达。

**When** 并发重放回调并统计身份记录、会话和实名标记。

**Then** 按 biz_seq 一次性消费并幂等收敛为单条身份记录；登录模式至多一个会话，实名模式不重复写标记。已消费 biz_seq 的重放返回 409 `conflict`，不得产生重复外部副作用。

**需求映射**：AUTH-079

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

### AC-NCIDAS-005 实名不创建登录会话且状态隔离

**Given** 同一适配器分别处理 `mode=real_name` 与 `mode=login`，网关返回 verified。

**When** 检查 Cookie、令牌、会话、biz_seq 绑定和写入目标。

**Then** 实名模式只写实名结果，不建立会话、不下发 Cookie/令牌；登录模式才建会话。两种模式的状态、绑定和存储不得互相污染。

**需求映射**：AUTH-080

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

### AC-NCIDAS-006 登录成功与会话建立

**Given** 组织和应用已启用 NCI，服务端生成的 biz_seq 绑定组织、应用、模式且未过期。

**When** 网关回调 verified=true，并重放同一 biz_seq。

**Then** 消费 biz_seq 后建立安全会话，acr/amr 按目标设计记录，身份绑定仅含去标识化 subject_ref；同一 biz_seq 不得产生第二个会话，审计不增加明文个人数据。

**需求映射**：AUTH-080

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

### AC-NCIDAS-007 租户与应用绑定及越权拒绝

**Given** biz_seq 属于组织 A、应用 A、登录模式。

**When** 在组织 B、应用 B 或不同模式下重放，并与随机不存在值比较。

**Then** 统一返回 404 `not_found`，状态、错误体和响应时延与资源不存在不可区分，不回显原组织/应用，不建会话；拒绝按最小字段审计。

**需求映射**：AUTH-080

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

### AC-NCIDAS-008 审计字段最小化

**Given** 发生 NCI 登录、实名、拒绝、越权或重放。

**When** 检查 records、日志、事件和导出。

**Then** 审计仅包含批准的 biz_seq、subject_ref、verify_result、gateway_code 等最小字段；成功、拒绝、越权和重放均留痕，但不得记录姓名、证件、人脸、证书、会话密钥、密文或原始报文。

**需求映射**：AUTH-078

**验证锚点**：OPEN：NCI 属规划态，适配器、目标表和同批测试当前不存在；仅在获得显式实施批准后执行未来 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 测试与外部网关联调。

## 3. 租户、授权与安全中间件

**测试重点**：所有 by-ID、批量、子资源、缓存和导出都要验证可信租户；授权引擎不确定时拒绝。PG RLS 与 MySQL 显式谓词分别取证，拒绝审计不得反转为放行条件。

### AC-TENANT-001 租户隔离

**Given** 用户仅属于组织 A，资源属于组织 B，或请求携带伪造 organizationId。

**When** 读取组织 B 的资源、伪造租户参数并重放。

**Then** 组织 ID 只由可信会话/令牌与 scope 裁决；跨租户详情按 404 `not_found` 防枚举，响应状态、体和时延与不存在资源不可区分，不回显 B 侧数据。普通 404 与显式跨租户拒绝的审计降级按 AC-AUDIT-DENIAL-001，不得虚构每条 404 都有审计。

**需求映射**：ORG-004

**验证锚点**：`go test ./internal/transport/http/api/v1/users ./internal/transport/http/middleware ./internal/platform/scopeauthorizer -count=1`；PG 隔离库执行 `go test -p=1 ./internal/infra/postgres/uow -count=1` 与 `bash scripts/check-rls.sh`。

### AC-TENANT-002 跨租户资源

**Given** 调用者属于 A，目标资源属于 B，或同租户内已认证但对象级无权。

**When** 请求详情、修改、删除及子资源。

**Then** 跨租户资源统一 404；仅同租户身份已确认且策略明确“存在但无权”时返回 403 `forbidden`。不得通过批量 IN、关联 ID、缓存键或错误差异绕过对象归属；拒绝审计按降级规则执行。

**需求映射**：DATA-RD-001、ORG-004

**验证锚点**：`go test ./internal/transport/http/api/v1/users ./internal/transport/http/middleware ./internal/platform/scopeauthorizer -count=1`；PG 隔离库执行 `go test -p=1 ./internal/infra/postgres/uow -count=1` 与 `bash scripts/check-rls.sh`。

### AC-AUDIT-DENIAL-001 拒绝审计的降级与去重

**Given** 跨租户或权限拒绝事件达到审计链路，审计写入受限流或存储故障。

**When** 重复产生同类拒绝并检查响应、计数、指标和日志。

**Then** 审计降级不改变原拒绝状态；同一 actor/target/resourceType/reason 的明细在注册窗口内去重并累计次数，超限丢弃、告警且 dropped 指标可计。L1 负责显式跨租户判定，L2 仅按登记范围兜底 403，不得把普通 404 冒充为已完整审计。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/platform/auditdenial ./internal/app/auditdenial -count=1`；故障注入验证限流和存储不可用。

### AC-TENANT-003 RLS 隔离（ADR-016）

**Given** 租户表启用 RLS，事务已建立或刻意缺失租户 GUC。

**When** 在有/无租户上下文、事务提交和连接归还后查询。

**Then** 无租户上下文按策略返回空或错误而非全量；租户 GUC 仅事务内局部生效，超级管理员/system 走独立受控路径。应用显式谓词与 RLS 双防线均须验证。

**需求映射**：ORG-004

**验证锚点**：`go test ./internal/transport/http/api/v1/users ./internal/transport/http/middleware ./internal/platform/scopeauthorizer -count=1`；PG 隔离库执行 `go test -p=1 ./internal/infra/postgres/uow -count=1` 与 `bash scripts/check-rls.sh`。

### AC-RLS-001 租户表 RLS 全量强制（ADR-016）

**Given** 全部租户域数据表及数据库角色已按声明部署。

**When** 检查 DDL、数据库目录、策略谓词、owner/角色并执行双租户回归。

**Then** 租户表按 Schema 与 RLS 契约 ENABLE/FORCE RLS，策略强制 organization_id 与可信上下文匹配；应用角色不得为 owner 或具备绕过能力，管理放行有独立策略。MySQL 不以本项替代显式 organization_id 验收。

**需求映射**：DATA-RD-001、ORG-004

**验证锚点**：`bash scripts/check-rls.sh && python3 scripts/check-rls-policy-content.py`；真实 PG 执行 RLS 集成与双租户测试。

### AC-RLS-002 连接租户上下文生命周期（ADR-016）

**Given** 连接池存在已执行过租户事务的连接。

**When** 归还连接、执行 RESET ALL，再以缺失或另一租户上下文复用。

**Then** 前一租户 GUC 不跨请求残留；无上下文查询被 RLS 拒绝，切换上下文后只能见目标租户。覆盖事务出错、回滚和连接销毁，不得因池复用产生跨租户数据。

**需求映射**：DATA-RD-001、ORG-004

**验证锚点**：`go test ./internal/transport/http/api/v1/users ./internal/transport/http/middleware ./internal/platform/scopeauthorizer -count=1`；PG 隔离库执行 `go test -p=1 ./internal/infra/postgres/uow -count=1` 与 `bash scripts/check-rls.sh`。

### AC-PERM-001 fail-close

**Given** Casbin/ReBAC、enforcer、主体或 namespace 不可用，策略不确定或明确 deny。

**When** 访问受保护路由且不进入 handler。

**Then** 明确策略 deny 返回 403 `forbidden`；引擎/依赖不可用、主体不明或解析失败返回注册的 503 `unavailable` 并告警审计；不得 fail-open、以 200 空列表替代或跳过对象级检查。 授权顺序固定为 Casbin 先行、ReBAC 叠加，ReBAC deny 覆盖 allow；引擎、namespace 或模型解析失败均 fail-close。

**需求映射**：PERM-001、PERM-003、PERM-007、PERM-010、PERM-011、REBAC-008

**验证锚点**：`go test ./internal/transport/http/api/v1/auth ./internal/platform/scopeauthorizer ./internal/infra/casbin ./internal/bootstrap -run "Authorization|RouteContract|Scope|Enforce|Public" -count=1`。

### AC-PERM-002 权限变更

**Given** 角色、权限或组织策略发生变更，缓存中仍有旧决策。

**When** 变更后立即及在缓存 TTL 上界前后并发访问。

**Then** 主动失效与 TTL 兜底共同保证旧权限不超过生命周期/observability 登记上界；并发读写只观察完整旧值或新值，不出现混合策略。菜单可见性缓存不得被当作后端授权依据。 objects/actions/roles 查询及 policies、update-policy、refresh-engines 管理操作同样执行可信租户、权限和资源归属校验；非法策略或跨租户 model/enforcer 不得写入，刷新失败返回明确错误并审计。

**需求映射**：PERM-002、PERM-004、PERM-005、PERM-006、PERM-008、PERM-009

**验证锚点**：`go test ./internal/transport/http/api/v1/auth ./internal/platform/scopeauthorizer ./internal/infra/casbin ./internal/bootstrap -run "Authorization|RouteContract|Scope|Enforce|Public" -count=1`。

### AC-PERM-003 受保护路由必须声明权限（缺失即拒绝启动）

**Given** 进程完成全部受保护路由注册。

**When** 启动时检查 route.Definition 的 Permission、Surface 与运行期路由集合。

**Then** 任一受保护路由缺少权限声明、声明与运行期不一致或存在未统一的放行分支时拒绝启动；不得把“未声明”解释为允许。

**需求映射**：PERM-010

**验证锚点**：`go test ./internal/bootstrap -run "RouteContract|Surface" -count=1 && bash scripts/check-openapi-contract.sh`。

### AC-PERM-004 公开白名单精确到「方法 + 路径模板」

**Given** 默认拒绝策略和公开白名单已加载。

**When** 枚举全量路由，测试方法+路径模板、相似路径、管理自助端点和启动自检。

**Then** 白名单只有单一声明和统一判定入口，逐项精确到方法与路径模板，不存在整前缀或并行豁免；账户、权限、退出模拟、登录挑战、consent、客户端认证和 DPoP 校验等管理/自助路径不得误命中。违例拒绝启动。

**需求映射**：AUTH-074、PERM-012

**验证锚点**：`go test ./internal/transport/http/api/v1/auth ./internal/platform/scopeauthorizer ./internal/infra/casbin ./internal/bootstrap -run "Authorization|RouteContract|Scope|Enforce|Public" -count=1`。

### AC-PERM-005 平台管理员 scope 有效性判定公式（[security-model](../docs/architecture/security-architecture.md)，ADR-036）

**Given** 平台管理员 scope 来自引导或审批，存在过期、未批准、伪造或跨租户使用场景。

**When** 执行管理面、跨租户或 impersonation 授权。

**Then** 所有查询和铸发路径复用同一有效 scope 谓词：未过期且具备引导或批准来源；过期、未批准和其他租户 scope 无效，按防枚举/403 契约拒绝并审计。不得在某一查询另写宽松条件或吞没授权错误。

**需求映射**：ORG-004、PERM-010

**验证锚点**：`go test ./internal/infra/postgres/platform_admins ./internal/app/users -run "Scope|Impersonate" -count=1`；PG 谓词行为另做隔离库验证。

### AC-SEC-001 速率限制

**Given** 登录及高风险协议端点配置了登记的限流组。

**When** 同一来源跨窗口超过配额，并注入 Redis 故障。

**Then** 返回 429、Retry-After 和登记的 RateLimit 头；认证、token、introspect、revoke 等限流组独立生效，计数与阈值以 `limits.yaml` 为准。共享存储故障不得导致无限放行，协议错误体仍按协议输出。

**需求映射**：SEC-003

**验证锚点**：`go test ./internal/platform/middleware -run "RateLimit" -count=1`；多实例 Redis 用真实共享存储复验。

### AC-SEC-002 CSRF

**Given** 用户持有会话 Cookie，写请求需要 CSRF 双提交校验。

**When** 缺失、伪造、跨域或不匹配 token/cookie，并检查 handler 是否执行。

**Then** 校验失败返回 403 `forbidden` 和统一管理错误体，不执行业务写入；安全拒绝按审计契约留痕。公开、协议或明确豁免端点必须有独立登记，不得全站关闭 CSRF。

**需求映射**：SEC-004

**验证锚点**：`go test ./internal/platform/middleware -run CSRF -count=1`。

### AC-SEC-003 SSRF 与上传

**Given** Webhook/LDAP 等出站目标或文件上传由用户影响。

**When** 请求 loopback、RFC1918、链路本地、云元数据、重定向/DNS rebinding，并上传超限或危险内容。

**Then** 按当前出站策略拒绝非法 scheme、私网/本机/元数据和未批准重定向；DNS 解析后固定连接 IP，防止 rebinding。上传在服务端校验大小、类型、路径和可执行/脚本内容，不写越界路径；拒绝记录安全事件，外部错误不得记为成功。

**需求映射**：FE-011、INFRA-001

**验证锚点**：`go test ./internal/infra/webhook ./internal/transport/http/api/v1/users -run "SSRF|URL|Upload|Invalid|Loopback|Metadata" -count=1`；代理/DNS 与真实上传边界另做安全测试。

### AC-TENANT-004 跨租户写并发隔离（并发/重复子句补齐）

**Given** 组织 A/B 并发创建相同业务唯一键，或全局唯一资源被并发插入。

**When** 同时提交并读取双方结果。

**Then** 组织内唯一键按 organization_id 隔离，两组织可各自成功；全局唯一键由数据库约束仲裁，恰好一个成功，其余 409 `conflict`。任一方事务内不得读到对方未提交或已提交的越权数据，跨租户写仍为 404。

**需求映射**：DATA-RD-001、ORG-004

**验证锚点**：真实 PG/MySQL 双租户并发夹具；静态核对 `contracts/schema/` 唯一索引与 `scripts/check-tenant-isolation.py`，未执行并发前保持待验证。

### AC-SEC-004 IP 黑白名单（SEC-001/002）

**Given** 组织配置 IP Allow/Block，支持精确、CIDR 和范围匹配及默认策略。

**When** 请求命中重叠规则，变更名单并跨缓存实例重放。

**Then** Allow 优先于 Block；三种匹配与显式默认策略一致，命中拒绝返回 403 `forbidden` 并记录规则 ID。变更经主动失效/TTL 后生效，旧规则不得长期残留；代理来源 IP 的信任链必须按部署配置核实。

**需求映射**：SEC-001、SEC-002

**验证锚点**：`go test ./internal/transport/http/middleware -run "IPRules|MatchRule" -count=1`；多副本失效另做部署测试。

### AC-SEC-005 审计查询与证据导出

**Given** 管理员、审计员或经授权只读角色查询审计并导出。

**When** 按 actor、目标、时间、租户、request_id 过滤、分页和导出，同时尝试越权。

**Then** 查询强制租户、权限和稳定分页，只读角色不能修改链；越权按 403/404 契约拒绝。导出包含清单、计数和 SHA-256 校验和，敏感字段脱敏，导出本身写审计；request_id 可检索。

**需求映射**：IGA-007、INFRA-019

**验证锚点**：`go test ./internal/transport/http/api/v1/records ./internal/app/risk -count=1`；真实大数据量导出另测。

### AC-AUDITCHAIN-001 审计哈希链防篡改（RISK-013，ADR-031）

**Given** records 按 chain_seq、prev_hash、entry_hash 追加写入，链构建/锚定任务运行。

**When** 篡改单条 payload/hash、删除或断链后执行只读校验，并注入链任务失败。

**Then** 校验定位首个断点及受影响后续序号，拒绝混合算法；链构建失败只重试告警，不阻塞业务审计写入。状态沿 pending/chained/anchored 与异常 broken 的注册状态机迁移，初始化和轮转可重放；越权校验 403。

**需求映射**：DATA-AU-001、DATA-WR-001、RISK-013

**验证锚点**：`go test ./internal/platform/outbox/providers/audit ./internal/app/risk ./cmd/audit-verify -count=1`；真实 PG 用隔离库执行链集成。

### AC-AUDITCHAIN-002 链锚定与 WORM 归档独立验证（RISK-013/014，ADR-031）

**Given** 链头/链尾已有锚点，WORM 或等同不可变归档环境已配置。

**When** 导出审计段、离线验证清单/签名/锚点，并尝试超期改写或删除。

**Then** 导出包含数据、清单、校验和及必要锚点，可由独立工具离线验证，不依赖在线服务；锚定与归档操作审计。保留期内 WORM 目标不可改写/删除，未闭环链段不得因清理断链；尚无真实 WORM/第三方工具时该外部证据保持 OPEN。

**需求映射**：DATA-AU-001、RISK-013

**验证锚点**：`go test ./internal/platform/outbox/providers/audit -run Anchor -count=1 && go run ./cmd/audit-verify --help`；离线恢复与 WORM 需外部环境证据。

### AC-SEC-006 SBOM 与供应链门禁（STD 9.9）

**Given** release 流水线构建发布制品。

**When** 生成、校验并归档 SBOM，模拟 SBOM 缺失、损坏或依赖未锁定。

**Then** 按当前 release 固定工具和格式生成 SPDX JSON SBOM 与校验值，产物缺失/损坏时 release 校验失败；依赖锁定，扫描任务结果单独记录，不能把“有扫描 job”当作无漏洞证明。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：检查并执行 `scripts/release/generate_sbom.sh`、`python3 scripts/release/check_sbom.py`（按脚本参数）；真实流水线证据对应提交与制品。

### AC-COV-018 WAF 与 Rule Engine 处置

**Given** 已登记 IP、UA、Rate、WAF 规则及默认动作，版本和优先级明确。

**When** 命中允许/阻断/限流/观察规则，测试冲突规则、伪造 UA/IP、规则更新和引擎故障。

**Then** 按登记优先级执行，阻断返回对应 403/429 或协议错误且不进入 handler；规则变更校验语法、资源和租户归属，非法规则不得发布。引擎不可用按安全策略 fail-close 或受控降级并告警，不得静默关闭防护；命中、放行和规则版本审计，日志不记录敏感载荷。

**状态说明**：目标验收，未执行。

**需求映射**：SEC-005

**验证锚点**：`go test ./internal/app/rules ./internal/platform/middleware -run "WAF|Rule" -count=1`；真实 HTTP 命中、热更新与故障注入。

### AC-COV-019 RADIUS 服务与计费配置

**Given** RADIUS 可选功能、共享 secret、UDP 端口和认证回调已明确配置，测试用户与计费数据就绪。

**When** 启动服务、执行 Access-Request/Accounting-Request、错误 secret、重放、超时和重复计费包。

**Then** 仅完整接入的认证回调可接受既定身份，无本地口令或不支持用户 fail-close；计费配置、会话/记账记录与租户绑定正确，重复 Accounting 包不产生重复计费。secret 不明文回显，跨租户用户名解析使用可信组织域，认证与计费事件审计。当前主进程自启动认证边界须先核实，不得仅凭端口监听宣称完整认证可用；本次未检索到可可靠关联的专用 OPEN 编号，需在 RTM/开放项处置中核定并登记。

**状态说明**：目标验收，未执行。

**需求映射**：SEC-006、SEC-007

**验证锚点**：`go test ./internal/app/radius ./internal/app/radiusconfigs ./internal/app/radiusaccountings ./internal/infra/radius -count=1`；真实 UDP 客户端与主进程启动联调。

## 4. API 列表、契约与前端治理

**测试重点**：分页、排序、枚举和路由错配必须在进入业务前明确失败；前端控件必须真实驱动服务端查询。静态门禁证明调用关系，浏览器测试证明可操作与错误反馈。

### AC-API-006 分页边界与 422（4.7.1）

**Given** 客户端请求列表端点，省略或提交 page/pageSize。

**When** 使用非整数、0、负数、超上限、小页和相邻页参数。

**Then** 省略时使用服务端默认值；存在但非法或 pageSize 超过注册表/OpenAPI 上限时返回 422 与 field/value/max 等详情，不静默截断。LIMIT/OFFSET 同源且稳定排序，请求小页不得被放大，total 与过滤条件一致。

**需求映射**：DATA-RD-001

**验证锚点**：`go test ./internal/transport/http/middleware -run "Pagination|Page" -count=1 && python3 scripts/check-api-params.py`；逐端点契约由 OpenAPI/真实请求复核。

### AC-API-007 排序白名单、tiebreaker 与 422（4.8.1）

**Given** 列表声明 sortField/sortOrder，仓储使用服务端白名单。

**When** 提交合法字段、snake_case、敏感列、注入串、非法方向和重复翻页。

**Then** 仅 API camelCase 白名单映射物理列，非法字段/方向返回 422 和 allowed 集合；ORDER BY 追加唯一 id tiebreaker，声明的排序值必须进入 SQL，请求文本不能成为 SQL 片段。

**需求映射**：DATA-RD-001

**验证锚点**：`go test ./internal/platform/sorting -count=1 && python3 scripts/check-sql-columns.py`。

### AC-FEGOV-007 控制台发出的排序与分页取值必须在服务端值域内

**Given** 控制台列表配置排序、分页和行选择。

**When** 切换表头、pageSize、页数及不同数据量。

**Then** 发出的 sortField 属于后端白名单，跨表/不支持列不得启用 sorter；pageSize 不超过服务端上限。任何行数下已声明的分页、勾选和排序能力不得以无提示的替代渲染消失。

**需求映射**：FE-001

**验证锚点**：`python3 scripts/check-ui-wiring.py && python3 scripts/check-api-params.py`；关键列表执行浏览器 E2E。

### AC-FEGOV-008 控制台调用的端点必须真实存在，422 必须可操作

**Given** 页面或页签调用真实管理端点，服务端可能返回字段级 422。

**When** 核对路由语义并提交非法值。

**Then** 不得调用不存在的端点，也不得把整体替换、单条重命名或其他语义错配到看似成功的路由；422 details 经统一错误助手呈现字段、非法值和期望，不能只显示散文。

**需求映射**：FE-001

**验证锚点**：`python3 scripts/check-ui-wiring.py`；`go test ./internal/transport/http/route -count=1`；页面错误反馈用组件/E2E 测试。

### AC-API-008 枚举入参闭集与跨端取值一致（4.14.3）

**Given** 枚举作为入参或出参，运行时能力注册表可解析。

**When** 提交未知值、缺字段、未注册 provider 类型，并让客户端收到新增枚举。

**Then** 缺字段与未知值分别按 invalid_argument/422 契约区分；未知入参不得落库或静默归一化，details 含 allowed/set。运行时已注册但暂未配置密钥的合法类型应允许先建记录；前端与后端值域经门禁双向一致，客户端对未知出参容错。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`python3 scripts/check-enums.py`；相关 provider/业务枚举包单元测试。

### AC-API-009 控制台请求的方法与路径必须命中一条已声明路由

**Given** 控制台声明请求方法、路径形态和响应字段。

**When** 逐页面枚举调用并与 routes.go、DTO 对比。

**Then** HTTP 方法、`:action` 位于路径或请求体的形态、路径参数和响应字段均与声明一致；不得调用未注册路由或绑定 DTO 从不发送的字段。

**需求映射**：FE-001

**验证锚点**：`python3 scripts/check-ui-wiring.py && python3 scripts/check-http-methods.py`。

### AC-FEGOV-010 列表页交互控件必须可达服务端

**Given** 列表页渲染筛选、排序或服务端数据控件。

**When** 选择筛选值、点击排序并检查请求和结果。

**Then** 筛选值实际进入请求，key 为 handler 读取且后端支持的参数；onSortChange 只用于真实可排序列，无 sorting.Spec 不得假启用。排序由服务端完成，不能只对当前页排序；无效控件应移除。

**需求映射**：FE-001

**验证锚点**：`python3 scripts/check-ui-wiring.py && python3 scripts/check-http-methods.py`；浏览器验证请求参数与刷新结果。

### AC-API-010 控制台请求的助手族必须与路径族匹配

**Given** 控制台使用 request/requestEnvelope/requestJson 或文档面 helper。

**When** 解析成功/错误响应并扫描新增请求封装。

**Then** 遗留信封面与裸文档面 helper 不得混用；新增 helper 必须纳入方法/路径门禁，所有路径命中已声明路由。响应 schema 不匹配必须显式失败，不得把解析异常伪装成空数据。

**需求映射**：FE-001

**验证锚点**：`python3 scripts/check-http-methods.py`；`pnpm --dir web test --run` 中 HTTP client 用例。

### AC-API-011 数据访问调用的参数个数必须等于语句绑定

**Given** 仓储 SQL 含位置参数，列表同时查询行和 COUNT。

**When** 静态扫描并在真实重建 schema 上 PREPARE，覆盖无参数、增删占位符和分页。

**Then** 调用参数数量与绑定完全一致，无占位符不得传参；修改筛选占位符时列表与 COUNT 同步。page size 上限和 offset 只由共享入口计算，真实库 PREPARE 能发现类型、歧义和缺列。

**需求映射**：DB-REQ-005

**验证锚点**：`python3 scripts/check-sql-args.py`；隔离 scratch 库执行 `SQL_CHECK_DSN=<新建隔离库> REQUIRE_SQL_RUNTIME_CHECK=1 python3 scripts/check-sql-runtime.py`，禁止指向开发库。

### AC-FEGOV-011 筛选下拉的键必须是后端读取的参数

**Given** 列表筛选下拉使用 filters 条目。

**When** 选择值并检查 query key、值类型和后端行为。

**Then** key 必须是后端实际读取的查询参数，布尔等类型使用服务端接受的表示；不存在列或无 handler 支撑的控件不得保留为无效装饰。

**需求映射**：FE-001

**验证锚点**：`python3 scripts/check-ui-wiring.py && python3 scripts/check-api-params.py`；浏览器逐项选择并核对请求与结果。

## 5. 外部协议与目录集成

**测试重点**：签名、issuer/audience、时效、重放、state 和租户映射必须同时校验；真实 IdP、KDC、LDAP、SCIM 对端与官方协议套件单独取证，不能由 mock 成功替代。

### AC-PROTO-001 SAML

**Given** SAML IdP/SP 的签名、Issuer、Audience、时间窗和 RelayState 配置有效。

**When** 处理 ACS/SLO，并重放 AuthnRequest/Assertion ID、篡改签名或使用过期断言。

**Then** 合法请求完成会话联动、注销和审计；无效签名、错误 audience/issuer、过期及重放被拒绝。请求与断言 ID 的共享重放缓存 TTL 和时钟容忍按当前 SAML 契约，重复 ID 不建立会话并写安全审计。 IdP/SP metadata 的实体 ID、证书、ACS/SLO 绑定与实际配置一致，签名证书轮换按 metadata 契约验证。

**需求映射**：AUTH-034、AUTH-036、AUTH-038、AUTH-076、AUTH-037

**验证锚点**：`go test ./internal/infra/saml ./internal/infra/idp ./internal/app/auth -run "SAML|Saml" -count=1`；真实 IdP 互操作另测。

### AC-PROTO-002 SCIM

**Given** SCIM 客户端已通过 Bearer 认证，User 字段和过滤器经白名单。

**When** 创建/更新 User，重复相同请求或制造唯一冲突。

**Then** 成功返回 SCIM 标准资源；重复请求按幂等语义返回既有结果或 409 `uniqueness`，不得产生重复用户。全族端点不得匿名暴露，错误体、media type 和 scimType 按 RFC 7644 与 AC-PROTO-006。

**需求映射**：AUTH-072

**验证锚点**：`go test ./internal/app/scim ./internal/transport/http/api/v1/scim -count=1`；真实 IdP 供给另联调。

### AC-PROTO-003 LDAP/Kerberos

**Given** LDAP/Kerberos 外部目录或 KDC 已配置，可能不可达、超时或返回异常映射。

**When** 执行登录、目录同步和故障注入。

**Then** 凭据无效返回 401；目录不可达/超时按依赖错误返回 503 `unavailable` 并保留同步失败报告，不绕过本地授权、不写入未验证属性。Kerberos 未完成密码学验证时不得把字符串解析当作认证成功；真实 KDC/LDAP 互操作是独立前置证据。 LDAP 用户预览必须区分远端存在、本地存在和映射冲突，且不落未验证属性或明文 bind secret。

**需求映射**：AUTH-073、INFRA-012、INFRA-014、INFRA-013

**验证锚点**：`go test ./internal/infra/ldap ./internal/infra/kerberos ./internal/app/auth -run "LDAP|Kerberos|Session" -count=1`；网络故障与真实 KDC/LDAP 需联调环境。

### AC-PROTO-004 CAS 代理票据（[saml](../docs/design/auth/authentication.md)）

**Given** SP 携带已登记的 pgtUrl，ST 验证通过。

**When** 执行 serviceValidate、PGT 回调、重放 ST/PT/PGT 和回调失败。

**Then** 验证响应只向 SP 返回 PGTIOU 而非 PGT 本体；IdP 通过受 SSRF 管控的 HTTPS 回调投递 pgtId/pgtIou，SP 据此建立映射。回调失败返回 `INVALID_PROXY_CALLBACK`；ST/PT/PGT/PGTIOU 的 TTL、一次性消费和持久化按 CAS 契约，重放不得再次出票。

**需求映射**：AUTH-039、AUTH-040

**验证锚点**：`go test ./internal/app/auth -run CAS -count=1`；真实 CAS 客户端、PGT 回调和 TTL/并发需端到端夹具。

### AC-PROTO-005 SAML SP 侧断言校验细化（[saml](../docs/design/auth/authentication.md)）

**Given** SP 收到 SAML Response，证书链、算法、issuer/audience 和元数据已配置。

**When** 执行 ACS，提交篡改断言、重放、过期、错误 audience 和 XSW 变体。

**Then** 断言签名与证书/算法白名单通过，时间窗按当前契约；`(issuer, assertionID)` 重放记录共享且重复拒绝。典型 XML Signature Wrapping 全部失败，拒绝写审计，不建立会话。

**需求映射**：AUTH-035、AUTH-038、AUTH-095

**验证锚点**：`go test ./internal/infra/saml ./internal/app/auth -run "ValidateSAML|SAML" -count=1`；官方套件/真实 IdP 另行验证。

### AC-PROTO-006 SCIM 入站同步与 scimType 错误体（[scim](../docs/design/protocol/protocols.md)）

**Given** SCIM 入站同步执行 filter、分页、创建、更新和删除。

**When** 提交非法 filter、超上限 count、唯一冲突、重复同步和下游 409。

**Then** invalidFilter、tooMany、uniqueness 等分别返回对应 400/409 和登记的 scimType，不得静默忽略非法字符或 clamp 超限 count；Error schema/detail/status 完整。重复同步不产生重复主体，下游冲突进入死信/原因映射且不得自动改写外部数据。

**需求映射**：AUTH-072

**验证锚点**：`go test ./internal/app/scim ./internal/transport/http/api/v1/scim ./internal/transport/http/route -run "SCIM|Scim" -count=1`；filter/错误码覆盖须按 RFC 用例逐项核对。

### AC-COV-012 多后端存储 Provider 与秘密边界

**Given** 存储 Provider 类型、桶/端点、凭据和租户前缀已按适配器注册。

**When** 测试连接、上传/下载/删除对象，注入超时、鉴权失败、路径穿越和重复对象键。

**Then** 仅已登记适配器和校验后的对象键可用，读写限制在租户前缀/授权桶，禁止 `../` 逃逸、未授权公开 URL 和任意本地路径。重复上传按内容哈希/版本策略幂等，删除失败不报告成功；超时和外部 5xx 受控返回，secret 加密、脱敏且不入日志，配置、轮换和删除审计。

**状态说明**：目标验收，未执行。

**需求映射**：PROV-005

**验证锚点**：`go test ./internal/app/providers ./internal/infra/storage -count=1`；每个实际支持的后端使用隔离桶联调。

### AC-COV-013 SCIM 出站连接器与定期调和

**Given** 下游 SCIM 连接器、凭证、事件订阅、字段映射和同步范围已配置。

**When** 创建/更新/删除下游用户组，重复投递、局部失败、分页漂移、远端冲突，并执行 dry-run/一键修复。

**Then** 变更经 Outbox/Worker 统一投递并按连接器、外部 ID 幂等；超时、429、5xx 按注册退避重试，未知结果经查询/调和确认，不盲目重复创建。定期 diff 区分缺失、多余、漂移和冲突，报告逐对象结果；修复需授权、审计且可重复执行，下游 409 不自动改写本地权威数据。真实厂商分页/删除语义逐端验证。

**状态说明**：目标验收，未执行。

**需求映射**：PROV-010、PROV-011

**验证锚点**：`go test ./internal/app/scim ./cmd/scim-reconcile -count=1`；合成 SCIM 下游或厂商沙箱验证、调和与重复执行。

### AC-COV-015 数据库同步器与 LDAP 预览

**Given** 数据库/LDAP 同步器配置、只读账号、字段映射和租户归属已建立。

**When** 创建、修改、删除、测试连接、运行同步、预览远端用户，并注入分页中断、重复外部 ID 和目录不可用。

**Then** 配置与连接测试需要管理权限且 secret 脱敏；预览区分远端存在、本地存在、映射冲突和将执行动作，不直接写入未确认字段。同步以稳定外部 ID/游标和锁保证可续跑，重复运行不重复建号或扩权，失败可重试并报告错误。跨租户配置/预览 404，目录不可用按依赖错误处理并审计；MySQL 不支持的调度能力须明确 503/跳过而非 panic。

**状态说明**：目标验收，未执行。

**需求映射**：INFRA-011、INFRA-013

**验证锚点**：`go test ./internal/app/syncers ./internal/app/ldapsync ./internal/app/ldaps -count=1`；真实测试数据库/OpenLDAP 同步与故障恢复。

### AC-COV-017 验证记录查询与敏感信息保护

**Given** 存在登录、绑定、找回和 MFA 等验证记录，调用者具备查询权限。

**When** 按时间、接收方、用途、结果和 request ID 过滤、分页、导出，并尝试跨租户查询。

**Then** 只返回授权租户和用途范围的记录，分页稳定且过滤进入 SQL；验证码、哈希、密钥和原始报文不得回显，联系方式脱敏。越权返回 403/404，导出含清单/校验和并审计；存储故障不返回伪造空页，重复查询无副作用。

**状态说明**：目标验收，未执行。

**需求映射**：INFRA-020

**验证锚点**：`go test ./internal/app/verifications -count=1`；隔离库租户、脱敏、导出和 HTTP 权限测试。

## 6. 数据一致性、迁移与异步投递

**测试重点**：先在隔离库证明迁移、约束、RLS 和 SQL 可执行，再证明业务/审计/Outbox 原子性及 worker 崩溃恢复；生成文件零差异不等于真实数据库通过。

### AC-DATA-001 乐观锁

**Given** 资源声明 revision，调用方取得版本并可能同时改变业务状态。

**When** 两个请求基于同一 revision 并发更新，或使用过期 If-Match。

**Then** 恰好一个成功，其余 412 `precondition_failed` 且 details/meta 带当前 revision；行消失或跨租户仍 404。零行若由状态、额度、过期或单次消费谓词导致，则映射为 409 或既有明确业务码；唯一冲突仍为 409，不得统一伪装为版本冲突。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/orders ./internal/app/subscriptions ./internal/app/coupons -run Revision -count=1`；真实双方言并发需隔离库。

### AC-DATA-002 迁移

**Given** 生产显式关闭自动迁移，新版本含数据库变更。

**When** 备份后独立执行迁移 Job，观察、前滚并验证旧版本读取。

**Then** 迁移按批准顺序执行且可观测，失败不破坏旧版本兼容和备份恢复；服务默认不自动迁移/播种。迁移时长、锁和失败恢复须在隔离演练记录，不能仅以脚本退出 0 宣称生产安全。

**需求映射**：DB-REQ-005

**验证锚点**：`bash scripts/check-migrations.sh`；`go run ./cmd/migrate status`（目标隔离库）及部署/回滚演练。

### AC-DATA-003 数据库设计规范门禁

**Given** 声明式 Schema 为唯一结构源，嵌入 DDL 是其生成副本。

**When** 提交 DDL 变更并执行数据库约定检查。

**Then** 命名、禁止危险 SQL、IF NOT EXISTS、revision、索引/约束前缀、重复索引、FK 顺序、金额/币种类型及嵌入镜像一致性等当前检查全部通过；任一违规非零退出。具体检查项以脚本现行版本为准，不为迎合旧九项叙述绕过新增门禁。

**需求映射**：DB-REQ-005

**验证锚点**：`bash scripts/check-db-conventions.sh`。

### AC-DATA-004 幂等重放

**Given** 使用新建隔离 schema 和具备重置权限的维护 DSN。

**When** 按验证脚本重放 reset、V1 两遍及种子两遍并执行结构/UPSERT 断言。

**Then** 各阶段幂等退出 0，主键无数据库 UUID 默认、金额/时间/币种类型、软删除部分唯一索引、FK 与全部 ON CONFLICT 仲裁目标等断言通过。不得对开发库或共享库执行重置。

**需求映射**：DB-REQ-005

**验证锚点**：`ALLOW_SCHEMA_RESET=1 DATABASE_URL=<新建隔离维护 DSN> bash scripts/dev/validate_schema_replay.sh`；完整输出和数据库标识入测试报告。

### AC-DATA-005 软删除下的业务唯一性

**Given** 组织内同名资源存在未删除或已软删除记录。

**When** 创建同名 username、organization slug 或 site host。

**Then** 活动记录冲突由部分唯一索引拒绝；软删除后允许按当前业务规则重建，不发生意外复活或全局误伤。跨组织同名互不影响，唯一条件与 deleted_at 语义一致。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：核对 `contracts/schema/` 对应部分唯一索引；`bash scripts/check-db-conventions.sh`，并在隔离 PG/MySQL 执行活动/删除/重建用例。

### AC-WEBHOOK-001 投递

**Given** Webhook 订阅已配置，目标出现 5xx、408/429、其他 4xx、410 或超时。

**When** 触发事件并观察重试、死信、告警和人工重放。

**Then** 按 `outbox.yaml` 的退避、抖动、最大次数和状态分类处理；不可重试 4xx/410 不做无意义重试，超限 dead 并告警。人工重放按事件/聚合去重，不产生重复不可逆副作用。 每个 event 的待投递、重试、dead、成功和重放历史可追踪；自定义 ContentType/body 仅接受登记字段和安全模板，签名针对实际发送字节，重放仍按 event_id 去重。

**需求映射**：INFRA-001、INFRA-004、INFRA-005、INFRA-006、INFRA-021

**验证锚点**：`go test ./internal/platform/outbox ./internal/app/webhooks -count=1`；真实接收端验证状态码、超时与重放。

### AC-WEBHOOK-002 签名头与防重放（[outbox](../docs/design/infrastructure/platform.md)）

**Given** 订阅方取得 webhook secret 并收到带时间戳的签名头。

**When** 篡改 body/t、重放 `(t,v1)`、使用窗外时间和错误密钥。

**Then** 平台按登记的 `GuliangIAM-Signature` 契约生成 HMAC；接收侧应校验时间窗和 `(t,v1)` 首次出现，拒绝篡改、过期和重放。平台只负责生成时，接收端验证须由订阅方夹具或联调提供，不能声称平台已替第三方完成。

**需求映射**：INFRA-001、INFRA-003

**验证锚点**：`go test ./internal/infra/webhook ./internal/app/webhooks -run Signature -count=1`；接收侧窗口/重放需外部对端证据。

### AC-OUTBOX-001 事务性 Outbox 与 Worker 可靠投递（ADR-008，[outbox](../docs/design/infrastructure/platform.md)）

**Given** 业务写操作已明确接入 Outbox，需要异步外发。

**When** 提交业务事务并在 worker 成功、失败、重试、超限和租约回收场景检查。

**Then** 业务事实与 outbox 在同一事务写入；至少一次投递下按注册退避和 max_attempts 重试，超限 dead、告警并可人工处置。未接入路径不得由本 AC 推定全覆盖，须按域列清单。

**需求映射**：DATA-AS-001、DATA-WR-001、INFRA-002

**验证锚点**：`go test ./internal/platform/outbox ./internal/platform/auditoutbox -count=1`；真实 PG 验证 SKIP LOCKED、租约和事务回滚。

### AC-OUTBOX-002 请求路径无同步外部调用（ADR-008）

**Given** API 请求触发邮件、短信、Webhook、SCIM 或其他外部投递。

**When** 在请求路径注入外部依赖延迟/故障并扫描同步调用。

**Then** 已纳入 Outbox 的投递由 worker 异步执行，外部慢或不可用不阻塞原请求、不把未投递记为已送达；确需同步协议调用的端点必须在设计中明确豁免，不得借本条掩盖。

**需求映射**：METER-001

**验证锚点**：静态调用链核查 `internal/app/` 与 `internal/transport/`；故障注入 API 测试和 `cmd/outbox-worker` 投递证据。

### AC-OUTBOX-003 消费方幂等（ADR-008）

**Given** 同一事件因重试、崩溃回收或人工重放重复到达。

**When** 消费者多次处理相同 event_id/业务幂等键并检查外部副作用。

**Then** 按 event_id、聚合作用域或自然唯一约束去重，不重复通知、入账或改变终态；去重 TTL 与消费完成记录符合 outbox 契约。外部响应未知时仍需查询/对账，不能宣称至少一次投递等于外部恰好一次。

**需求映射**：DATA-AS-001

**验证锚点**：`go test ./internal/platform/outbox ./internal/app/webhooks -count=1`；各消费者补充重复/乱序集成测试。

### AC-DATA-006 平台内核表齐备

**Given** 全新空库按当前 V1/基线建表。

**When** 检查 outbox、idempotency_keys、encryption_keys 的列、约束、索引和密钥材料边界。

**Then** 三张平台内核表及状态/尝试次数/scope 唯一等约束与 Schema 一致；待执行索引存在，encryption_keys 不含明文私钥或密钥材料列。表清单以当前声明为准，不沿用旧数量叙述。

**需求映射**：DATA-AS-001

**验证锚点**：`bash scripts/check-target-schema.sh`；隔离库查询 pg_catalog/information_schema 与实际约束。

### AC-DATA-007 版本化迁移通道（ADR-022）

**Given** 结构变更只修改 `contracts/schema/*.yaml`。

**When** 运行生成器、检查版本化迁移/回滚和账本，并在隔离库升级。

**Then** 生成器产出迁移、回滚、快照及方言投影，版本顺序、checksum 和账本连续；禁止手改已应用迁移或自建并行账本。生产迁移独立执行、先备份、可观测，服务启动默认不重放。

**需求映射**：DB-REQ-005

**验证锚点**：`python3 scripts/gen_schema.py --check && bash scripts/check-migrations.sh && python3 scripts/check-schema-parity.py`；真实升级另测。

### AC-DATA-008 变更可收敛性

**Given** 对既有表执行兼容扩展或破坏性变更。

**When** 新增列/表/索引、放宽约束，或删除/改类型/重命名/收紧约束。

**Then** 兼容变更由声明生成前向迁移并在目标基线重复验证收敛；破坏性变更按显式评审、旧版本备份、兼容窗口和回滚流程执行，禁止原地改写已应用迁移。具体扩展/收缩步骤以当前开发规范和 ADR 为准。

**需求映射**：DB-REQ-005

**验证锚点**：`python3 scripts/check-schema-parity.py && python3 scripts/gen_schema.py --check`；破坏性变更须隔离库旧→新→旧→新演练。

### AC-MIGRATE-001 迁移全链路 CI 验证（ADR-022）

**Given** CI 和隔离数据库具备完整迁移链。

**When** 执行空库建表、顺序升级、回滚至上版本、再升级和生成物零差异检查。

**Then** 终态与声明 Schema 一致，回滚/再升级通过；DDL、迁移、快照、前端类型及其他生成物零差异。数据库必须满足当前版本与安全能力前置，能力缺失按契约拒绝或受控不可用，不得静默降级 RLS/锁/JSON 等关键语义。

**需求映射**：DB-REQ-005

**验证锚点**：`bash scripts/check-migrations.sh && bash scripts/check-generated-zero-diff.sh`；真实 PostgreSQL 版本与能力探测另记录。

### AC-MIGRATE-002 迁移后约束强制（ADR-022）

**Given** 迁移已在目标库完成。

**When** 扫描 ON CONFLICT 仲裁、部分唯一索引、状态 CHECK、FK ON DELETE 和冗余索引。

**Then** 所有 UPSERT 均有列集合及谓词匹配的唯一仲裁目标；软删除业务唯一性由数据库部分唯一索引保证，非法状态由 CHECK/枚举拒绝，FK 删除行为显式。不得只靠应用预检。

**需求映射**：DB-REQ-005

**验证锚点**：`bash scripts/dev/validate_schema_replay.sh`（隔离库）、`bash scripts/check-db-conventions.sh`、`python3 scripts/check-enums.py`、`python3 scripts/check-fk-coverage.py`。

### AC-RELEASE-001 回滚

**Given** 发布后出现批准口径中的严重错误或登录故障。

**When** 执行应用/配置回滚并观察错误率、健康、迁移兼容和审计。

**Then** 按 runbook 恢复服务并验证关键登录/管理旅程；数据库兼容、审计链和迁移账本可核验。RTO/RPO 只按 `dr.yaml` 对应档位与实测报告判定，旧 L1 数值不得在没有演练时宣称达成。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`python3 scripts/release/check_release_readiness.py`（按参数）、`bash scripts/dev/check-rollback-independence.sh`；真实回滚演练记录。

### AC-RELEASE-002 优雅停机（[runbook.md §1](../docs/operations/runbook.md#1-三探针分离与优雅停机)）

**Given** 实例收到 SIGINT/SIGTERM，滚动更新或缩容开始。

**When** 观察摘流、新请求、在途请求超时、worker 批次释放和连接关闭。

**Then** 停止接收新请求后在批准超时内排空，超时强制退出且可恢复；未完成 worker 批次释放或经租约回收，不永久卡死、不重复产生失控副作用。当前静态证据未确认显式 HTTP Shutdown，须先核实实现，再以真实 SIGTERM 测试关闭该缺口。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：真实进程/容器 SIGTERM 测试与 `go test ./internal/platform/workpool ./internal/bootstrap -count=1`；滚动发布观察。

### AC-DATA-015 仓储 SQL 与 DDL 一致

**Given** 仓储 SQL 位于允许边界，输入为按当前 Schema 重建的隔离库。

**When** 执行静态表/列检查、SQL 参数检查、list/COUNT 一致性检查和全量 PREPARE。

**Then** SQL 引用表、列、类型和参数均可解析，列表与 COUNT 过滤一致；重置只作用于明确 scratch/隔离 DSN，使用其他高优先级 DSN 时必须显式允许重置，防止误删开发库。

**需求映射**：DB-REQ-005

**验证锚点**：`python3 scripts/check-sql-columns.py`；`SQL_CHECK_DSN=<新建隔离库> REQUIRE_SQL_RUNTIME_CHECK=1 python3 scripts/check-sql-runtime.py`；`bash scripts/check-db-conventions.sh`。

## 7. 会话、密钥、幂等、事件与限流

**测试重点**：会话撤销必须覆盖令牌与跨副本传播；密钥不得明文降级；幂等与并发须核对真实副作用。SLO/性能注册表是目标与测量口径，不是本次实测结果。

### AC-SESSION-001 会话状态机

**Given** 会话具有 idle 与 absolute 超时及合法状态机。

**When** 超过任一超时、尝试非法状态迁移或审计状态变化。

**Then** idle/absolute 到期按策略进入对应状态并拒绝使用，活动只重置允许的 idle；absolute 不被持续活动延长。状态迁移合法且可审计，撤销、过期和清理不互相覆盖终态。

**需求映射**：ORG-009

**验证锚点**：`go test ./internal/domain/sessions ./internal/app/sessionpolicy -count=1`；真实请求验证过期和组织覆盖。

### AC-SESSION-002 会话固定防护

**Given** 用户完成认证并将建立新会话。

**When** 登录、权限提升或会话轮换发生。

**Then** 认证后重新生成会话标识并撤销旧会话，防止会话固定；token 仅哈希入库，明文只经安全 Cookie/批准通道。旧 Cookie、缓存投影和跨副本请求不得继续通过权威活性校验。

**需求映射**：AUTH-001

**验证锚点**：`go test ./internal/app/sessions ./internal/app/auth -run "Rotate|Session" -count=1`；真实 PG 与浏览器全入口另测。

### AC-SESSION-003 会话劫持检测

**Given** 会话已有设备/IP 基线，风险信号可识别高风险变化。

**When** 发生指纹、地理位置或 IP 高风险变化并继续请求。

**Then** 按批准的风险策略撤销/降级会话，产生 critical 安全事件并返回 401，不向客户端泄露预期指纹。当前静态证据未确认“变化→撤销+critical”完整闭环，须先核对 RISK/OPEN 状态，不能仅凭登录快照字段判通过。

**需求映射**：RISK-001、RISK-005

**验证锚点**：`go test ./internal/app/risk ./internal/app/auth -run "Risk|Session" -count=1`；高风险变化真实请求夹具仍待验证。

### AC-SESSION-004 注销传播

**Given** 应用登记 back-channel logout URI，会话或用户被登出/撤销。

**When** 触发单点注销、worker 重试、死信和重复事件。

**Then** 向各 RP 投递与该会话/应用匹配的 logout token，事件经 Outbox 持久化；失败按注册表退避，超限 dead 并告警，不静默丢失。重复投递不得造成错误会话清理或跨应用 sid 混用。

**需求映射**：AUTH-033、AUTH-076

**验证锚点**：`go test ./internal/app/auth -run Backchannel -count=1`；真实 RP 接收端与故障重试另联调。

### AC-TOKEN-003 令牌绑定

**Given** access token 绑定 DPoP 密钥或 mTLS 证书。

**When** 资源请求/内省携带不匹配证明、缺失证明或错误证书。

**Then** 绑定校验失败视为无效令牌并拒绝；不得因调用方未带 DPoP 证明、证书链缺失或缓存命中而降级为 Bearer 通过。

**需求映射**：AUTH-024

**验证锚点**：`go test ./internal/app/auth ./internal/platform/dpop ./internal/platform/mtls -count=1`；资源服务器真实 HTTP/mTLS 另测。

### AC-TOKEN-004 内省缓存一致性

**Given** 令牌已撤销或过期，内省缓存可能保留旧 active 结果。

**When** 撤销后立即及缓存故障时调用 introspection。

**Then** 以权威令牌状态和注册的传播上界返回 `active=false`；缓存缺失、过期或故障时回退数据库，不得因缓存故障放行。若当前实现直读数据库，应据实记录“无缓存层”，不虚构缓存命中测试。

**需求映射**：AUTH-026

**验证锚点**：`go test ./internal/app/auth ./internal/app/tokens -run Introspect -count=1`；撤销→内省真实 PG/HTTP 夹具。

### AC-KEY-001 密钥版本与信封

**Given** 敏感字段信封包含 key_id/key_version，多个密钥版本已登记。

**When** 使用不同版本解密、提交未知版本或篡改信封。

**Then** 严格按信封版本选钥，未知/不允许版本返回结构化错误并告警，不逐版本试错；AAD、租户/字段上下文和密文完整性校验失败不得返回明文。

**需求映射**：SEC-008

**验证锚点**：`go test ./internal/platform/crypto -run "FieldEncryptor|Envelope|AAD" -count=1`。

### AC-KEY-002 密钥轮换

**Given** 密钥轮换已批准，存在 current/previous/retired 状态和重加密任务。

**When** 激活新版本、批量重加密、断点重试并尝试提前 retired。

**Then** 重加密幂等、可分批续跑，回退窗口内新旧版本均可解密；旧版本密文未清零或仍处允许验证窗口前不得提前 retired。状态迁移、检查点和删除均审计。

**需求映射**：SEC-008

**验证锚点**：`go test ./internal/platform/crypto -run "Key|Rotate|Envelope" -count=1`；重加密 worker 用隔离数据演练。

### AC-KEY-003 明文降级拒绝

**Given** 敏感字段加密已启用，部署缺少当前有效密钥或提供明文/legacy 密文。

**When** 在任意环境启动、读取或写入敏感字段。

**Then** 缺钥时 fail-fast 拒绝启动，不存在关闭加密后明文写入路径；明文、不受支持 legacy 格式或错误密钥解密均 fail-close。测试只能使用专用测试密钥，不得在仓库或日志泄露真实秘密。

**需求映射**：SEC-008

**验证锚点**：`go test ./internal/platform/crypto ./internal/platform/config -run "MissingKey|Plaintext|WrongKey|Legacy" -count=1`。

### AC-KEY-004 密钥/证书一次性导出的三重闸门（[security-model](../docs/architecture/security-architecture.md)，G8 系列）

**Given** 存在 keys/certs 明文导出端点，调用者可能只有 read/write 或通配权限。

**When** 分别在无 export 权限、合法授权和缓存场景调用，并检查审计/响应头。

**Then** 专属 `keys:export`/`certs:export` 权限独立于 read/write 和通配展开；成功导出写对应审计且组织归属正确，响应 `Cache-Control: no-store`。列表/详情只给脱敏投影，导出明文不进日志、快照或共享缓存。

**需求映射**：SEC-008

**验证锚点**：`go test ./internal/app/keys ./internal/app/certs ./internal/bootstrap -run "Export|Permission" -count=1`；路由权限契约同步核对。

### AC-CRYPTO-001 国密能力缺失即拒绝启动（PRIV-009/DR-004，ADR-031）

**Given** 部署选择 `CRYPTO_PROFILE=gm`，能力探测器可注入缺失项。

**When** 逐一缺失 sm2_sign/sm2_encrypt/sm3/sm4，以及仅缺失 gm_tls。

**Then** `failure_mode=refuse` 的必需能力任一缺失时拒绝启动且不静默回退国际算法；gm_tls 等登记的可降级项按注册表保持服务可用并在健康状态披露 degraded/reasons。正常启动失败与运行期 healthz unavailable 分支分别验证。

**需求映射**：DR-004、PRIV-009

**验证锚点**：`go test ./internal/platform/crypto ./internal/bootstrap -run "AssessProfile|ValidateRuntimeProfile|Healthz|ApplyCryptoProfile" -count=1`；能力位以 `contracts/registries/crypto.yaml` 为准。

### AC-CRYPTO-002 ID Token 的 SM2-SM3 签名与 JWKS 多算法发布（ADR-031）

**Given** 应用明确选择 SM2-SM3 ID Token 签名或国际算法。

**When** 签发、验签并从标准/国密 JWKS 通道选择 kid，尝试跨算法 kid。

**Then** ID Token 使用所选封闭算法；标准 JWKS 只发布国际族，SM2 公钥由独立 gm 端点和 discovery 扩展宣告，kid 前缀区分。跨族/未知 kid 拒绝，标准端点不得混入 SM2 曲线密钥；不得把 opaque access token 或其他 JWT 载体误纳入本 AC。

**需求映射**：AUTH-029、PRIV-009

**验证锚点**：`go test ./internal/app/auth ./internal/infra/jwt ./internal/platform/jwks ./internal/transport/http/api/v1/wellknown -run "SM2|SigningAlgorithm|CrossAlgorithm|JWKS" -count=1`。

### AC-CRYPTO-003 审计链 SM3 篡改定位与算法一致性（RISK-013，ADR-031）

**Given** 审计链指定 `chain_algo=sm3` 或 sha256。

**When** 篡改记录、混用算法并运行只读校验。

**Then** 按链段算法计算摘要并定位具体 chain_seq；同链混用 sha256/sm3 或未知算法必须拒绝，不得静默切换/回落。数据库 CHECK 与平台分派共同拒绝未登记算法，真实 PG 用隔离库验证单点篡改。

**需求映射**：RISK-013

**验证锚点**：`go test ./internal/platform/outbox/providers/audit ./cmd/audit-verify -count=1`；`AUDIT_VERIFY_TEST_DSN=<隔离库> go test ./cmd/audit-verify/... -run TestVerifyChainIntegration -count=1`。

### AC-CRYPTO-004 三类密码学资产形态分离与算法↔材料族一致性（[security-model](../docs/architecture/security-architecture.md)，G8 系列）

**Given** 系统管理随机串凭据、非对称密钥对和 X.509 证书三类资产。

**When** 创建、轮换、读取、导出及跨算法族提交材料。

**Then** 密码/令牌只存规定哈希，密钥/证书材料独立列存储，三类资产不得互相承载明文或密文；算法与 RSA/EC/SM2 材料族由同一判定校验，不匹配返回 422。SAML 等签发/验签链要求证书与密钥配对，读面不串型。

**需求映射**：SEC-008

**验证锚点**：`go test ./internal/platform/crypto ./internal/app/keys ./internal/app/certs -run "KeyFamily|Algorithm|Material|Cert" -count=1`；列族以 Schema 声明核对。

### AC-EVENT-001 领域事件

**Given** 关键写操作产生领域事件并要求统一 Outbox 状态。

**When** 提交事务、取件、成功、可重试失败、超限和 worker 崩溃。

**Then** 事件具备 ID、类型、聚合/租户、发生时间和 schema 版本，与业务事实同事务写入；pending→processing→succeeded/failed/dead 等迁移合法，重试回 pending 时设置 available_at 并清空锁。崩溃后租约超时回收，交出 locked_by，避免永久卡死和无 fence 的双副作用。

**需求映射**：DATA-AS-001、DATA-WR-001、INFRA-022

**验证锚点**：`go test ./internal/platform/outbox -count=1`；事件字段/状态核对 `contracts/schema/00_platform.yaml`、`contracts/registries/outbox.yaml`。

### AC-IDEM-001 统一幂等

**Given** 管理写请求携带规范化 Idempotency-Key。

**When** 同键同体重放并检查首次响应、重放头和副作用。

**Then** 已完成请求返回首次状态/响应并带 `Idempotency-Replayed: true`，不重复业务写入或审计；响应过期后的行为按生命周期契约，不得误删进行中键。

**需求映射**：DATA-AS-001

**验证锚点**：`go test ./internal/platform/middleware -run "Idempotency" -count=1`；真实 PG 验证唯一仲裁与响应恢复。

### AC-IDEM-002 幂等键同键异体冲突（ADR-018）

**Given** 某 Idempotency-Key 已处理或正在处理，请求体 hash 不同。

**When** 携带相同 key、不同 body 提交。

**Then** 返回 409 `conflict`，不进入业务处理、不覆盖首次响应或 request_hash；执行中同键异体同样不得绕过。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/platform/middleware -run "Idempotency.*Conflict" -count=1`。

### AC-IDEM-003 幂等键并发请求恰好一次副作用（ADR-018）

**Given** 至少两个相同 body、相同 key 的请求并发到达。

**When** 同时提交并统计业务事实、审计、Outbox 和外部副作用。

**Then** 唯一约束/事务仲裁保证恰好一个业务执行者，其余等待或重放首次响应；副作用计数为 1，不能仅以 HTTP 200 数量判断。并发未知提交结果由查询和恢复流程处理。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：真实 PG 并发测试 `go test ./internal/platform/middleware` 配合隔离库；当前若无并发夹具，登记待验证而非宣称通过。

### AC-RATE-001 分布式限流（ADR-019）

**Given** 至少两个服务实例共享 Redis/Lua 计数。

**When** 跨实例累计超过配额并注入共享存储故障。

**Then** 集群合计不超发，超限返回 429；计数窗口和原子性与 `limits.yaml` 一致。共享存储不可用执行登记的保守降级，不得无限放行，恢复后计数不得被重复累加。

**需求映射**：SEC-003

**验证锚点**：`go test ./internal/platform/middleware -run "RateLimit_Redis" -count=1`；真实 Redis 双实例故障注入。

### AC-SLO-001 SLO 与错误预算

**Given** 已按 `slo.yaml` 定义分面 SLI、窗口和错误预算。

**When** 查询管理、认证、协议面可用性及登录/令牌成功率、燃尽率和告警。

**Then** 按 28 天滚动窗口和各面成功/排除口径计算，管理、认证、协议目标不得合并成单一可用性数字；健康探针与业务请求区分。没有连续观测数据时只能写“暂无实测基线”，不得以注册表目标宣称达标。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`python3 scripts/check-registry-sync.py --strict`；从目标 Prometheus/监控环境导出 SLI、错误预算和告警记录。

### AC-RATE-002 限流四维取最严与降级（[observability](../docs/architecture/observability.md)）

**Given** 多实例、多维限流和共享存储已配置。

**When** IP、用户、client、端点族任一超限，并使 Redis 故障。

**Then** 任一维度超限按最严策略拒绝，429 与 Retry-After/IETF 头完整；认证、管理只读及其他面的降级按 observability 矩阵执行，认证高风险路径不得无限放行。参数只来自登记的环境/ limits 契约。

**需求映射**：SEC-003、SEC-012

**验证锚点**：`go test ./internal/platform/middleware -run "RateLimit" -count=1`；故障注入与响应头实测。

### AC-RATELIMIT-001 多实例分布式限流一致（ADR-019，SEC-003）

**Given** 至少两个实例共享同一认证限流计数。

**When** 同一来源请求被分配到不同实例并超过单组配额。

**Then** Redis/Lua 原子计数使集群总通过量不超过该组限额，超限统一 429；窗口过期和 TTL 一致，单实例本地桶不能绕过集群总量。

**需求映射**：SEC-003、SEC-012

**验证锚点**：`go test ./internal/platform/middleware -run "MultiInstanceConsistency|RateLimit_Redis_TTL" -count=1`；双实例端到端复压。

### AC-RATELIMIT-002 共享存储故障保守拒绝（ADR-019，[observability](../docs/architecture/observability.md)）

**Given** Redis 不可用，认证、令牌、密码重置等高风险请求持续到达。

**When** 超过本地保守容量并检查管理只读与告警。

**Then** 无法确认共享配额时认证/高风险操作按矩阵 fail-close 或保守拒绝，不得无限放行；管理只读若允许 fail-open 必须可观测且不扩大安全豁免，恢复后告警解除有记录。

**需求映射**：SEC-003、SEC-012

**验证锚点**：`go test ./internal/platform/middleware -run "FailClose|DeniedWrites" -count=1`；Redis 断连/恢复演练。

### AC-EVENT-002 Outbox 事件幂等与崩溃恢复（[outbox](../docs/design/infrastructure/platform.md)）

**Given** 同一聚合事件被重放、重复领取，worker 在 processing 中崩溃。

**When** 等待租约回收并统计消费次数和业务副作用。

**Then** event_id/聚合去重保证同事件仅一个有效执行，去重 TTL 按 outbox 注册表；崩溃后租约超时回 pending、释放旧 owner，新 worker 可恢复。外部副作用无法靠重试保证恰好一次时，以幂等键、查询和对账闭环。

**需求映射**：DATA-AS-001

**验证锚点**：`go test ./internal/platform/outbox -run "MultipleWorkers|Lease|Timeout" -count=1`；双实例 kill-worker 崩溃测试待执行。

### AC-SLO-002 API 延迟与压测刻度（[observability](../docs/architecture/observability.md) / PERF）

**Given** 性能测试环境、数据分布和请求组合已定义。

**When** 按批准的稳态模型采样，记录 P50/P99、错误率、资源饱和和依赖耗时。

**Then** 性能阈值只引用 [non-functional.md](requirements/non-functional.md) 与经批准的发布基线；报告不得混用 L1 数据库刻度、L2 API 压测和生产 SLO，也不得用空路径或剔除 Argon2id/MFA/DB/审计后的结果代替端到端认证。当前无本批压测报告，结论保持待验证。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：按 `contracts/registries/slo.yaml` 和测试计划执行 L2/L3 压测；报告须含环境、数据集、预热、并发、分位算法和原始结果。

## 8. 管理控制台与前端治理

**测试重点**：页面可达、写操作可完成、错误可理解和权限不泄露是最低要求；前端隐藏只改善体验，所有安全结论以后端授权、脱敏和租户隔离为准。

### AC-FE-001 管理页面覆盖所有后端域

**Given** 已发布后端业务域、前端路由和导航登记可枚举。

**When** 逐模块比对菜单、路由、页面与可操作资源，访问非导航详情页。

**Then** 每个纳入发布范围的管理域有可达页面或经书面批准的豁免/内部端点理由；菜单、路由、面包屑和非导航登记一致，不得静默缺页。实验性适配器是否豁免由产品逐项裁决。

**需求映射**：FE-014、FE-017

**验证锚点**：`python3 scripts/check-frontend-coverage.py && python3 scripts/gen_frontend_registry.py --check`；逐域浏览器清单。

### AC-FE-002 暗色模式

**Given** 用户选择 light/dark/system，系统主题偏好可变化。

**When** 切换主题、刷新首帧并改变 OS 配色。

**Then** 全部颜色经 `--gl-*` 令牌联动，无漏改硬编码；system 实时跟随，偏好持久化并在首帧前应用且不阻塞交互。

**需求映射**：FE-002

**验证锚点**：`pnpm --dir web test --run theme-store`；`python3 scripts/check-token-parity.py`；浏览器检查首帧和对比度。

### AC-FE-003 国际化

**Given** 语言包含 FE-003 登记的语言和独立 auth 命名空间。

**When** 切换语言、新增用户可见 key、格式化日期/数字/货币并检查缺失翻译。

**Then** 各语言键集合与命名空间解析一致，选择可持久化；格式化使用 Intl/当前 locale，不改变业务值。键齐全不代表人工翻译完整，zh-CN/zh-TW/en 真实语义和其他语言回退须分别记录。

**需求映射**：FE-003

**验证锚点**：`python3 scripts/check-i18n-keys.py && python3 scripts/gen-help-locales.py --check`（如适用）；组件与语言切换 E2E。

### AC-FE-004 前端权限控制非安全边界

**Given** 用户缺少某权限点，直接访问菜单、按钮和 API。

**When** 渲染页面并绕过前端调用后端。

**Then** 无权菜单/入口不渲染而非仅禁用；后端对每个请求独立鉴权，越权按 403/404 契约拒绝。不得把前端 PermissionGuard、隐藏按钮或路由守卫当作安全边界。

**需求映射**：FE-004

**验证锚点**：`pnpm --dir web test --run PermissionGuard`；`python3 scripts/check-permission-keys.py`；后端越权 API 测试。

### AC-FE-005 会话空闲超时提醒

**Given** 组织存在生效的 idle/absolute 会话策略，用户持续或停止活动。

**When** 临近 idle、继续操作、超过 absolute、修改策略并超时。

**Then** 前端读取服务端生效策略并显示可取消提醒，活动只重置 idle；absolute 不延长，策略变更以服务端返回为准。超时后安全跳登录并保留可验证的返回目标，不把本地计时当作服务端会话有效性。

**需求映射**：FE-005、ORG-009

**验证锚点**：`pnpm --dir web test --run session-store`；浏览器假时钟/真实会话测试与后端策略 API。

### AC-FE-006 401 全局拦截与并发去重

**Given** 多个并发请求同时收到 401，可能正在刷新会话。

**When** 全局拦截器处理并发失效并完成或放弃刷新。

**Then** 只触发一次会话失效/刷新 single-flight，不重复弹窗、跳转或并发 refresh；失败后进入一致登录态，不循环重试。所有用户可见提示纳入 i18n。

**需求映射**：FE-006

**验证锚点**：`pnpm --dir web test --run http.test`；浏览器并发 401 场景。

### AC-FE-007 主题编辑器

**Given** 主题编辑器加载令牌白名单和当前组织/用户主题。

**When** 编辑、预览、保存、导入导出并提交非法颜色、越界值或 CSS 注入构造。

**Then** 只允许白名单 `--gl-*` 令牌，非法值、`url(`、`expression(` 等危险构造被拒，不能注入任意脚本/CSS；预览/对比可用，导入导出可复现且不污染系统默认或其他租户。

**需求映射**：FE-007

**验证锚点**：`pnpm --dir web test --run ThemeEditor`（若无专属测试则记录缺口）；`python3 scripts/check-token-parity.py`；安全浏览器验证。

### AC-FE-008 个人中心

**Given** 已登录用户进入个人中心，可管理本人资料、密码、MFA、会话和设备。

**When** 修改资料/密码、解绑 MFA、撤销会话并尝试访问他人资源。

**Then** 只能操作本人资源，他人/跨租户按 404 防枚举；改密、MFA 解绑等高风险操作要求 step-up/重新认证。撤销后会话立即失效，安全事件和设备信息不泄露他人数据。

**需求映射**：FE-008

**验证锚点**：`pnpm --dir web test --run Account`；本人/他人 API 越权与 step-up 集成测试。

### AC-FE-009 系统信息页面

**Given** 有权用户和无权用户访问系统信息页及数据 API。

**When** 读取版本、构建、能力、数据库/迁移信息并检查敏感字段。

**Then** 展示值来自服务端运行期事实而非硬编码，不包含密钥、令牌、连接串口令或敏感配置；无权请求返回 403 且不返回部分数据。

**需求映射**：FE-009

**验证锚点**：页面/API 浏览器验证与响应脱敏检查；当前无专属组件测试时记录待验证。

### AC-FE-010 全部登录方式的前端组件

**Given** 系统已发布密码、OTP、MFA、WebAuthn/Passkey、扫码、设备码、Face ID 和联邦等登录方式。

**When** 逐方式完成成功、过期、重复提交、限流、取消和联邦回跳异常。

**Then** 每种已声明支持的方式有可达组件和可操作错误反馈；一次性凭据不在界面持久化或写日志，回跳目标经白名单。未纳入发布或外部未验证的方式须明确标识，不得用同一通用登录页假装全部闭环。

**需求映射**：FE-010

**验证锚点**：目标登录组件测试（LoginSigninForm、LoginQrcodeCard、SamlCallbackPage 等）；真实 IdP/设备浏览器 E2E。

### AC-FE-011 文件上传

**Given** 头像和资源具有上传入口，服务端配置大小/类型/存储策略。

**When** 上传合法、超限、伪造 MIME、可执行脚本/SVG，并取消上传。

**Then** 前后端均校验且服务端为权威，绕过前端不能上传危险内容；进度和取消可用，取消不残留对象，返回稳定对象引用而非本地路径或凭据。

**需求映射**：FE-011

**验证锚点**：`pnpm --dir web test --run ImageCropUpload`；服务端上传边界与对象存储清理集成测试。

### AC-FE-012 可折叠侧边栏导航

**Given** 控制台主框架含可折叠侧边栏和多级导航。

**When** 折叠/展开、刷新、键盘遍历、恢复层级并启用 reduced-motion。

**Then** 状态持久化，键盘可聚焦并通过悬停/焦点获得完整标签；刷新后导航状态合理恢复，不依赖鼠标才能到达菜单，动画尊重 prefers-reduced-motion。

**需求映射**：FE-012

**验证锚点**：组件测试与浏览器键盘/响应式 E2E；检查本地存储状态。

### AC-FE-013 统一全局样式规范

**Given** 页面包含表单分区、空状态、加载和页面过渡。

**When** 遍历同族页面并在 reduced-motion 下核对。

**Then** 分区标题、说明和错误位一致；空状态使用统一组件并给出下一步，加载/错误不呈现为空白页；动画降级不丢失信息。

**需求映射**：FE-013

**验证锚点**：`pnpm --dir web test --run FormSection`；`python3 scripts/check-ui-wiring.py` 与页面人工/视觉清单。

### AC-FE-014 CAS 单点登出控制台入口

**Given** CAS 单点登出页面和 `POST /auth/cas/logout` 可用。

**When** 携带白名单内外 service、重复登出且无活动会话。

**Then** 仅允许白名单回跳，外部 service 不得形成开放重定向；重复/无会话登出保持幂等成功语义，不重复终止其他会话，落地页为允许目标或 CAS 登录页。

**需求映射**：FE-014

**验证锚点**：`pnpm --dir web test --run CasLogout`；后端 CAS 路由和重定向安全测试。

### AC-FE-015 会话 transcript 查看器

**Given** 会话 transcript 有读取端点和查看器。

**When** 有权用户分页查看，无权/跨租户用户请求同一会话。

**Then** 有权用户可加载消息并分页/虚拟滚动，服务端脱敏凭据、令牌和未批准个人信息；越权或跨租户返回 404，不通过错误差异泄露会话存在性。

**需求映射**：FE-015

**验证锚点**：`pnpm --dir web test --run EntryTranscript`；后端租户与脱敏集成测试。

### AC-FE-016 独立支付二维码页

**Given** 独立支付二维码页可在非宿主浏览器打开。

**When** 展示二维码、切换标签可见性、到达终态、刷新并重进页面。

**Then** 二维码和轮询只读服务端订单，状态由服务端状态机裁决；隐藏时暂停、终态停止，刷新后恢复服务端状态，不产生重复支付或本地推断的成功。

**需求映射**：FE-016

**验证锚点**：`pnpm --dir web test --run OrderPay`（若无专属测试记录缺口）；支付沙箱浏览器 E2E。

### AC-FE-017 密码重置的应用上下文

**Given** 密码重置链接携带应用上下文，账户存在或不存在。

**When** 分别提交找回请求、使用无效上下文并比较响应/时序。

**Then** 应用上下文只影响品牌和展示，不参与账户定位；两类响应和状态一致，不构成账号枚举，无效上下文回落默认品牌而不泄露应用信息。

**需求映射**：FE-017

**验证锚点**：`pnpm --dir web test --run ForgotPassword`；后端防枚举响应与时延对比测试。

### AC-FEGOV-001 设计令牌单一来源

**Given** 视觉常量集中在登记的 `--gl-*` 令牌和主题镜像。

**When** 扫描 TSX/CSS 字面颜色、未登记令牌和动画媒体查询。

**Then** 不存在违规行内/十六进制色值，新令牌先在单一来源声明；reduced-motion 覆盖过渡与动画。门禁例外必须显式登记，不得局部绕过。

**需求映射**：FE-013

**验证锚点**：`python3 scripts/check-token-parity.py`。

### AC-FEGOV-002 导航单一事实源

**Given** 菜单集中在单一 menuGroups 事实源，页面和权限已登记。

**When** 新增页面、渲染无权菜单并检查面包屑和分组。

**Then** 菜单项含 key/label/icon 且 routeKeys 覆盖路径，面包屑由导航派生；无权项不渲染，组内全隐藏时分群隐藏。

**需求映射**：FE-001、FE-012

**验证锚点**：`pnpm --dir web test --run menu`；`python3 scripts/gen_frontend_registry.py --check`。

### AC-FEGOV-003 菜单一致性门禁

**Given** 菜单、路由、i18n 和 CI 门禁已接入。

**When** 提交菜单/路由/可见文案变更，包含动态拼接 key。

**Then** 菜单 key、分组覆盖和 nav 键检查通过；全量 `t('...')` 字面 key 在各语言包存在，失败逐条列出。动态键不得静默漏检：按现行规则短路并计数输出。

**需求映射**：FE-001、FE-003

**验证锚点**：`python3 scripts/check-i18n-keys.py && python3 scripts/check-registry-sync.py --strict && python3 scripts/gen_frontend_registry.py --check`。

### AC-FEGOV-004 国际化覆盖

**Given** 用户可见文案分布于各页面和 help 命名空间。

**When** 新增文案、切换语言并制造缺失 key。

**Then** 所有语言包的同名键检查通过；开发模式显式暴露缺失，不静默空白。真实翻译覆盖、help 生成回退和占位文案另按内容审查，不以键存在替代语义验收。

**需求映射**：FE-003

**验证锚点**：`python3 scripts/check-i18n-keys.py`；`python3 scripts/check-descriptions-responsive.py` 及 help 生成零差异（适用时）。

## 9. API 错误、幂等与三面边界

**测试重点**：应用、OAuth/OIDC、SCIM 和 AI 数据面的响应契约分别验证；幂等重放先于乐观锁，三面路由、限流、指标和审计可独立枚举。

### AC-API-001 错误码命名空间分离

**Given** 应用错误与协议错误分属不同命名空间。

**When** 扫描生产 Go 源码并在各 API 面触发错误。

**Then** 业务端点使用 `internal/platform/errors`/注册表错误码，不手写未登记 code；协议码只出现在对应协议面，废弃或未登记名称不得存在。错误包装保留分类与 `%w`，不得自造无状态错误。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`python3 scripts/check-errors.py && bash scripts/check-error-response.sh`；`go test ./internal/platform/errors ./internal/transport/http/route -count=1`。

### AC-API-002 统一响应封装

**Given** 所有应用错误和列表经统一序列化出口。

**When** 触发校验、拒绝、冲突、依赖和内部错误。

**Then** 错误体为当前统一的 error/code/message/details 与 requestId/traceId 结构，requestId 与响应头一致且可检索；不泄露堆栈、SQL、内部路径或秘密。列表 items/page/total 稳定，total 与过滤一致。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/transport/http/route -count=1 && bash scripts/check-error-response.sh`。

### AC-API-003 幂等与乐观锁

**Given** 写接口启用幂等，可编辑资源支持 ETag/If-Match。

**When** 同键同体、同键异体、过期 If-Match，以及键与 If-Match 同时出现。

**Then** 同键同体重放首次响应且不新增业务/审计/revision；异体 409；首次请求版本冲突 412 并返回当前 revision。组合场景先查幂等：已完成同体重放不再校验 If-Match，异体先 409；首次 412 将键记 failed 且不缓存成功体，允许新 If-Match 重试。If-Match:* 仅明确声明接口可用。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/platform/middleware -run Idempotency -count=1`；`go test ./internal/app/subscriptions -run Revision -count=1`；真实 PG 验证键状态。

### AC-API-004 契约与路由同源

**Given** OpenAPI 由路由声明生成，受保护路由有权限和资源派生信息。

**When** 运行生成零差异、路由契约和高风险写接口检查。

**Then** 提交的 OpenAPI 与生成结果一致，每条受保护路由有 x-permission；所有权转让、组织删除、批量删除、全量导出和退出模拟等高风险写按契约返回 audit_id。禁止手改生成段。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`python3 scripts/gen_openapi.py --check && bash scripts/check-openapi-contract.sh && python3 scripts/check-route-resource-derivation.py`。

### AC-API-005 API 三面可分离

**Given** 路由带 Surface， surfaces.yaml 登记管理/认证/协议家族。

**When** 枚举三面并分别触发限流、错误、指标和审计查询。

**Then** 每条 Surface 非空、合法且与路径判定一致；三面独立限流且可叠加，防枚举生效；OAuth/SCIM 错误不套管理信封，401/429 头完整；指标带 surface，records.surface 为闭集且可聚合，不接受客户端伪造。

**需求映射**：COMM-001

**验证锚点**：`go test ./internal/bootstrap -run TestSurfaceContract -count=1 && python3 scripts/check-surface-registry.py`；真实请求/Prometheus/SQL 分面取证。

### AC-COV-014 Dashboard 统计口径与租户隔离

**Given** 审计、用户、登录和 Provider 数据已产生，统计时间范围、时区和过滤条件明确。

**When** 请求总量、Provider 分布、MFA 覆盖率和按小时登录热力图，核对跨租户、空数据、时区切换和重复查询。

**Then** 各统计使用登记的 COUNT/GROUP BY/FILTER/时间桶口径并与明细对账；当前页合计不得冒充全量汇总。查询强制租户、权限和时间范围，缓存键含租户/过滤条件，跨租户只允许批准的不可逆汇总。DB 故障返回明确错误或受控降级，不得用零值冒充真实统计。

**状态说明**：目标验收，未执行。

**需求映射**：INFRA-007、INFRA-008、INFRA-009、INFRA-010

**验证锚点**：`go test ./internal/app/dashboard -count=1`；隔离 PG 构造已知数据集执行 SQL 对账，MySQL 按 OPEN-API-36 的受控能力边界验证。

### AC-COV-016 Gateway、Agent、MCP 与 Form 基础资源 CRUD

**Given** 管理员具备各资源写权限，Gateway Server/Site、Agent、MCP Server、Form 的租户和关联配置有效。

**When** 创建、查询、更新、删除、分页、重复名称/端点、跨租户 ID 和依赖删除。

**Then** 各资源 CRUD、列表和状态/配置字段按当前 DTO 与 Schema 工作，非法枚举、URL、工具绑定或表单定义返回 422；重复唯一键 409，跨租户 by-id 404，删除有依赖时执行预检或明确级联。secret/访问令牌不明文回显，写操作审计并处理 revision/重复提交；Agent 高级 ping/events/stream 不包含在基础 CRUD 结论内，目标态差距见 OPEN-API-83。

**状态说明**：目标验收，未执行。

**需求映射**：INFRA-015、INFRA-016、INFRA-017、INFRA-018

**验证锚点**：`go test ./internal/app/gateway ./internal/app/agents ./internal/app/mcpservers ./internal/app/forms -count=1`；四类资源 HTTP 契约与租户矩阵。

## 10. 商业、支付与退款

**测试重点**：金额由服务端重算，状态只沿注册边迁移；回调验签、金额/商户/订单核对、幂等和乱序是一组条件。渠道不支持的操作必须显式失败，对账差异不得被自动改写成成功。

### AC-COMM-001 订单状态机（COMM-002/003）

**Given** 用户对可售产品下单、支付、取消，订单状态与迁移表已登记。

**When** 执行合法/非法迁移、取消已支付订单和同键重复下单。

**Then** 状态仅沿 `state-machines.yaml` 合法边推进，非法迁移如取消后再支付返回 409 并审计；已支付取消必须先走退款，不直接改终态。同 Idempotency-Key 重放不重复建单，订单归属和金额由服务端校验。 用户订单查询仅返回本人及本租户授权范围内订单，by-id、分页和导出不得泄露他人订单。

**需求映射**：COMM-002、COMM-003、COMM-005

**验证锚点**：`go test ./internal/app/orders ./internal/domain/orders -count=1`；状态注册表一致性与 PG 并发另测。

### AC-COMM-002 订阅状态族（COMM-008/009）

**Given** 订阅存在开通、试用、续费、逾期、取消和到期。

**When** 创建及推进订阅，提交缺失/倒置起止时间和非法状态。

**Then** 状态集与合法迁移以注册表和 CHECK 为准，统一拼写和 expired 终态；开始/结束时间满足业务约束，结束晚于开始。重复回调/续费和并发修改不得产生双重账期或覆盖更新。 Plan 的 Monthly/Yearly、独占标记及价格关联须在创建/更新时校验，重复或冲突计划不得破坏既有订阅。

**需求映射**：COMM-008、COMM-009、COMM-006

**验证锚点**：`go test ./internal/app/subscriptions -run "Subscription|Revision" -count=1 && python3 scripts/check-enums.py`。

### AC-COMM-003 支付回调签名验证（INFRA-003/[outbox](../docs/design/infrastructure/platform.md)）

**Given** 支付渠道异步回调到达，渠道密钥和订单映射已配置。

**When** 提交错误签名、重复事件、乱序事件和合法回调。

**Then** 验签失败拒绝且不入账、不迁移状态并记安全事件；通过后核对商户、金额、币种、订单和回调来源，重复事件返回幂等结果。乱序按事件时间与状态机仲裁，不得从终态回退；外部响应未知进入查询/对账。

**需求映射**：COMM-010、INFRA-003

**验证锚点**：`go test ./internal/app/payments ./internal/app/orders ./internal/app/transactions -count=1`；真实渠道/回调签名和退款须按 Provider 沙箱联调，Dummy 网关不得作为生产证据。

### AC-COMM-004 金额精度（DECIMAL(19,4)）

**Given** 订单、支付、退款、价格等金额字段参与计算和展示。

**When** 创建、优惠、税费、部分退款和舍入。

**Then** 定点金额列为 DECIMAL(19,4)，币种 VARCHAR(3)，禁止浮点累计；计算、舍入、优惠和币种精度规则显式且一致，不隐式截断。服务端不信客户端价格，跨币种不得直接相加。

**需求映射**：COMM-002、COMM-007、COMM-010、COMM-011

**验证锚点**：`bash scripts/check-db-conventions.sh`；`go test ./internal/app/orders ./internal/app/payments ./internal/app/coupons -count=1` 金额边界用例。

### AC-COMM-005 支付幂等与对账（[outbox](../docs/design/infrastructure/platform.md) 双轨收敛）

**Given** 同一支付请求或回调重复，本地业务幂等键和统一 idempotency 表已接入。

**When** 重复提交、回调重投并运行渠道/本地对账。

**Then** 按可信租户、scope、request_hash 和业务唯一键收敛，不重复扣款/入账；双写期字段一致，收敛后按登记口径退化。对账核对渠道流水与本地金额/状态，差异生成批次告警；对账不篡改终态，处置留痕并执行双人复核。

**需求映射**：COMM-010、COMM-011

**验证锚点**：`go test ./internal/app/payments ./internal/app/orders ./internal/app/transactions -count=1`；真实渠道/回调签名和退款须按 Provider 沙箱联调，Dummy 网关不得作为生产证据。

### AC-COMM-006 交易与退款状态（COMM-011/012/013）

**Given** 交易类型和状态已注册，原支付存在可退余额。

**When** 创建 payment/refund/cancellation，推进状态并并发部分退款。

**Then** 类型/状态限于注册表与 CHECK，退款以 transaction_type=refund 表达；累计退款不超过原支付，超额/并发返回明确 conflict 或业务错误，不超退。退款成功联动订单/订阅按状态机处理，失败不得记为已退款。

**需求映射**：COMM-011、COMM-012、COMM-013

**验证锚点**：`go test ./internal/app/payments ./internal/app/orders ./internal/app/transactions -count=1`；真实渠道/回调签名和退款须按 Provider 沙箱联调，Dummy 网关不得作为生产证据。

### AC-COMM-007 优惠券使用计数并发（COMM-004）

**Given** 优惠券剩余次数接近耗尽，多个订单并发核销或取消。

**When** 至少两个请求同时核销，随后重复取消/回补。

**Then** 原子条件更新保证不超发，恰好允许声明数量成功，其余 409/明确业务冲突；计数与核销记录可对账。取消回补幂等，重复取消不重复增加次数。

**需求映射**：COMM-004

**验证锚点**：真实 PG/MySQL 并发核销测试；`go test ./internal/app/coupons ./internal/infra/postgres/coupons -count=1`。

### AC-PAY-001 渠道配置与发起支付（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 渠道配置为 active 且环境/商户正确，订单与金额已由服务端确认。

**When** 发起 Charge 并接收渠道结果。

**Then** 调用所选渠道并保存 channel_order_no、尝试和状态；请求金额、币种、商户和订单一致。渠道失败、超时或 UNKNOWN 不得直接记为成功，密钥不以明文返回或入日志。

**需求映射**：COMM-010、PROV-006

**验证锚点**：`go test ./internal/app/payments ./internal/app/orders ./internal/app/transactions -count=1`；真实渠道/回调签名和退款须按 Provider 沙箱联调，Dummy 网关不得作为生产证据。

### AC-PAY-002 回调五阶段管线（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 渠道回调报文通过初步来源校验并进入五阶段管线。

**When** 执行正常回调及回执存储失败、审计/Outbox 失败等路径。

**Then** 只有全部一致性条件通过才将 payments 置 succeeded、回执置 accepted 并写 Outbox；任一步失败按事务/阶段设计保留可重试状态，不得业务成功而回执/事件丢失。

**需求映射**：COMM-010

**验证锚点**：`go test ./internal/app/payments ./internal/app/orders ./internal/app/transactions -count=1`；真实渠道/回调签名和退款须按 Provider 沙箱联调，Dummy 网关不得作为生产证据。

### AC-PAY-003 回调幂等（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 相同渠道回调报文或渠道事件 ID 已处理。

**When** 再次 POST 同一回调并检查响应、回执状态和业务副作用。

**Then** 返回渠道可接受的成功/重复响应，回执标记 duplicated 或等价幂等状态，不重复入账、发货、激活或写重复业务事件。

**需求映射**：COMM-010

**验证锚点**：`go test ./internal/app/payments -run CallbackPipeline -count=1`。

### AC-PAY-004 并发退款超额拦截（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 同一 payment 有多个并发退款请求，累计金额超过可退余额。

**When** 同时提交全部退款并检查锁内校验、状态和流水。

**Then** 未超余额的请求可成功，超额请求在锁内被拒并返回 `payment_refund_exceeds_balance` 或现行登记等价错误；不得出现负可退余额或重复退款。真实 K 并发须用隔离 DB/渠道模拟验证。

**需求映射**：COMM-011

**验证锚点**：`go test ./internal/app/payments -run Refund -count=1`；K 并发真实库夹具待补证据。

### AC-PAY-005 UNKNOWN 状态收敛（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** Charge 或渠道查询返回 unknown/网络超时。

**When** 保存 UNKNOWN 尝试并运行 Query Worker 至渠道给出终态。

**Then** payments 保持处理中，attempt 记录 unknown；查询在注册周期/批次内收敛为 succeeded/failed，重复查询和乱序结果不回退终态。超过对账窗口仍未知时告警并进入人工/对账，不臆测成功。

**需求映射**：COMM-010

**验证锚点**：`go test ./internal/app/payments -run QueryWorker -count=1`；真实渠道超时/未知结果联调。

### AC-PAY-006 未激活渠道拒绝（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 渠道配置处于 draft、disabled 或未完成激活。

**When** 尝试使用该渠道 Charge。

**Then** 返回 `payment_channel_not_activated` 或现行登记等价错误，不调用真实渠道、不创建成功支付；激活必须满足配置、密钥和状态迁移前置并审计。

**需求映射**：COMM-010

**验证锚点**：`go test ./internal/app/payments ./internal/transport/http/api/v1/payments -run "Channel|Draft" -count=1`。

### AC-PAY-007 渠道密钥轮换（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 渠道配置使用信封加密，encryption_keys 新增版本。

**When** 轮换到新版本并读取/调用渠道，检查 sealed key_version。

**Then** 新版本可解密、旧密文按轮换窗口可读，调用成功后配置密文版本按当前重加密/更新机制推进；明文密钥不入库、日志或审计，旧版本提前删除不得导致支付不可用。

**需求映射**：COMM-010、PROV-009、SEC-008

**验证锚点**：`go test ./internal/platform/crypto ./internal/app/payments -run "Envelope|ChannelConfig|Rotation" -count=1`。

### AC-PAY-008 对账差异双人复核（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 对账批次已分类差异并进入人工处置。

**When** 一人提交 resolved，再尝试自审、同一人复核或越权审批。

**Then** 处置与复核为不同主体，权限 `pay-recon-items:approve` 等按路由契约校验；状态、证据、处置人和复核人可查，records/Outbox 同事务写入。自审、重复决定和越权拒绝。

**需求映射**：COMM-010

**验证锚点**：真实 PG 执行 `go test ./internal/app/payments -run ReconciliationApproval -count=1`（需隔离 DSN/测试门控）。

### AC-PAY-009 回调金额一致性（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 回调金额、币种或商户与本地 payment/order 不一致。

**When** 执行回调一致性阶段并检查入账和状态。

**Then** 返回 `payment_consistency_mismatch` 或现行登记等价错误，不入账、不推进成功状态，保留回执与安全/对账事件供调查；不得通过四舍五入掩盖币种或金额差异。

**需求映射**：COMM-010

**验证锚点**：`go test ./internal/app/payments -run CallbackPipeline -count=1`。

### AC-PAY-010 已支付订单取消前置退款（[design/commerce/payment.md](../docs/design/commerce/commerce.md)）

**Given** 已支付订单仍有未完成退款，用户尝试取消。

**When** 调用订单 cancel 并检查订单、支付和退款状态。

**Then** 返回 `payment_refund_required` 或现行等价错误，订单不得直接取消为已退款；完成退款后按状态机允许的路径取消并审计，重复取消保持幂等。

**需求映射**：COMM-002、COMM-003、COMM-011

**验证锚点**：`go test ./internal/app/orders -run CancelOrder -count=1`。

## 11. ReBAC、IGA、WLI 与风险会话

**测试重点**：对象关系、临时授权和工作负载身份均须校验租户、有效期、scope 与审计；外部联邦和真实 KMS/Issuer 互操作单独验证，不能把内存求值器当作完整分布式授权系统。

### AC-REBAC-001 ReBAC check API 与延迟出口（REBAC-001，ADR-024）

**Given** 命名空间、关系类型和元组已写入，check/write/expand/batch/list 入口可用。

**When** 直接、继承、组展开和非法命名空间/关系/主体调用 check。

**Then** 合法关系得到正确 allow/deny，未注册或非法输入返回 invalid_argument 并审计；环和深度受控，ReBAC deny 覆盖 Casbin allow，引擎故障 fail-close。延迟目标只在批准的 L2 数据集和并发模型下测量，旧 P99 数值不直接作为 SLO。 组嵌套以既有 groups 表为主体来源，元组仅保存 subject_relation，不得复制出第二套组成员事实或因环/深层嵌套绕过展开限制。

**需求映射**：REBAC-001、REBAC-002、REBAC-003、REBAC-004

**验证锚点**：`go test ./internal/app/rebac -count=1`；真实 PG、规模与 P99 报告另需提供。

### AC-REBAC-002 Zookie 一致性与对象共享撤销（REBAC-002/005）

**Given** 关系变更产生 zookie，用户或管理员撤销对象共享。

**When** 携 zookie 写后读、使用旧/伪造令牌、撤销后 check，并跨组织共享。

**Then** 有效 zookie 保证写后读快照一致，伪造/过期令牌拒绝；撤销后下一次 check 立即按策略拒绝，双向枚举分页正确。跨组织共享受租户策略和审计约束，不得借关系元组绕过 ORG-004。

**需求映射**：REBAC-002、REBAC-005

**验证锚点**：真实 PG 执行 `go test ./internal/app/rebac -run "Zookie|Revocation" -count=1`；多副本一致性另测。

### AC-IGA-001 JIT 时间窗授权与到期回收（IGA-003/004）

**Given** JIT/JEA 经审批产生明确开始/结束、范围和回收策略。

**When** 窗口内外访问、超范围请求、到期、重复扫描和回收失败重试。

**Then** 窗口内仅按声明范围授权且临时身份/审计可区分，超范围 403；到期或提前撤销回收角色、凭据/会话等登记产物，重复扫描无重复副作用，失败重试并告警，未完成不得宣称已回收。

**需求映射**：IGA-003、IGA-004

**验证锚点**：`go test ./internal/app/iga -run "ExpireWorker|JIT" -count=1`；隔离 PG 运行 worker runtime 测试。

### AC-IGA-002 审批式提权与特权会话隔离（IGA-010）

**Given** 特权访问经过申请、多级审批、时限授予和 PAM 生命周期。

**When** 未审批/拒绝请求、批准会话、到期、越权操作和重复审批。

**Then** 未批准不产生特权会话并返回 403；批准后会话有独立标记、最小权限和到期限制，特权操作审计/告警，到期自动回收。PAM 凭据柜、会话录制和 Impersonate 分别验收，不能相互替代。 PAM 凭据保险柜中的秘密仅在批准会话和时限内可取用，读取/轮换/归还全程审计；保险柜、会话录制与 Impersonate 不得相互替代。

**需求映射**：IGA-002、IGA-004、IGA-010、IGA-008

**验证锚点**：`go test ./internal/app/iga -run "PAM|Privileged|ApproveAccess" -count=1`；真实会话录制/外部连接器另验。

### AC-WLI-001 Service Account 一等主体（WLI-001）

**Given** 组织创建 service account 并绑定角色/组，拥有独立凭据和生命周期。

**When** 非交互认证、API 调用、轮换/禁用/删除、预检及交互式登录。

**Then** SA 作为非人主体审计可区分，权限受租户和 scope 限制；轮换保持声明的 client identity 并吊销旧令牌，删除前预检关联授权/凭据。SA 不得登录交互式 UI，禁用/删除后凭据立即失效。

**需求映射**：WLI-001

**验证锚点**：`go test ./internal/app/workload ./internal/app/auth -run "ServiceAccount|Account|PasswordLogin" -count=1`。

### AC-WLI-002 OIDC 联邦信任与短期凭据（WLI-002/003）

**Given** 外部 OIDC issuer、JWKS、audience、subject 白名单和组织绑定已登记。

**When** 联邦断言换发，测试 aud/iss/sub 不匹配、JWKS 轮换、过期和长效凭据。

**Then** 仅完整匹配的信任候选可换发，拒绝写审计/Outbox；令牌 scope/act 收敛，有效期符合 WLI-003（默认不超过 1 小时），不签发无边界 refresh。静态长效 key 仅经审批保留并强制轮换，真实外部 issuer 互操作另验。 身份池将已验证的外部主体映射到登记角色/权限集并作为授权出口，映射缺失、冲突、禁用或越权扩权时拒绝并审计。

**需求映射**：WLI-002、WLI-003、WLI-005、WLI-004

**验证锚点**：`go test ./internal/app/auth ./internal/app/workload -run "RFC8693|Federation|TokenExchange|Trust|TTL" -count=1`。

### AC-RISK-001 风险分级决策与 step-up 联动（RISK-005）

**Given** 风险规则已版本化，low/medium/high/critical 决策映射和静态认证策略生效。

**When** 在各登录通道制造 medium/high/critical 信号，并执行申诉/复核。

**Then** 按配置分别放行、step-up、加固 MFA 或拒绝并通知；不得降低既有静态策略，所有通道一致。决策可解释、版本可追踪，申诉/复核使用带 revision 的工作流并审计，规则灰度/回滚不覆盖历史决策。 规则版本须可灰度、可回滚，变更全程审计，历史决策保留当时版本与解释。

**需求映射**：AUTH-105、RISK-005、RISK-006

**验证锚点**：`go test ./internal/app/risk -count=1`；真实 PG 执行 risk runtime 测试，外部 IP 信誉服务另联调。

### AC-RISK-002 会话并发策略与强制下线（RISK-007/008）

**Given** 组织配置会话并发策略，管理员具有独立权限、step-up 和目标范围。

**When** 超限登录、单会话/组织级批量强制下线并刷新/内省旧令牌。

**Then** 按拒新/踢旧策略执行并通知；被撤会话及适用 refresh/access token 在注册传播上界内失效，批量结果准确且按目标 organization 解析。批量操作限速、独立授权、step-up 和审计，不得误撤其他租户。 撤销传播时延须按 RISK-012 采集分位指标并纳入 SLO/告警，跨副本缓存与数据库权威状态分别记录。 会话内持续评估按 RISK-009 对风险变化执行降级、要求 step-up 或吊销，信号不可用时按登记策略 fail-close，不得只在登录时评估。

**需求映射**：RISK-007、RISK-008、RISK-012、RISK-009

**验证锚点**：`go test ./internal/app/sessions ./internal/app/risk -run "Revoke|DeleteSession|Governance" -count=1`；跨副本传播实测。

### AC-RISK-003 审计哈希链与完整性校验（RISK-013）

**Given** 审计链持续写入并定期锚定，审计员有只读权限。

**When** 运行完整性校验、跨租户校验、篡改和锚定验证。

**Then** 单点篡改可定位，校验只读且跨租户被拒；链头/尾快照和外部锚点可独立验证，链构建失败不阻塞业务写入，初始化/轮转可重放。与 AC-AUDITCHAIN-001/002 共用证据，不重复建立第二套链规则。

**需求映射**：RISK-013

**验证锚点**：`go test ./internal/app/risk ./internal/platform/outbox/providers/audit -run "Audit|Chain|Anchor" -count=1`；真实 PG/CLI 证据。

### AC-COV-020 ReBAC Why 溯源与 Watch 订阅

**Given** 关系元组、组继承和命名空间已存在，调用者有 check/Why/Watch 权限。

**When** 请求 Why 路径、写入/删除元组并观察 Watch，覆盖环、深度、无路径、断线重连和跨租户订阅。

**Then** Why 返回可解释的命中关系、继承链或拒绝原因，但不泄露无权限的对象/主体；环和超深路径受控终止。Watch 仅发送本租户授权变更，事件顺序/游标可恢复，断线重连不遗漏已确认游标后的变更，重复事件由消费端去重。非法命名空间和跨租户订阅拒绝并审计；进程内 Watch 不得被宣称为跨中间件分布式日志。

**状态说明**：目标验收，未执行。

**需求映射**：REBAC-006、REBAC-007

**验证锚点**：`go test ./internal/app/rebac -run "Why|Watch|Check|Cycle|Depth" -count=1`；真实流订阅、断线重连和租户隔离测试。

### AC-COV-021 ReBAC 命名空间模型版本与迁移

**Given** 命名空间和关系定义以 JSON 表示，模型版本、校验器和迁移门禁已接入。

**When** 提交合法新版本、非法关系/循环定义、重复版本和跨租户模型引用，并执行回滚或灰度。

**Then** 模型 JSON 经 Schema/关系闭包校验后版本化保存，重复版本幂等或冲突，非法定义不得覆盖现行模型；迁移可追踪且与元组数据兼容，旧版本决策可解释。跨租户 model/enforcer 引用拒绝，发布、回滚和刷新失败审计，缓存不得出现半新半旧混合决策。

**状态说明**：目标验收，未执行。

**需求映射**：REBAC-010

**验证锚点**：`go test ./internal/app/rebac ./internal/infra/postgres/rebac -count=1`；`python3 scripts/check-schema-parity.py` 及隔离 PG 模型迁移/回滚验证。

### AC-COV-022 访问评审 Campaign 全生命周期

**Given** Campaign 的 scope 模板、评审人、due_at 和逾期策略已配置，目标权限快照已生成。

**When** 创建、启动、逐项批准/拒绝、转办、逾期、重复决定和提前结束。

**Then** 评审范围与评审人权限匹配，申请人不能评审越权范围；决定写审计并驱动登记的保留/撤销动作，重复提交幂等或 409。到期按策略通知、升级或自动处置，部分失败不得标记全部完成；撤销失败可重试、告警并保留未完成状态，跨租户 campaign 和 by-id 访问 404。

**状态说明**：目标验收，未执行。

**需求映射**：IGA-001

**验证锚点**：`go test ./internal/app/iga -run "Campaign|Review|Access" -count=1`；隔离 PG 到期 Worker、权限撤销与审计/Outbox 集成。

### AC-COV-023 SoD 双时机与全写入路径校验

**Given** SoD 互斥规则已启用，用户已有冲突角色/权限，申请、角色变更、SCIM 和同步器入口可用。

**When** 在申请和实际角色变更时提交冲突组合，绕过 UI 直接调用 SCIM/同步器，并重试并发授权。

**Then** 申请和角色变更执行同一 SoD 裁决，冲突拒绝且不产生部分授权；SCIM、同步器和批量导入不得绕过。规则变更版本化并审计，豁免须独立审批、限时且可追溯；并发授予不能形成互斥组合，拒绝和覆盖结果写审计。

**状态说明**：目标验收，未执行。

**需求映射**：IGA-005

**验证锚点**：`go test ./internal/app/iga ./internal/app/scim ./internal/app/syncers -run "SoD|Sod" -count=1`；跨入口 HTTP/集成冲突矩阵。

### AC-COV-024 CAEP/SSF 事件签名、投递与重放

**Given** 已注册 SSF Receiver、流、签名密钥和投递策略，风险/会话事件可生成 CAEP 载荷。

**When** 创建/更新/删除流，投递会话撤销、凭据变化等事件，模拟重复、乱序、签名错误、接收端 5xx 和重放。

**Then** 事件按 RFC 8935/8936 与接收方 profile 签名、编码和投递，接收方鉴权、iss/aud、jti 和时效校验失败即拒绝。Outbox 重试和死信保证可恢复，重复 jti 不产生重复撤销，乱序事件不得让旧状态覆盖新状态；密钥轮换、流管理和人工重放审计，跨租户接收方隔离。

**状态说明**：目标验收，未执行。

**需求映射**：RISK-010

**验证锚点**：`go test ./internal/platform/ssf ./internal/app/sessions ./internal/app/risk -count=1`；真实或模拟 SSF 接收端联调、重放与故障恢复。

### AC-COV-026 SPIFFE 命名映射与 SVID 边界

**Given** 身份池、Service Account 和联邦信任的命名规则已批准。

**When** 为不同租户/主体生成并解析 `spiffe://` 映射，尝试名称碰撞、跨租户伪造和不受支持的 SVID 声明。

**Then** 映射确定、可文档化且包含受控租户/主体边界，相同输入稳定生成同一名称，不同租户不得碰撞；解析失败或越界名称拒绝。该映射不等于已完成 SPIFFE SVID 签发/验证，未实现的 SVID 能力明确标为契约预留，不得凭字符串格式通过联邦认证；映射变更审计。

**状态说明**：目标验收，未执行。

**需求映射**：WLI-006

**验证锚点**：`go test ./internal/app/workload ./internal/app/auth -run "SPIFFE|Subject|Federation" -count=1`；命名样例、跨租户碰撞和外部 SVID 验证矩阵。

## 12. 组织域、扩展执行、计量与区域隐私

**测试重点**：组织树和域名不得突破租户边界；Action 沙箱、配额、区域驻留和 DSAR 均需真实故障/外部环境证据。计量以业务事实和去重键为准，隐私擦除不得破坏审计链。

### AC-B2B-001 组织树策略继承（B2B-001/002）

**Given** 多级组织树及主题、安全策略、注册项的继承/覆盖/锁定已配置。

**When** 创建/移动子组织、修改父级锁定项、预览生效策略并构造环/孤儿/非法父节点。

**Then** 树深度、环、孤儿和父级合法性受控；继承、覆盖、锁定结果与预览一致，父级锁定项子级不能修改（403）。委派仅在子树 scope 内有效，不改变资源租户归属，所有变更审计。 委派管理员的授予与收回按子树 scope 过滤，跨子树操作拒绝并审计，收回后缓存和后续请求立即按授权策略生效。

**需求映射**：B2B-001、B2B-002、ORG-008、ORG-009、B2B-003

**验证锚点**：`go test ./internal/app/organizations ./internal/app/b2b -run "PolicyInheritance|Organization|Tree" -count=1`；真实 PG 继承解析与跨子树越权。

### AC-B2B-002 企业域名认领与 SSO 发现（B2B-004/005）

**Given** 企业提交域名认领并配置 DNS TXT，可能已验证、过期或属于另一组织。

**When** 验证域名、周期续验、移除 TXT、以该域邮箱发现 SSO，并制造多组织冲突。

**Then** 一次性可过期 TXT、全局唯一归属和续验生效；未验证/失效域名不得自动路由 IdP，冲突按显式仲裁并审计。已验证域才进入 SSO 发现，发现响应限流且不泄露组织存在性，跨租户管理返回 404。 入站 OIDC 联邦还须校验 issuer/JWKS/audience、subject 白名单和组织映射；已验证域名可自动归属组织并路由多个已配置 IdP，首选不可用时按登记策略回退，发现响应始终不泄露组织存在性。

**需求映射**：B2B-004、AUTH-094、AUTH-096、AUTH-097、AUTH-098

**验证锚点**：`go test ./internal/app/b2b ./internal/transport/http/api/v1/b2b -run "Domain|Claim|SSO|Tenant" -count=1`；真实 DNS 与企业 IdP 联调。

### AC-EXT-001 Actions 沙箱资源限额（EXT-002）

**Given** Action 挂载于已声明触发点，CPU/内存/时长和失败策略已配置。

**When** 执行正常脚本、超时、超内存、资源耗尽和沙箱逃逸用例。

**Then** 限额真实生效且指标可观测；超时/内存越界按触发点 fail-close/fail-open 策略处理，安全触发点默认拒绝。主链路事务一致性不被沙箱破坏，沙箱版本升级有回归和审计。

**需求映射**：EXT-001、EXT-002、EXT-004

**验证锚点**：`go test ./internal/app/actions -count=1`；容器/WASM 隔离与资源限制另做安全测试。

### AC-EXT-002 Actions 密钥注入与出站白名单（EXT-003）

**Given** Action 声明密钥引用和出站域名白名单。

**When** 运行时读取密钥、访问允许/拒绝域名、轮换密钥并检查日志。

**Then** 密钥仅运行时注入且不出现在配置明文、日志、事件或错误；非白名单出站被阻断并产生安全审计，空白名单默认全拒。白名单和密钥变更审计，轮换后按传播策略生效。

**需求映射**：EXT-003

**验证锚点**：`go test ./internal/app/actions -run "Whitelist|Proxy|Dispatch" -count=1`；密钥注入与轮换需真实运行时夹具。

### AC-METER-001 用量计量事件管道（METER-001/002）

**Given** 至少三类计量指标已定义，事件来自已确认的认证、令牌、支付或 AI 等业务事实。

**When** 产生成功、失败、重复、乱序、迟到和跨账期事件并聚合重跑。

**Then** 失败执行不计量；事件含租户、时段、指标、数量、资源和去重键，按 METER-003 去重。聚合重跑幂等，退款/冲正/迟到保留原始事件和调整记录，指标定义版本可解释，跨区域仅汇聚去标识聚合。 跨区域汇聚只接收不可逆的去标识聚合，不发送邮箱、手机号、姓名、原始 IP、令牌或可反推个人的明细。

**需求映射**：DATA-MT-001、METER-001、METER-003、METER-002、METER-005

**验证锚点**：`go test ./internal/app/metering -count=1`；Outbox/PG 集成与对账报告。

### AC-METER-002 租户配额与超限处置（METER-004）

**Given** 租户配额绑定套餐/计划，软/硬阈值、宽限和超限策略已声明。

**When** 用量达到阈值、并发越过配额、变更套餐并检查运行时请求。

**Then** 软阈值告警，硬阈值按配置拒绝新会话、降级或只读；策略/配额拒绝使用 403 `forbidden`，平台容量故障才用 503。配额变更即时生效并审计，计数与计量管道一致；尚未接入运行时拒绝的路径必须按 OPEN 状态验证，不得仅凭 domain 函数判通过。  套餐到隔离强度、限流配额和备份频率的映射按 ORG-019 逐项核对，套餐变更只调整已声明策略，不绕开租户隔离或备份保留要求。

**需求映射**：COMM-008、METER-001、METER-004、ORG-020、ORG-019

**验证锚点**：`go test ./internal/domain/metering ./internal/app/aigateway -run "Quota|TenantQuota" -count=1`；真实运行时配额与并发扣减待验证。

### AC-DR-001 RTO/RPO 三档演练（DR-002，[non-functional §6.2](requirements/non-functional.md)）

**Given** L1/L2/L3 故障场景、备份和恢复环境已准备。

**When** 执行实例故障、数据库主库故障和数据损坏恢复，计时并核对数据/审计/密钥。

**Then** 按 `dr.yaml` 对应 RTO/RPO 硬闸判定，实测从故障到业务验证完成计时；恢复后迁移账本、审计链、数据一致性和密钥可用。记录环境、备份点、WAL 连续性、差值和整改；未达标登记 OPEN/缺陷，不改目标。

**需求映射**：DR-002、DR-005

**验证锚点**：按 `docs/operations/backup-and-dr.md` 与 `scripts/release/rehearse_v1_restore.py`（如适用）执行真实隔离演练并归档报告。

### AC-DR-002 区域桶与数据面驻留（DR-001）

**Given** 多区域拓扑、租户区域归属、控制面/数据面和密钥路由已声明。

**When** 在区域内读写、尝试跨区域复制/访问、断开控制面并检查故障扩散。

**Then** 个人数据在声明区域存储处理，未授权跨区域访问/复制默认拒绝并审计；控制面只保存必要注册/套餐/路由元数据。控制面故障时数据面仅按批准策略降级，区域故障不无条件扩散；真实拓扑未验证前不得宣称驻留或跨境阻断。  shared/bridged/dedicated 三档隔离强度及 dedicated 区域绑定按 ORG-016 与部署契约验证，档位变更不得静默改变既有租户的数据归属。

**需求映射**：DR-001、PRIV-010、ORG-016

**验证锚点**：区域中间件/守卫测试 `go test ./internal/transport/http/middleware ./internal/platform/regions -count=1`；真实多区域网络、复制和故障切换需外部环境证据。

### AC-PRIV-001 DSAR 处置时限与擦除边界（PRIV 域，[data.md §3.2](requirements/data.md) / [non-functional §5.2](requirements/non-functional.md)）

**Given** DSAR 工作台受理访问、更正、冻结、可携、撤回或擦除请求，存在法定期限和法律保全。

**When** 导出/审批/执行擦除，注入部分失败、逾期和保全例外。

**Then** 按 PRIV-001 与 lifecycle 的 30 天处置目标跟踪至完成，访问/导出校验身份、 scope、状态和下载时效；擦除先处理认证材料，再匿名化直接标识并保留必要审计骨架，链不断裂。搜索、缓存、对象、导出和备份按策略处理，部分失败不得关闭请求，拒绝/例外/逾期均审计。

**需求映射**：PRIV-001

**验证锚点**：`go test ./internal/app/privacy ./internal/transport/http/api/v1/privacy -count=1`；真实隔离库、派生数据与 30 天计时流程另验。

### AC-PRIV-002 同意版本与冷静期（PRIV 域，[non-functional §5.2](requirements/non-functional.md)）

**Given** 用户同意记录版本化，擦除请求设冷静期和二次确认。

**When** 更新同意版本、在冷静期撤回擦除、期外再次确认并尝试关闭强制同意。

**Then** 同意含版本、时间、范围且历史可追溯；冷静期内撤回可恢复并审计，期外执行不可逆擦除前必须二次确认。安全通知等强制类同意不可被普通开关关闭；若当前无冷静期实现，保留缺口而不是以 OAuth consent 测试替代。

**需求映射**：PRIV-001

**验证锚点**：`go test ./internal/domain/consents -count=1`；擦除冷静期撤回需专门实现/测试与真实工作流证据。

### AC-COV-025 Vanity 登录域名、ACME 与主机头防混淆

**Given** 组织已完成域名认领，DNS、证书自动化和 Vanity 路由配置就绪。

**When** 绑定域名、申请/续期证书、发送伪造 Host、未验证域名和错误租户回调。

**Then** 仅已验证且归属明确的域名可启用 Vanity 登录；证书签发/续期失败不得把流量切到错误或默认租户，Host 与组织/应用映射严格校验，未知或混淆 Host 拒绝且不泄露其他租户登录配置。证书和私钥按密钥契约保存，重复申请幂等，到期/失败告警，绑定、切换和删除审计。

**状态说明**：目标验收，未执行。

**需求映射**：B2B-006

**验证锚点**：`go test ./internal/app/b2b ./internal/app/certs ./internal/transport/http/middleware -run "Domain|ACME|Host|Vanity" -count=1`；测试域名 DNS/ACME 与真实 Host/TLS 联调。

### AC-COV-027 BYOK/HYOK 区域密钥主权

**Given** 租户 KMS/HSM、密钥区域、访问策略和跨区域路由已批准并配置。

**When** 创建/轮换/解密跨区域数据，撤销 KMS 权限、使密钥不可用并尝试跨区域导出密钥材料。

**Then** 密钥材料留在租户批准的 KMS/HSM，不跨区域传输，加解密路由到密钥所在区域；跨区域请求默认拒绝并审计，密钥不可用时字段解密/启动 fail-close，不回落平台明文或较弱算法。旧密文在批准轮换窗口可恢复，吊销后不可解密；当前运行链尚未完成 BYOK/HYOK 接入，目标验收未执行，差距关联 OPEN-API-39。

**状态说明**：目标验收，未执行。

**需求映射**：DR-003

**验证锚点**：未来执行 `go test ./internal/domain/crypto ./internal/infra/postgres/crypto ./internal/platform/crypto` 及真实 KMS/HSM 故障、区域和轮换演练；OPEN-API-39。

## 13. AI 网关验证场景（REQ 映射待核定）

**测试重点**：新 SRS §18 未设独立 AI REQ 编号；以下保留原 AC 作为发布风险与验证场景，不得借用 METER/INFRA 编号扩义。真实上游、流式计量和跨副本配额另行取证。

### AC-AIGW-001 OpenAI 协议面兼容（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** OpenAI SDK/兼容客户端、已启用 alias 和上游配置可用。

**When** 调用 OpenAI Chat Completions，覆盖成功与上游错误。

**Then** 响应结构、状态码、模型/alias 映射和 usage 符合已登记兼容边界；请求 ID、密钥脱敏、租户和用量记录正确。未声明的 OpenAI 能力不得因路径相似而宣称支持。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway ./internal/transport/http/api/v1/aigateway -run "OpenAI|Chat" -count=1`；真实上游 SDK 联调。

### AC-AIGW-002 Anthropic 协议面兼容（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** Anthropic SDK 或 Messages 客户端和对应上游可用。

**When** 调用 Anthropic 原生 messages 及已登记兼容路径。

**Then** 请求/响应符合 Anthropic Messages 约定，system/content/tool/usage 和错误映射不丢失；外部版本差异单独记录，不能由 converter 单测替代真实 SDK。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway -run "Anthropic" -count=1`；真实 Anthropic 兼容上游联调。

### AC-AIGW-003 请求幂等重放（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** AI 数据面的幂等挂载范围和请求 key 规则已明确。

**When** 相同 Idempotency-Key 重放 Chat Completions，包括流式和响应未知场景。

**Then** 仅在正式声明启用幂等的路径返回首次结果和 `Idempotency-Replayed: true`，不得重复调用产生额外计费；流式、客户端断连和上游结果未知须有明确恢复口径。若协议面刻意豁免，应在契约中说明并改用业务去重键验收。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/platform/middleware ./internal/app/aigateway -run "Idempotency|Chat" -count=1`；真实 HTTP 重放与用量核对。

### AC-AIGW-004 配额限流（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** API Key 的 RPM/TPM、租户配额和超限策略已配置。

**When** 在一秒及跨窗口发送超过限额的请求，并检查用量。

**Then** 超限按协议数据面错误返回 429 与 Retry-After，不转发超额上游调用；成功/拒绝/失败用量不混淆，配额事件审计。旧“60 RPM/61 次”仅在配置确为 60 时作为测试数据，不是统一阈值。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway -run "Quota|RPM|TPM" -count=1`；Redis 多副本真实压测。

### AC-AIGW-005 路由故障转移（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** 同一路由配置多个 provider，健康状态和熔断可注入。

**When** 令优先 provider 熔断/超时，发起请求并观察 failover、用量和审计。

**Then** 仅对可重试错误按策略故障转移，避免重复非幂等副作用；路由记录实际 provider/failover_from，熔断和半开恢复正确。全部上游失败返回明确错误，不把备用成功记成原 provider 可用。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/domain/aigateway ./internal/app/aigateway -run "Health|Circuit|Failover|Route" -count=1`；真实上游故障注入。

### AC-AIGW-006 跨协议面适配无语义损失（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** OpenAI、Anthropic、Gemini 等已声明协议面共享 canonical 模型，alias 指向异构上游。

**When** 跨协议发送文本、工具、多模态和流式请求并比较语义。

**Then** 字段映射保留角色、内容、tool call/result、finish reason 和 usage；不支持的能力显式报错而非静默丢弃。跨协议错误和流事件符合各自契约，具体支持矩阵以路由/模型登记为准。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway -run "Convert|Canonical|Gemini|SSE" -count=1`；各协议 SDK 联调。

### AC-AIGW-007 已撤销 API Key 拒绝（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** AI API Key 已撤销、禁用、过期或属于错误租户。

**When** 使用该 Key 调用数据面并尝试访问其他租户资源。

**Then** 撤销/禁用/过期 Key 返回 401 和登记的 `ai_api_key_revoked` 或对应状态错误，不进入上游；跨租户 alias/provider 返回防枚举 404，管理读接口不回传明文 key。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway ./internal/transport/http/api/v1/aigateway -run "APIKey|Revoked|Tenant" -count=1`。

### AC-AIGW-008 跨租户隔离（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** 组织 A/B 各有 API Key、provider 和 alias。

**When** 用 A 的 key/管理身份访问 B 的 alias、usage、health 和 by-ID 资源。

**Then** 数据面和管理面均按可信 organization 过滤，跨租户解析失败并返回 404，不泄露模型、用量、健康或密钥信息；缓存键包含租户，平台 scope 例外须独立授权和审计。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway ./internal/transport/http/api/v1/aigateway -run "Tenant|Foreign" -count=1`；PG RLS/显式谓词回归。

### AC-AIGW-009 tool/MCP 调用闭环（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** alias 允许 tool，MCP Server 已注册工具且执行权限/脱敏策略生效。

**When** 发起 tool_choice=auto 的多轮调用，覆盖无绑定、参数分片、工具错误和敏感结果。

**Then** 模型 tool_use 被完整聚合，网关按授权调用 MCP，结果回传继续推理；无绑定/越权工具不执行，结果和日志脱敏，外部失败不伪造成工具成功。重复 tool call 不得产生危险的重复副作用。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway -run "Tool|MCP" -count=1`；真实 MCP Server 联调。

### AC-AIGW-010 流式透传（[design/ai-gateway/README.md](../docs/design/ai-gateway/ai-gateway.md)）

**Given** 客户端请求 stream=true，上游支持 SSE。

**When** 正常流、首 token 延迟、心跳、客户端断开和上游中断。

**Then** SSE 事件按协议透传/转换，心跳和终止事件正确；首 token、总时长、中断和 usage 可观测。客户端断开/上游失败不得重复计费或留下悬挂 worker，流式用量按批准口径汇总。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`go test ./internal/app/aigateway -run "Stream|SSE" -count=1`；真实上游断流与网络代理测试。

## 14. 架构、用户、应用、Provider 与页面契约

**测试重点**：架构门禁只证明依赖/声明约束；用户、应用和 Provider AC 还需真实授权、脱敏和事务审计。最后核对所有稳定 AC 均有且仅有一个三级标题。

### AC-ARCH-001 分层依赖零违规（layers §8.2.2，9 规则）

**Given** 全仓 Go 生产代码和分层规则脚本可用。

**When** 执行分层及模块边界检查，查看阻塞与 informational 规则。

**Then** 当前 Rule 1–5、9 等阻塞项违规为 0；Rule 6/7/8 按脚本现行定义报告或提示，不得为通过而修改规则/基线。IAM 核心 UoW 不反向依赖 AI/Commerce，另执行严格模块边界。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`bash scripts/check-layers.sh && bash scripts/check-module-boundaries.sh --strict`。

### AC-ARCH-002 Platform 边界纯净（layers §7.1 B2）

**Given** `internal/platform/` 生产代码包含共享横切能力。

**When** 扫描 import 和共享接口例外。

**Then** 不得违规 import app/infra/transport/domain 具体包；登记的共享接口或维护例外必须在允许清单内。Platform 不成为绕过分层的业务域，前端 barrel 边界辅助检查按现行规则执行。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`bash scripts/check-layers.sh`；`python3 scripts/check-app-barrel-imports.py`（如适用）。

### AC-ARCH-003 状态列闭集（开发规范 §3.2，命名裁决 N15）

**Given** Schema、状态注册表和 enumset 为状态闭集事实源。

**When** 扫描状态列、注册值、Go enumset 和前端枚举。

**Then** 状态列命名符合现行例外清单，每个状态机合法值只在 `state-machines.yaml` 唯一登记并同步生成；前后端闭集一致，未知值不得静默通过。新增状态先改声明与迁移，再改业务逻辑。

**需求映射**：无直接逐号 REQ（通用安全/数据/性能/AI/架构约束；RTM 不强行关联）

**验证锚点**：`python3 scripts/check-enums.py && python3 scripts/check-registry-sync.py --strict`；`go test ./internal/platform/enumset -count=1`。

### AC-USER-001 用户 CRUD 与状态机（USER-001/002/021）

**Given** 管理员具备 users:write，目标用户和内置管理员状态明确。

**When** 创建、查询、更新、删除用户及按组织过滤，重复用户名、非法字段、自删/删内置管理员。

**Then** 成功响应脱敏，分页/搜索/排序稳定；重复标识 409，非法字段 422，跨租户 by-ID 404，删除保护返回 403。写操作与 records 同事务记录 actor/目标/结果，禁用/删除后的会话联动按安全状态验证。 用户交易记录与 OAuth consent 子资源仅允许本人或有权管理员查询，分页和租户过滤不得泄露他人交易、client、scope 或授权时间。 管理员设置用户密码必须走独立授权端点，校验目标租户与密码策略，使既有会话/令牌按安全策略失效并写审计；不得借用用户资料更新绕过该流程。

**需求映射**：USER-001、USER-002、USER-021、USER-019、USER-020、USER-017

**验证锚点**：`go test ./internal/app/users ./internal/transport/http/api/v1/users -count=1`；真实 PG 唯一约束与租户测试。

### AC-USER-002 身份绑定与凭证子资源（USER-006/007/009/011）

**Given** 用户存在，调用者有 users:write，身份/凭证/角色/组资源属于同租户。

**When** 绑定/解绑外部身份、更新凭证、轮换 Access Secret、整体替换角色/组并重放。

**Then** `(provider_id,subject)` 唯一，重复绑定 409，跨租户子资源 404；整体替换不得接受越权角色/组或导致自我提权。Access Secret/凭证仅创建时返回一次或按批准流程展示，读接口只有 Set/Masked；解绑最后登录身份等业务保护生效，所有变更审计。 身份整体替换与 Access Key/Secret 轮换按同事务、同租户和防提权规则处理，替换后旧绑定/旧密钥按策略失效，重放不得产生重复身份或有效旧凭据。

**需求映射**：USER-006、USER-007、USER-009、USER-011、USER-008、USER-010

**验证锚点**：`go test ./internal/app/users -run "Identity|Credential|Role|Group|Access" -count=1`；路由与脱敏门禁。

### AC-USER-003 MFA 方法与偏好（USER-012/013/015/016）

**Given** 目标用户存在，管理员有 MFA/角色/组管理权限。

**When** 查询、重绑、删除 MFA、设置首选方法并替换角色/组，覆盖冷却期和跨租户 ID。

**Then** 重绑注册 ceremony 与冷却期生效，删除/重置按策略撤销相关会话；首选方法和角色/组整体替换即时生效、写审计且防止越权提权。读接口不返回 TOTP secret、恢复码或其他明文。 MFA 方法整体替换须逐项校验同租户归属、至少保留策略要求的可用因素，并防止并发替换造成全部因素意外丢失或越权启用。

**需求映射**：USER-012、USER-013、USER-015、USER-016、USER-014

**验证锚点**：`go test ./internal/app/users -run "MFA|Preferred|Role|Group" -count=1`；会话撤销与脱敏 API 测试。

### AC-APP-001 应用 CRUD 与凭据（APP-001/002/003/005）

**Given** 管理员有 applications:write，应用和 client 状态明确。

**When** 创建/更新/删除/查询应用、轮换 secret、提交 redirect URI 或 client_secret_jwt、删除有依赖应用。

**Then** 创建 secret 仅一次性返回且随后单向哈希存储，读接口掩码；重复 client_id 409，非法 redirect URI/永久非目标认证方式 422，不得保存或静默归一化。删除预检返回关联摘要并阻止不安全删除，全部写操作审计且租户隔离。 org+app slug 公共解析只返回登录所需安全投影，无效或跨租户 slug 按防枚举规则拒绝。

**需求映射**：APP-001、APP-002、APP-003、APP-005、APP-010、APP-004

**验证锚点**：`go test ./internal/app/applications -count=1`；`go test ./internal/transport/http/api/v1/applications -count=1`。

### AC-APP-002 DCR 与导入导出（APP-006/007/009）

**Given** DCR/管理端或导入导出入口已启用，调用者权限和客户端元数据明确。

**When** 动态注册/管理、提交 private_key_jwt 或 client_secret_jwt、导入含 secret 配置并导出。

**Then** DCR 校验 redirect URI、元数据和 JWKS；private_key_jwt 缺 JWKS 拒绝，client_secret_jwt 作为永久非目标以 invalid_client_metadata 拒绝且不创建。注册 secret/管理令牌一次性返回、仅存哈希；导入不接受 secret 字段，导出不含 secret/私钥，操作审计。

**需求映射**：APP-006、APP-007、APP-009

**验证锚点**：`go test ./internal/app/applications -run "DCR|Import|Export" -count=1`；RFC 7591/7592 外部客户端联调。

### AC-PROV-001 Provider 注册与健康（PROV-001/002）

**Given** 调用者有 providers:write，Provider kind、密钥和健康检查已注册。

**When** 创建/更新/删除、测试连接、查看健康、提交托管 kind 和注入一致性 worker 失败。

**Then** 配置、能力和 secret 字段按 kind 校验，托管 LDAP/验证码/Face ID 等走专用入口；测试连接不得把任意响应视为认证成功或泄露 secret。健康 degraded 不改变授权/认证决策，一致性证据失败回滚，全部写操作审计。 验证码、通知和 Face ID 配置分别按其专用 kind/渠道契约校验并脱敏，测试消息或连接不得把外部失败记为健康成功；统一入口与专用入口的委托边界以 provider-kinds 注册表为准。

**需求映射**：PROV-001、PROV-002、PROV-004、PROV-007、PROV-008、SEC-009、SEC-010、SEC-011、PROV-003

**验证锚点**：`go test ./internal/app/providers -count=1`；真实厂商连接和密钥轮换另联调。

### AC-FE-018 页面↔API 契约（FE-001/004/006/010）

**Given** 控制台页面发起列表、筛选、排序、详情和表单请求。

**When** 逐页面核对方法/路径、参数、响应字段、422 反馈、权限入口与写后刷新。

**Then** 方法和路径命中已声明路由，筛选 key 与排序白名单有效；字段级错误可定位/聚焦，写操作可提交、防重复、显示结果并刷新。页面和行操作受权限保护，无权不渲染；后端仍独立鉴权，跨租户数据不残留。

**需求映射**：FE-001、FE-004、FE-006、FE-010

**验证锚点**：`python3 scripts/check-ui-wiring.py && python3 scripts/check-frontend-coverage.py && python3 scripts/check-http-methods.py`；目标页面组件测试与关键旅程浏览器 E2E。

### AC-COV-008 用户 Excel 批量导入导出

**Given** 管理员具备用户导入/导出权限，文件大小、行数、列映射和租户范围已确定。

**When** 导入合法、重复、部分非法、跨租户角色/组及公式注入样本，并导出筛选后的用户。

**Then** 导入逐行报告成功/失败，部分成功不得返回全量成功；重复标识按唯一性和幂等规则处理，非法行不写入，角色/组必须同租户且不能提权。导出只含授权字段并脱敏，公式型单元格按安全文本处理，大数据量分页或任务化且不越出租户；重复上传不产生重复用户，导入导出及结果计数审计。

**状态说明**：目标验收，未执行。

**需求映射**：USER-003、USER-004

**验证锚点**：`go test ./internal/app/users -run "Import|Export|Excel" -count=1`；合成 Excel 的 HTTP 上传、错误报告与导出内容检查。

### AC-COV-009 Impersonate 授权、时限与退出

**Given** 平台管理员或获批 scope 主体拟模拟目标用户，理由、时限及 step-up/scope 要求明确。

**When** 开始、使用模拟会话、退出、过期/撤销后继续使用及跨租户目标尝试。

**Then** 仅 AC-PERM-005 的有效平台 scope 和显式授权可铸发模拟会话；会话带 impersonation 标记、主体/目标/理由和到期时间，权限不超过目标用户，不执行未批准的高风险操作。退出恢复原管理员会话，过期、撤销和跨租户目标 fail-close；开始、退出、拒绝及关键操作审计。

**状态说明**：目标验收，未执行。

**需求映射**：USER-005

**验证锚点**：`go test ./internal/app/users ./internal/app/auth -run "Impersonate" -count=1`；真实 HTTP 同/跨租户、退出和过期测试。

### AC-COV-010 自定义 Scope 定义与运行期校验

**Given** 应用管理员具备 scope 管理权限，scope 名称、描述和保留词规则已登记。

**When** 创建、修改、删除自定义 scope，并在 authorize/token/consent 中使用合法、未知、冲突或已删除值。

**Then** 自定义 scope 在约定租户/应用范围内唯一，保留词和非法名称被拒；未知或未授权 scope 返回 `invalid_scope`，不得静默授予。修改/删除对既有授权和新令牌按版本与撤销策略生效，重复提交不产生重复定义；跨租户读写 404，变更审计并同步 discovery/consent 可见范围。

**状态说明**：目标验收，未执行。

**需求映射**：APP-008

**验证锚点**：`go test ./internal/app/applications ./internal/app/auth -run "Scope|Consent" -count=1`；授权与 token 端点 HTTP 矩阵。

### AC-COV-011 应用登录主题与自定义入口 URL

**Given** 应用具有品牌 CSS、登录页 URL 和公开投影配置，匿名登录入口可访问。

**When** 保存合法/非法 CSS、脚本注入串、外部/开放重定向 URL，并从组织/应用链接进入及提交找回密码。

**Then** 主题仅允许安全 CSS/品牌字段，`CustomJs` 已废弃且不得恢复执行任意租户脚本；自定义登录 URL 只按登记协议、主机和回跳规则使用，不形成开放重定向或泄露其他租户配置。变更和发布审计，公开投影不含 secret。signinUrl 等字段若只有存储而无运行期消费不得宣称生效，差距关联 OPEN-FE-10。

**状态说明**：目标验收，未执行。

**需求映射**：APP-011、APP-012

**验证锚点**：`go test ./internal/app/applications ./internal/transport/http/api/v1/applications -run "Theme|Custom|URL|Projection|Resolve" -count=1`；浏览器品牌、跳转和安全回归，OPEN-FE-10。
