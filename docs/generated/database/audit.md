# 数据库字典：audit

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（60_audit.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.audit_chain_anchors

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.audit_chain_anchors |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | audit_chain_anchors（retention=permanent） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| chain_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| anchor_seq | BIGINT | BIGINT | BIGINT | 否 | — | — | 否 | — |
| entry_hash | BYTEA | BYTEA | BLOB | 否 | — | — | 否 | — |
| proof | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| anchored_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| anchor_source | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'system' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_audit_chain_anchors_anchored_at | anchored_at DESC | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_audit_chain_anchors_hash_len | check | octet_length(entry_hash) = 32 | — |
| uq_audit_chain_anchors_org_chain_seq | unique | organization_id, chain_id, anchor_seq | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_audit_chain_anchors_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.authorization_audit_records

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.authorization_audit_records |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() |
| partition | 无 |
| 生命周期登记 | security_evidence_logs（retention_days=180） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| actor_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | 逻辑引用：polymorphic |
| actor_type | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | — | — | 否 | — |
| source_tenant | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| target_tenant | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| resource_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| action | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| risk_level | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | — | — | 否 | — |
| scope_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| ticket_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| decision | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | — | — | 否 | — |
| reason | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| prev_hash | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | — | — | 否 | — |
| hash | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| trace_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_authorization_audit_actor | actor_id, created_at DESC | 否 | — | — |
| idx_authorization_audit_created | created_at DESC | 否 | — | — |
| idx_authorization_audit_tenants | source_tenant, target_tenant, created_at DESC | 否 | — | — |
| idx_authorization_audit_ticket | ticket_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_authorization_audit_actor_type | check | actor_type IN ('user', 'platform_admin', 'service_account', 'system') | — |
| ck_authorization_audit_decision | check | decision IN ('allow', 'deny') | — |
| ck_authorization_audit_hash | check | char_length(hash) = 64 AND (prev_hash IS NULL OR char_length(prev_hash) = 64) | — |
| ck_authorization_audit_risk | check | risk_level IN ('low', 'medium', 'high', 'critical') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_authorization_audit_records_source_tenant_organizations | source_tenant | guliangiam.organizations | id | RESTRICT | — |
| fk_authorization_audit_records_target_tenant_organizations | target_tenant | guliangiam.organizations | id | RESTRICT | — |
| fk_authorization_audit_records_scope_id_platform_admin_scopes | scope_id | guliangiam.platform_admin_scopes | id | SET_NULL | — |
| fk_authorization_audit_records_ticket_id_cross_tenant__dc79ba9b | ticket_id | guliangiam.cross_tenant_operations | id | SET_NULL | — |

## guliangiam.authorization_chain_state

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.authorization_chain_state |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | INTEGER | INTEGER | INT | 否 | — | — | 否 | — |
| last_hash | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_authorization_chain_state_singleton | check | id = 1 | — |

### 外键

无

## guliangiam.cross_tenant_operations

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.cross_tenant_operations |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() |
| partition | 无 |
| 生命周期登记 | cross_tenant_tickets（retention_days=365） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| scope_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| actor_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| source_tenant | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| target_tenant | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| resource_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| action | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| risk_level | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | — | — | 否 | — |
| status | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | 'pending' | — | 否 | — |
| approved_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| approved_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| used_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| trace_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| reason | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_cross_tenant_operations_actor | actor_id, status, created_at DESC | 否 | — | — |
| idx_cross_tenant_operations_scope | scope_id, created_at DESC | 否 | — | — |
| idx_cross_tenant_operations_target | target_tenant, expires_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_cross_tenant_operations_risk | check | risk_level IN ('low', 'medium', 'high', 'critical') | — |
| ck_cross_tenant_operations_status | check | status IN ('pending', 'approved', 'rejected', 'used', 'expired') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_cross_tenant_operations_scope_id_platform_admin_scopes | scope_id | guliangiam.platform_admin_scopes | id | SET_NULL | — |
| fk_cross_tenant_operations_actor_id_users | actor_id | guliangiam.users | id | RESTRICT | — |
| fk_cross_tenant_operations_source_tenant_organizations | source_tenant | guliangiam.organizations | id | RESTRICT | — |
| fk_cross_tenant_operations_target_tenant_organizations | target_tenant | guliangiam.organizations | id | RESTRICT | — |
| fk_cross_tenant_operations_approved_by_platform_admins | approved_by | guliangiam.platform_admins | id | SET_NULL | — |

