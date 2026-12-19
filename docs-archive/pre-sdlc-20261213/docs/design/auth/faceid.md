# Face ID 活体检测登录

> 设计锚点：[DESIGN:auth/faceid]

> 设计规范「Face ID 活体检测登录」；写作约束见 [docs/README.md](../../README.md)。

---

## 1. 三步 Ceremony 完整规格

### 1.1 时序

> **强制契约**：Initiate、Verify、Complete 必须共用同一 Face ID SPI 与统一准入编排。实现锚点为 `internal/app/auth/faceid.go`、`internal/bootstrap/runtime_providers.go` 与 `internal/infra/faceid/{aliyun_verifier,local_uniface}.go`；`go test ./internal/app/auth ./internal/infra/faceid ./internal/infra/postgres/faceidsessions ./internal/infra/mysql/faceidsessions` 必须覆盖挑战绑定、阈值裁决、原子失败计数与一次性签发。

```mermaid
sequenceDiagram
    participant U as 用户浏览器
    participant B as GuliangIAM 后端
    participant DB as PostgreSQL
    participant FP as Face ID Provider<br/>(Local UniFace / 阿里云 Face Body)

    U->>B: ① POST /api/v1/auth/faceid<br>(organizationSlug, username, applicationId?)
    B->>DB: ② 查组织 + 查用户 + 校验已实名（IsVerified）且存在人脸底图
    B->>B: ③ 生成 challenge (32B, base64url)
    B->>DB: ④ INSERT face_id_sessions<br>(session_id, challenge, user_id, expires_at=now+2min, verified=false, liveness_ok=false)
    B-->>U: ← { sessionId, challenge, expiresIn }

    U->>U: ⑤ getUserMedia 采集图像
    U->>B: ⑥ POST /api/v1/auth/faceid/verify<br>(sessionId, imageData, deviceInfo)
    B->>DB: ⑦ 查 session → 判过期 → 判已消费 → 判 attempt_count < 3
    B->>DB: ⑧ 按组织取第一个 enabled Provider
    B->>FP: ⑨ VerifyLiveness(imageData, deviceInfo)
    Note over B,FP: SPI 必须接收并校验 sessionID + session.Challenge；阿里云图像输入为可访问 HTTP(S) URL
    FP-->>B: ← { isLive, score, scoreScale, providerSessionId, challengeBound }
    alt 活体未通过或 Provider/基础设施错误
        B->>DB: ⑩a 业务失败原子 RecordFailedAttempt；基础设施错误不消耗业务尝试
        B-->>U: ← { verified: false, livenessPassed: false }
    else 活体通过
        B->>DB: ⑪ 查用户 face template（已注册）
        B->>FP: ⑫ CompareFace(sessionID, session.Challenge, imageData, storedTemplate)
        FP-->>B: ← { isMatch, confidence, scoreScale, challengeBound }
        Note over B,FP: 分值先按 Provider 量纲归一，再由 App 统一阈值裁决；绑定无效按业务失败消耗尝试
        B->>DB: ⑬ UPDATE session SET verified=true, liveness_ok=true<br/>WHERE session_id=$1 AND verified=false AND challenge <> ''
        B-->>U: ← { verified: matched, livenessPassed: true }
    end

    U->>B: ⑭ POST /api/v1/auth/faceid/complete<br>(sessionId, previousSessionId?, applicationId?, responseType?, redirectUri?, state?, nonce?, scope?)
    B->>DB: ⑮ 查 session → 判 verified=true 且未过期
    B->>DB: ⑯ 事务内重读用户/组织/应用并复核准入、实名与付费权益
    B->>DB: ⑰ ConsumeVerified（DELETE ... WHERE session_id=$1 AND verified=true）
    B->>DB: ⑱ 风险 → pre-login actions → 创建会话、撤销旧会话、会话策略与审计
    B-->>U: ← 登录结果（session cookie + 可选 OAuth2 code/token 响应）
```

**强制契约与验收门**：

