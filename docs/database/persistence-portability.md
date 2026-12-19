---
doc_id: GL-IAM-DBD-005
title: 持久化仓储、事务、方言移植与真实数据库准入
version: 1.0.0
status: draft
owner: DBA/架构
approver: null
baseline: b90e114
upstream:
- GL-IAM-DBD-001
downstream:
- GL-IAM-DES-007
related:
- docs/database/physical-model.md
- docs/database/logical-model.md
- docs/adr/ADR-023-multi-dialect-abstraction.md
- docs/adr/ADR-022-declarative-schema-versioned-migration.md
- internal/domain/uow/uow.go
- internal/app/uow
- internal/bootstrap/wire_db.go
- internal/bootstrap/runtime_factory.go
- internal/bootstrap/runtime.go
- internal/infra/dialect/dialect.go
- internal/infra/postgres/shared/dialect.go
- internal/infra/postgres/uow/uow.go
- internal/infra/postgres/pgerror/pgerror.go
- internal/infra/mysql/shared/db.go
- internal/infra/mysql/uow/uow.go
- internal/platform/db/rls.go
- internal/platform/db/migrate.go
- contracts/registries/open-items.yaml
- .trae/documents/sdlc-evidence/gaussdb-review.md
- .trae/documents/sdlc-evidence/database.md
- .trae/documents/sdlc-evidence/backend.md
classification: internal
---

# 持久化仓储、事务、方言移植与真实数据库准入

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | DBA/架构 | 建立 Repository/UoW、租户与错误映射、方言接线、迁移边界及实机准入标准 | 待评审 |

## 仓储分层与组合根

持久化依赖方向为 `domain → app → infra → transport`，`platform` 提供横切能力：

- 领域层定义实体、Repository 端口和 UoW 接口，不导入 PostgreSQL/MySQL 实现。
- 应用层决定事务边界、可信租户上下文、审计与 Outbox 嵌入、幂等、锁和重试语义。
- `internal/infra/postgres/**` 使用 pgxpool、`pgx.Tx` 和 PostgreSQL SQL；`internal/infra/mysql/**` 使用 `database/sql`、`*sql.DB`、`*sql.Tx` 和独立 MySQL SQL。
- `internal/bootstrap` 是组合根，负责驱动解析、连接池、角色检查、迁移、UoW、仓储和后台 worker 的选择。
- transport 不直接写 SQL；请求租户来自已认证上下文，而不是信任 query/body/header 中的组织字段。

`internal/domain/uow` 将访问器与事务接口分开，避免 IAM、AI、Commerce 的窄回调接口因 Go 方法签名不协变而冲突。应用侧的 AI/Commerce UoW 包装基础事务运行器，只向对应用例暴露本上下文仓储。模块边界由独立门禁检查，不能借持久化移植引入反向依赖。

## 两条运行期路径

| 维度 | PostgreSQL / pgx 协议路径 | MySQL 路径 |
|---|---|---|
| 连接与 DBTX | `pgxpool.Pool`；PG 仓储使用共享 `DBTX`，事务内为同一 `pgx.Tx` | `*sql.DB`；MySQL 仓储使用 `QueryRowContext`/`QueryContext`/`ExecContext` 的最小接口 |
| UoW | `postgresuow.New(...)`；Begin、设置租户 GUC、回调、Commit，失败 defer Rollback | `mysqluow.New(*sql.DB)`；真实事务中共享 `*sql.Tx`，嵌套调用使用 SAVEPOINT，最终由外层提交/回滚 |
| 租户隔离 | 数据库 RLS + 父链谓词 + 应用可信 scope；system/super-admin 为显式特权模式 | 无同等 RLS，依赖显式 `organization_id` 或父链条件；跨租户平台能力有受控 `Unimplemented` |
| 错误映射 | `internal/infra/postgres/pgerror.Map` 在部分写边界统一映射 SQLSTATE | 各仓储独立处理；本次检索未见与 `pgerror.Map` 对等的统一 MySQL 错误号映射，不能宣称语义完全一致 |
| 迁移 | 结构/数据账本、版本链、checksum、启动完整性检查 | 启动迁移路径跳过，依赖生成 DDL 和受控初始化；当前态 V1 不是增量升级链 |
| 后台能力 | Outbox、审计链、支付查询/对账、provider 一致性、LDAP 等按装配运行 | 部分调度器显式告警跳过；不能由服务启动推断所有 worker 等价 |

