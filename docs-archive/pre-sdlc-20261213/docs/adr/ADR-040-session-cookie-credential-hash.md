# ADR-040: 会话 Cookie 凭据与内部会话主键分离（令牌哈希存储）

- 状态：[Current]（PostgreSQL 与 MySQL 会话凭据读写、真实 Redis 多进程撤销、PG 回滚、password/LDAP/MySQL 完整服务链路均已取证；其余特殊登录入口 E2E 登记 `OPEN-API-102`）
- 日期：2026-12-04
- 关联：修订 [ADR-013](ADR-013-session-state-machine.md) 的会话标识语义；落实 [security-model.md](../architecture/security-model.md) S-04 与 [AC-SESSION-002](../acceptance-criteria.md)

## 背景

当前控制台会话 Cookie（`session_id` / `__Host-session`）的值就是 `sessions.id` 的 UUIDv7 明文：

- 签发：各登录路径经 `UUIDGenerator.NewString()` 生成 UUID，直接作为会话主键与 Cookie 值（如 `internal/app/auth/login_flow.go`）。
- 解析：`internal/transport/http/api/v1/auth/cookie.go` 取出 Cookie 后，由 `ResolveSessionContextForClient` 回源；PostgreSQL 仓储以 `WHERE s.id = $1::uuid` 定位（`internal/infra/postgres/sessions/sql.go`）。
- 缓存：会话缓存键为 `session:{sessionID}`（`internal/infra/cache/session_cache.go`），Redis 与进程内缓存均以该值为键。

这与两处既有契约冲突：

1. **S-04**：「所有 bearer 凭据只存哈希（可带前缀），明文仅在创建/轮换响应出现一次」。
2. **AC-SESSION-002**：「会话 Token 仅以哈希入库，明文只存在于 HttpOnly Cookie」。

`contracts/schema/40_session.yaml` 的 `sessions.sid` **不能**承担 Cookie 哈希：`sid` 是签发给 RP 的 OIDC 会话标识（ID Token `sid` claim、Back-/Front-Channel Logout），由 `internal/app/auth/session_sid.go` 以 `gl_sid_` 前缀独立生成。把它改成 Cookie 凭据会让 RP 持有可直接控制 OP 会话的值，并破坏单点登出语义。

风险需要准确表述：UUIDv7 不可由随机数猜测，因此这不是「可伪造会话」；问题是**数据库只读泄露、审计/SQL 日志、备份、运维查询或管理接口输出中出现的内部 ID 可被直接重放为有效会话**。主键与 bearer 凭据共用同一值，使「读到 ID」与「获得会话控制权」等价，违反凭据与标识符分离原则。

## 决策

### D1. 三标识模型 + 独立会话凭据表：内部主键不变，外部凭据独立生成且只存哈希

`sessions` 表继续承担会话状态；新增 1:1 的 `session_credentials` 表承担认证凭据。三类值语义严格分离：

| 值 | 形态 | 存储位置 | 用途 |
|---|---|---|---|
| `id` | UUIDv7 | `sessions.id` 明文主键 | 内部外键、审计关联、CAS 会话关联、管理面资源标识、缓存值对象内部 ID |
| `sid` | `gl_sid_<256bit>` | `sessions.sid` 明文（OIDC 关联标识，非 bearer） | ID Token `sid`、Back-/Front-Channel Logout；**不得**作为 Cookie 或任何认证凭据 |
| 外部会话凭据 | `gl_sess_<256bit>` 明文，仅存在于 Cookie | 不落库；`SHA-256` 后存 `session_credentials.token_hash`（64 位小写 hex，唯一索引） | **唯一**用于解析会话 Cookie 的 bearer |

`session_credentials` 的最小列集：