- Verify/Complete 的挑战、图像与 `session.Challenge` 绑定：两个 SPI 都必须接收 `sessionID` 与 `session.Challenge`，Provider 必须证明本次图像属于该挑战；Verify 必须回传绑定结果，Complete 必须拒绝绑定缺失或失效的 session。仅生成并持久化随机值不构成防重放证明；验收必须覆盖跨 session 重放、换图、过期与并发重放，锚点为 `internal/app/auth/faceid_test.go` 与 `internal/infra/faceid/*_test.go`（复现：`go test ./internal/app/auth ./internal/infra/faceid`）。
- 前端眨眼、转头、点头、张嘴等动作序列必须由服务端挑战编排并验证，前端提示不得单独作为动作已完成的证据。验收必须断言每个动作结果进入 challenge 绑定与审计判定，锚点为 `FaceRecognitionModal.tsx` 与 Verify 用例。
- 浏览器采集图像到可访问图像 URL 必须经过受控上传/对象存储链路；对象键、租户、有效期与 challenge 绑定，禁止把任意调用方 URL 当作可信图像来源。阿里云适配器不接受直接 base64 输入；URL 获取、SSRF 防护与跨租户拒绝必须有契约测试。
- Provider 必须同时返回活体/比对原始分值与 `scoreScale`；原始分值和配置阈值必须按同一 `scoreScale` 同步归一化到统一量纲，App 再在统一量纲上执行阈值裁决。布尔值只能作为归一化后的派生结果，不得取代分值；0–1 与 0–100 不得直接比较。阈值边界、缺省值、NaN/Inf/越界与量纲漂移必须 fail-close，验收锚点为 `internal/app/auth/faceid_test.go`。

### 1.2 Initiate 端点校验项

| # | 校验项 | 失败语义 |
|---|--------|---------|
| 1 | `organizationSlug` 非空 | 400 invalid_argument |
| 2 | `username` 非空 | 400 invalid_argument |
| 3 | 组织存在 | 仓储错误按统一错误映射 |
| 4 | 用户在该组织下存在 | 仓储错误按统一错误映射 |
| 5 | 用户已完成实名认证（`user.IsVerified == true`） | 401 unauthorized |
| 6 | 用户存在人脸底图：`FaceTemplates()` 仓储活跃行（加密引用）优先，存量 `face_ids` JSONB 的 `ImageUrl` 仅作迁移前回退（`getFaceTemplate`） | 401 unauthorized |

`applicationId` 不是 Initiate 的必需项，也不在此处绑定 face session；协议登录的目标应用在 Complete 解析。门控与 `user.MfaMethods` 无关：Face ID 是主登录凭证，底图注册闭环不写 `MfaMethods[faceid]`（`InitiateFaceID`）。

### 1.3 Verify 端点校验项

| # | 校验项 | 失败语义 |
|---|--------|---------|
| 1 | `sessionId`、`imageData` 非空 | 400 invalid_argument |
| 2 | session 存在 | 400 invalid_argument |
| 3 | session 未过期（`expires_at > now`）→ 过期则物理删除 | 400 invalid_argument |
| 4 | session 尚未成功验证（`verified=false`） | 409 conflict |
| 5 | `attempt_count < 3`；达到上限则删除 session | 423 account_locked |
| 6 | 组织存在且至少一个 enabled Provider | 按 `unimplemented` 等 Provider 错误映射 |
| 7 | SPI 返回的 session/challenge 绑定有效，归一化活体分值达到 `liveness_threshold` | 业务失败（verified=false, livenessPassed=false），原子消耗一次业务尝试 |
| 8 | SPI 返回的 session/challenge 绑定有效，归一化比对分值达到 `match_threshold` | 业务失败（verified=false），原子消耗一次业务尝试 |

