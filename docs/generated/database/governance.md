# 数据库字典：governance

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（80_governance.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.access_campaigns

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.access_campaigns |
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
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'draft' | — | 否 | — |
| start_date | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| end_date | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_access_campaigns_status | check | status IN ('draft', 'active', 'completed', 'cancelled') | — |
| uq_access_campaigns_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_access_campaigns_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.access_lifecycle

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.access_lifecycle |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| role_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| ticket_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：lifecycle |
| enforcer_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：lifecycle |
| resource | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| action | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | '' | — | 否 | — |
| policy_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：lifecycle |
| granted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| starts_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| retry_count | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| last_error | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_access_lifecycle_expires | expires_at | 否 | — | status = 'active' |
| idx_access_lifecycle_org_user | organization_id, user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_access_lifecycle_status | check | status IN ('active', 'expired', 'revoked') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_access_lifecycle_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
| fk_access_lifecycle_role_id_roles | role_id | guliangiam.roles | id | CASCADE | — |
| fk_access_lifecycle_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.action_versions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.action_versions |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.identity_actions a WHERE a.id = action_id AND a.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| action_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| version | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_action_versions_action_version | unique | action_id, version | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_action_versions_action_id_identity_actions | action_id | guliangiam.identity_actions | id | CASCADE | — |

## guliangiam.certs

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.certs |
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
| scope | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'JWT' | — | 否 | — |
| type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'x509' | — | 否 | — |
| crypto_algorithm | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'RS256' | — | 否 | — |
| bit_size | INTEGER | INTEGER | INT | 否 | 2048 | — | 否 | — |
| expire_in_years | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| expire_time | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| certificate | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| private_key | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| provider | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| account | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| access_key | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| access_secret | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| domain | JSONB | JSONB | JSON | 否 | '[]' | — | 否 | — |
| authority_public_key | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| authority_root_public_key | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| acme_issuer | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| acme_endpoint | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| domain_expire_time | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_certs_scope | scope | 否 | — | — |
| idx_certs_type | type | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_certs_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_certs_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.connectors

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.connectors |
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
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| scim_base_url | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| bearer_token_sealed | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| timeout_ms | INTEGER | INTEGER | INT | 否 | 5000 | — | 否 | — |
| max_rate_per_min | INTEGER | INTEGER | INT | 否 | 300 | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_connectors_org_enabled | organization_id, is_enabled | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_connectors_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_connectors_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.consent_records

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.consent_records |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | consent_records（retention_days=1095） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| subject_type | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | — | — | 否 | — |
| subject_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | 逻辑引用：polymorphic |
| purpose | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| version | INTEGER | INTEGER | INT | 否 | — | — | 否 | — |
| granted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| withdrawn_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_consent_records_subject_type | check | subject_type IN ('user', 'contact') | — |
| ck_consent_records_withdrawn | check | withdrawn_at IS NULL OR withdrawn_at >= granted_at | — |
| uq_consent_records_version | unique | organization_id, subject_type, subject_id, purpose, version | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_consent_records_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.dsar_events

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.dsar_events |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | dsar_events（retention_days=1095） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| dsar_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| action | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | — | — | 否 | — |
| actor_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| payload | JSONB | JSONB | JSON | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_dsar_events_dsar_created | dsar_id, created_at | 否 | — | — |
| idx_dsar_events_org_created | organization_id, created_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_dsar_events_action | check | action IN ('created', 'verifying', 'in_progress', 'fulfilled', 'rejected') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_dsar_events_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_dsar_events_dsar_id_dsar_requests | dsar_id | guliangiam.dsar_requests | id | CASCADE | — |
| fk_dsar_events_actor_id_users | actor_id | guliangiam.users | id | SET_NULL | — |