| 列 | 类型 | 约束/存储 | 用途 |
|---|---|---|---|
| `session_id` | UUID | 主键 + 外键 → `sessions.id`，`ON DELETE CASCADE` | 凭据行与会话行 1:1 绑定 |
| `token_hash` | 64 位小写 hex（SHA-256） | 哈希，唯一约束 | 仅用于解析会话 Cookie；**永不**出现在 API、日志、审计、前端 |
| `hash_version` | INTEGER，默认 1 | 明文 | 哈希算法版本，为未来 HMAC/KMS 版本化预留 |
| `created_at` | TIMESTAMPTZ | 明文 | 凭据行创建时间 |

不增加逐行 `token_prefix`：所有会话凭据共享固定 `gl_sess_` 前缀，逐行前缀没有辨识价值，反而扩大不必要的数据暴露面。该表沿用 RLS 与「认证回源走系统事务」的既有边界，但不提供任何管理面读取 API。

**为什么独立表优于在 `sessions` 上加 `token_hash` 列**：

1. 新表从第一行起就是 `NOT NULL`，无需对高增长 `sessions` 大表做「加可空列 → 全表回填 → 收紧 NOT NULL」的两阶段迁移；
2. 存量会话天然没有凭据行，硬切换不需要伪造回填值，也不会出现「回填哈希对应哪个 Cookie」的歧义；
3. 凭据数据与会话状态、设备信息、审计字段物理分离，可单独收紧授权与扫描规则；
4. 登录签发与撤销删除凭据行不增加 `sessions.revision` 乐观锁竞争，凭据轮换与状态迁移互不干扰。

### D2. 凭据生成与解析

- 明文：`gl_sess_` + 256 bit `crypto/rand`（复用 `platformcrypto.NewRandomSecret`，与 `session_sid.go` 同一熵标准）。
- 存储：`SHA-256(明文)`，复用 `platformcrypto.HashTokenValue`；与 access/refresh token、authorization code 的哈希口径一致。
- 解析：先对 Cookie 值做格式识别（固定前缀 + 长度），哈希后以 `JOIN session_credentials c ON c.session_id = s.id WHERE c.token_hash = $1` 查询；禁止对哈希列做范围/前缀模糊查询。
- 常量时间：按唯一索引等值查询即可；不得在取到行后用非常量时间比较哈希。
- 明文只存在于：登录响应的 `Set-Cookie` 头、当前请求内存。禁止写入访问日志、错误信息、审计 payload、Outbox、URL query。
- 会话轮换/固定防护：登录成功签发**新的**外部凭据与会话行；旧会话撤销。外部凭据轮换不改变「登录后重新生成会话」的既有语义。

### D3. 硬切换，不设 legacy UUID 双读

不采用「UUID  Cookie 回退按 `id` 查询」或「惰性补哈希」过渡。理由：

1. 双读窗口内旧攻击面持续有效，与本 ADR 的安全目标矛盾；
2. 用户已明确以最优安全设计为准、不考虑迁移成本；
3. 会话是短期状态（绝对寿命 ≤ 30 天，闲置策略更短），强制重新登录的业务代价可接受，且无需数据回填。

发布要求：

- 迁移只创建 `session_credentials` 新表（空表），**不改动 `sessions` 主键、不回填任何凭据**；
- 应用上线后，存量会话因没有凭据行且不再支持 UUID 回退而**全部失效**，用户重新认证；
- 新登录在同一事务内创建 `sessions` 行与 `session_credentials` 行；不存在「有会话无凭据」的新数据；
- 回滚应用版本会恢复 UUID 按 `id` 查询，因此**迁移回滚不等于安全回滚**；回滚预案必须同时撤销存量会话（`revoked_at = now()`）并清空/删除 `session_credentials`，同时清空所有 `session:` 共享缓存，避免旧版本重新让旧 UUID 或缓存投影生效。可执行顺序见 `docs/operations/runbook.md` §发布与回滚；自动生成的 V27 down 脚本只负责删表，不能替代该流程。

### D4. 缓存与撤销