Provider/基础设施错误不消耗业务尝试。`RecordFailedAttempt` 必须以 `verified=false AND expires_at>now AND attempt_count<3` 单条 SQL 原子完成资格检查与递增；成功比对必须以 `session_id + verified=false + challenge 绑定有效` 做 compare-and-set。`provider.config.liveness_threshold` / `match_threshold` 必须由 App 在统一量纲上执行；实现必须通过 `internal/infra/postgres/faceidsessions/repository_exec_test.go` 与 `internal/infra/mysql/faceidsessions/repository_test.go` 的原子性用例，以及 `internal/app/auth/faceid_test.go` 的阈值与重放用例证明。

### 1.4 Complete 端点一次性消费

`ConsumeVerified(sessionID)` 必须是签发边界前的原子数据库操作：

```sql
DELETE FROM guliangiam.face_id_sessions
WHERE session_id = $1 AND verified = true AND liveness_ok = true AND challenge <> '';
-- 影响行数为 0 → 返回 conflict
```

当前 Schema（`contracts/schema/50_protocol.yaml` 的 `face_id_sessions`）没有独立的挑战证明列；**挑战证明的落地表示**即上述谓词三元组——持久化的非空 `challenge` + `verified=true` + `liveness_ok=true`，且只有完成挑战绑定校验并通过统一阈值裁决的 Verify 才能同时置位两个布尔值。新增独立证明列属结构变更，须走 Schema 生成链与人工确认，不得以文档虚构。

**双门禁**：

1. `challenge 非空 && verified && liveness_ok && expires_at > now` 是 `complete` 的事务内前置条件；组织、用户、应用、实名、通用准入与付费权益也在该事务重读复核。
2. `ConsumeVerified` 是签发 session/token 前的原子闸门（并发双 complete 只有一个能通过）；后续风险、pre-login actions 或签发任一步失败都会回滚删除。

因此，一次 face session 只产出一个登录结果；`expires_at` 不在 DELETE 谓词内，而是由同一事务的前置检查保证。

---

## 2. Face Session 状态与生命周期

### 2.1 数据模型

> 事实源：`contracts/schema/50_protocol.yaml`（`face_id_sessions` 表；复现：`grep -n 'face_id_sessions' contracts/schema/50_protocol.yaml`）。列、索引、约束与 RLS 以 Schema 为准（生成物复现：`python3 scripts/gen_schema.py --check`），本文不复制 DDL。

生命周期语义：

- `session_id` 是对外暴露的一次性句柄；`challenge` 为 32B base64url 随机值，Verify/Complete 必须通过统一 SPI 与持久化绑定消费该值。
- `verified` / `liveness_ok` 分别标记人脸比对与活体检测通过；二者与非空 `challenge` 共同构成当前 Schema 下的挑战证明（§1.4），只有挑战绑定有效且统一阈值裁决通过的 Verify 才能置位。`attempt_count` 记录业务级失败次数，成功 Verify 不递增；上限为 3。
- `expires_at` 承载 2 分钟 TTL；过期清理作业扫描 `verified=false` 的行，具体保留期以 Schema/生命周期注册表为准。
- 表启用 RLS，租户隔离按 ADR-016。

### 2.2 Provider 数据模型

> 事实源：`contracts/schema/20_identity.yaml`（`face_id_providers` 表，复现：`grep -n 'face_id_providers' contracts/schema/20_identity.yaml`）与 `internal/domain/faceidproviders/face_id_provider.go`；列与约束以 Schema 为准，本文不复制 DDL。

语义约束：

- Provider 类型必须按规范化值显式分派：`localuniface` / `uniface`（忽略大小写、空格、`-`、`_`）选择 Local UniFace；阿里云选择阿里云适配器。未知、空值、腾讯/百度/Custom 等未适配类型必须拒绝，不得回退到阿里云。
- `access_key_id` / `access_key_secret` 的加解密与脱敏以字段加密实现为准；读接口不回显密钥。
- `config.liveness_threshold` / `match_threshold` 必须与 `scoreScale` 同源解析，缺失、非法或量纲不明时 fail-close；Verify 必须在 App 层执行统一阈值裁决。
- Verify 按组织查询 `is_enabled=true` 的第一条 Provider（分页大小为 1），并校验 Provider 类型与能力满足完整活体 + 比对流程。