## guliangiam.dsar_requests

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.dsar_requests |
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
| subject_type | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | — | — | 否 | — |
| subject_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | 逻辑引用：polymorphic |
| request_type | VARCHAR(24) | VARCHAR(24) | VARCHAR(24) | 否 | — | — | 否 | — |
| state | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | 'received' | — | 否 | — |
| sla_due_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| closed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| cooling_until | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| rejection_reason | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| created_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_dsar_requests_org_state | organization_id, state | 否 | — | — |
| idx_dsar_requests_sla | state, sla_due_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_dsar_requests_closed | check | state NOT IN ('fulfilled', 'rejected') OR closed_at IS NOT NULL | — |
| ck_dsar_requests_state | check | state IN ('received', 'verifying', 'in_progress', 'fulfilled', 'rejected') | — |
| ck_dsar_requests_subject_type | check | subject_type IN ('user', 'contact') | — |
| ck_dsar_requests_type | check | request_type IN ('access', 'rectify', 'freeze', 'erase', 'portability', 'withdraw_consent') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_dsar_requests_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.execution_logs

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.execution_logs |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.identity_actions a WHERE a.id = action_id AND a.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | operational_logs（retention_days=90） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| action_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| version | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | — | 否 | — |
| input | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| output | JSONB | JSONB | JSON | 是 | — | — | 否 | — |
| error | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| executed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_execution_logs_action | action_id | 否 | — | — |
| idx_execution_logs_status | status | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_execution_logs_status | check | status IN ('pending', 'running', 'success', 'failed', 'timeout') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_execution_logs_action_id_identity_actions | action_id | guliangiam.identity_actions | id | CASCADE | — |

## guliangiam.identity_actions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.identity_actions |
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
| trigger_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'draft' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_identity_actions_status | check | status IN ('draft', 'active', 'disabled', 'deleted') | — |
| uq_identity_actions_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_identity_actions_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.invitations

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.invitations |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| email | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| code | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| role_ids | UUID[] | UUID[] | JSON | 否 | '{}' | — | 否 | — |
| group_ids | UUID[] | UUID[] | JSON | 否 | '{}' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| accepted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| invited_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_invitations_email | email | 否 | — | — |
| idx_invitations_org_created_at_desc | organization_id, created_at DESC | 否 | — | — |
| idx_invitations_status | status | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_invitations_status | check | status IN ('pending', 'accepted', 'expired', 'revoked') | — |
| uq_invitations_code | unique | code | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_invitations_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.ip_rules

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.ip_rules |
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
| rule_type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'block' | — | 否 | — |
| cidr | CIDR | CIDR | VARCHAR(45) | 否 | — | — | 否 | — |
| description | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_ip_rules_org | organization_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_ip_rules_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.keys

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.keys |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | key_material |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| key_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| public_key | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| private_key | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| algorithm | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'RS256' | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_keys_type | key_type | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_keys_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_keys_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.ldap_sync_configs

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.ldap_sync_configs |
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
| ldap_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| sync_interval_minutes | INTEGER | INTEGER | INT | 否 | 60 | — | 否 | — |
| base_dn | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| user_filter | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | '(objectClass=person)' | — | 否 | — |
| group_filter | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | '(objectClass=group)' | — | 否 | — |
| enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| last_sync_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| next_sync_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| sync_status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | 'idle' | — | 否 | — |
| sync_error | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_ldap_sync_configs_ldap_id | ldap_id | 否 | — | — |
| idx_ldap_sync_configs_org_id | organization_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_ldap_sync_configs_ldap_id_ldaps | ldap_id | guliangiam.ldaps | id | CASCADE | — |
| fk_ldap_sync_configs_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.ldap_sync_tasks

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.ldap_sync_tasks |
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
| ldap_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| config_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'pending' | — | 否 | — |
| trigger_type | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | — | — | 否 | — |
| users_synced | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| users_created | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| users_updated | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| users_failed | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| groups_synced | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| groups_created | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| error_message | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 否 | '' | — | 否 | — |
| started_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| completed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_ldap_sync_tasks_config | config_id | 否 | — | — |
| idx_ldap_sync_tasks_ldap_created | ldap_id, created_at DESC | 否 | — | — |
| idx_ldap_sync_tasks_org_status | organization_id, status | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_ldap_sync_tasks_status | check | status IN ('pending', 'running', 'succeeded', 'failed') | — |
| ck_ldap_sync_tasks_trigger_type | check | trigger_type IN ('manual', 'scheduled') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_ldap_sync_tasks_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_ldap_sync_tasks_ldap_id_ldaps | ldap_id | guliangiam.ldaps | id | CASCADE | — |
| fk_ldap_sync_tasks_config_id_ldap_sync_configs | config_id | guliangiam.ldap_sync_configs | id | CASCADE | — |

