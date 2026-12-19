# ADR-018: 统一幂等性

- 状态：[Current]/[Target] — 统一 Idempotency-Key 中间件、四种领域专用幂等与 PostgreSQL/MySQL idempotency_keys TTL 清理已落地；Outbox 仅提供 at-least-once 投递，接收方与业务写入仍须自行幂等。依据：中间件挂载、两种方言适配、TTL 清理与拒绝分支单测均已取证，见「验证证据」；管理面/认证面/协议面的 428 强制边界与前端管理面写请求注入已落地取证；OpenAPI 声明、外部客户端适配、认证与协议面的可选键记录、端点级 PUT/DELETE 白名单、容量监控/告警与 ADR-008/ADR-017 消费者联动验证为 Target
- 日期：2026-09-14

## 背景

客户端重试、网关超时重发与用户重复点击，会让同一笔写请求到达服务端多次，后果是重复用户、重复订单、重复扣款与重复 Webhook。当前各模块已经各自长出了“局部幂等”实现，但语义与覆盖面不一致：新模块没有可复用的统一机制，每次都要重新判断“这次算不算重复”。需要把通用 HTTP 写幂等收敛成可测试的中间件，同时保留票据/令牌/事件等领域专用机制各自的正确形态。

## 决策

对管理面有副作用且可安全重试的写接口统一使用 `Idempotency-Key` 请求头：服务端以“幂等键 + 请求语义指纹”为唯一约束存储首次响应，重复请求返回缓存响应并标记 `Idempotency-Replayed: true`；“同键不同请求语义”判定为冲突（409），不得覆盖首次请求。请求语义指纹按顺序覆盖 HTTP 方法、完整 `RequestURI`（路径与原始查询串）、`Content-Type`、`If-Match`、`If-None-Match` 与原始请求体，避免同路径下不同操作语义错误重放。领域专用幂等保持各自机制：Webhook 以 `event_id` 去重、一次性票据/Nonce 以条件更新原子消费、刷新令牌以 family 重用检测整族撤销（RFC 6819/OAuth 2.1 威胁模型）。

强制缺键拒绝（428）只适用于管理面。认证面与协议面不挂载该门：认证握手在响应时尚无可信组织与主体，且响应可能承载凭据；协议报文由外部标准约束，不能要求客户端发送私有请求头。该边界是安全与协议裁决，不是兼容性让步。

## 实现证据（`[Current]` 子事实）

- **授权码一次性**：`internal/app/auth/token_exchange.go` 以 `UsedAt != nil` 或过期判定重复使用并拒绝。
- **Web3 Nonce 原子消费**：`internal/infra/postgres/web3identity/sql.go` 的 `UPDATE ... WHERE nonce = $1 AND consumed = false AND expires_at > NOW() RETURNING ...`，靠数据库行锁保证只消费一次。
- **刷新令牌 family 重用检测**：`internal/app/auth/token_reuse_detection.go` 的 `detectTokenReuse` + `revokeTokenFamilyUoW`（经 `Tokens().RevokeByFamilyID` 整族撤销）。
- **Webhook 事件投递去重**：outbox 单轨（H40），扇出以 `(事件 ID, webhook ID)` 派生的确定性投递主键 + `ListExistingIDs` 预检去重（`internal/app/webhooks/domain_outbox.go`），投递由 `platform/outbox.Worker` + `DeliveryOutboxHandler`（`internal/app/webhooks/delivery_outbox.go`）执行；接收侧以 `X-GuliangIAM-Delivery`（event_id）吸收 at-least-once 重复。遗留 `webhook_events` 直轮询 Worker 已删除（口径见 ADR-008/ADR-017）。
- **统一承载表已建**：`guliangiam.idempotency_keys`，含 `uq_idempotency_keys_scope_key (scope, idempotency_key)` 唯一约束、`status IN ('in_progress','succeeded','failed')` CHECK 与 `expires_at` TTL 索引。

## 统一中间件实现