### 2.3 生命周期参数

本节对应 Face ID 挑战有效期与尝试次数约束 [REQ:AUTH-062]。

| 参数 | 规范值 | 理由 |
|------|------|------|
| Session TTL | **2 分钟** | `faceIDSessionTTL`；Complete 在事务内再次检查未过期 |
| 最大业务失败次数 | **3 次** | 活体或比对失败由单条 SQL 原子递增；第 3 次仍返回 `verified=false`，下一次 Verify 发现计数达到上限时删除 session 并返回 423（`faceIDMaxAttempts`） |
| 活体判定 | Provider 配置阈值，作用于统一量纲分值 | 阿里云 `Suggestion == "pass"` 与 `Rate`（0–100）必须转换为统一量纲；App 必须保留并裁决分值 |
| 人脸比对判定 | Provider 配置阈值，作用于统一量纲分值 | 阿里云 `Confidence`（0–100）与 Local UniFace 服务分值必须显式标记量纲并归一；布尔 `matched` 仅是派生结果 |

常量复现：`grep -n 'faceIDSessionTTL\|faceIDMaxAttempts' internal/app/auth/faceid.go`。采用 0–1 语义时，必须由适配器先归一化并在 App 层统一裁决；阈值必须由 Provider 配置显式给出，不得把文档示例值当作默认值。

### 2.4 清理作业

生命周期注册表将 `face_id_sessions` 归入短期凭据，要求按 `expires_at` 分批物理删除。bootstrap 必须调用 `FaceIDSessions().DeleteExpired`，并以清理作业测试证明过期行被删除且不影响有效 session；保留期只引用 `contracts/registries/lifecycle.yaml`，不在正文另定窗口。Verify 遇到已过期 session 时必须即时删除，达到尝试上限的下一次 Verify 也必须删除对应 session。

---

## 3. Provider SPI 适配器设计

### 3.1 适配点

`internal/app/auth/faceid.go` 必须通过统一函数变量注入活体与比对适配器，两个端口共享同一 session/challenge/score 语义：

```go
var faceIdVerifyLivenessFunc faceIdVerifyLivenessFuncType
var faceIdCompareFaceFunc    faceIdCompareFaceFuncType

func SetFaceIdAdapters(
    verifyLivenessFn faceIdVerifyLivenessFuncType,
    compareFaceFn    faceIdCompareFaceFuncType,
)
```

**统一 SPI 契约**（实现与类型锚点：`internal/app/auth/faceid.go`，复现：`grep -n 'faceIdVerifyLivenessFuncType\|faceIdCompareFaceFuncType\|SetFaceIdAdapters' internal/app/auth/faceid.go`）：

```go
// scoreScale 必须显式声明原始量纲；isLive 仅为派生结果，最终阈值与
// challengeBound 绑定有效性由 App 裁决；不具备挑战绑定能力的 Provider
// 必须如实返回 challengeBound=false。
type faceIdVerifyLivenessFuncType func(
    ctx context.Context,
    providerType, accessKeyID, accessKeySecret, endpoint string,
    sessionID, challenge, imageData, deviceInfo string,
) (isLive bool, score float64, scoreScale string, providerSessionID string, challengeBound bool, err error)

type faceIdCompareFaceFuncType func(
    ctx context.Context,
    providerType, accessKeyID, accessKeySecret, endpoint string,
    sessionID, challenge, imageData, storedTemplate string,
) (isMatch bool, confidence float64, scoreScale string, challengeBound bool, err error)
```

未注入适配函数时，默认实现必须返回 `unimplemented`（fail-close，不静默放行）。两个 SPI 都必须接收并校验 `sessionID` / `challenge`，返回非空 `scoreScale` 与有效分值；挑战绑定、量纲归一、App 阈值裁决和并发/重放回归必须同批验收，不能仅在前端补字段。

### 3.2 适配器分派与能力约束

