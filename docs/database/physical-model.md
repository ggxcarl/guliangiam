---
doc_id: GL-IAM-DBD-004
title: 物理数据模型、索引约束、存储与迁移
version: 1.0.0
status: draft
owner: DBA/架构
approver: null
baseline: b90e114
upstream:
- GL-IAM-DBD-001
downstream: []
related:
- docs/database/logical-model.md
- docs/database/persistence-portability.md
- docs/generated/database/tenant.md
- docs/generated/database/identity.md
- docs/generated/database/authz.md
- docs/generated/database/session.md
- docs/generated/database/protocol.md
- docs/generated/database/audit.md
- docs/generated/database/governance.md
- docs/generated/database/commerce.md
- docs/generated/database/ai_gateway.md
- docs/generated/database/metering.md
- docs/generated/database/platform.md
- docs/generated/database/support.md
- docs/generated/database/workload.md
- contracts/schema/00_infra.yaml
- scripts/gen_schema.py
- scripts/gen_database_dictionary.py
- internal/platform/db/migrate.go
- internal/bootstrap/migrate.go
- internal/bootstrap/integrity.go
- internal/bootstrap/db_role_check.go
- db/postgresql
- db/mysql
- db/gaussdb
- db/kingbasees
- db/rollback
- docs/adr/ADR-022-declarative-schema-versioned-migration.md
- docs/adr/ADR-023-multi-dialect-abstraction.md
- .trae/documents/sdlc-evidence/database.md
classification: internal
---

# 物理数据模型、索引约束、存储与迁移

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | DBA/架构 | 建立 schema、类型、索引约束、RLS、存储核验及四方言迁移边界 | 待评审 |

## 物理结构的权威来源

物理模型由 `contracts/schema/*.yaml` 经 `scripts/gen_schema.py` 生成。每个域字典列出表级 PK、RLS、分区声明、生命周期，以及补齐隐式列后的字段、PG/MySQL 类型、默认值、索引、CHECK/UNIQUE 和外键。字典不读取真实数据库 catalog，因此下列内容必须区分“声明可生成”与“实例已验证”。[契约事实]

不得直接编辑：

- `db/postgresql/V*.sql`、`db/rollback/*.down.sql` 及 `internal/bootstrap/schema_sql/*.sql`；
- `db/mysql/V1__*.sql`、`db/gaussdb/V1__*.sql`、`db/kingbasees/V1__*.sql`；
- `docs/generated/database/*.md`；
- Go/TypeScript 结构生成类型。

结构变更入口是声明层，随后重新生成迁移、回滚、字典和其他下游产物。具体命令以 ADR-022 与脚本帮助为准，不能用手工 SQL 修补已记账迁移。

## Schema 与数据库对象

### 声明的 schema、扩展和函数

`00_infra.yaml` 声明统一 schema `guliangiam`，主要基础设施包括：

- 必需扩展 `pgcrypto`；可选扩展 `pg_stat_statements`，后者还受 `shared_preload_libraries` 等实例配置约束。
- `set_tenant_context`、`current_organization_id`、`is_super_admin`、`resolve_org_id` 等函数，以及用户 `is_deleted` 派生列的触发器。
- 应用角色 `guliangiam_app`，声明 schema USAGE、表 DML、函数 EXECUTE 等授权；迁移角色和实际部署角色需分开管理。
- 全局 RLS 强制开关及默认租户谓词。表级 `rls_predicate` 可通过父表 EXISTS/IN 表达间接租户关系。

这些对象在 GaussDB/openGauss、KingbaseES 上是否支持相同签名、PL/pgSQL 行为、扩展名称、函数稳定性、触发器和 GUC，必须按精确版本及兼容模式验证。DDL 复用 PostgreSQL 文本不构成支持证明。

### 迁移账本是独立例外

`guliangiam.schema_migrations` 由 `internal/platform/db/migrate.go` 直接创建和维护，**不是**声明式 Schema 中的业务表，也不应出现在域字典的业务表清单中。其主键为 `(kind, version)`，记录 name、checksum、applied_at、execution_ms；`kind` 区分 structure 与 data。

这意味着物理库盘点应同时报告：

1. 声明式业务对象及 `00_infra` 对象；
2. 迁移账本及其实际版本、校验和；
3. 部署创建的额外角色、授权、扩展和运维对象。

不得把账本表纳入业务域模型，也不得通过修改声明 Schema 重建或清空账本。

## 类型映射与精度

字典为每列提供逻辑类型、PG 类型和 MySQL 类型。下表仅解释物理映射原则，不复制逐列清单。

