# MFA Challenge 状态机

> 设计锚点：[DESIGN:auth/mfa]

> 设计规范「MFA Challenge 状态机」；写作约束见 [docs/README.md](../../README.md)。

---

## 状态机

MFA Challenge 领域常量定义于 `internal/domain/mfachallenges/challenge.go`，DDL 列 `login_challenges.status VARCHAR(64) NOT NULL DEFAULT 'pending'`（配套 `ck_login_challenges_status` CHECK 约束与 COMMENT 列举同 4 态；结构事实源 `contracts/schema/40_session.yaml`，复现：`grep -n 'ck_login_challenges_status' contracts/schema/40_session.yaml`）。

```
                  +-----------+
                  |  pending  |  密码校验通过后创建（TTL 10min）
                  +-----+-----+
                        |
           +------------+------------+
           |                         |
   +-------v-------+        +-------v--------+
   | push_pending  |        |   approved     |  TOTP/SMS/Email/恢复码验证通过
   | (Push等待确认) |        +----------------+
   +-------+-------+
           |
   +-------v--------+
   |   rejected     |  用户拒绝
   +----------------+
```

状态值必须恰为四态闭集：`pending`、`push_pending`、`approved`、`rejected`。任何存储、DTO、注册表投影与消费条件都不得引入第五态；成功消费以原子删除表达，过期以有效期裁决表达。

## 状态转换规则

| 转换 | 触发条件 |
|------|---------|
| `pending → approved` | 用户完成 TOTP/SMS/Email/恢复码验证；RADIUS 先完成挑战绑定预验证 |
| `pending → push_pending` | Push MFA 等待移动端确认 |
| `push_pending → approved` | 移动端确认 |
| `push_pending → rejected` | 移动端拒绝 |
| 逆向转换 | **不允许** |

## 生命周期参数

| 参数 | 规范值 | 代码位置 |
|------|--------|---------|
| Challenge TTL | **10 分钟**（`mfaChallengeTTL`，创建时 `expires_at = now+TTL`） | `internal/app/auth/login.go` 的 `mfaChallengeTTL`；复现：`grep -n 'mfaChallengeTTL' internal/app/auth/login.go` |
| 最大验证失败次数 | **5 次**（`maxMfaAttempts`）；第 6 个请求返回 403，challenge 保留锁定至成功消费或过期，不得删除在途预留 | `internal/app/auth/login_mfa.go` 的 `maxMfaAttempts`、`internal/app/auth/login_util.go` 的 `persistMfaChallengeFailure` |
| 过期处理 | `expires_at` 已过即拒绝验证、审批和登录消费；不新增 `expired` 状态。有效 challenge 保留供 Login 重验，过期行可被登录、审批/拒绝等相关请求机会性物理删除；Verify 纯轮询不删除 challenge。清理策略只引用 `contracts/registries/lifecycle.yaml` | `internal/app/auth/login_mfa.go`、`internal/app/auth/login_challenge.go`、`internal/app/auth/mfa_push.go` |
| 成功消费 | 签发会话的登录事务必须按 `id + revision + status` 条件原子删除 challenge；零行表示并发状态变化或重复消费，必须拒绝且不得写成功审计。仓储不得先读后删，也不得以无条件 DELETE 替代条件消费 | `internal/app/auth/login_mfa.go`、`internal/infra/{postgres,mysql}/mfachallenges`；`go test ./internal/app/auth ./internal/infra/postgres/mfachallenges ./internal/infra/mysql/mfachallenges` |
| 批准/拒绝 | Push 仅允许 `push_pending + method_type=push` 转换为 `approved` 或 `rejected`；challenge 用户、组织、应用必须与已验证会话一致。批准写入 `verified_at`，拒绝清空 `verified_at`；两者均更新 `updated_at` 并保留 challenge 供 Login 重验。领域模型不得投影 `resolved_at`；DDL 的 nullable `resolved_at` 仅为结构兼容字段，不得作为生命周期事实源。拒绝不得签发会话 | `internal/app/auth/login_challenge.go`、`internal/app/auth/login_mfa.go` |