| ProviderType 裁决 | 分派 | 活体检测 | 人脸比对 |
|----------|-------------|-------------|---------|
| 规范化后 `localuniface` / `uniface` | `LocalUniFaceVerifier` | 必须提供完整挑战绑定活体能力；仅有 `/v1/compare` 时返回 `unimplemented`，标准 Face ID 流程 fail-close | `POST {endpoint}/v1/compare`，JSON `{imageA,imageB}`；可选 Bearer API key 来自 `accessKeySecret`；服务端 `matched` 与分值必须映射到统一量纲 |
| 规范化后阿里云类型 | `AliyunVerifier` | Face Body 2019-12-30 `DetectLivingFace`，`Tasks.1.ImageURL`；`Suggestion` 与 `Rate` 必须进入统一阈值裁决 | Face Body 2019-12-30 `CompareFace`，`ImageURLA` / `ImageURLB`；`Confidence` 必须进入统一阈值裁决 |
| 未知、空值、腾讯/百度/Custom 等未适配类型 | 拒绝 | 不得回退其他 Provider | 不得回退其他 Provider |

阿里云两个输入都必须是**可被阿里云访问的 HTTP(S) 图像 URL**。`faceBodyImageURL` 对非 HTTP(S) 输入（包括浏览器常见 base64）必须返回 `invalid_argument`；受控上传链路必须把浏览器图像转换为绑定 challenge 的可访问 URL。因此，阿里云路径不仅要求本次采集图是 URL，也要求解密后的底图引用是 URL；底图仍为 base64 时必须拒绝比对。

腾讯、百度、Custom 等类型只有新增独立适配器、明确分派、统一 SPI 与契约测试后才可启用；不得把“非 Local UniFace 一律阿里云”的兼容回退描述为多云适配能力。

### 3.3 安全注意

- `access_key_secret` 通过 `AES-256-GCM` 字段加密存储（ADR-021 + 《security-model》§2.7），不回显到前端
- **App 编排 + Infra 适配器实现**：App 层（`internal/app/auth/faceid.go`）只做用例编排与错误分类（业务失败 vs 内部故障 vs 限流）；Provider 外部调用实体在 `internal/infra/faceid/`（`aliyun_verifier.go`、`local_uniface.go`、`verifier.go`），经 `bootstrap/runtime_providers.go` 的适配函数 → `wire_domains.go` 的 `SetFaceIdAdapters` 注入 App 函数变量
- Provider 外部调用**不发射专用审计事件**；登录通道审计收敛到注册表已登记事件（`user.login_succeeded`，`payload.method=faceid`，见 §5.4），事件集以 `contracts/registries/events.yaml` 为唯一事实源，不得在文档或代码虚构未登记事件

### 3.4 端口形式

Face ID Provider 的端口抽象必须符合 [ADR-005](../../adr/ADR-005-port-interfaces.md) 的 Domain Interface 要求；跨 App 层复用与开放项以 `contracts/registries/open-items.yaml` 为准（复现：`python3 -c "import yaml; print([i['id'] for i in yaml.safe_load(open('contracts/registries/open-items.yaml'))['items'] if 'face' in str(i).lower()])"`），本文不登记待决方案与实施位置。

---

## 4. 路由与鉴权矩阵

| 端点 | Method | 鉴权 | 限流 | 匿名可达 | 说明 |
|------|--------|------|------|---------|------|
| `/api/v1/auth/faceid` | POST | 匿名可达（username 在请求体；PEP 公开白名单） | `AuthRateLimit` + Provider 级叠加 | 是 | Initiate：验证 user 存在 + 已实名 + 存在底图 |
| `/api/v1/auth/faceid/verify` | POST | 匿名可达（PEP 公开白名单） | `AuthRateLimit` + 每 session 3 次业务限制 | 是 | 活体检测 + 比对 |
| `/api/v1/auth/faceid/complete` | POST | 匿名可达（PEP 公开白名单） | `AuthRateLimit` | 是 | 校验 verified 且未过期后一次性消费 + 签发会话 |