- 统一中间件已落地：`internal/platform/middleware/idempotency.go` 处理 POST/PUT/PATCH/DELETE；POST/PATCH 缺键返回 428，PUT/DELETE 可缺省但带键仍校验、记录与重放；非法或非规范 UUIDv7/ULID 返回 422，同键异体返回 409，`in_progress` 返回 409 + `Retry-After: 2`。键控请求体超过 1 MiB 哈希上限返回 413，恢复完整请求流且不执行、不落库；仓储获取/读取故障返回脱敏 500 并 fail-closed。端口定义在 `internal/domain/idempotency/repository.go`，`internal/app/idempotency/service.go` 转出类型与 `ScopeFor`；PostgreSQL/MySQL 适配器均支持同哈希 failed 行原子重抢，并回填既有行 ID 供 `Complete` 使用。PostgreSQL 以 `INSERT ... ON CONFLICT DO NOTHING RETURNING` 裁决首次获取；MySQL 无 `RETURNING`，以 `ExecContext + RowsAffected` 判断插入成功后 `SELECT` 回读并核对记录 ID，冲突后先定点删除同键过期行再重试插入，最后读取并裁决现有行。两种方言的读取均过滤 `expires_at > NOW()`，`Complete` 均要求恰好更新一行 `in_progress` 记录。组合根在认证、授权、ScopeAuthorizer 与可信租户解析之后挂载（`internal/bootstrap/chi.go`），scope 为 `{资源及具体路径}:{可信 organizationId}:{用户/客户端/已验证 subject}`，不读取 query/body/header 的 `organizationId`。
- **面边界（强制范围）**：428 门只挂在管理面。`internal/bootstrap/chi.go` 的 `mountIdempotency(face, repo)` 仅对 `management` 组调用；认证面与协议面不挂载，依据是两条独立的安全论证而非兼容性让步：
  - 认证面握手（登录、MFA 校验、改密、找回密码）在响应时尚无可信 organizationId 与可信 subject，scope 无法构造；其响应体承载凭据（会话令牌、imp token），一旦按键缓存并对外重放，等于把同一份凭据二次投递给另一个调用者，属于凭据泄露放大而非幂等收益。
  - 协议面（OAuth2/OIDC/SAML/CAS/SCIM/.well-known）报文形态由外部标准定义，其客户端无法被要求发送私有请求头；此处缺键只能保持协议语义（例如 OAuth 错误响应契约），不得改写为 428。
  - 门仍位于授权与可信租户解析之后，因此缓存命中不可能绕过已撤销的权限（规范 §4.9.1）。
- 前端适配：`web/src/shared/api/http.ts` 对同源管理面写请求（POST/PUT/PATCH/DELETE）自动注入 `Idempotency-Key: <UUIDv7>`，认证面/协议面前缀（`/api/v1/auth/`、`/oauth2/`、`/oauth/`、`/cas/`、`/scim/`、`/saml/`、`/.well-known/`）与绝对 URL（第三方端点）不注入；键由 `web/src/shared/lib/uuidv7.ts` 生成以匹配服务端只接受规范 UUIDv7/ULID 的校验（`crypto.randomUUID()` 的 v4 会 422）。调用方显式传入的同名头优先，可用于上层有意构造的"同键重试"。生产端 mutation 默认 `retry: false`（`web/src/app/providers/AppProviders.tsx`），因此按调用生成新键不会破坏重试语义。
- `grep -rn 'Idempotency-Key' internal --include='*.go' | grep -v _test` 命中中间件与 CORS 白名单；`grep -rln 'idempotency_keys' internal --include='*.go'` 命中领域端口、两种方言仓储与生成类型。
- TTL 清理已落地：`internal/infra/postgres/idempotency/repository.go` 与 `internal/infra/mysql/idempotency/repository.go` 实现 `DeleteExpired`（有界 `LIMIT` 批量删除），由 `internal/bootstrap/wire_session_cleanup.go` 的维护节拍回收 `expires_at` 已过期的行；两种方言在首次获取冲突后均可定点回收同键过期行并重试插入，读取均以 `expires_at > NOW()` 过滤，清理失败不影响主流程。
- `[Target]`：OpenAPI 尚未声明该请求头，外部客户端仍需自行适配；认证面与协议面的「有可信主体时可选记录与重放」尚未实现（当前两面完全不挂载该门）；端点级完整字段 PUT/条件 DELETE 白名单、容量监控与告警、ADR-008/ADR-017 消费者联动验证仍待完成。当前中间件按方法统一放行 PUT/DELETE，尚不能识别天然幂等端点。

## 理由与后果

- 正面：重复请求的判断从各模块临时逻辑收敛为一处可测试的中间件行为；客户端安全重试；首次响应可复现，避免“服务端已扣款但客户端看到超时”的争议。
- 负面：幂等表持续增长需要 TTL/归档治理（与 ADR-011 相同的容量纪律）；“重放”与“冲突”的区分要求严格按请求语义指纹判定，中间件不能只按键存在与否短路；缓存的首次响应涉及响应序列化与权限上下文（重放者必须仍是原调用方）。
- **发布兼容边界**：旧版本只对原始请求体计算哈希。升级到请求语义指纹后，同一未过期键的旧记录会因哈希构成不同而返回 409，不会错误重放或重复执行；最长影响窗口为 24 小时 TTL。发布说明必须要求客户端在该窗口内对新的逻辑请求生成新键，不得通过更换键来绕过仍在处理中的同一操作。

## 替代方案

