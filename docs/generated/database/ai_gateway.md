# 数据库字典：ai_gateway

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（75_ai_gateway.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.llm_api_keys

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_api_keys |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | key_material |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| key_prefix | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | — | — | 否 | — |
| key_hash | VARCHAR(128) | VARCHAR(128) | VARCHAR(128) | 否 | — | — | 否 | — |
| allowed_aliases | JSONB | JSONB | JSON | 否 | '[]' | — | 否 | — |
| rpm_limit | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| tpm_limit | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| monthly_budget | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 是 | — | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | 'USD' | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'active' | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Soft-delete timestamp (implied by soft_delete: true) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_api_keys_org | organization_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_api_keys_status | check | status | — |
| uq_llm_api_keys_org_name | unique_partial | organization_id, name | deleted_at IS NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_api_keys_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |

## guliangiam.llm_metering_events

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_metering_events |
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
| outbox_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | 逻辑引用：audit_trail |
| organization_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| aggregate_type | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | — | — | 否 | — |
| aggregate_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：polymorphic |
| event_type | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 否 | — | — | 否 | — |
| provider_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| model_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| payload_json | JSONB | JSONB | JSON | 否 | — | — | 否 | — |
| recorded_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_metering_events_event_type | event_type | 否 | — | — |
| idx_llm_metering_events_org | organization_id, recorded_at DESC | 否 | — | — |
| idx_llm_metering_events_provider | provider_id, recorded_at DESC | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_metering_events_organization_id_organizations | organization_id | guliangiam.organizations | id | SET_NULL | — |
| fk_llm_metering_events_provider_id_llm_providers | provider_id | guliangiam.llm_providers | id | SET_NULL | — |
| fk_llm_metering_events_model_id_llm_models | model_id | guliangiam.llm_models | id | SET_NULL | — |

## guliangiam.llm_model_aliases

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_model_aliases |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| alias | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Soft-delete timestamp (implied by soft_delete: true) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_aliases_status | check | status | — |
| uq_llm_aliases_org_alias | unique | organization_id, alias | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_model_aliases_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |

## guliangiam.llm_models

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_models |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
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
| provider_model_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| capabilities | JSONB | JSONB | JSON | 否 | '{}' | — | 否 | — |
| max_context_tokens | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| max_output_tokens | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Soft-delete timestamp (implied by soft_delete: true) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_models_org | organization_id | 否 | — | — |
| idx_llm_models_provider | provider_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_models_status | check | status | — |
| uq_llm_models_provider_model | unique_partial | provider_id, provider_model_name | deleted_at IS NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_models_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_llm_models_provider_id_llm_providers | provider_id | guliangiam.llm_providers | id | RESTRICT | CASCADE |

## guliangiam.llm_price_versions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_price_versions |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| model_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| version_no | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| input_price_per_1m | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| output_price_per_1m | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | 'USD' | — | 否 | — |
| effective_from | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Soft-delete timestamp (implied by soft_delete: true) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_price_effective | effective_from | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_llm_price_model_version | unique | model_id, version_no | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_price_versions_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_llm_price_versions_model_id_llm_models | model_id | guliangiam.llm_models | id | RESTRICT | CASCADE |

