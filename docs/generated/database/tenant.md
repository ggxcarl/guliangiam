# 数据库字典：tenant

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（10_tenant.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.deployment_regions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.deployment_regions |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 否 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| region_code | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| country_code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| timezone | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| is_primary | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| rto_minutes | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| rpo_minutes | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_deployment_regions_country_code | check | char_length(country_code) = 2 | — |
| ck_deployment_regions_rpo_minutes | check | rpo_minutes >= 0 | — |
| ck_deployment_regions_rto_minutes | check | rto_minutes >= 0 | — |
| uq_deployment_regions_region_code | unique | region_code | — |

### 外键

无

## guliangiam.idempotency_keys

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.idempotency_keys |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | idempotency_keys（ttl=24h） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| scope | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| idempotency_key | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| request_method | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| request_path | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| request_hash | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'in_progress' | — | 否 | — |
| response_status | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| response_body | LONGTEXT | TEXT | MEDIUMTEXT | 是 | — | — | 否 | — |
| content_type | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| completed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() + INTERVAL '24 hours' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_idempotency_keys_expires_at | expires_at | 否 | — | — |
| idx_idempotency_keys_organization_id | organization_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_idempotency_keys_status | check | status IN ('in_progress', 'succeeded', 'failed') | — |
| uq_idempotency_keys_scope_key | unique | scope, idempotency_key | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_idempotency_keys_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_auth_config

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_auth_config |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| password_type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'argon2id' | — | 否 | — |
| password_salt | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| password_obfuscator_type | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| password_obfuscator_key | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| password_options | VARCHAR(255)[] | VARCHAR(255)[] | JSON | 否 | '{}' | — | 否 | — |
| master_password | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| master_verification_code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| default_password | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| use_email_as_username | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| ldap_attributes | VARCHAR(255)[] | VARCHAR(255)[] | JSON | 否 | '{}' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_auth_config_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_billing

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_billing |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| balance | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| balance_credit | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | 'USD' | — | 否 | — |
| default_currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | 'CNY' | — | 否 | — |
| enable_deposit | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| mu | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| default_quota | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_billing_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_branding

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_branding |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| enable_dark_logo | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| has_privilege_consent | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| is_profile_public | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| use_permanent_avatar | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| enable_tour | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_branding_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_domains

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_domains |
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
| domain | VARCHAR(253) | VARCHAR(253) | VARCHAR(253) | 否 | — | — | 否 | — |
| verification_token | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| status | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | 'pending' | — | 否 | — |
| verified_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| attempts | INT | INT | INT | 否 | 0 | Number of failed DNS TXT verification attempts while pending | 否 | — |
| last_error | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | Sanitized failure classification code + short reason, truncated to 255 chars | 否 | — |
| next_retry_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Earliest time this pending row may be claimed again; frozen once terminal | 否 | — |
| last_checked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Last DNS TXT query time | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_organization_domains_domain | domain, status | 否 | — | — |
| idx_organization_domains_retry | status, next_retry_at | 否 | — | — |
| idx_organization_domains_status | status, created_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_organization_domains_status | check | status IN ('pending', 'verified', 'failed') | — |
| uq_org_domain | unique | organization_id, domain | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_domains_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_kerberos_config

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_kerberos_config |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| kerberos_realm | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| kerberos_kdc_host | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| kerberos_keytab | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| kerberos_service_name | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'HTTP' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_kerberos_config_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_policy_inheritance

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_policy_inheritance |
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
| policy_key | VARCHAR(128) | VARCHAR(128) | VARCHAR(128) | 否 | — | — | 否 | — |
| mode | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | — | — | 否 | — |
| source_organization_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_organization_policy_inheritance_mode | check | mode IN ('inherit', 'override', 'lock') | — |
| uq_organization_policy_inheritance_key | unique | organization_id, policy_key | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_policy_inheritance_organization_id_org_5d6d705e | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_organization_policy_inheritance_source_organization_698f8308 | source_organization_id | guliangiam.organizations | id | SET_NULL | — |

## guliangiam.organization_security_policies

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_security_policies |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| password_policy | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| password_derive_algorithm | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | 'hmac_sha256' | 密码派生摘要算法；存储哈希固定 argon2id，不提供国密降级选项 | 否 | — |
| mfa_policy | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| ip_policy | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| session_policy | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| risk_policy | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| lockout_policy | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| concurrent_session_policy | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_org_security_password_policy | password_policy | 否 | gin | password_policy != '{}'::jsonb |
| idx_orgs_password_policy_gin | password_policy JSONB_PATH_OPS | 否 | gin | password_policy IS NOT NULL |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_organization_security_policies_password_derive_algorithm | check | password_derive_algorithm IN ('hmac_sha256', 'hmac_sm3') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_security_policies_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_settings

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_settings |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| languages | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| default_application_id | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| account_items | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| nav_preferences | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| feature_flags | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| country_codes | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| user_types | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| tags | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| mfa_items | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| account_menu | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'horizontal' | — | 否 | — |
| mfa_remember_in_hours | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| dcr_policy | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_orgs_account_items_gin | account_items JSONB_PATH_OPS | 否 | gin | account_items IS NOT NULL |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_settings_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organization_theme_settings

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organization_theme_settings |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| theme_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| tokens | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| custom_css | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| assets | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

