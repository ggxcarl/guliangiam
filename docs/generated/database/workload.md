# 数据库字典：workload

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（85_workload.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.federation_trusts

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.federation_trusts |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| pool_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| issuer | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| jwks_uri | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| audience | TEXT[] | TEXT[] | JSON | 否 | '{}' | — | 否 | — |
| subjects | TEXT[] | TEXT[] | JSON | 否 | '{}' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_federation_trusts_pool | pool_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_federation_trusts_status | check | status IN ('active', 'disabled', 'deleted') | — |
| uq_federation_trusts_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_federation_trusts_pool_id_identity_pools | pool_id | guliangiam.identity_pools | id | CASCADE | — |
| fk_federation_trusts_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.identity_pools

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.identity_pools |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| description | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_identity_pools_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_identity_pools_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.service_accounts

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.service_accounts |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| pool_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| description | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| client_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| client_secret_hash | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| scopes | TEXT[] | TEXT[] | JSON | 否 | '{}' | — | 否 | — |
| access_token_ttl_seconds | INTEGER | INTEGER | INT | 否 | 900 | — | 否 | — |
| last_rotated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_service_accounts_pool | pool_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_service_accounts_access_token_ttl | check | access_token_ttl_seconds BETWEEN 60 AND 3600 | — |
| ck_service_accounts_status | check | status IN ('active', 'disabled', 'deleted') | — |
| uq_service_accounts_client_id | unique | client_id | — |
| uq_service_accounts_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_service_accounts_pool_id_identity_pools | pool_id | guliangiam.identity_pools | id | SET_NULL | — |
| fk_service_accounts_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