## guliangiam.ldaps

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.ldaps |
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
| server_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| host | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| port | INTEGER | INTEGER | INT | 否 | 389 | — | 否 | — |
| admin | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| bind_dn | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| bind_password | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| base_dn | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| attribute_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| password_type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'Plain' | — | 否 | — |
| filter | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| filter_fields | TEXT[] | TEXT[] | JSON | 否 | '{}' | — | 否 | — |
| enable_ssl | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| allow_self_signed_cert | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| enable_groups | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| default_groups | TEXT[] | TEXT[] | JSON | 否 | '{}' | — | 否 | — |
| custom_attributes | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| sync_interval | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| last_sync_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_ldaps_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_ldaps_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.lockout_attempts

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.lockout_attempts |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | security_evidence_logs（retention_days=180） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| attempts | INT | INT | INT | 否 | 0 | — | 否 | — |
| locked_until | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| window_started_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| lockout_level | INT | INT | INT | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_lockout_attempts_user_id | unique | user_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_lockout_attempts_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.mcp_servers

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.mcp_servers |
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
| url | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| token | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| application | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| tools | JSONB | JSONB | JSON | 否 | '[]' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_mcp_servers_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_mcp_servers_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.notification_channel_bindings

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.notification_channel_bindings |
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
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| channel | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | — | — | 否 | — |
| external_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| verified | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_notification_channel_bindings_user_channel | organization_id, user_id, channel | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_notification_channel_bindings_user_channel_external | unique | user_id, channel, external_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_notification_channel_bindings_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_notification_channel_bindings_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.notification_preferences

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.notification_preferences |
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
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| category | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| channel | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | — | — | 否 | — |
| enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_notification_preferences_user | organization_id, user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_notification_preferences_user_category_channel | unique | user_id, category, channel | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_notification_preferences_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_notification_preferences_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.notification_providers

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.notification_providers |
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
| provider_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| provider_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| webhook_url | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| access_token | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| config | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_notification_providers_organization_id | organization_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_notification_providers_provider | unique_partial | provider_id | provider_id IS NOT NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_notification_providers_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_notification_providers_provider_id_providers | provider_id | guliangiam.providers | id | RESTRICT | CASCADE |

## guliangiam.notifications

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.notifications |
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
| provider_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_notification_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| channel | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 是 | — | — | 否 | — |
| provider_kind | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | — | — | 否 | — |
| recipient | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| subject | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| content | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| template_id | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| variables | JSONB | JSONB | JSON | 是 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | 'pending' | — | 否 | — |
| error | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| sent_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| retry_count | INTEGER | INTEGER | INT | 是 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_notifications_org_status | organization_id, status | 否 | — | — |
| idx_notifications_status_created | status, created_at | 否 | — | — |
| idx_notifications_user_notification | user_notification_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_notifications_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_notifications_provider_id_notification_providers | provider_id | guliangiam.notification_providers | id | CASCADE | — |
| fk_notifications_user_notification_id_user_notifications | user_notification_id | guliangiam.user_notifications | id | CASCADE | — |