会话应用绑定只接受两类可信来源，且 Cookie 优先：存在内部 `SessionContext.ID` 时，重载该内部 `sessions` 行，并校验用户、组织、非空应用、active 状态、未撤销与严格未过期；没有内部 SessionID 的已验证 Bearer 请求，按原始 token 的哈希重载 `access_tokens` 行，并校验用户、组织、非空应用、未撤销与严格未过期，且用户必须为 active 并满足 `CanLogin()`（非 forbidden、非 soft-deleted）。普通不透明 `gl_pat_` Bearer 仅在 Push MFA 的 challenge 读取、approve、reject、verify 限定端点受支持，不构成全站 PAT 认证；这类请求显式标记 `CredentialKind=push_pat`，challenge 读取、approve、reject 均要求 `method_type=push + state=push_pending`，verify 要求 `method_type=push` 并允许轮询 `push_pending`、`approved` 或 `rejected`；应用层重新校验 token prefix、用户、组织、应用、撤销状态和严格有效期。Cookie 有效时不得调用 Bearer resolver。OIDC `sid` 是协议会话标识，不等于 `sessions.id`；Access Token 的协议 claim 不得冒充内部 SessionID，二者不得混用。token 不存在或任一绑定不匹配时与缺失 challenge 使用同一拒绝语义；resolver 的 Unauthorized 可按未认证继续，存储等内部错误必须直接返回，不得伪装成 401。

领域常量与 DDL CHECK 必须共同固化为四态：`pending`、`push_pending`、`approved`、`rejected`。`consumed` 和 `expired` 不属于状态闭集：成功消费以条件删除表达，过期以有效期裁决表达；审计记录与列数据共同还原生命周期。任何终态模型变更都必须同步领域常量、Schema 声明、生成迁移、仓储条件更新和回归测试，不得只修改文档或 DDL COMMENT；验证命令为 `go test ./internal/app/auth ./internal/domain/mfachallenges` 与 `python3 scripts/gen_schema.py --check`。

**注意**：`login_challenges.status` 与 `sessions.session_state` 是两张表的两个独立列，引用时不得混用。

## Push MFA 通知与消费

Push 的身份主体和租户边界由 challenge 与已验证会话共同确定：