**匿名可达性与 CSRF 是两道独立门**（事实源：`internal/transport/http/api/v1/auth/auth_paths.go` 与 `internal/platform/middleware/csrf.go`；回归：`TestFaceIDCompleteIsAnonymousHandshake`）：

- PEP 公开白名单（`isAuthLoginFlowPublic`）覆盖 `/api/v1/auth/faceid`、`/api/v1/auth/faceid/verify` 与 `/api/v1/auth/faceid/complete`。三步握手均不要求预先存在登录会话；`complete` 必须持有服务端签发且 verified、未过期的一次性 face session 凭据，不能仅凭用户名签发会话。
- **三个端点均不在 CSRF 豁免清单**：豁免谓词只有「客户端认证协议端点精确 POST 清单（`clientAuthenticatedProtocolPaths`）」与「已验证 Bearer 会话」两类（《webauthn.md》§CSRF 豁免边界）。faceid 的 mutating 请求一律要求 `X-CSRF-Token` 双提交；浏览器匿名流程先经安全方法取得 csrf cookie 再提交。

**限流键**：

| 端点 | 限流键 | 理由 |
|------|--------|------|
| Initiate | client IP | 枚举用户名探测 |
| Verify | client IP + sessionId | 弱 session 枚举 |
| Complete | client IP | 一次性凭据滥用 |

**错误体**：认证面标准应用错误体三件套（`error.code / error.message / requestId / traceId`），不走 RFC 6749/6750。

---

## 5. 与 MFA / Session / Audit 的集成

### 5.1 与 MFA 模型的对齐

Face ID 是**主登录凭证**（与密码 / WebAuthn Passkey 同级），不是 MFA 二次因子：生物识别可作为单一因子直接替代密码，无需先通过密码/MFA。`InitiateFaceID` 的可用性门槛为：

```
user.IsVerified == true                 -- 已完成实名认证（设计 3.2 已实名前置）
  && 存在有效人脸底图                    -- user_face_templates 活跃行（加密引用），
                                         -- 或存量 face_ids JSONB 的 ImageUrl 回退
```

底图注册闭环（`user_face_templates`，见 `docs/design/iam/users.md`）不写 `user.MfaMethods`；`isSupportedMfaType` 的二次因子闭集（totp/email/sms/radius/push）也不含 face。实名门槛必须在 `CompleteFaceIDLogin` 签发边界再校验一次，防止 Initiate 之后实名被撤销仍签发 Token/Session。Complete 还必须在同一事务执行通用登录准入、paid-user 权益、风险与 pre-login actions；风险 `challenge` 在无 step-up 路径时按拒绝处理。

### 5.2 会话安全

Face ID 完成登录后创建的 session：

| 字段 | 规范值 | 边界 |
|------|-----|------|
| `SessionState` | `active` | 与其他登录路径一致 |
| `DeviceInfo.loginMethod` | `faceid` | 用于异常登录检测、会话审计查询 |
| `AuthenticationLevel` | `fido2` | **仅为兼容标签**；不证明通过 WebAuthn，也不证明持有 FIDO2 硬件因子，更不等同于硬件认证器证明 |
| `ApplicationID / ApplicationSlug` | Complete 显式解析 `command.ApplicationID` | 带 `responseType` 时必须提供应用；应用必须属于用户组织，否则拒绝 |

WebAuthn 的 challenge、origin、RP ID、用户验证与签名计数器校验不能由 Face ID 流程继承。若产品要求把人脸登录提升到硬件因子等级，必须另行定义并实现可证明的认证器绑定与保证，而不是复用 `fido2` 标签。

### 5.3 Session Fixation 防护

如果客户端携带了已有的（或攻击者植入的）session cookie，客户端请求里通过 `previousSessionId` 明确提交，`CompleteFaceIDLogin` 在创建新 session 的同一事务内：

```
1. CREATE sessions (新, loginMethod=faceid)
2. embedAuditOutbox "session.created"
3. Revoke previousSessionId → embedAuditOutbox "session.revoked"
4. applyLoginSessionPolicies（排他登录 / 并发上限）
```