## guliangiam.radius_accountings

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.radius_accountings |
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
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| service_type | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| nas_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| nas_ip_addr | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| nas_port_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| nas_port_type | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| nas_port | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| framed_ip_addr | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| framed_ip_netmask | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| acct_session_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| acct_session_time | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| acct_input_total | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| acct_output_total | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| acct_input_packets | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| acct_output_packets | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| acct_terminate_cause | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| acct_start_time | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| acct_stop_time | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| last_update | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_radius_accountings_org | organization_id | 否 | — | — |
| idx_radius_accountings_username | username | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_radius_accountings_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.radius_configs

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.radius_configs |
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
| host | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| port | INTEGER | INTEGER | INT | 否 | 1812 | — | 否 | — |
| shared_secret | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| auth_protocol | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'PAP' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_radius_configs_organization_id | organization_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_radius_configs_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.risk_decisions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.risk_decisions |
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
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| score | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| decision | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'allow' | — | 否 | — |
| factors | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_risk_decisions_created | created_at DESC | 否 | — | — |
| idx_risk_decisions_org_user | organization_id, user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_risk_decisions_decision | check | decision IN ('allow', 'challenge', 'deny') | — |
| ck_risk_decisions_score | check | score >= 0 AND score <= 100 | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_risk_decisions_user_id_users | user_id | guliangiam.users | id | SET_NULL | — |
| fk_risk_decisions_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.risk_signals

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.risk_signals |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | risk_signals |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| signal_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| signal_value | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| ip | INET | INET | VARCHAR(45) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_risk_signals_created | created_at DESC | 否 | — | — |
| idx_risk_signals_org_type | organization_id, signal_type | 否 | — | — |
| idx_risk_signals_user | user_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_risk_signals_user_id_users | user_id | guliangiam.users | id | SET_NULL | — |
| fk_risk_signals_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.rules

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.rules |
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
| scope | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| rule_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| conditions | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| action | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| priority | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_rules_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_rules_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.scim_reconciliation_reports

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.scim_reconciliation_reports |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| connector_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'completed' | — | 否 | — |
| started_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| finished_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| user_report | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| group_report | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| error_message | VARCHAR(2048) | VARCHAR(2048) | VARCHAR(2048) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_scim_reconciliation_reports_org_created | organization_id, created_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_scim_reconciliation_reports_status | check | status IN ('completed', 'failed') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_scim_reconciliation_reports_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.scim_schemas

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.scim_schemas |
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
| schema_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| description | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| attributes | JSONB | JSONB | JSON | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_scim_schemas_org_schema_id | unique | organization_id, schema_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_scim_schemas_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.servers

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.servers |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | soft_delete_operational |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| endpoint | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| protocol | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'https' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| metadata | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_servers_org_created_at_desc | organization_id, created_at DESC | 否 | — | — |
| idx_servers_status | status | 否 | — | deleted_at IS NULL |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_servers_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_servers_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.session_governance

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.session_governance |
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
| session_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| risk_score | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| action | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'monitor' | — | 否 | — |
| reason | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_session_governance_created | created_at DESC | 否 | — | — |
| idx_session_governance_org_session | organization_id, session_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_session_governance_action | check | action IN ('monitor', 'step_up', 'revoke') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_session_governance_session_id_sessions | session_id | guliangiam.sessions | id | SET_NULL | — |
| fk_session_governance_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.sites

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.sites |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | soft_delete_operational |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| host | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| ssl_mode | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | 'off' | — | 否 | — |
| cert_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| force_https | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| enable_health_check | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| health_check_interval | INTEGER | INTEGER | INT | 否 | 60 | — | 否 | — |
| last_health_status | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | 'unknown' | — | 否 | — |
| last_health_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| enable_alert | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| alert_interval | INTEGER | INTEGER | INT | 否 | 300 | — | 否 | — |
| alert_try_times | INTEGER | INTEGER | INT | 否 | 3 | — | 否 | — |
| alert_provider_ids | TEXT[] | TEXT[] | JSON | 否 | '{}' | — | 否 | — |
| metadata | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_sites_org_created_at_desc | organization_id, created_at DESC | 否 | — | — |
| idx_sites_status | status | 否 | — | deleted_at IS NULL |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_sites_host_active | unique_partial | host | deleted_at IS NULL |
| uq_sites_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_sites_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_sites_cert_id_certs | cert_id | guliangiam.certs | id | SET_NULL | CASCADE |

## guliangiam.sod_rules

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.sod_rules |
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
| role_a_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| role_b_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_sod_rules_org_name | unique | organization_id, name | — |
| uq_sod_rules_org_roles | unique | organization_id, role_a_id, role_b_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_sod_rules_role_a_id_roles | role_a_id | guliangiam.roles | id | CASCADE | — |
| fk_sod_rules_role_b_id_roles | role_b_id | guliangiam.roles | id | CASCADE | — |
| fk_sod_rules_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.ssf_receivers

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.ssf_receivers |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| receiver_url | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| auth_token_hash | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| event_types | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| created_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_ssf_receivers_org_status | organization_id, status | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_ssf_receivers_status | check | status IN ('active', 'disabled') | — |
| uq_ssf_receivers_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_ssf_receivers_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.user_notification_replies

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.user_notification_replies |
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
| notification_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| content | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_user_notification_replies_notification | notification_id, created_at | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_user_notification_replies_notification_id_user_notifications | notification_id | guliangiam.user_notifications | id | CASCADE | — |
| fk_user_notification_replies_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_user_notification_replies_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.user_notifications

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.user_notifications |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | soft_delete_operational |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| category | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'system' | — | 否 | — |
| event_type | VARCHAR(128) | VARCHAR(128) | VARCHAR(128) | 否 | '' | — | 否 | — |
| title | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| content | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| link | VARCHAR(512) | VARCHAR(512) | VARCHAR(512) | 否 | '' | — | 否 | — |
| source_type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | '' | — | 否 | — |
| source_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：polymorphic |
| allow_reply | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| is_read | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| read_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_user_notifications_event | event_type | 否 | — | — |
| idx_user_notifications_user_created | organization_id, user_id, created_at DESC | 否 | — | — |
| idx_user_notifications_user_unread | organization_id, user_id, is_read | 否 | — | deleted_at IS NULL |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_user_notifications_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_user_notifications_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