无

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organization_theme_settings_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.organizations

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.organizations |
| 注释 | — |
| PK | id |
| 软删除 | 是 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | soft_delete_operational |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| slug | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| display_name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| website_url | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| logo_url | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| logo_dark_url | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| favicon_url | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| region_code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| updated_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |
| init_score | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| default_avatar | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| disable_signin | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| enable_soft_deletion | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| ip_whitelist | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| initiate_login_url | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| disable_signup | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| parent_id | UUID | UUID | CHAR(36) | 是 | — | Parent organization in the tenant hierarchy; NULL = root. Tree does not change data-plane isolation (ADR-028). | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_organizations_created_at_desc | created_at DESC | 否 | — | — |
| idx_organizations_parent_id | parent_id | 否 | — | deleted_at IS NULL |
| idx_orgs_slug_deleted | slug | 否 | — | deleted_at IS NULL |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_organizations_slug_active | unique_partial | slug | deleted_at IS NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_organizations_parent_id_organizations | parent_id | guliangiam.organizations | id | RESTRICT | — |

## guliangiam.outbox

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.outbox |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | outbox（succeeded_retention_days=7） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Outbox event primary key (UUID) | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| aggregate_type | TEXT | TEXT | TEXT | 否 | — | Source aggregate type (users / orders / sessions / ...) | 否 | — |
| aggregate_id | UUID | UUID | CHAR(36) | 否 | — | Source aggregate UUID | 否 | 逻辑引用：polymorphic |
| event_type | TEXT | TEXT | TEXT | 否 | — | Domain event type name (e.g. user.created, order.paid) | 否 | — |
| event_version | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| payload | JSONB | JSONB | JSON | 否 | '{}'::jsonb | Full event body (structured document); consumed by subscribers without needing to re-read the aggregate | 否 | — |
| headers | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | Dispatch lifecycle: pending / dispatching / delivered / failed / dead_lettered | 否 | — |
| attempts | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| max_attempts | INTEGER | INTEGER | INT | 否 | 12 | — | 否 | — |
| available_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| locked_by | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| locked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| processed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| last_error | TEXT | TEXT | TEXT | 是 | — | Last dispatch failure message, truncated | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Event emission timestamp (transaction-committed moment) | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last row modification timestamp | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_outbox_aggregate | aggregate_type, aggregate_id | 否 | — | — |
| idx_outbox_organization_id_created_at | organization_id, created_at DESC | 否 | — | — |
| idx_outbox_pending_available_at | available_at | 否 | — | status = 'pending' |
| idx_outbox_status_created_at | status, created_at DESC | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_outbox_attempts | check | attempts >= 0 AND attempts <= max_attempts | — |
| ck_outbox_status | check | status IN ('pending', 'processing', 'succeeded', 'failed', 'dead') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_outbox_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.outbox_dead_letters

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.outbox_dead_letters |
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
| organization_id | UUID | UUID | CHAR(36) | 是 | — | Tenant owner copied from outbox; NULL rows are super-admin only | 否 | — |
| aggregate_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| aggregate_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| event_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| event_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| payload | JSONB | JSONB | JSON | 否 | — | — | 否 | — |
| headers | JSONB | JSONB | JSON | 是 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'dead' | — | 否 | — |
| attempts | INTEGER | INTEGER | INT | 否 | 12 | — | 否 | — |
| last_error | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| dead_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| replayed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| replayed_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_outbox_dead_letters_event_id | event_id | 否 | — | — |
| idx_outbox_dead_letters_status_created | status, dead_at DESC | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_outbox_dead_letters_organization_id_organizations | organization_id | guliangiam.organizations | id | SET_NULL | — |

## guliangiam.tenant_identities

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.tenant_identities |
| 注释 | — |
| PK | organization_id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | tenant_identities（retention_days=365） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | Tenant identity primary key; equals organizations.id (single tenant_id source) | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'provisioning' | Identity lifecycle: provisioning / active / failed / decommissioned | 否 | — |
| isolation_tier | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'row' | Isolation tier: row only today; schema/database require a new ADR | 否 | — |
| is_built_in | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | Built-in organization identity cannot be decommissioned | 否 | — |
| provisioned_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| decommissioned_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| last_error | TEXT | TEXT | TEXT | 是 | — | Sanitized provisioning failure reason; never contains credentials | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_tenant_identities_status | status | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_tenant_identities_isolation_tier | check | isolation_tier IN ('row') | — |
| ck_tenant_identities_status | check | status IN ('provisioning', 'active', 'failed', 'decommissioned') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_tenant_identities_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.tenant_instances

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.tenant_instances |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | tenant_instances（retention_days=365） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| region_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| region_code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| is_primary | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | Topology lifecycle: pending / active / failed / decommissioned | 否 | — |
| placement_kind | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'shared_cluster' | Placement kind: shared_cluster today; dedicated_cluster requires routing work | 否 | — |
| storage_boundary | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'shared' | Storage boundary: shared / tenant (metadata only, never an RLS input) | 否 | — |
| backup_boundary | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'shared' | Backup boundary: shared / tenant | 否 | — |
| data_residency_country | VARCHAR(2) | VARCHAR(2) | VARCHAR(2) | 否 | '' | ISO 3166-1 alpha-2; defaults from deployment_regions.country_code | 否 | — |
| capacity_quota_units | BIGINT | BIGINT | BIGINT | 否 | 0 | Capacity quota units; 0 means unlimited | 否 | — |
| provisioned_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| effective_from | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_tenant_instances_region_id | region_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_tenant_instances_country | check | data_residency_country = '' OR char_length(data_residency_country) = 2 | — |
| ck_tenant_instances_status | check | status IN ('pending', 'active', 'failed', 'decommissioned') | — |
| uq_tenant_instances_org_region | unique | organization_id, region_id | — |
| uq_tenant_instances_primary | unique_partial | organization_id | is_primary AND status <> 'decommissioned' |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_tenant_instances_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_tenant_instances_region_id_deployment_regions | region_id | guliangiam.deployment_regions | id | RESTRICT | — |