MySQL 的 `Unimplemented` 是设计内的明确能力边界，不是可以忽略的空实现。平台管理员、管理员 scope、跨租户票据、部分租户身份/拓扑及 PostgreSQL 合规审计链等能力不得通过 nil pool、假成功或静默跳过伪装为可用。

## 事务、锁和一致性要求

### PostgreSQL

`WithinTransaction` 的关键顺序是：

1. `Begin`；
2. `setTenantContext` 从事务上下文读取可信 scope；
3. 普通 member 将 slug 解析为组织 UUID，并调用 `guliangiam.set_tenant_context(uuid, role)`；
4. system/super-admin 设置 `app.current_role=super_admin` 和空组织；
5. 以同一事务构造 UoW 并执行回调；
6. 成功 Commit，失败或未提交时 Rollback。

连接池 AfterConnect 设置空角色、空组织的 fail-closed 默认值，事务局部 GUC 在提交/回滚后失效。slug 解析失败时以空组织继续，使 RLS fail-closed；但这可能表现为未找到或权限错误，不等于所有仓储都显式返回同一错误码。

### MySQL

`WithinTransaction` 在外层通过 `BeginTx` 开启事务，内层检测到当前句稿不是 Beginner 时创建 SAVEPOINT；成功释放，失败回滚到保存点，外层仍决定最终提交或回滚。MySQL 不设置 PostgreSQL GUC，因此每个仓储 SQL 的租户条件、更新/删除条件和父子表 JOIN 都是安全边界。

### 共同要求

- 业务变更、审计记录和 Outbox 事件需要同事务时，应由同一 UoW/DBTX 完成；任一失败应回滚。
- `revision` CAS、行锁、唯一约束、幂等键和一次性消费条件各有适用场景，不能相互替代。
- Outbox 租约、owner、fencing 和 `SKIP LOCKED` 只解决部分并发领取问题；至少一次投递下，消费端仍需处理重复副作用。
- 支付/计量等外部副作用与数据库事务不存在天然原子性，必须保留回调、查询、对账和恢复路径。
- 事务内避免不可控外部 HTTP 调用；若现有用例存在此类行为，需按具体链路验证超时、断连和未知提交结果。

## 方言解析与生产接线缺口

`wireDeps()` 根据原始 `DB_DRIVER` 映射 `dialectKey`，调用 `dialect.New` 并记录 returning、upsert、skip_locked、RLS、JSON 等能力。随后只按 `driver` 选择 `postgresuow` 或 `mysqluow`。

关键事实：

```text
DB_DRIVER
  → driverNormalize / runtime factory
  → dialect.New(dialectKey)
  → 日志记录 d.Name()/Supports(...)
  → 按 driver 选择 PG UoW 或 MySQL UoW
  → PG 仓储使用 postgres/shared.Dialect
```

`d` 没有被赋给 `postgres/shared.Dialect`。该变量生产默认是 `dialect.PostgresDialect{}`，只有 `SetDialectForTest` 测试替换入口；本次检索未发现生产调用方。因此：

- GaussDB 继承 PostgreSQL 能力声明，但其实际 SQL 仍主要走 PostgreSQL 单例和 PG 仓储。
- KingbaseES 的 `FeatureRLS=false`、`FeatureArrayType=false` 只反映能力表；没有自动触发“应用层 TenantFilter 替代 RLS”、拒绝启动或其他降级编排。
- KingbaseES 的 `Cast(... VARCHAR(36))`、`ArrayLiteral(...)` 不会通过上述接线自动作用于 PG 仓储。
- `postgresuow` 仍直接调用 `set_config`、UUID 转换和 RLS 辅助函数；仅修改能力表不会改变这些调用。
- MySQL 有独立 `mysql/shared.Dialect` 单例和独立仓储，不能把 PG 单例结论套用到 MySQL。

这不是“只需把全局变量赋值即可安全修复”的问题。例如把 UUID cast 改为字符串形式可能影响 UUID 列比较、参数类型推断和索引使用；启用应用层过滤则要求覆盖所有 SQL，包括动态查询、JOIN、子查询、聚合、锁、批量作业和维护路径。任何接线调整都必须配合目标版本实机回归与租户攻击测试。

## 租户隔离的验证口径

