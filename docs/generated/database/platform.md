# 数据库字典：platform

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（00_platform.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.encryption_keys

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.encryption_keys |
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
| key_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| key_version | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| algorithm | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'AES-256-GCM' | — | 否 | — |
| purpose | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'field-encryption' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | — | 否 | — |
| key_material_ref | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| key_fingerprint | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| tenant_scope | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'global' | — | 否 | — |
| scope_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| region_code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| sovereignty_mode | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'platform-default' | — | 否 | — |
| activated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| retired_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| rotate_after | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_encryption_keys_purpose_status | purpose, status | 否 | — | — |
| idx_encryption_keys_rotate_after | rotate_after | 否 | — | status = 'active' |
| idx_encryption_keys_tenant_scope | tenant_scope, scope_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_encryption_keys_algorithm | check | algorithm IN ('AES-256-GCM', 'SM4-GCM') | — |
| ck_encryption_keys_key_version | check | key_version >= 1 | — |
| ck_encryption_keys_sovereignty_mode | check | sovereignty_mode IN ('platform-default', 'byok', 'hyok') | — |
| ck_encryption_keys_status | check | status IN ('pending', 'active', 'retiring', 'retired', 'revoked') | — |
| ck_encryption_keys_tenant_scope | check | tenant_scope IN ('global', 'region', 'organization') | — |
| uq_encryption_keys_purpose_key_version | unique | purpose, key_id, key_version | — |

### 外键

无

## guliangiam.encryption_reencrypt_progress

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.encryption_reencrypt_progress |
| 注释 | Re-encryption job checkpoint table (DB-based alternative to file checkpoint) |
| PK | col_key |
| 软删除 | 否 |
| revision | 否 |
| RLS | 否 |
| partition | 无 |
| 生命周期登记 | security_evidence_logs（retention_days=180） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| col_key | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | — | 否 | — |
| last_revision | BIGINT | BIGINT | BIGINT | 是 | — | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_encryption_reencrypt_status | check | status IN ('pending', 'in_progress', 'completed', 'failed') | — |

### 外键

无

## guliangiam.platform_admin_scopes

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.platform_admin_scopes |
| 注释 | Cross-tenant scopes granted to platform admins (with expiry and approval) |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() |
| partition | 无 |
| 生命周期登记 | platform_admin_scopes（retention_days=365） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Scope primary key | 否 | — |
| platform_admin_id | UUID | UUID | CHAR(36) | 否 | — | FK -> platform_admins.id | 否 | — |
| scope_type | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | — | Scope kind: all \| targeted | 否 | — |
| target_tenants | UUID[] | UUID[] | JSON | 否 | '{}' | Tenant UUIDs — empty for scope_type='all' | 否 | — |
| approved_by | UUID | UUID | CHAR(36) | 是 | — | FK -> users.id (approver; NULL for bootstrap) | 否 | — |
| approved_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Approval timestamp (must be set when approved_by is set) | 否 | — |
| is_bootstrap | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | Bootstrap exemption — seed-created built-in admin ONLY; never backfill other approved_by IS NULL rows | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Scope expiry (max 1 year from creation) | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_pas_platform_admin_id | platform_admin_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_pas_all_empty_tenants | check | scope_type <> 'all' OR cardinality(target_tenants) = 0 | — |
| ck_pas_expires_after_created | check | expires_at >= created_at | — |
| ck_pas_expires_within_year | check | expires_at <= created_at + INTERVAL '1 year' | — |
| ck_pas_scope_type | check | scope_type IN ('all', 'targeted') | — |
| ck_pas_targeted_has_tenants | check | scope_type <> 'targeted' OR cardinality(target_tenants) > 0 | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_platform_admin_scopes_platform_admin_id_platform_admins | platform_admin_id | guliangiam.platform_admins | id | CASCADE | — |
| fk_platform_admin_scopes_approved_by_users | approved_by | guliangiam.users | id | SET_NULL | — |

## guliangiam.platform_admins

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.platform_admins |
| 注释 | Platform admin registry — cross-tenant operator credentials and scope |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Platform admin primary key | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | FK -> users.id (admin user) | 否 | — |
| created_by | UUID | UUID | CHAR(36) | 是 | — | FK -> users.id (creating admin; nullable for bootstrap) | 否 | — |
| is_active | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | Master on/off switch for this platform admin | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic lock version (implied by revision: true) | 是 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_platform_admins_user_id | unique | user_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_platform_admins_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
| fk_platform_admins_created_by_users | created_by | guliangiam.users | id | SET_NULL | — |