| 逻辑/语义 | PostgreSQL 基线 | MySQL 镜像注意事项 |
|---|---|---|
| UUID 标识 | `UUID` | `CHAR(36)`；排序、字符集、隐式转换与索引体积需实测 |
| 有界字符串 | `VARCHAR(n)` | 按长度和 utf8mb4 语义映射；索引长度及唯一约束需在目标版本验证 |
| 长文本、证书、载荷 | `TEXT` | `TEXT`/相应长类型；TEXT 默认值限制按生成器策略处理 |
| 时间 | `TIMESTAMPTZ` | `TIMESTAMP(6)`，使用 `CURRENT_TIMESTAMP(6)` 等避免秒级截断；时区语义需单独验证 |
| 金额 | `DECIMAL(19,4)` 等声明精度 | 保持 DECIMAL，禁止改为 FLOAT/DOUBLE；真实舍入和 CHECK 行为需测试 |
| 布尔 | `BOOLEAN` | `TINYINT(1)`，扫描与驱动转换由仓储适配 |
| JSON/扩展属性 | `JSONB` 及声明的默认值/表达式 | 映射为 JSON 等类型；部分表达式默认值、索引和 CHECK 需生成器改写 |
| 数组 | `TEXT[]` 等 | 无等价原生数组时采用相应 JSON/生成或投影策略；不得假设 GaussDB/Kingbase 与 PG 完全相同 |
| 网络/二进制等 | 按声明映射（如 INET/BYTEA） | 存在方言特定转换；逐列以字典和生成器为准 |

主键通常为应用生成的 UUIDv7，不使用数据库序列或默认 UUID 函数。该约定减少方言差异，但不意味着 UUID 列在所有数据库具有相同存储和比较行为。

## 主键、唯一约束与外键

### 主键和唯一约束

- `pk` 生成单列或复合 `PRIMARY KEY`；一对一子表常以父标识作为主键。
- `constraints[]` 生成 `UNIQUE`、`CHECK` 和 `UNIQUE_PARTIAL` 等。部分唯一索引的谓词必须与业务查询的软删除条件一致，否则可能出现“数据库约束存在，但冲突未被预期拦截”。
- `ON CONFLICT` / `ON DUPLICATE KEY` 的仲裁目标必须能落到真实唯一约束或部分唯一索引。静态检查可发现声明问题，但不能证明目标库的谓词匹配、表达式类型和权限允许该语句。
- 唯一冲突通常映射为应用冲突错误；具体映射见 DBD-005。不能只依赖错误字符串判断约束名。

### 外键