| 场景 | PostgreSQL 基线必须验证 | MySQL/其他方言不得直接外推 |
|---|---|---|
| 普通列表与详情 | 只返回当前组织；伪造 query/body/path 组织字段不能跨租户 | 每条 SQL 是否有显式条件，path-ID 篡改和原生 detailId 是否重新校验组织 |
| 新增与更新 | `WITH CHECK`、父对象同租户、UPDATE/DELETE 条件不能通过 ID 移动或修改他行 | 无 RLS 时，INSERT 的 organization_id 来源及 UPDATE/DELETE WHERE 是重点 |
| 间接表 | 凭据、会话、令牌、绑定、子配置的父链谓词可达且无递归/性能陷阱 | 必须逐表验证 JOIN/EXISTS，不能因主表有过滤就认定子表安全 |
| 事务与连接池 | GUC 不串租户，提交/回滚后恢复 fail-closed，slug 解析和 system 上下文正确 | 无 GUC 可依赖；需验证事务复用、嵌套事务和批量 worker 的上下文传递 |
| 平台与跨租户 | 仅可信 system/super-admin 和审批 scope；审计票据完整 | 不支持的能力必须明确拒绝，不能退化为普通租户过滤或全表可见 |
| 后台与维护 | worker 显式 system 上下文，迁移/维护角色与应用角色分离 | 每个调度器、清理任务和 Outbox handler 的租户范围需单独审查 |

请求中间件的 TenantFilter、ScopeAuthorizer 和数据库 RLS 是不同层。任何一层都不能被描述为“唯一足够”的隔离保证。

## 错误映射与冲突语义

PG 的 `pgerror.Map` 已声明以下映射，且只在接入该函数的写边界生效：

| PostgreSQL SQLSTATE | 平台结果 |
|---|---|
| `23505` unique_violation | 409 conflict |
| `23514` check_violation | 422 unprocessable entity |
| `23503` foreign_key_violation | 422 unprocessable entity |
| `22P02` invalid_text_representation | 422 unprocessable entity |
| `40001` serialization_failure | 503 unavailable，`retryable=true` |
| `40P01` deadlock_detected | 503 unavailable，`retryable=true` |

约束名只有在调用方白名单内且符合安全标识符格式时才进入响应元数据；原始错误保留在服务端错误链。已有应用错误不会被驱动错误覆盖。

移植审查要求：

1. 确认每个 PG 写仓储是否实际调用 `Map`，不能因包存在就推断全部路径已映射。
2. MySQL 需按真实驱动错误号/SQLSTATE 验证 1062、1452、3819、1213、1205、数据截断和死锁等响应；不能只比较 HTTP 500。
3. GaussDB/KingbaseES 需验证 pgx 返回的 SQLSTATE、错误结构、约束名和事务中止行为是否与 PostgreSQL 一致。
4. 序列化失败、死锁和锁等待超时后的事务是否可重试由调用方决定；返回 `retryable` 不等于自动重试已发生。
5. 错误响应不得泄露 DSN、完整 SQL、驱动详情、密钥或敏感参数。

## Schema 漂移与启动探针

- 声明式 Schema、生成 DDL、Go/TS 类型和字典由生成器及零差异门禁约束。
- `check-sql-columns.py` 等检查可发现部分仓储 SQL 列漂移，但不能覆盖所有动态 SQL、数据库函数、表达式和真实执行语义。
- MySQL `users.Preflight` 在启动时校验部分仓储与 schema 的一致性；失败会受控拒绝启动。探针不是全模块证明，未覆盖的仓储仍需真实读写。
- PostgreSQL 启动角色检查只验证 `rolsuper=false`、`rolbypassrls=false`，不能替代 RLS 策略和迁移权限验证。
- 非 MySQL 驱动的启动迁移、管理员 scope 与完整性检查对 GaussDB/KingbaseES 同样执行；当前态 DDL 与版本账本不匹配时可能严格失败。

## MySQL 当前开放项

`contracts/registries/open-items.yaml` 中两项仍为 `open`、`closed: false`，本套文档不修改其状态：

- **OPEN-API-105**：已有真实 MySQL 8.4.13 隔离库、登录/管理端点、支付/对账、部分第二租户拒绝、审计失败回滚、用户禁用和 Provider HTTP 等证据；但 DPoP/region/crypto、其他模块跨租户矩阵、部分支付后台 query/reconcile scheduler 与新增 Provider 攻击路径的真实 HTTP 回放尚未完成。关闭必须满足其登记的全部条件。
- **OPEN-API-106**：已有单事务领取、过期/NULL 租约回收、owner/fencing 和真实 MySQL 并发证据；仍需死锁、断连、未知提交结果及生产双实例投递 E2E。fencing 不消除 at-least-once 的 handler 重复副作用。

