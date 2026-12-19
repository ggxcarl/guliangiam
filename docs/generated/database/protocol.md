# 数据库字典：protocol

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（50_protocol.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.authorization_codes

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.authorization_codes |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR user_id IN (SELECT id FROM guliangiam.users WHERE organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| code_hash | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| code_prefix | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| redirect_uri | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| scopes | VARCHAR(255)[] | VARCHAR(255)[] | JSON | 否 | '{}' | — | 否 | — |
| status | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| sid | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| nonce | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| resource | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| code_challenge | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| code_challenge_method | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| auth_time | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| used_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_authorization_codes_expires_at | expires_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_authorization_codes_hash | unique | code_hash | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_authorization_codes_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_authorization_codes_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.cas_tickets

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.cas_tickets |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR user_id IN (SELECT id FROM guliangiam.users WHERE organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| ticket_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| ticket_type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'service' | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| service | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| pgt_iou | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| pgt_iou_expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| pgt_iou_used | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | FALSE | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_cas_tickets_pgt_iou | unique | pgt_iou | — |
| uq_cas_tickets_ticket_id | unique | ticket_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_cas_tickets_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.consents

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.consents |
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
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| organization_slug | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| application_slug | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| scopes | VARCHAR(255)[] | VARCHAR(255)[] | JSON | 否 | '{}' | — | 否 | — |
| granted_scopes | JSONB | JSONB | JSON | 否 | '[]'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_consents_application_active | application_id | 否 | — | revoked_at IS NULL |
| idx_consents_user_active | user_id, application_id | 否 | — | revoked_at IS NULL |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_consents_user_application | unique | user_id, application_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_consents_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_consents_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_consents_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.device_auth_codes

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.device_auth_codes |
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
| device_code | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| user_code | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| client_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| scope | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| poll_interval_sec | INT | INT | INT | 否 | 5 | — | 否 | — |
| verified | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| verified_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| last_polled_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| slow_down_count | INT | INT | INT | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_device_auth_codes_device_code | unique | device_code | — |
| uq_device_auth_codes_user_code | unique | user_code | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_device_auth_codes_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_device_auth_codes_user_id_users | user_id | guliangiam.users | id | SET_NULL | — |

## guliangiam.face_id_sessions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.face_id_sessions |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR user_id IN (SELECT id FROM guliangiam.users WHERE organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| session_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| challenge | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| verified | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| liveness_ok | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| attempt_count | INT | INT | INT | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_face_id_sessions_session_id | unique | session_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_face_id_sessions_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.kerberos_tickets

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.kerberos_tickets |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR user_id IN (SELECT id FROM guliangiam.users WHERE organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| ticket_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| service | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| realm | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_kerberos_tickets_ticket_id | unique | ticket_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_kerberos_tickets_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.qr_code_sessions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.qr_code_sessions |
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
| code_id | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| username | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| ip_address | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| user_agent | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_qr_code_sessions_code | unique | code | — |
| uq_qr_code_sessions_code_id | unique | code_id | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_qr_code_sessions_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_qr_code_sessions_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_qr_code_sessions_user_id_users | user_id | guliangiam.users | id | CASCADE | CASCADE |

## guliangiam.web3_nonces

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.web3_nonces |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| nonce | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| wallet_address | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| chain_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| consumed | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_web3_nonces_nonce | unique | nonce | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_web3_nonces_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_web3_nonces_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
