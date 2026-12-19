# 数据库字典：authz

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（30_authz.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.adapters

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.adapters |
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
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'database' | — | 否 | — |
| server | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| database | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| table_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| password | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| owner | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| use_same_db | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | TRUE | — | 否 | — |
| database_type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'postgresql' | — | 否 | — |
| host | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| port | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| db_user | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| db_password | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| database_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| policy | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | TRUE | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_adapters_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_adapters_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.casbin_rules

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.casbin_rules |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 否 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| enforcer_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| ptype | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| v0 | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| v1 | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| v2 | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| v3 | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| v4 | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| v5 | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_casbin_rules_ptype | ptype | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_casbin_rules_rule | unique | enforcer_id, ptype, v0, v1, v2, v3, v4, v5 | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_casbin_rules_enforcer_id_enforcers | enforcer_id | guliangiam.enforcers | id | CASCADE | — |

## guliangiam.enforcers

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.enforcers |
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
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| model_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| adapter_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| owner | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_enforcers_is_enabled | is_enabled | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_enforcers_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_enforcers_adapter_id_adapters | adapter_id | guliangiam.adapters | id | SET_NULL | — |
| fk_enforcers_model_id_models | model_id | guliangiam.models | id | SET_NULL | — |
| fk_enforcers_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.groups

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.groups |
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
| display_name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| manager | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| contact_email | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| parent_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| is_top_group | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| homepage | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| users | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_groups_org_enabled | organization_id, is_enabled | 否 | — | is_enabled = true |
| idx_groups_parent_id | organization_id, parent_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_groups_organization_id_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_groups_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_groups_parent_id_groups | parent_id | guliangiam.groups | id | RESTRICT | CASCADE |

## guliangiam.models

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.models |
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
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| model_text | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| owner | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | TRUE | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_models_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_models_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.permissions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.permissions |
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
| display_name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| users | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| groups | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| roles | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| domains | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| resource_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| resources | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| actions | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| effect | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'Allow' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| submitter | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| approver | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| status | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| model | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| adapter | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| sorter | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| application | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| approve_time | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_permissions_org_enabled | organization_id, is_enabled | 否 | — | is_enabled = true |
| idx_permissions_organization_id | organization_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_permissions_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.relation_namespaces

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.relation_namespaces |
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
| relation_defs | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| version | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |
| revision_counter | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_relation_namespaces_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_relation_namespaces_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.relation_tuples

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.relation_tuples |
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
| namespace_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| subject | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| subject_relation | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| relation | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| object | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| zookie | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_relation_tuples_object | object | 否 | — | — |
| idx_relation_tuples_subject | subject | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_relation_tuples_org_ns_sub_rel_obj | unique | organization_id, namespace_id, subject, relation, object | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_relation_tuples_namespace_id_relation_namespaces | namespace_id | guliangiam.relation_namespaces | id | CASCADE | — |
| fk_relation_tuples_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.resources

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.resources |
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
| created_by | UUID | UUID | CHAR(36) | 是 | — | Uploader user id; NULL for legacy rows and system/provisioned resources; object reads use it for self-service access. | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'file' | — | 否 | — |
| tag | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| file_path | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| file_size | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| mime_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_resources_type | type | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_resources_org_app_name | unique | organization_id, application_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_resources_application_id_applications | application_id | guliangiam.applications | id | SET_NULL | — |
| fk_resources_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_resources_created_by_users | created_by | guliangiam.users | id | SET_NULL | — |

## guliangiam.roles

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.roles |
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
| display_name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| group_ids | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| role_ids | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| domains | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| users | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_roles_org_enabled | organization_id, is_enabled | 否 | — | is_enabled = true |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_roles_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_roles_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.syncers

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.syncers |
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
| type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'database' | — | 否 | — |
| database_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| host | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| port | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| database | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| table_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| password | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| ssl_mode | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'disable' | — | 否 | — |
| ssh_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| ssh_host | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| ssh_port | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| ssh_username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| ssh_password | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| ssh_cert_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| sync_interval | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| field_mapping | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| column_mapping | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| is_read_only | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| affinity | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| affiliation_table | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| avatar_base_url | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| error_text | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| last_sync_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_syncers_is_enabled | is_enabled | 否 | — | is_enabled = true |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_syncers_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_syncers_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.user_group_memberships

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.user_group_memberships |
| 注释 | — |
| PK | user_id, group_id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR user_id IN (SELECT id FROM guliangiam.users WHERE organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| group_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_user_group_memberships_group_id | group_id | 否 | — | — |
| idx_user_group_memberships_user_id | user_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_user_group_memberships_group_id_groups | group_id | guliangiam.groups | id | CASCADE | — |
| fk_user_group_memberships_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.user_role_bindings

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.user_role_bindings |
| 注释 | — |
| PK | user_id, role_id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.roles r WHERE r.id = role_id AND r.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | time_bound_role_bindings（retention_days=365） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| role_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| source | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'manual' | — | 否 | — |
| starts_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| lifecycle_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：lifecycle |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_user_role_bindings_role_id | role_id | 否 | — | — |
| idx_user_role_bindings_user_id | user_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_user_role_bindings_role_id_roles | role_id | guliangiam.roles | id | CASCADE | — |
| fk_user_role_bindings_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