## guliangiam.llm_provider_health

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_provider_health |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR provider_id IN (SELECT id FROM guliangiam.llm_providers WHERE organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| provider_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| state | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'healthy' | — | 否 | — |
| consecutive_failures | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| open_until | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| last_checked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| last_latency_ms | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| uq_llm_health_provider | provider_id | 是 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_health_state | check | state | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_provider_health_provider_id_llm_providers | provider_id | guliangiam.llm_providers | id | CASCADE | CASCADE |

## guliangiam.llm_providers

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_providers |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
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
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| provider_type | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | — | — | 否 | — |
| base_url | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 否 | — | — | 否 | — |
| api_key_sealed | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| api_key_fingerprint | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'active' | — | 否 | — |
| request_timeout_ms | INTEGER | INTEGER | INT | 否 | 30000 | — | 否 | — |
| max_retries | INTEGER | INTEGER | INT | 否 | 2 | — | 否 | — |
| priority | INTEGER | INTEGER | INT | 否 | 100 | — | 否 | — |
| weight | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| rpm_limit | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| tpm_limit | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| supported_protocols | JSONB | JSONB | JSON | 否 | '[]' | — | 否 | — |
| preferred_protocol | VARCHAR(30) | VARCHAR(30) | VARCHAR(30) | 否 | 'openai' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Soft-delete timestamp (implied by soft_delete: true) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_providers_org | organization_id | 否 | — | — |
| idx_llm_providers_status | status | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_providers_preferred_protocol | check | preferred_protocol | — |
| ck_llm_providers_provider_type | check | provider_type | — |
| ck_llm_providers_status | check | status | — |
| uq_llm_providers_org_name | unique_partial | organization_id, name | deleted_at IS NULL |
| uq_llm_providers_provider | unique_partial | provider_id | provider_id IS NOT NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_providers_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_llm_providers_provider_id_providers | provider_id | guliangiam.providers | id | RESTRICT | CASCADE |

## guliangiam.llm_quota_policies

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_quota_policies |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| scope | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | — | — | 否 | — |
| scope_ref | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| limit_type | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | — | — | 否 | — |
| limit_value | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | — | — | 否 | — |
| reset_cycle | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | 'monthly' | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Soft-delete timestamp (implied by soft_delete: true) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_quota_org | organization_id | 否 | — | — |
| idx_llm_quota_scope_ref | scope, scope_ref | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_quota_reset_cycle | check | reset_cycle | — |
| ck_llm_quota_scope | check | scope | — |
| ck_llm_quota_status | check | status | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_quota_policies_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |

## guliangiam.llm_routes

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_routes |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| alias_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| model_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| weight | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| priority | INTEGER | INTEGER | INT | 否 | 100 | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Soft-delete timestamp (implied by soft_delete: true) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_routes_alias | alias_id | 否 | — | — |
| idx_llm_routes_model | model_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_routes_status | check | status | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_routes_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_llm_routes_alias_id_llm_model_aliases | alias_id | guliangiam.llm_model_aliases | id | RESTRICT | CASCADE |
| fk_llm_routes_model_id_llm_models | model_id | guliangiam.llm_models | id | RESTRICT | CASCADE |

## guliangiam.llm_usage_logs

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.llm_usage_logs |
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
| api_key_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| alias_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| provider_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| model_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| price_version_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| protocol_face | VARCHAR(30) | VARCHAR(30) | VARCHAR(30) | 否 | — | — | 否 | — |
| attempt_no | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| input_tokens | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| output_tokens | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| total_tokens | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| cost_amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | 'USD' | — | 否 | — |
| status | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| error_code | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 是 | — | — | 否 | — |
| ttft_ms | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| total_latency_ms | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| upstream_request_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| failover_from | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| request_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_llm_usage_alias | alias_id | 否 | — | — |
| idx_llm_usage_api_key | api_key_id | 否 | — | — |
| idx_llm_usage_created | created_at | 否 | — | — |
| idx_llm_usage_org | organization_id | 否 | — | — |
| idx_llm_usage_provider | provider_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_llm_usage_protocol_face | check | protocol_face | — |
| ck_llm_usage_status | check | status | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_llm_usage_logs_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_llm_usage_logs_api_key_id_llm_api_keys | api_key_id | guliangiam.llm_api_keys | id | SET_NULL | CASCADE |
| fk_llm_usage_logs_alias_id_llm_model_aliases | alias_id | guliangiam.llm_model_aliases | id | RESTRICT | CASCADE |
| fk_llm_usage_logs_provider_id_llm_providers | provider_id | guliangiam.llm_providers | id | RESTRICT | CASCADE |
| fk_llm_usage_logs_model_id_llm_models | model_id | guliangiam.llm_models | id | RESTRICT | CASCADE |
| fk_llm_usage_logs_price_version_id_llm_price_versions | price_version_id | guliangiam.llm_price_versions | id | SET_NULL | CASCADE |