- 缓存键改为 `session:token_hash`（或带版本前缀 `session:v2:<hash>`），值仍是完整会话投影（含内部 `id`）。
- 选择哈希而非明文作为缓存键，避免 Redis `KEYS`/监控/慢日志泄露可用凭据。
- 撤销、闲置判定、`last_seen` 更新、审计关联仍使用内部 `id`；管理面撤销按 `id` 操作后删除对应 `token_hash` 缓存键。仓储需提供 `GetByTokenHash`（返回会话投影与内部 ID），撤销路径需能由内部 ID 找到缓存键（可在会话实体中携带 `TokenHash`，或维护 `id → hash` 的短期映射；不得要求调用方重新计算明文）。
- 多实例撤销语义（2026-12-05 加固）：缓存仅保存可重建投影，**不是撤销事实源**。缓存命中时在同一个 RLS 策略事务内通过 `ActivityRepository.GetActivity(internalID)` 读取 `session_state/expires_at/revoked_at/last_seen_at/revision` 并覆盖投影的终态字段；因此 Redis `DEL` 失败、key 未过期或另一实例持有旧值都不能让已撤销会话继续通过鉴权。代价是每次缓存命中增加一次主键窄查询（不再是“只读 organizations”），但仍避免 users/applications 多表 JOIN 与完整会话扫描。不支持该可选能力的仓储 fail-closed。

### D5. CAS、OIDC 与管理面边界

- **CAS**：ST/PGT/PGTIOU 是独立随机票据（`casGenerateTicketID`），不属于 Cookie 凭据；CAS 会话关联继续使用内部 `id`。CAS 单点登出、front-channel logout、`PreviousSessionID` 的内部流转不变，只有 HTTP 入口处的「外部值 → 会话」解析改为哈希查询。
- **OIDC `sid`**：保持 `gl_sid_` 独立生成与明文存储，仅作为 RP 侧关联标识，不参与认证。
- **管理面**：会话列表/详情/撤销继续以内部 `id` 为资源标识；响应不得新增 `token_hash`、`sid` 明文（`sid` 是否展示沿用现有契约，不因本 ADR 扩大暴露）。
- **审计**：记录内部 `id`、`user_id`、动作与结果；禁止记录 Cookie 明文或其完整哈希（哈希等同可查询句柄，按敏感句柄对待）。

### D6. 协议面与多登录入口统一

所有下发会话 Cookie 的路径必须经同一签发函数（`SetOpaqueSessionCookie` 的调用点不允许各自拼值）：password、LDAP、social、MFA、QR、Face ID、WebAuthn、SAML ACS、自助 MFA/改密后重签。测试需覆盖每个入口返回的 Cookie 均为 `gl_sess_` 形态且数据库只存哈希。

### D7. MySQL 镜像方言

本轮只以 PostgreSQL 运行期基线为交付范围。声明式 Schema 变更仍按 ADR-022 生成四方言产物以维持零差异门禁，但 MySQL 仓储的 `GetByTokenHash` 与写入适配**不在本批实施**，登记于 OPEN-API-102 的边界中：

- `DB_DRIVER=mysql` 的会话解析在适配完成前必须显式报「不支持该认证路径」或保持受控不可用，**不得**静默退回 `WHERE id = ?` 造成名义哈希化、实际仍接受 UUID；
- MySQL 能力状态继续以 `contracts/registries/open-items.yaml` 为准，不得宣称双方言等价。

### D8. 同族明文凭据的后续边界（不在本 ADR 实施）

审计中发现以下值也以明文存储并直接作为 bearer/一次性凭据查询：

- `cas_tickets.ticket_id`、`pgt_iou`（CAS ST/PGT/IOU）；
- `kerberos_tickets.ticket_id`（且校验错误信息会回显 ticket）。

它们与 F2 同类（DB 泄露可重放），但生命周期短、用途不同，且 CAS 协议要求票据 ID 在协议交互中可见。是否哈希化、如何在「协议可见性 + 一次性消费 + 审计」之间取舍，应单独立项，不夹带在会话 Cookie 批次中。本 ADR 不改变其现状。

## 理由