## guliangiam.records

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.records |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | records（retention_days=365） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Audit record primary key (UUID) | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | Tenant org (RLS predicate key) | 否 | — |
| actor_id | UUID | UUID | CHAR(36) | 是 | — | User or service account UUID that performed the action; NULL for system events | 否 | — |
| action | TEXT | TEXT | TEXT | 否 | — | Verb-style action name (create / update / delete / login / token_revoke / ...) | 否 | — |
| resource_type | TEXT | TEXT | TEXT | 否 | — | Domain entity type: users / roles / orders / ... | 否 | — |
| resource_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | Entity UUID (or string ID) the action targeted | 否 | — |
| ip | INET | INET | VARCHAR(45) | 是 | — | Client IP observed at the time of the action | 否 | — |
| user_agent | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | User-Agent header captured with the request | 否 | — |
| surface | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'management' | Interface where the action originated: management / user_portal / api / cli / system | 否 | — |
| request_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | Incoming request correlation ID (X-Request-ID header); empty when unavailable | 否 | — |
| trace_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | OpenTelemetry trace ID for distributed tracing correlation | 否 | — |
| metadata | JSONB | JSONB | JSON | 否 | '{}'::jsonb | Action-specific payload (diff fields, risk scores, geo info, etc.) | 否 | — |
| chain_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | Audit chain identifier; links records into tamper-evident append-only chains per (org, surface, period) | 否 | — |
| chain_seq | BIGINT | BIGINT | BIGINT | 否 | 0 | Monotonic sequence within the chain; used to verify append order | 否 | — |
| prev_hash | BYTEA | BYTEA | BLOB | 是 | — | Previous entry_hash in the chain (NULL for the first entry); digest algorithm per chain_algo (sha256 or sm3) | 否 | — |
| entry_hash | BYTEA | BYTEA | BLOB | 是 | — | Tamper-evident digest of the canonical record body plus prev_hash; algorithm per chain_algo (sha256 or sm3) | 否 | — |
| chain_status | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | 'pending' | Chain build state: worker advances pending -> chained -> anchored asynchronously; broken marks a verification failure | 否 | — |
| chain_algo | VARCHAR(8) | VARCHAR(8) | VARCHAR(8) | 否 | 'sha256' | Hash algorithm backing prev_hash / entry_hash: sha256 or sm3 | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Timestamp of last modification (rarely used; records are mostly append-only) | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_audit_records_action | action | 否 | — | — |
| idx_audit_records_actor_id | actor_id | 否 | — | — |
| idx_audit_records_org_created_at_desc | organization_id, created_at DESC | 否 | — | — |
| idx_audit_records_resource_type | resource_type | 否 | — | — |
| idx_records_action_created_at_date | action, created_at | 否 | — | — |
| idx_records_action_created_at_desc | action, created_at DESC | 否 | — | — |
| idx_records_actor_id_created_at | actor_id, created_at DESC | 否 | — | — |
| idx_records_created_at_desc | created_at DESC | 否 | — | — |
| idx_records_org_action_created_at | organization_id, action, created_at DESC | 否 | — | — |
| idx_records_request_id | request_id | 否 | — | request_id <> '' |
| idx_records_surface_created | surface, created_at DESC | 否 | — | — |
| idx_records_trace_id | trace_id | 否 | — | trace_id <> '' |
| idx_records_user_created | actor_id, created_at DESC | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_records_chain_algo | check | chain_algo IN ('sha256', 'sm3') | — |
| ck_records_chain_hash_len | check | (entry_hash IS NULL AND prev_hash IS NULL) OR (octet_length(entry_hash) = 32 AND (prev_hash IS NULL OR octet_length(prev_hash) = 32)) | — |
| ck_records_chain_seq_nonneg | check | chain_seq >= 0 | — |
| ck_records_chain_status | check | chain_status IN ('pending', 'chained', 'anchored', 'broken') | — |
| uq_records_chain_seq | unique | organization_id, chain_id, chain_seq | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_records_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_records_actor_id_users | actor_id | guliangiam.users | id | SET_NULL | — |

## guliangiam.secret_rotation_audit

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.secret_rotation_audit |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.providers p WHERE p.id = provider_id AND p.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | security_evidence_logs（retention_days=180） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| provider_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| secret_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| old_version | INT | INT | INT | 否 | — | — | 否 | — |
| new_version | INT | INT | INT | 否 | — | — | 否 | — |
| rotated_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| rotated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| reason | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_secret_rotation_audit_provider | provider_id | 否 | — | — |
| idx_secret_rotation_audit_rotated_at | rotated_at | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_secret_rotation_audit_provider_id_providers | provider_id | guliangiam.providers | id | CASCADE | — |
