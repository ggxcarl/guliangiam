---
doc_id: GL-IAM-DBD-001
title: 数据库设计导航、模型边界与事实源
version: 1.0.0
status: draft
owner: DBA/架构
approver: null
baseline: b90e114
upstream:
- GL-IAM-ARC-001
- GL-IAM-GOV-001
downstream:
- GL-IAM-DBD-002
- GL-IAM-DBD-003
- GL-IAM-DBD-004
- GL-IAM-DBD-005
related:
- docs/engineering/document-control.md
- docs/engineering/document-templates.md
- docs/database/conceptual-model.md
- docs/database/logical-model.md
- docs/database/physical-model.md
- docs/database/persistence-portability.md
- docs/generated/database/identity.md
- contracts/schema
- contracts/registries/referential-integrity.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/tenant-isolation.yaml
- contracts/registries/open-items.yaml
- scripts/gen_database_dictionary.py
- .trae/documents/sdlc-evidence/database.md
- .trae/documents/sdlc-evidence/backend.md
- .trae/documents/sdlc-evidence/gaussdb-review.md
- docs/adr/ADR-022-declarative-schema-versioned-migration.md
- docs/adr/ADR-023-multi-dialect-abstraction.md
classification: internal
---

# 数据库设计导航、模型边界与事实源

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | DBA/架构 | 建立 DBD-001 至 DBD-005 的数据库模型、物理结构、持久化移植与证据边界 | 待评审 |

## 目的与范围

数据库设计覆盖组织与租户、身份与授权、会话与协议凭证、审计与治理、商业与计量、AI 网关和工作负载身份。本文件是数据库文档集入口，说明模型层次、事实源、方言定位、生成字典用法和验证边界。

本套文档描述当前声明与代码能够证明的结构及约束，不把目标态分区、多区域物理部署、备份容量、真实实例性能或国产数据库兼容性写成已验收事实。完整字段、类型、默认值、索引、约束、外键、RLS 谓词和生命周期标注只存在于生成字典及声明式 Schema，正文不维护第二份全量清单。

## 文档地图

| ID | 文档 | 回答的问题 | 主要消费者 |
|---|---|---|---|
| DBD-001 | 本文 | 模型如何分层，事实源和字典在哪里，各方言属于什么级别 | 全部研发、DBA、架构与测试 |
| DBD-002 | [概念模型](conceptual-model.md) | 核心业务实体、Mermaid ER、租户所有权和关系基数是什么 | 产品、架构、领域研发 |
| DBD-003 | [逻辑模型](logical-model.md) | 逻辑实体的键、不变量、引用完整性、生命周期和敏感级别如何裁决 | 领域研发、安全、DBA |
| DBD-004 | [物理模型](physical-model.md) | 物理 schema、索引、约束、方言类型、存储核验和迁移链如何组织 | DBA、后端研发、SRE |
| DBD-005 | [持久化与可移植性](persistence-portability.md) | Repository、UoW、方言、租户过滤、错误映射及真实库准入如何衔接 | 后端研发、架构、测试、DBA |

GaussDB/openGauss 的专项静态审查见 [gaussdb-review.md](../../.trae/documents/sdlc-evidence/gaussdb-review.md)。该报告给出逐模块审查范围、冻结边界和解除条件，不替代真实实例验收。

## 模型关系与层次

```text
业务概念与租户所有权（DBD-002）
        ↓ 细化为实体、键、状态、引用与敏感分级
逻辑数据模型（DBD-003）
        ↓ 由声明式 Schema 映射为方言结构
物理数据模型（DBD-004）
        ↓ 由 Repository / UoW / 迁移执行器消费
运行期持久化与方言边界（DBD-005）
        ↓ 按域生成
generated/database/*.md 完整表级字典
```

三层模型的职责不同：

- **概念模型**解释业务聚合及基数。多态引用和跨聚合历史证据可以没有单一物理外键，图中以逻辑关系表示。
- **逻辑模型**定义主键、外部标识、唯一键、状态闭集、乐观锁、软删除、物理或逻辑引用、生命周期及数据敏感级别。
- **物理模型**描述声明可生成的 PostgreSQL、MySQL、GaussDB 和 KingbaseES 结构，以及必须到目标实例核实的 catalog、存储和执行计划事项。