1. **最小信任原则**：内部主键承担外键、审计、管理资源标识等多重职责，本就不应同时是认证秘密。
2. **与既有实现一致**：access/refresh token、authorization code、remember-me token、trusted device credential 均已采用「随机明文 + SHA-256 哈希入库」；会话 Cookie 是唯一例外，统一后心智模型与工具链（日志脱敏、扫描规则）可复用。
3. **不加密钥也能显著降险**：SHA-256 对 256 bit 随机串足够；不需要 HMAC pepper。pepper 只在凭据低熵（如口令）时才有意义。若未来要求「DB 泄露后连离线确认都不可行」，可再引入 KMS/HMAC，但那是增量加固，不改变本 ADR 的列模型。
4. **硬切换优于双读**：会话可强制重登、无业务数据迁移；双读会永久保留「UUID 即凭据」的降级路径，且与 S-04 的「只存哈希」字面要求不符（回退查询意味着 `id` 仍是可用 bearer）。
5. **不改 `sid`**：避免把 OIDC 登出关联标识变成认证凭据，保持协议语义正确。

## 后果

- **正面**：DB/备份/只读查询泄露不再直接给出可用会话；S-04 与 AC-SESSION-002 闭合；缓存键不再暴露可重放 ID；内部主键可继续用于审计与关联而不扩大敏感面。
- **负面**：
  - 一次强制全员重新登录；
  - 新增一张 1:1 凭据表及其唯一索引，登录多一次插入、认证回源多一次 JOIN（缓存命中路径不增加查询）；
  - 会话仓储接口、缓存失效、MySQL 适配与大量测试需要同步修改；
  - 旧 Cookie 在上线后返回 401，前端应沿用既有「会话失效 → 跳登录」处理，不得出现死循环。
- **安全注意**：哈希列本身是高价值查询句柄但**不是** bearer（持有哈希无法构造 Cookie）；仍应按内部敏感数据限制读取权限。

## 替代方案

1. **复用 `sessions.sid` 作为 Cookie 值（不采用）**：破坏 OIDC `sid` 语义，RP 获得可控制 OP 会话的句柄。
2. **新增 HMAC/pepper 哈希（暂不采用）**：对 256 bit 随机 token 无实质增益，却增加密钥轮换与多实例配置复杂度；保留为未来合规增强。
3. **UUID 双读过渡（不采用）**：安全目标不彻底、旧攻击面保留，且用户明确不考虑迁移成本。
4. **无状态会话 JWT（不采用）**：ADR-013 已否决——即时撤销、强制下线、状态机与审计会被迫以黑名单形式重新引入。
5. **只加密 Cookie 值、DB 仍存 UUID（不采用）**：密钥泄露或加密格式被绕过即失效，且没有解决「DB 中的 ID 可重放」这一核心问题。

## 验证证据

当前 PostgreSQL 与 MySQL 凭据读写均已落地（2026-12-05），证据如下；真实 Redis 多进程撤销、PG 安全回滚、LDAP 与 MySQL 完整服务组合均已完成，剩余特殊登录入口 E2E 保留在 `OPEN-API-102`。