1. Initiate 的 `organizationId` 只取可信会话租户；`userId` 必须与已验证会话主体一致，显式传其他用户返回 403。服务层仍以已加载用户的组织重绑 challenge，并拒绝跨组织 application；未指定 application 时解析用户组织的默认应用。
2. 只有 `pending`、未过期且尚未失败的 challenge 可转为 `push_pending`。密码登录首次可携带通用 MFA `pending` challenge 进入 Push 分发；已分发或终态的 Push challenge 必须保持 `method_type=push`。读取、轮询、批准和拒绝按上述 Cookie/Bearer 规则解析会话应用，并要求 challenge 的用户、组织、应用全部匹配，不接受请求体指定 application 绕过。Initiate 在业务事务内写 challenge、审计和 Outbox 投递意图；事务提交后 Worker 才允许调用外部通知 provider。
3. Outbox 仅保存 challenge ID、组织 ID、用户 ID 和来源 IP，不保存 provider 凭据或用户 receiver。Handler 在系统租户上下文内先重载并校验 challenge、用户、目录 provider、原生 provider 和有效期；发送前在第二个事务中再次重载 challenge、用户、目录 provider 与原生 provider，并使用第二次快照中的最新有效 receiver、provider 与凭据。challenge 的用户、组织、方法、revision、pending 状态或有效期漂移，以及第二次快照中的用户非 active、不满足 `CanLogin()`、关闭 Push、receiver/provider 为空或 provider 配置无效时，均确认事件而不发送；不是任何配置文本变化都拒绝，只有最新快照不可用才 fail-closed。已批准、已拒绝、已消费、已过期或不再启用的记录直接确认事件，不发送通知。第二次事务提交后、外部 `Send` 调用前仍存在并发窗口，因此不能承诺“Reject 完成后绝不发送”；该复核只能保证复核时点已拒绝或失效的记录不发送。
4. Push 支持 `pushbullet`、`pushover`、`slack`、`dingtalk`、`lark`、`wecom`、`bark`、`telegram`。Enable 与 Initiate 必须拒绝其他通知类型，不得把“通知工厂支持”误判为“Push MFA 支持”。
5. Token 渠道使用用户 receiver 作为接收者，凭据只来自统一 Provider 的原生 `notification_providers` 详情；目录行仅承载目录信息，不提供发送凭据回退。原生详情缺失、禁用、跨租户、provider 类型不一致或缺少渠道必需凭据时 fail-closed，旧 shell-only 配置必须迁移或重新配置。启动环境实例回退不得替代 MFA 的原生详情预检。仓储存储故障原样返回，不得伪装成认证失败。Webhook 渠道必须把原生配置中的 webhook URL 作为通知 Recipient，用户 receiver 不得充当 HTTP 目标。
6. Bark 的 device key 就是用户 receiver，同时作为通知 Recipient；provider 的 `clientSecret`/`clientID` 不改变发送目标。Verify 是纯状态轮询，先按会话用户重载真实组织和应用，再要求 challenge 的用户、组织、应用及 `method_type=push` 全部匹配，只返回 `approved`、`rejected` 或仍待确认，不消费 challenge。Get、Approve、Reject 使用同一会话应用绑定；Approve/Reject 还要求 `push_pending` 状态。密码 Login 允许通用 `pending` challenge 首次分发 Push；所有 MFA challenge 的唯一成功消费点都是签发会话的 Login 成功事务，按 `id + revision + status` 条件原子删除。Push 验证路径要求 `approved + method_type=push`；可信设备或 remember-me 等替代因子命中时，也可消费当前 challenge，但仍须通过同一条件删除门控。`rejected` 返回认证失败。
7. 外部投递是 **at-least-once**，不是 exactly-once。Provider 已接收而 Worker 尚未标记成功时发生崩溃可能重复发送；稳定事件 ID、pending 状态、有效期与双快照复核只能减少无效投递，不能消除第二次复核提交后到 `Send` 调用之间的并发窗口。客户端必须按 challenge ID 去重，重复推送不得产生额外登录会话。
8. 永久配置失败包括 `invalid_argument`、`unimplemented`、原生 provider 详情缺失/禁用/跨租户/类型漂移/缺少渠道必需凭据，以及 provider HTTP 400/401/403/404；HTTP 429、5xx、notifier 尚未装配、发送时 provider unavailable 和瞬时网络错误保持可重试。启动装配必须在通知工厂注入完成后发布 notifier，且未装配时不得返回 unavailable 的永久包装。
9. 外部错误不得原样进入日志或 Outbox `last_error`，因为其中可能包含 webhook URL 或 token。通知适配器不得把非成功响应 body 拼入错误；日志只记录 challenge ID 与稳定错误码；持久化错误使用脱敏消息。


## 恢复码（Recovery Code）

| 项 | 规范 |
|----|------|
| 存储 | **仅存哈希**（Argon2id）；明文只在生成响应中出现一次，禁止以明文 JSONB 落库 |
| 生成 | 一次性生成一组高熵随机码，互不相同；生成新组即作废旧组 |
| 消费 | 原子条件更新（未用 → 已用）；同一码重复提交一律拒绝并触发安全通知 |
| 耗尽 | 全部用尽后强制进入重新生成流程，未重新生成前不得再以恢复码登录 |
| 审计 | `mfa.recovery_code.used` / `mfa.recovery_code.exhausted`；只记 actor、来源 IP、结果，不记码值 |

结构承载：`user_mfa_config.recovery_code_hashes`（`TEXT[]`，Argon2id 哈希）与 `recovery_generated_at` 必须由声明式 Schema 承载并经生成迁移交付；**禁止明文恢复码列**。

## TOTP 失步与重同步

重同步是 **challenge 内自动门控**，不是独立端点或登录页入口（实现 `internal/app/auth/login_mfa.go`，复现：`grep -n 'totpResyncRequired\|totpResyncAfterFailures\|emitTotpResyncAudit' internal/app/auth/login_mfa.go`）：