这个模式与 WebAuthn finish、QR Code exchange 同义——**每次凭据消费都显式断开旧会话**。

### 5.4 Audit Outbox

审计事件以 `contracts/registries/events.yaml` 为唯一事实源，**不新造未登记事件**。Complete 成功路径在同事务内嵌入（`internal/app/auth/faceid.go` 的 `CompleteFaceIDLogin`，复现：`grep -n 'embedAuditOutboxPlain' internal/app/auth/faceid.go`）：

| 事件 | 触发位置 | payload |
|------|---------|---------|
| `session.created` | Complete 事务内创建会话 | 会话聚合标识（不写人脸/身份明文） |
| `session.revoked` | Complete 事务内轮换 `previousSessionId`（仅携带旧会话时） | 旧会话标识 |
| `user.login_succeeded` | Complete 成功（审计 Record + Outbox 同事务） | `{ method: "faceid", ... }`（注册表已登记事件，`method` 区分登录通道；不写人脸/身份明文） |

Initiate 与 Verify 不嵌入专用审计事件；活体/比对失败以错误体与结构化日志表达，face session 的过期清理由维护作业执行（§2.4）。faceid 专用事件（如 session 级 initiated/completed）若确有需要，须走注册表登记 + 代码同批变更，不得先在文档虚构。

---

## 6. 前端设计（FaceIdCard 组件契约）

### 6.1 组件位置

- `web/src/pages/auth/FaceIdCard.tsx` — Face ID 登录卡片
- `web/src/pages/auth/FaceRecognitionCommonModal.tsx` — 采集/确认通用模态框
- `web/src/pages/auth/FaceRecognitionModal.tsx` — 采集模态框（camera + live 序列引导）

### 6.2 渐进揭示 UI

> 下图定义**强制交互契约**；眨眼/转头/点头/张嘴动作必须由服务端挑战编排并验证，前端动作提示不能作为这些动作已由服务端验证的依据。

```
┌──────────────────────────────────────────────────────┐
│  Face ID 登录                                          │
│                                                        │
│  步骤 1：点击"开始识别" → 进入步骤 2                     │
│  ┌──────────────────────────────────────────────────┐ │
│  │  📷 请正对着摄像头                                  │ │
│  │  按照屏幕提示完成活体动作                            │ │
│  │  · 眨眼 · 点头 · 左右摇头 · 张嘴                   │ │
│  │                                                    │ │
│  │  ┌──────────────────────────────────────────────┐ │ │
│  │  │                                              │ │ │
│  │  │           Camera Stream 预览                  │ │ │
│  │  │                                              │ │ │
│  │  └──────────────────────────────────────────────┘ │ │
│  │                                                    │ │
│  │  [启动摄像头] → [停止]                               │ │
│  │                                                    │ │
│  │  ⚠️ Face ID 可被 MFA 重置码替代；不建议在公共设备上使用│ │
│  └──────────────────────────────────────────────────┘ │
└──────────────────────────────────────────────────────┘
```

### 6.3 浏览器能力检测

调用前必须检测：

```typescript
// web/src/shared/hooks/useBrowserCapabilities.ts（接口全集见 login.md §浏览器能力检测 Hook）
type BrowserCapabilities = {
  // ...
  hasMediaDevices: boolean;             // navigator.mediaDevices?.getUserMedia
  isSecureContext: boolean;             // window.isSecureContext（摄像头 API 要求）
};
```

### 6.4 降级路径