实体关系的权威细节不是手绘 Mermaid，而是 `contracts/schema/*.yaml` 中的表、列、`pk`、`constraints`、`indexes`、`fk_constraints` 与 `rls_predicate`。概念图只覆盖主干，不能用于判断某张表是否存在或某个字段是否可空。

## 事实源与生成物

| 事实类别 | 唯一或首要来源 | 使用规则 |
|---|---|---|
| 表、列、逻辑类型、主外键、索引、CHECK、RLS、隐式列 | `contracts/schema/*.yaml`，加载规则以 `scripts/schema_common.py` 为准 | 修改声明层后运行生成器；不得手改 DDL 或字典 |
| 数据库扩展、函数、触发器、角色和全局 RLS 开关 | `contracts/schema/00_infra.yaml` | 目标库仍需验证扩展、函数、角色和 GUC 的真实行为 |
| 物理外键之外的多态、生命周期和历史引用 | `contracts/registries/referential-integrity.yaml` | `pending_physical_fks` 未关闭时不得把逻辑引用描述成已强制 FK |
| 数据保留、过期清理、隐私擦除 | `contracts/registries/lifecycle.yaml` | 登记策略不等于清理任务已在所有方言执行 |
| 直接、间接、自作用域、平台和全局表分类 | `contracts/registries/tenant-isolation.yaml` | 分类须与 RLS 谓词和实际访问路径共同验证 |
| 状态及合法迁移 | `contracts/registries/state-machines.yaml` | CHECK 与应用状态机分别核对，不把字符串存在当成迁移已验证 |
| 开放项及关闭条件 | `contracts/registries/open-items.yaml` | 只有满足 `close_condition` 的证据才能关闭；本套文档不改状态 |
| 迁移版本、嵌入 SQL、校验和与账本语义 | `internal/bootstrap/migrate.go`、`internal/platform/db/migrate.go`、`db/postgresql/` | 版本清单和实际执行结果以代码、账本及隔离库证据为准 |
| 域数据字典 | `docs/generated/database/<domain>.md` | 由 `scripts/gen_database_dictionary.py` 生成，禁止手工编辑 |

字典生成器复用 `load_tables()`，因此会包含 `created_at`，以及由 `soft_delete`、`revision` 等标志推导的 `updated_at`、`deleted_at`、`revision`。生成器还会合并生命周期与逻辑引用登记，但不连接数据库，不读取真实 catalog，也不证明某条清理策略已有调度器执行。[代码事实]

重新生成与零差异检查：

```bash
python3 scripts/gen_database_dictionary.py
python3 scripts/gen_database_dictionary.py --check
```

## 数据库与方言定位

| 数据库/产品 | 当前定位 | 不得外推的结论 |
|---|---|---|
| PostgreSQL | 唯一产品、安全与升级基线；维护 V1 基线及后续结构增量、配对回滚和迁移账本语义 | DDL 生成、静态检查或编译通过不等于具体版本的真实库迁移、性能、备份恢复和 RLS 攻击路径已全部验收 |
| MySQL 8.4+ | `database/sql` 与 `internal/infra/mysql/**` 的 infra 镜像方言；无 PostgreSQL RLS，依赖显式租户谓词 | `OPEN-API-105`、`OPEN-API-106` 仍为 open；不得宣称全路由、全 worker、跨租户矩阵和 Outbox 故障注入已完成 |
| GaussDB、openGauss | 归入 pgx 协议和 PostgreSQL UoW/仓储路径，DDL 复用 PostgreSQL 渲染；属于 **PG 复用部分适配** | 无目标版本、兼容模式、拓扑和隔离库上的应用闭环证据，不能称完整适配；商业 GaussDB 与 openGauss 证据不得互换 |
| KingbaseES | 同样复用 pgx/PostgreSQL 运行路径，并有独立能力声明及 Cast/Array 改写；属于 **PG 复用部分适配** | `FeatureRLS=false` 不会自动切换为应用层过滤；独立 Cast/Array 方法未注入 PostgreSQL 生产方言单例，不能视为已生效 |

特别注意：`wireDeps()` 解析出的方言对象用于日志，但没有赋给 `postgres/shared.Dialect`；后者生产默认仍是 `PostgresDialect`，只有测试替换入口。`postgresuow` 仍执行 PostgreSQL 的 `set_config`、UUID 转换和 RLS 函数。因此，“能力表为 false”不是安全降级已经落地的证据。[代码事实]