1. **结构（已取证）**：`contracts/schema/40_session.yaml` 新增 `session_credentials`（`session_id` 主键/级联外键、`token_hash` 唯一、`hash_version`）；V27 正/回滚与四方言产物由生成器产出，`check-migrations.sh` PASS、`check-schema-parity.py` PASS（165 表）、`gen_schema.py --check` 零差异。隔离 PG 库从 V1 连续迁移至 V27 成功；全新库 `guliangiam_f2_grant_verify` 迁移后以 `has_table_privilege` 实测 `guliangiam_app` 对 `session_credentials` 的 SELECT/INSERT/UPDATE/DELETE 均为 true，`SET ROLE guliangiam_app` 查询该表受 FORCE RLS 约束（无租户上下文时仅见 0 行）；另以非属主 `guliangiam_app` + `app.current_role=member` 实测同租户 SELECT/INSERT 成功、切换到他租户 UUID 后 SELECT 为 0 行。生成器自 V27 起在全部 DDL 之后重放应用角色授权——授权若置于 `CREATE TABLE` 之前会漏掉新表（真实 PG 复验发现并修正）。
2. **签发（单元/路由回归）**：`domain/sessions/credential.go` 使用 256 bit CSPRNG + `gl_sess_` 前缀，`CredentialPlaintext` 标记 `json:"-"`；password/LDAP/social/Kerberos/Face ID/QR（含匿名扫码）/WebAuthn/SAML/MFA/改密与重置轮换均已接入。Kerberos login/negotiate 有回归用例断言明文凭据只出现在 Set-Cookie、不出现在 JSON；SAML ACS 有回归用例断言 public 路由从 Cookie 解析内部 `PreviousSessionID`，且非 401 解析失败中止 ACS。`go test ./...` 全绿。
3. **解析（真实 PG 取证）**：`GetByTokenHash` 经 `sessions JOIN session_credentials` 解析；临时真实 PG 用例验证正确哈希命中内部会话、`GetByID` 回填同一 `TokenHash`、未知哈希拒绝（测试后已删除临时文件）。旧 UUID 不再作为 Cookie 查询键；`GetByID`/`GetByIDForOrganization`/`List` 使用 `LEFT JOIN` 回填哈希，保证缓存索引可重建。
4. **缓存与撤销（单元回归）**：内存/Redis 均维护 `token_hash → 内部 ID` 索引，会话主体仍按内部 ID 缓存；Delete 同步删除索引，批量撤销 `InvalidateAll`。`internal/infra/cache` 与 `internal/infra/postgres/sessions` 测试通过。
5. **协议（现有回归）**：CAS/OIDC `sid` 未改动；`go test ./...` 含 CAS、OIDC、front/back-channel logout、SAML ACS 用例。登出族新增终态解析：过期/撤销会话仍能按凭据取得内部 ID 并执行 CAS/front-channel 清理，依赖故障返回错误而非按“未知 Cookie”静默成功；密码重置新增无当前会话时仍 `RevokeByUser` + 撤销 refresh/access token 的回归。尚未执行真实 RP/浏览器栈 E2E。
6. **审计与日志**：未新增 Cookie 明文日志；明文只经 `Set-Cookie` 与请求内存流转。既有全量日志脱敏门禁待最终 `verify-docs.sh`/CI 复核。
7. **MySQL（2026-12-05 已适配）**：`internal/infra/mysql/sessions/repository.go` 与 PG 对齐：Create 写 `sessions` + `session_credentials`，提供 `GetByTokenHash`、`GetActivity`，GetByID/List 回填 `TokenHash`，不回退 `WHERE id = ?` 认证。sqlmock 契约测试通过；在隔离 MySQL 8.4.13 + 生成的当前态 DDL 上，真实覆盖 Create 双写、DB 只存哈希、哈希命中、GetByID 回填、未知哈希 404、撤销后 GetActivity；另在真实事务中 Create 后 ROLLBACK，验证 sessions 与 session_credentials 均为 0 行（同连接同事务，不会留下无会话凭据）。MySQL UoW 暂未接 SessionCacheUoW，因此走 DB 回源与权威活性查询，不使用 Redis 快速路径。

8. **安全回滚（2026-12-05 真实 PG 演练）**：全新隔离库 V1→V27，插入会话与凭据；撤销全部会话、删除独立测试 Redis 中的 `session:` 键后，执行 `migrate rollback -version 27 -yes`。实测 `session_credentials` 消失、结构账本最大值回到 26、`structure/27` 账本行删除、旧 UUID 活跃会话数为 0；再次 `migrate up` 恢复 V27 成功。回滚命令在同一事务执行生成的 down 与账本删除，仅允许最新结构版本，V1 禁止，生产需额外显式开关。
9. **真实 HTTP/浏览器与双实例（2026-12-05）**：隔离 PG + 非 superuser 应用角色 + 独立 Redis，管理员 password 登录返回 `gl_sess_` HttpOnly Cookie，响应体不含明文凭据；DB 中 `token_hash` 均为 64 位 SHA-256，无 `gl_sess_` 明文。当前 Cookie 访问 `/auth/account` 200，内部 UUID 与随机凭据均 401；直接 DB 撤销后 Redis 旧键仍存在，但请求立即 401。两个真实后端进程共享 PG/Redis：A 登录、B 访问 200，DB 撤销后 B 立即 401。`PLAYWRIGHT_CHANNEL=chrome` 的浏览器 setup 登录通过。特殊协议入口未在本轮外部依赖环境逐一重放，不宣称“全入口 E2E 完成”。

