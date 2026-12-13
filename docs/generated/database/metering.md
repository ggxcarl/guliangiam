# 数据库字典：metering

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（90_metering.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.metering_aggregates

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.metering_aggregates |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| period | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| subject | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| metric | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| quantity | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| unit | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| calculated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_metering_aggregates_org_period_subject_metric | unique | organization_id, period, subject, metric | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_metering_aggregates_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.metering_events

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.metering_events |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | metering_logs（retention_days=1095） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| event_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| subject | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| quantity | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| unit | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| idempotency_key | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| occurred_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| metadata | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_metering_events_occurred | organization_id, occurred_at DESC | 否 | — | — |
| idx_metering_events_org_type | organization_id, event_type | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_metering_events_org_idem | unique | organization_id, idempotency_key | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_metering_events_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.plan_quotas

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.plan_quotas |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| plan_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| quota_key | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| soft_limit | BIGINT | BIGINT | BIGINT | 是 | — | — | 否 | — |
| hard_limit | BIGINT | BIGINT | BIGINT | 否 | — | — | 否 | — |
| unit | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_plan_quotas_plan | plan_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_plan_quotas_hard_limit | check | hard_limit >= 0 | — |
| ck_plan_quotas_soft_limit | check | soft_limit IS NULL OR (soft_limit >= 0 AND soft_limit <= hard_limit) | — |
| uq_plan_quotas_key | unique | organization_id, plan_id, quota_key | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_plan_quotas_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_plan_quotas_plan_id_plans | plan_id | guliangiam.plans | id | CASCADE | — |

## guliangiam.tenant_quotas

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.tenant_quotas |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| quota_key | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| limit_value | BIGINT | BIGINT | BIGINT | 否 | — | — | 否 | — |
| used_value | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_tenant_quotas_limit | check | limit_value >= 0 | — |
| ck_tenant_quotas_used | check | used_value >= 0 | — |
| uq_tenant_quotas_key | unique | organization_id, quota_key | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_tenant_quotas_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