1. 验证窗口为前后各 1 个时间步（30s，`internal/platform/mfatotp/mfatotp.go` 的 `MatchStep`）；窗口外的码一律拒绝，不因连续失败而放宽窗口。同一时间步的码重复提交按重放拒绝（`mfatotp.Replayed` 对照 `last_used_at`）。
2. challenge 累计失败满 **3 次**（`totpResyncAfterFailures`）后进入受控重同步门控：只接受**晚于最后一次失败时间步**的码（`totpResyncRequired`），强制客户端时钟/窗口前进，而不是重放同一个漂移码。
3. 进入门控时写 **`mfa.totp.resync_required`** 审计（`emitTotpResyncAudit`）；该事件在登录事务回滚后由 `persistMfaChallengeFailure` 的独立事务提交（事务内嵌入会随回滚丢弃）。若嵌入失败，转入 `auditdenial` 有界补偿：按完整安全事件维度去重、独立限流、最多重试 3 次并记录丢弃指标，不阻塞拒绝响应。payload 只含 challengeId/methodType，不含码值与密钥。事件登记以 `contracts/registries/events.yaml` 为唯一事实源，补偿语义见 [design/infrastructure/audit.md §拒绝与越权事件](../infrastructure/audit.md#拒绝与越权事件)。
4. 验证成功更新 `user_mfa_config` 对应方法的 `last_used_at`；失败计入 challenge 失败次数（上限见 §生命周期参数）。
5. 管理员「重绑 TOTP」须重新走注册 ceremony，并写 `mfa.credential.rebound` 审计。
6. 页面入口与交互以 `docs/design/frontend/registry.md` 与 `design/frontend/interaction.md` 为准。

## RADIUS MFA 两阶段验证

RADIUS 的 `passcode` 是 RADIUS password，不适用 TOTP 数字格式；设置命令的 `secret` 为 provider ID、`dest` 为 RADIUS username。设置与登录共用 provider 配置解析规则，跨组织 provider 查询按 NotFound 拒绝。

1. 首轮登录事务验证密码或首因子一次性码及必要 CAPTCHA，不携带 RADIUS passcode；到达 RADIUS MFA 时生成仅进程内的 credential proof，绑定组织、应用、用户和 challenge，并以内部 sentinel 回滚。响应返回 challengeId，禁止在数据库事务内执行 UDP。
2. RADIUS passcode 请求必须携带首轮返回的 challengeId，不自动补建 challenge。预验证事务重新检查账号锁定、用户/组织/应用状态、tag、订阅和 challenge 有效期，并在 UDP 前原子预留一次失败额度。预留执行 `Revision++` 和乐观锁更新；PostgreSQL/MySQL 均以调用方递增前的 revision 作为 `WHERE` 旧值。challenge 已达 5 次时直接返回 403，不读取 provider、不发 UDP。
3. UDP 在事务外执行。RADIUS proof 绑定 provider ID、username、完整配置、启用且已验证方法的 ID/type/enabled/verified、preferred MFA type、remember deadline，以及本次预留的 revision/失败次数；不绑定 `LastUsedAt`，避免并发正常使用误拒绝。
4. 最终登录事务复用 credential proof，不重复消费首因子 OTP 或 CAPTCHA，但重新执行准入检查、challenge 有效期检查和 provider 配置比较。预留 revision/次数漂移、方法状态漂移或 provider 配置漂移均拒绝签发会话。
5. UDP 拒绝和最终 proof 拒绝都只计一次额度；已预留请求的失败 sidecar 不得再次递增。普通 MFA 失败在回滚后的独立事务中重读并递增，optimistic conflict 最多重试两次。
6. 耗尽观察者不得物理删除 challenge，否则会破坏第 5 次已预留请求的在途 UDP；耗尽行继续由准入逻辑拒绝，直至成功消费或被相关请求机会性删除。
7. 可信设备与 remember-me 是按既有验收标准跳过 MFA 的替代因子；若请求已经执行 RADIUS 预验证，最终事务即使命中替代因子，也必须先重验 RADIUS proof，防止 provider 配置漂移绕过。
8. 所有 MFA 成功消费（含 RADIUS 登录和 Push `approved`）必须按 `id + revision + status` 条件原子执行；条件 `DELETE` 的零行结果表示并发状态变化或已消费，必须拒绝且不得签发会话或写入成功审计。Push `rejected` 不是成功消费点，Verify 也不得删除 challenge。Push 消费的存储错误不得伪装成拒绝，冲突统一映射为无效 challenge。

## 记住时长与因子绑定生命周期

**记住时长（MFA remember）唯一事实源是 `organization_settings.mfa_remember_in_hours` 列**。`security_policies.session_policy` 中的 `mfaRememberHours`/`mfaRememberInHours` 键不被任何产品代码读写，不得作为配置入口或判定依据；`session_policy` 只承载 `idleTimeoutMinutes`、`bindIp`、`bindUserAgent`。

1. 写入端：组织管理详情页「安全」区提交 `settings.mfaRememberInHours`，经 `UpdateSettingsCommand` 落该列（`internal/app/organizations/update_settings.go`）。
2. 读取端三处必须同源：登录 `mfa_required` 响应的 `mfaRememberInHours` 与成功验证后写入的 `user.mfa_remember_deadline`（`internal/app/auth/mapper.go` 的 `toMfaRequiredLoginResponse`、`internal/app/auth/login_mfa.go` 的 `mfaRememberInHours`/`applyMfaRememberDeadline`）；用户 MFA 注册 Initiate 响应（`internal/app/users/mfa_setup.go` 的 `userMfaRememberHours`）；用户详情 `mfaSetupSummary[].mfaRememberInHours`（`internal/app/users/mapper.go`）。列值为 0 或负数即关闭记住设备，不得回退到任何缺省小时数。
3. 前端登录页的「记住该设备 N 小时」只取登录响应透传的值（`web/src/shared/lib/auth-login-transitions.ts` 的 `toMfaProps`），不得自行推断或写死。

**因子绑定材料的删除语义**：`PUT /users/{id}/mfa-methods` 是全量替换，不是追加。被移除的方法行删除后，其绑定材料必须同步清空——TOTP 的 `totp_secret`、RADIUS 的 `mfa_radius_provider`/`mfa_radius_username`、Push 的 `mfa_push_enabled`/`mfa_push_provider`/`mfa_push_receiver`（`internal/app/users/replace_mfa_methods.go` 的 `clearRemovedMfaBindings`，与 `internal/app/users/admin_mfa.go` 的管理员重绑同源）。`verified` 由服务端拥有，客户端断言 `verified=true` 返回 422；启用未验证的因子同样 422。删除因子不经过独立的 DELETE 路由，也不得只删镜像集合而留下密钥列残值。

因子类型从清单中真正消失（包括仅有 legacy 密钥/材料列而缺少方法行的存量因子）属于访问吊销事件：同一事务撤销该用户的其他会话、全部 refresh/access token、trusted-device 信任记录与已接线的 remember-me family，并清空 `mfa_remember_deadline`；自助调用者的当前可信会话通过 `PreviousSessionID` 保留，管理员操作其他用户时目标会话全部撤销。MySQL 组合当前没有 remember-me 仓储，不能宣称该方言已撤销 remember-me；其余已接线能力失败均回滚。仅修改显示名或保持因子存在的禁用操作不触发全链路吊销；撤销存储失败必须回滚因子删除。平台管理员 TOTP 重绑在确实存在 TOTP 行、密钥或恢复码时采用同一吊销口径。step-up 的 TOTP 校验同样要求方法行存在且 `enabled && verified`（兼容 `app` 别名），不得仅凭残留 `totp_secret` 提升 AAL2。step-up 已签发的 AAL2/scope 尚未接入敏感业务操作的强制重认证执行点，缺口以 `OPEN-API-108` 跟踪。

注册 ceremony 的接收方口径：email/sms 的 Initiate 不返回接收方（`internal/app/users/mfa_util.go` 只回填 `MfaType`），发码接收方只能取管理员在表单填写的 `dest`，留空时回退用户档案的邮箱/手机号；TOTP 的 Initiate 返回 `otpauth://` URL，管理端必须渲染为可扫描二维码才能完成验证与启用。

因子绑定的 email/sms 发码与登录/注册共用同一投递端点，因此同样受[发码前的人机校验](login.md#发码前的人机校验fail-close)约束：绑定页与二次验证卡均以 `useCaptchaSendGate(organizationId, { force: true })` 承接点击——题以弹框出现，确认答案后请求才离开浏览器，取消则不消耗任何发送次数；组织没有可用 Provider 时回退内置 `default` 出题；发码成功后按钮按门内 60 秒倒计时锁定（与 `minSendIntervalSeconds` 同窗），服务端 429 的 `Retry-After` 直接回写该倒计时。

## 协议域声明

完整 OAuth2/OIDC 协议扩展见《design/protocol/oauth2.md》。