| 条件 | 处置 |
|------|------|
| `mediaDevices` 不可用（HTTP、老浏览器） | Face ID Tab **disabled** + i18n 提示（`getUserMedia` 本身仅在 secure context 可用，Tab 禁用判定以 `hasFaceIdProvider` + `hasMediaDevices` 为准，见 login.md §登录方法 Tab 禁用判定矩阵） |
| Provider 未配置 / Provider down | Initiate 只检查实名与底图，Verify 才解析 Provider；按统一错误映射显示 retry，用户可主动改用其他已启用登录方法，不自动降级 |
| 活体或比对第 3 次业务失败 | 返回 `verified=false` 并保留计数；下一次 Verify 达到上限时删除 session 并返回 423，提示重新 Initiate |
| 使用 Local UniFace | 必须具备完整挑战绑定活体接口；仅有 `/v1/compare` 时必须返回 `unimplemented` 并 fail-close，不得把比对结果伪装成活体通过 |
| 使用阿里云 | 输入必须是可访问 HTTP(S) 图像 URL；base64 直传不是可用路径，必须经受控上传/对象存储链路并绑定 challenge |

---

## 7. 安全校验清单（等保 2.0 三级对齐）

| # | 校验项 | 实现 / 验证锚点 | 标准 |
|---|--------|---------|------|
| 1 | Session TTL + 业务失败次数限制 | `face_id_sessions.expires_at` + `attempt_count`；Verify 边界用例 | 等保 2.0 资源控制 |
| 2 | Challenge 随机性（32B crypto/rand）与 session/图像绑定 | `faceid.go` Initiate + 统一 SPI + 重放用例 | 随机值生成与绑定必须分别验证 |
| 3 | Verified session 一次性消费（ConsumeVerified 原子 DELETE） | `faceidsessions.Repository.ConsumeVerified`；并发 Complete 用例 | 防并发双签发；challenge 防重放必须另行验证 |
| 4 | Provider 凭据加密与不回显 | 字段加密实现 + 统一错误脱敏 | 等保 2.0 密码保护 |
| 5 | 活体检测 + 人脸比对双阶段 | `VerifyFaceID` 调用链；Local UniFace 无活体时必须 fail-close | 两阶段均通过才可 verified |
| 6 | 会话 fixation 防护（revoke previousSessionId） | `CompleteFaceIDLogin` 事务内 | OWASP Session Management Cheat Sheet |
| 7 | 审计同事务（Outbox embed） | `embedAuditOutboxPlain` | ADR-031 |
| 8 | 登录通道审计（注册表已登记事件） | `user.login_succeeded`（payload.method=faceid）+ `session.created`/`session.revoked` 同事务嵌入 | 等保 2.0 安全审计 |
| 9 | 限流双防线（AuthRateLimit + 业务 attempt_count 3 次） | middleware + `VerifyFaceID` | ADR-019 |
| 10 | 敏感字段脱敏（error body 不泄露 imageData / template） | errors package | 《security-model》§2.9 日志脱敏 |
| 11 | 数据库 RLS + TenantFilter | `face_id_sessions` 表 RLS + 租户作用域 | ADR-016 |
| 12 | challenge 与本次采集绑定、配置化分值阈值 | 统一 SPI + 量纲归一 + App 阈值 + 重放/边界回归 | 未通过上述验证不得声明能力成立 |

---

## 附录 A：底图读取与注册边界

Face ID 的 **Face Template 注册**（首次用户录入 face image 并生成可比对底图）不在本文件范围内，属于 IAM 用户域的实名/底图注册子流程，详细规格见 `docs/design/iam/users.md`。

登录侧底图读取由 `getFaceTemplate(ctx, user)` 承载（`internal/app/auth/faceid.go`）：优先经 `FaceTemplates()` 仓储读取 `user_face_templates` 活跃行的加密引用，解密后交给 Provider 比对；仅对迁移前存量行回退读取 `face_ids` JSONB 的 `ImageUrl`。解密失败显式报错，不静默降级为存量明文值。阿里云适配器要求最终底图值与本次采集图都为可访问 HTTP(S) URL；底图仍为 base64 时不能完成阿里云比对。

---

协议域声明：完整 OAuth2/OIDC 协议扩展见《design/protocol/oauth2.md》。WebAuthn/Passkey 登录见《design/auth/webauthn.md》。QR Code 扫码登录见《design/auth/qrcode.md》。