- **各模块继续各自实现幂等**：放弃理由——语义不一致、无法统一测试、漏网模块直接产生重复写；现状已证明同一代码库中长出了至少四种不同机制。
- **只靠数据库唯一约束兜底**：放弃理由——只能防止重复插入行，无法重放首次响应、无法覆盖多步副作用与“先扣款后通知”类链路，也表达不了同键异体冲突。
- **由 API 网关全包幂等、应用不做**：放弃理由作为当前方案——当前部署中没有提供该能力的网关，且下游（Webhook 消费者、Worker）仍需自身幂等；网关方案保留为复审项。

## 验证证据

**已取证（`[Current]`）**：`go test ./internal/app/idempotency ./internal/platform/middleware ./internal/infra/postgres/idempotency ./internal/infra/mysql/idempotency ./internal/bootstrap -count=1` 通过，覆盖四类写方法缺键策略、UUIDv7/ULID 校验、413 请求流完整性、获取/读取故障 fail-closed、409 + `Retry-After`、可信 scope、并发重放、Content-Type/status/body 回放、脱离取消的 `Complete` 与两种方言 failed 行重抢；请求目标、方法、Content-Type 与条件写头参与指纹的回归已分别以临时回退字段的方式验证 RED→GREEN。MySQL 首次插入使用 `ExecContext + RowsAffected + SELECT`、读取过滤过期行、冲突后定点回收过期键、`Complete` 零行返回冲突均有包级 RED→GREEN 证据。相关包 `go test -race`、`go vet` 与 `bash scripts/check-layers.sh` 亦通过。`internal/bootstrap/chi.go` 的面级挂载顺序及 `idempotencyIdentity` 的可信身份投影已由代码检查与 `go test ./internal/bootstrap/ -count=1` 取证通过。

**已取证（面边界与前端适配）**：`go test ./internal/bootstrap -count=1` 通过，`internal/bootstrap/idempotency_face_scope_test.go` 以真实 chi 路由 + 真实中间件证明三条边界——管理面 POST 缺键 428 且在落库前返回、认证面 `POST /api/v1/auth/login` 与协议面 `POST /oauth2/token` 不由该门应答；把挂载点改回 `protected` 会使两条豁免用例失败（`precondition_required`），证明断言非空洞。前端 `pnpm --dir web test --run src/shared/api/http.test.ts src/shared/lib/uuidv7.test.ts` 26+4 通过，覆盖管理面 POST/PATCH 注入规范 UUIDv7、认证/协议前缀与 GET 不注入、调用方显式键优先。生成键已用服务端同一判定链复核：`github.com/google/uuid` 解析后 `Version()==7 && Variant()==RFC4122 && String()==原串` 为真，而 `crypto.randomUUID()` 的 v4 为假（会被 422 拒绝）。运行期取证：隔离库 `guliangiam_console_verify` 上 `POST /api/v1/auth/login`（携带 CSRF 双提交、不携带 `Idempotency-Key`）返回 **200 `status: mfa_required`**，不再出现 428。

**已取证（2026-12-06 已登录实时链路与控制台 E2E）**：在本地 PostgreSQL 18.7 隔离库 `guliangiam_e2e_fullaudit_20261206` 完成 V1–V28 重放与 V1/V2 种子导入，仅在该库关闭测试管理员的强制改密标记，使用无 SUPERUSER/BYPASSRLS 的应用角色启动真实服务；未放宽 MFA、CSRF 或租户校验。`POST /api/v1/groups` 缺 `Idempotency-Key` 返回 **428**；固定键首次 **201**，同键同体再次 **201**，两份原始响应体 `cmp` 逐字节一致且第二次 `Idempotency-Replayed: true`；同键异体 **409**。同一隔离环境执行 `ENABLE_E2E=true PLAYWRIGHT_CHANNEL=chrome pnpm --dir web e2e:pw --project=viewport-1440 --workers=2`，结果 **407 passed / 3 skipped / 0 failed**，FE-B-18 五项桌面数据断言均执行通过。OPEN-API-100 的关闭条件由此满足。

**遗留项（`[Target]`）**：OpenAPI 无 `Idempotency-Key` 声明；认证面与协议面的可选键记录未实现；外部客户端仍需适配。端点级 PUT/DELETE 天然幂等白名单、容量监控/告警、ADR-008/ADR-017 消费者幂等联动验证，以及真实 MySQL 集成重放仍待取证；上述浏览器结果也不代表全部外部协议或厂商 E2E。

## 复审条件

网关层提供并强制全局幂等保证、且下游全部支持自身幂等时复审中间件的去留；引入 gRPC/异步消息渠道需要新键模型（消息 id / 幂等属性）时复审；`idempotency_keys` 增长触及容量阈值时联动 ADR-011 复审清理策略。