- `fk_constraints[]` 生成 FK 和 `on_delete/on_update`，前向引用由生成器排序或延迟补加。
- 删除动作包括 `CASCADE`、`SET NULL`、`RESTRICT` 等，必须结合历史证据和隐私要求审查，不能统一改成级联删除。
- MySQL 对引用带 `ON UPDATE/ON DELETE` 动作列的 CHECK 有额外限制；生成器可能增加 `VIRTUAL INVISIBLE` 投影列。这些列是方言实现细节，不属于业务实体，也不应被前端或 API 当作新增字段。
- 逻辑引用和待补 FK 见 [DBD-003](logical-model.md#引用完整性与删除语义)；物理字典的“无外键”可能是已裁决的多态或历史保留，不一定是遗漏。

## 索引与查询物理设计

`indexes[]` 可表达普通/唯一索引、索引方法、表达式及 predicate。字典逐项列出名称、列、唯一性、using 和 predicate。

设计和审查原则：

1. 租户前导列、父 ID、状态、过期时间、创建时间和外部流水等索引必须来自真实查询，而非按“所有筛选字段”机械添加。
2. 部分索引常用于 `deleted_at IS NULL`、`revoked_at IS NULL`、特定状态或非空字段。查询谓词必须匹配，否则优化器可能无法使用。
3. PostgreSQL GIN、表达式索引、`INCLUDE`、排序方向和部分索引能力不能自动外推到 MySQL 或国产库。生成器对 MySQL 不支持的索引会跳过或改写，具体以生成 DDL 和 parity 豁免为准。
4. 索引会增加写入放大和存储成本。审计、用量、事件和 Outbox 等高写入表需用真实数据分布评估批量清理、HOT 更新、索引膨胀和 VACUUM；本基线没有实测结果。
5. `check-sql-columns`、`check-sql-args` 等静态门禁不能替代 `EXPLAIN`、慢查询和锁等待证据。

`[待确认]` DBA 需在等价数据量和目标版本上提供核心列表、令牌查询、Outbox 领取、审计链写入、支付对账和计量聚合的执行计划，记录是否使用预期索引、扫描行数、排序/临时文件及锁等待。

## RLS、角色与授权的物理前提

PostgreSQL 基线的隔离链包括：

- 表级 `ENABLE`/`FORCE ROW LEVEL SECURITY`；全局 `rls.force: true` 与表声明合并解释。
- 默认策略调用 `is_super_admin()` 或比较 `organization_id = current_organization_id()`；间接表使用父表子查询。注册表要求 `WITH CHECK`，并禁止恒真策略。
- 事务内通过 `set_config(..., true)` 设置 `app.current_organization_id` 与 `app.current_role`；连接建立时设置空角色/空组织的 fail-closed 默认值。
- 应用连接角色不得为超级用户或 `BYPASSRLS`。启动检查查询 `pg_roles` 的 `rolsuper`、`rolbypassrls`，任一为 true 或查询失败即拒绝启动；该检查对所有 pgx 协议分支执行，包括 GaussDB/KingbaseES。

必须区分三件事：

1. **角色属性检查通过**：只说明当前角色不是 PG 语义上的 superuser/bypassrls，不证明每条策略、每个父链子查询和每个 SQL 都安全。
2. **RLS 已启用**：不证明应用事务正确设置 GUC，也不证明表 owner、SECURITY DEFINER、维护连接和后台 worker 的权限边界正确。
3. **Kingbase 能力声明 `RLS=false`**：当前不会自动关闭 RLS、不会自动启用等价应用层过滤，也不会改变 PG UoW 的 GUC 调用。实际行为必须逐版本验证；在等价方案落地前，不能把该标志当成安全降级。

MySQL 不使用这套 RLS，租户隔离依赖显式 `organization_id`/父链谓词。平台管理员、跨租户运维及部分拓扑能力存在明确 `Unimplemented`，不能用“表已生成”推断能力可用。

## 存储、分区与容量：已知与未知

| 项目 | 当前可写事实 | 必须实机核验 |
|---|---|---|
| PostgreSQL 表存储 | 声明 schema，未声明具体 tablespace、WITH 参数或存储引擎；字典注明 heap/默认表空间需实例核验 | 实际访问方法、tablespace、fillfactor、autovacuum、TOAST、膨胀、磁盘与备份容量 |
| 分区 | 字典的 `partition` 来自 `partition_by` 声明；基线声明没有实际分区定义，不能把生命周期中的“按分区/清理”文字当成已分区 | `pg_partitioned_table`、分区键/边界、默认分区、索引与 FK 限制、分区维护和归档作业 |
| MySQL 存储 | 生成器声明 InnoDB、utf8mb4、utf8mb4_unicode_ci | 实际参数、行格式、主键聚簇代价、索引长度、字符集排序规则、锁与事务隔离级别 |
| GaussDB/openGauss/KingbaseES | 复用 PG 渲染；引擎、表空间、分区与兼容行为在字典中标为待核验 | 产品/版本/兼容模式/拓扑对应的存储引擎、表空间、分布键、分区、schema 和字符集；禁止套用集中式或 PostgreSQL 经验 |
| 备份与恢复 | 生命周期和 DR 注册表提供策略输入，不由 DDL 自动实现 | 备份一致性、WAL/binlog、恢复时间目标、跨区域副本、备份加密和恢复演练 |

当前没有真实容量、TPS、数据增长率、分区数或表空间实测数据，本文不提供虚构数值。多区域布局、区域级 schema、分布式分布键和对象存储归档属于独立部署/设计议题，不能从 `tenant_instances` 表存在推断已完成物理部署。

## 迁移链与当前态 V1

### PostgreSQL：冻结 V1 加增量

基线 `b90e114` 的嵌入迁移声明为结构 V1–V28、数据 V1–V2；`db/postgresql/`、`db/rollback/` 和 `internal/bootstrap/migrate.go` 是版本集合事实源。

- **V1 是历史冻结基线的渲染**，不是每次从当前声明覆盖的“当前态全量 V1”。
- V2+ 由相邻活动快照 diff 生成增量及配对回滚；最新活动快照应与当前声明一致。
- 全新隔离库按版本顺序执行至最新；既有库依赖账本、校验和与连续版本。
- 服务默认不自动迁移、不自动播种；`-migrate`/`-seed` 或显式环境变量才开启。`-seed` 隐含结构迁移。
- 每个迁移与账本行在同一事务中执行；校验顺序、重复版本、checksum、未知新版本和镜像外版本。生产禁止通过 `ALLOW_CHECKSUM_DRIFT` 修复漂移。
- 数据 V2 是历史 `admin_profile_enrich` 例外，文件不可变；它不是新增种子版本机制。

### MySQL、GaussDB、KingbaseES：当前态 V1，非增量链

这三个方言目录只有当前声明重新渲染的全量 V1：

- 适用于新建隔离库的结构基线或方言 parity 检查；
- **不是既有数据库的 V1→V2→…→VN 升级链**，重复执行也不会自动把旧库安全升级到当前声明；
- 不具备与 PostgreSQL 同等的版本史、配对回滚和账本语义，不能用文件名 `V1` 推断存在可追溯升级路径。

MySQL 的真实升级需另行制定经评审的受控迁移、备份、回滚和验证方案。GaussDB/KingbaseES 若手工导入当前态 V1，还会遇到下一节的账本与完整性基线问题；在没有版本映射和基线化方案前，不能直接纳入现有启动器。

## 启动完整性与角色检查的实际影响

对非 MySQL 驱动，`NewRuntime` 调用 `migrateAndSeed()`，随后执行管理员 scope 与启动完整性检查；`runtime_factory.go` 在进入 `NewRuntime` 前执行 PG 角色属性检查。

默认严格完整性检查要求：

- 结构账本覆盖期望的 `1..N`，数据账本覆盖期望的 `1..M`；
- 核心种子表非空；
- 内置管理员存在且口令哈希非空。

因此，**仅手工导入 GaussDB/KingbaseES 当前态 DDL，而没有相应结构 1..N、数据 1..M 账本和种子数据，默认严格启动会失败**。直接在当前态库重放全部 PostgreSQL V1→V28 也不是已验证的基线化方案：V1 与当前态 V1 的内容不同，增量可能重复添加已有对象或不兼容。

`BOOTSTRAP_INTEGRITY_STRICT=false` 只允许非生产显式完全跳过启动完整性校验，不会补齐迁移能力，也不构成生产准入方案。生产禁止关闭严格校验。

`[待确认]` 目标数据库需验证 `pg_roles` 查询字段与语义、`pg_policies`/系统 catalog、DO 块、扩展、GUC、RLS、部分索引、`ON CONFLICT`、事务性 DDL、咨询锁及迁移 SQL 的行为，并明确全新库和既有库各自的账本基线。

## 真实库物理验收清单

以下为执行要求，不是本轮已执行结果。所有命令必须针对新建或经批准的隔离库，先核对 `current_database()`、实例地址、版本和兼容模式；禁止指向开发共享库或生产库。

1. **版本与拓扑**：记录精确产品版本、兼容模式、集中式/分布式拓扑、字符集、时区、隔离级别和扩展清单；GaussDB、openGauss、KingbaseES 证据分别保存。
2. **结构重放**：全新库执行对应方言当前态 DDL 两次或按设计验证幂等；核对表、列、类型、约束、索引、RLS、函数、触发器和授权与声明一致。
3. **PostgreSQL 增量**：从 V1 按链前滚到最新，再按批准范围验证回滚；核对每版账本、checksum、失败回滚、重启续跑、未知版本和镜像外版本拒绝。
4. **角色与 RLS**：验证非 owner、非 superuser、非 BYPASSRLS 应用角色；双租户读写、间接表、WITH CHECK、事务结束后 GUC 不串用、特权 system 路径及拒绝路径。
5. **约束与仲裁**：验证唯一/部分唯一、FK 删除动作、CHECK、金额精度、`ON CONFLICT`、软删除活跃唯一性和 MySQL 投影列行为。
6. **并发与故障**：验证令牌轮换、Outbox 多 worker 领取、租约回收、死锁/断连/未知提交结果、审计链并发及迁移中断后的账本一致性。
7. **存储与性能**：采集真实 catalog、表/索引体积、执行计划、锁等待、VACUUM/统计信息和批量清理影响；不得用声明计数代替容量实测。
8. **备份与恢复**：验证备份、时间点恢复或逻辑恢复、迁移前快照、回滚演练和恢复后的账本/RLS/管理员完整性。
9. **启动闭环**：真实服务完成迁移或明确跳过、种子与管理员检查、角色检查、登录和最小 IAM 读写；保存脱敏日志及数据库名证据。

## 按域字典链接

以下覆盖生成器当前输出的全部 13 个域。字段级问题进入对应页，不在本文件复制。

1. [tenant — 租户、Outbox、幂等与拓扑](../generated/database/tenant.md)
2. [identity — 用户、应用、Provider 与验证](../generated/database/identity.md)
3. [authz — 角色、组、Casbin 与 ReBAC](../generated/database/authz.md)
4. [session — 会话、令牌、WebAuthn 与设备](../generated/database/session.md)
5. [protocol — 授权码、设备码、票据与协议挑战](../generated/database/protocol.md)
6. [audit — 审计记录、链锚点与跨租户证据](../generated/database/audit.md)
7. [governance — 治理、通知、IGA、风险与集成](../generated/database/governance.md)
8. [commerce — 商品、订单、订阅、支付与对账](../generated/database/commerce.md)
9. [ai_gateway — 模型路由、密钥、用量与计量](../generated/database/ai_gateway.md)
10. [metering — 计量事件、聚合与配额](../generated/database/metering.md)
11. [platform — 加密密钥、重加密与平台管理员](../generated/database/platform.md)
12. [support — 工单、消息与表单](../generated/database/support.md)
13. [workload — 身份池、联邦信任与服务账号](../generated/database/workload.md)