## 13 个域的字典索引

以下链接覆盖生成器当前输出的全部域。域名来自声明文件去掉序号前缀后的文件名，不是运行期微服务边界。

| 域 | 字典 | 主要内容 |
|---|---|---|
| `tenant` | [租户与平台基础设施](../generated/database/tenant.md) | 组织、租户身份与拓扑、区域、域名、策略继承、Outbox、死信、幂等键 |
| `identity` | [身份与应用](../generated/database/identity.md) | 用户及其规范化子表、凭据与 MFA、应用与客户端材料、身份 Provider、Webhook、验证 |
| `authz` | [授权与目录](../generated/database/authz.md) | 角色、权限、用户与组绑定、Casbin、资源/模型/适配器/执行器、同步器、ReBAC |
| `session` | [会话与令牌](../generated/database/session.md) | 会话、会话凭证、访问/刷新令牌、登录挑战、WebAuthn、可信设备与 Remember-me |
| `protocol` | [协议状态](../generated/database/protocol.md) | 授权码、同意、设备码、二维码、Web3/Face ID 会话、CAS 与 Kerberos 票据 |
| `audit` | [审计与跨租户证据](../generated/database/audit.md) | 合规审计记录与链锚点、密钥轮换审计、授权链状态、跨租户操作及授权审计 |
| `governance` | [治理、集成与 IGA](../generated/database/governance.md) | 通知、LDAP/SCIM、风险、访问活动与生命周期、DSAR、SSF、连接器及相关运行记录 |
| `commerce` | [商业与支付](../generated/database/commerce.md) | 商品、订单、支付、交易、套餐定价、订阅、优惠券、退款、支付尝试与对账 |
| `ai_gateway` | [AI 网关](../generated/database/ai_gateway.md) | LLM Provider、模型、别名、路由、API Key、配额、价格、健康、用量与计量事件 |
| `metering` | [计量与配额](../generated/database/metering.md) | 通用计量事件、聚合、套餐配额和租户配额 |
| `platform` | [平台管理与密钥](../generated/database/platform.md) | 字段加密密钥、重加密检查点、平台管理员及其租户 scope |
| `support` | [工单与表单](../generated/database/support.md) | 工单、工单消息和表单 |
| `workload` | [工作负载身份](../generated/database/workload.md) | 身份池、联邦信任和服务账号 |

字典中的 `—` 表示声明未提供、不适用或无法解析，不表示真实数据库一定不存在该对象。实际 constraint 名称、索引定义和外键方向以对应页及声明源为准。

## 证据标签与基线

- `[代码事实]`：当前工作树可定位的实现，不代表测试通过。
- `[契约事实]`：YAML、注册表或生成产物中的声明，不代表已在真实数据库执行。
- `[实测证据]`：本轮或开放项中记录了环境和范围的执行结果；历史实测不等于本轮复跑。
- `[待确认]`：需要 DBA、安全负责人、产品或外部数据库供应商提供的环境、裁决或验收证据。
- `[目标设计]`：尚未落地的应然方案，不得用于描述当前能力。

本套文档基线为 `b90e114`。编写时工作树存在其他未提交改动，因此该基线不是“纯净提交全量验证”的证明。本轮只进行只读源码核查和文档编写，未连接数据库、未执行迁移、未运行 Go 测试，也未复跑历史真实库场景。详细证据来源见 [数据库与多方言证据](../../.trae/documents/sdlc-evidence/database.md) 和 [后端实现事实证据](../../.trae/documents/sdlc-evidence/backend.md)。

## 维护与变更顺序

1. 先判断变更属于概念关系、逻辑不变量、物理结构、运行期行为还是开放项状态。
2. 表结构变更只改 `contracts/schema/*.yaml`；引用、生命周期和租户分类同步改对应注册表。
3. 运行 Schema 生成器、迁移与回滚生成、字典生成及适用门禁，核对生成物零差异。
4. 若改变事务、RLS、Repository 语义、方言能力或错误映射，同步更新 DBD-003、DBD-005、对应 ADR 与测试证据。
5. 真实库准入、迁移账本、角色属性、备份恢复和性能结论必须记录精确版本、兼容模式、拓扑、隔离库及可复现命令；不得由编译或 `--check` 推断。