历史“服务可启动”“指定集成测试通过”“DDL 重放成功”均不能替代上述关闭条件，也不能作为 GaussDB/KingbaseES 的兼容证据。

## 真实数据库迁移与分级准入

不同证据等级回答不同问题，不得跳级宣称“完整适配”。

| 级别 | 必须提供的证据 | 通过后的有限结论 |
|---|---|---|
| L0 静态一致 | 声明校验、四方言生成零差异、parity、SQL 列/参数检查、编译与单元测试 | 源码和生成物在静态层面一致；未连接数据库 |
| L1 全新库结构 | 精确版本/模式/拓扑的隔离库执行 DDL；catalog 核对表、列、类型、索引、约束、函数、RLS、授权；重复初始化行为明确 | 能建立结构基线；不证明应用 SQL、迁移升级或性能 |
| L2 最小应用闭环 | 真实服务启动或明确受控初始化；角色检查、可信租户、登录、一个非 SkipReBAC 管理端点、最小读写与拒绝路径；事务/审计/Outbox 同事务 | 可作为候选验证环境；不证明全模块等价或可生产部署 |
| L3 可部署候选 | 迁移/回滚和账本基线、重启与并发、双租户及 WITH CHECK、备份恢复、故障注入、关键 worker、错误映射、性能与容量证据 | 可在限定版本、拓扑和业务范围内评审部署；仍需责任人批准 |
| L4 逐域扩张 | 按域完成正常/异常/边界、跨租户矩阵、并发与外部依赖证据，并更新 ADR/OPEN 和支持矩阵 | 仅覆盖已验证域；新增模块或数据库版本需重新评估 |

### PostgreSQL 发布前的最小复演

使用新建隔离库和独立维护/迁移/应用角色，先核对数据库名与实例，再执行：

- V1→当前版本的完整前滚、失败续跑、账本 checksum 和镜像外版本拒绝；
- 明确批准的回滚链及备份恢复；
- 四场景启动回归：空库拒绝、已初始化库跳过迁移、仅结构迁移、结构加种子；
- 双租户 RLS、间接表、WITH CHECK、GUC 清理和超级用户/BYPASSRLS 拒绝；
- 登录、最小 IAM 写读、审计/Outbox 回滚、令牌和 Outbox 并发；
- 真实版本上的核心查询计划、清理批处理和备份恢复。

### MySQL 与国产库的额外门槛

**MySQL**：在 8.4+ 精确版本上验证当前态 V1、仓储 SQL、显式租户谓词和错误映射；既有库必须另有受控升级方案。OPEN-API-105/106 按各自条件独立关闭，不能互相替代。

**GaussDB/openGauss**：分别记录商业 GaussDB 与社区 openGauss、集中式/分布式、版本和兼容参数。验证 pgx 连接、`pg_roles` 与系统 catalog、扩展/函数/DO 块、事务性 DDL、GUC、RLS、UUID、数组、JSON、部分索引、`ON CONFLICT`、锁和 SQLSTATE。必须解决当前态 V1 与结构 1..N、数据 1..M 账本及种子完整性的基线关系。

**KingbaseES**：除上述 PG 兼容项外，必须明确 PG/Oracle 兼容模式，验证 UUID Cast、数组策略、RLS 实际语义和对应方言实现是否真正接入。若 `RLS=false`，要么经评审落地并验证等价应用层隔离与 fail-closed 启动条件，要么明确拒绝以不安全配置启动；不得只修改能力声明。

## 移植变更的安全顺序

1. 先在精确目标实例采集不兼容证据：具体 SQL、错误码、版本、兼容模式和最小复现。
2. 判断能否在现有 PostgreSQL/MySQL 仓储边界内做局部、可测试的修复；不得复制全仓或全局替换稳定 SQL。
3. 涉及租户、错误映射、事务、迁移账本或安全默认值的变更，先更新设计/ADR 并取得明确批准。
4. 为差异增加真实目标库回归，同时保留 PostgreSQL 基线测试和跨租户拒绝用例。
5. 更新支持矩阵、开放项关闭证据、部署说明与回滚方案；未验证项继续保留 open。
6. 新产品、全量方言扩张和无客户/合规依据的适配维护继续冻结，除非满足专项审查的解除条件。

GaussDB/openGauss 的逐模块审查表、冻结范围和解除条件见 [gaussdb-review.md](../../.trae/documents/sdlc-evidence/gaussdb-review.md)，机器可读缺口为 `OPEN-API-112`。该编号保持 open；只有满足其中的真实实例、迁移账本、租户安全和故障恢复条件后才能复核状态。