10. **MySQL 完整服务链路（2026-12-05 真实 HTTP）**：隔离 MySQL 8.4.13 + 生成 DDL + 真实后端 `DB_DRIVER=mysql` 启动，password 登录 200 并下发 `gl_sess_` HttpOnly Cookie，响应体无凭据；`session_credentials.token_hash` 为 64 位 hex 且无 `gl_sess_` 明文，当前 Cookie `/auth/account` 200，内部 UUID、随机凭据与 DB 撤销后均 401；再次登录后 logout 清除 Cookie、会话置 `revoked`、`/auth/account` 401。链路中修复三个真实阻断：`GetByLoginIdentifier` 重复 JOIN `user_profiles p`（Error 1066）；`records.Create` 对所有未入链记录写 `chain_id=''`/`chain_seq=0` 导致同组织第二条记录唯一键 1062，以及空 `actor_id=''` 违反可空 FK 导致匿名审计 1452；用户聚合把 `created_ip`/`register_type`/`mfa_radius_*` 等 NOT NULL 列误绑 NULL（1048）。按 ADR-031，MySQL 审计行不计算链哈希，改用逐记录唯一的 `pending:<recordID>` 占位 `chain_id`，保持 `chain_status=pending`、`entry_hash=NULL`，不伪造可校验链。另跳过 MySQL 下仅 PG 仓储的 payments query/reconcile 与 provider consistency 后台 worker，消除 nil `pgxpool` 首轮 panic。
11. **LDAP 真实目录链路（2026-12-05 真实 HTTP）**：隔离 PG + 独立 Redis，连接真实公网 OpenLDAP 测试目录（Forumsys 公共测试服务，仅使用其公开测试账号），`POST /api/v1/auth/login/ldap` 首次登录自动注册成功并显式写入 `user_identities`，再次登录按 provider identity 命中且不重复建用户；两次均返回 `gl_sess_` HttpOnly Cookie，响应体无凭据，DB 为 64 位 SHA-256 且无明文；当前 Cookie `/auth/account` 200，内部 UUID 401，logout 清 Cookie、会话 `revoked`、后续 `/auth/account` 401。修复 LDAP/social 自动注册漏填 `Profile.UserID` 导致 PG `user_profiles.user_id` UUID 参数 22P02（PG/MySQL 用户聚合 Create 统一以 `User.ID` 回填），以及 LDAP 身份只存在内存、未在同一事务调用 `CreateIdentity` 的缺口。本地私网 LDAP 按 [LDAP 出站安全契约](../design/protocol/ldap.md) 默认拒绝，未以环境变量绕过；内网 allowlist 需独立安全审批，不属于本次凭据链路验证的例外。

剩余出口（关闭 OPEN-API-102 前）：其余特殊登录入口（social/Kerberos/Face ID/QR/WebAuthn/SAML/MFA/改密）在真实外部依赖或完整夹具下的专项 Cookie E2E。LDAP、MySQL 完整服务组合、真实浏览器 password 主链路、旧 UUID/随机值拒绝、双实例 Redis/DB 撤销与 PG 安全回滚均已取证。

## 复审条件

- 若合规要求「DB 泄露后亦无法离线验证 token」或需要跨区域统一 pepper，评估引入 KMS/HMAC 版本化哈希（`hash_version` + key id）。
- 若会话迁移到独立高吞吐存储（ADR-013 复审条件），双标识模型仍适用，但缓存与索引方案需随存储重审。
- 若 CAS/Kerberos 票据单独立项，应复用本 ADR 的「内部 ID / 外部凭据 / 协议关联标识」三分原则。
