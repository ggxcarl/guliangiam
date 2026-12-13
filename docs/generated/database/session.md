# 数据库字典：session

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（40_session.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.access_tokens

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.access_tokens |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | tokens |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Access token primary key (UUID) | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | Token owner user | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 否 | — | Client application the token was issued for | 否 | — |
| token_hash | TEXT | TEXT | TEXT | 否 | — | SHA-256 hash of the token value used for lookup and revocation. | 否 | — |
| token_prefix | TEXT | TEXT | TEXT | 否 | — | Non-sensitive prefix shown in management UIs instead of exposing the full token value. | 否 | — |
| device_secret_hash | TEXT | TEXT | TEXT | 是 | — | SHA-256 of the bound device secret; set only for Proof-of-Possession tokens | 否 | — |
| device_secret_expires_in | INTEGER | INTEGER | INT | 否 | 0 | Seconds until device_secret_hash expires; 0 when not bound | 否 | — |
| scopes | TEXT[] | TEXT[] | JSON | 否 | '{}' | Space-separated OAuth scopes granted to this token | 否 | — |
| audience | TEXT[] | TEXT[] | JSON | 否 | '{}' | Intended API audiences (JWT aud claim) | 否 | — |
| metadata | JSONB | JSONB | JSON | 否 | '{}'::jsonb | Extension attribute bag; may contain authorization_code_id, dpop_jkt, org_idp context etc. | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Token lifetime end; unix timestamp in seconds | 否 | — |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Revocation timestamp; NULL when token is active | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Token issuance timestamp | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last row modification timestamp | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_access_tokens_application_id | application_id | 否 | — | — |
| idx_access_tokens_application_id_created | application_id, created_at DESC | 否 | — | — |
| idx_access_tokens_authorization_code_id | (metadata ->> 'authorizationCodeId') | 否 | — | metadata ? 'authorizationCodeId' |
| idx_access_tokens_device_secret_hash | device_secret_hash | 否 | — | device_secret_hash IS NOT NULL |
| idx_access_tokens_expires_at | expires_at | 否 | — | — |
| idx_access_tokens_expires_at_not_revoked | expires_at | 否 | — | revoked_at IS NULL |
| idx_access_tokens_user_active | user_id, expires_at | 否 | — | revoked_at IS NULL |
| idx_access_tokens_user_app | user_id, application_id | 否 | — | — |
| idx_access_tokens_user_id_created | user_id, created_at DESC | 否 | — | — |
| idx_tokens_app_expires | application_id, expires_at, revoked_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_access_tokens_hash | unique | token_hash | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_access_tokens_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_access_tokens_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.login_challenges

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.login_challenges |
| 注释 | Pending MFA login challenges created after password verification and consumed by second-step MFA verification. |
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
| organization_id | UUID | UUID | CHAR(36) | 是 | — | Tenant org of the user attempting login | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 是 | — | User being authenticated (populated after account identification step) | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 是 | — | Client app that started the login flow | 否 | — |
| challenge_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | MFA factor requested: totp / webauthn / sms / email / push / qr | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | Current login challenge state such as pending, push_pending, approved, or rejected. | 否 | — |
| method_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | MFA method currently associated with the challenge when state transitions need method-specific handling. | 否 | — |
| verified_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Timestamp when an external approval path marked the challenge approved. | 否 | — |
| identity_provider | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | IdP identifier for federated MFA; empty for local factors | 否 | — |
| identity_sub | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | IdP subject claim for federated MFA correlation | 否 | — |
| redirect_url | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | Post-login callback URL; stored at challenge creation, sent to the approval channel | 否 | — |
| device_info | JSONB | JSONB | JSON | 否 | '{}'::jsonb | Device fingerprint at challenge initiation | 否 | — |
| ip | INET | INET | VARCHAR(45) | 是 | — | Request IP at challenge creation | 否 | — |
| user_agent | TEXT | TEXT | TEXT | 是 | — | User-Agent header at challenge creation | 否 | — |
| metadata | JSONB | JSONB | JSON | 否 | '{}'::jsonb | Attribute bag for factor-specific state (e.g. TOTP window, WebAuthn cred ID) | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Expiration timestamp for the pending MFA login challenge. | 否 | — |
| resolved_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Timestamp when challenge transitioned to approved/rejected state | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Challenge initiation timestamp | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last state transition timestamp | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_auth_login_challenges_expires_at | expires_at | 否 | — | — |
| idx_auth_login_challenges_status | status | 否 | — | — |
| idx_auth_login_challenges_user_id | user_id | 否 | — | — |
| idx_login_challenges_application_id | application_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_login_challenges_status | check | status IN ('pending', 'push_pending', 'approved', 'rejected') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_login_challenges_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_login_challenges_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_login_challenges_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.refresh_tokens

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.refresh_tokens |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | tokens |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Refresh token primary key (UUID) | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | Token owner user | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 否 | — | Client application the token was issued for | 否 | — |
| token_hash | TEXT | TEXT | TEXT | 否 | — | SHA-256 of the refresh token; stored instead of plaintext | 否 | — |
| token_prefix | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | First N chars of plaintext token shown in admin UIs for identification | 否 | — |
| device_secret_hash | TEXT | TEXT | TEXT | 是 | — | Bound-device proof hash; refresh token rotation verifies same device | 否 | — |
| device_secret_expires_in | INTEGER | INTEGER | INT | 否 | 0 | Seconds until device_secret_hash expires | 否 | — |
| scopes | TEXT[] | TEXT[] | JSON | 否 | '{}' | Scopes this refresh token is restricted to (narrowest of parent access token) | 否 | — |
| audience | TEXT[] | TEXT[] | JSON | 否 | '{}' | Audience carried forward from the access token family | 否 | — |
| access_token_id | UUID | UUID | CHAR(36) | 是 | — | The access token this refresh token was first minted with (link for revocation chains) | 否 | — |
| family_id | UUID | UUID | CHAR(36) | 是 | — | Rotating-token family UUID; shared across token rotation generations for reuse detection | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Hard expiration; refresh rejected after this point even if unused | 否 | — |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Revocation timestamp; part of reuse-detection flow (rotation marks previous gen revoked) | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | First-generation issuance timestamp | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last row modification timestamp | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_refresh_tokens_access_token_id | access_token_id | 否 | — | — |
| idx_refresh_tokens_application_id | application_id | 否 | — | — |
| idx_refresh_tokens_application_id_created | application_id, created_at DESC | 否 | — | — |
| idx_refresh_tokens_expires_at_not_revoked | expires_at | 否 | — | revoked_at IS NULL |
| idx_refresh_tokens_family_id | family_id | 否 | — | family_id IS NOT NULL |
| idx_refresh_tokens_family_revoked | family_id, revoked_at | 否 | — | family_id IS NOT NULL |
| idx_refresh_tokens_hash | token_hash | 否 | — | token_hash IS NOT NULL |
| idx_refresh_tokens_user_app | user_id, application_id | 否 | — | — |
| idx_refresh_tokens_user_id | user_id | 否 | — | — |
| idx_refresh_tokens_user_id_created | user_id, created_at DESC | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_refresh_tokens_hash | unique | token_hash | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_refresh_tokens_access_token_id_access_tokens | access_token_id | guliangiam.access_tokens | id | SET_NULL | — |
| fk_refresh_tokens_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_refresh_tokens_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
| fk_refresh_tokens_family_id_refresh_tokens | family_id | guliangiam.refresh_tokens | id | CASCADE | CASCADE |

## guliangiam.remember_me_families

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.remember_me_families |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR (organization_id = guliangiam.current_organization_id() AND EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id())) |
| partition | 无 |
| 生命周期登记 | remember_me（ttl=30d） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Remember-me family primary key (UUID) | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | Tenant that owns the family | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | User the family restores | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 是 | — | Application the family was issued for | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Hard family expiration (issued_at + 30 days) | 否 | 生命周期过期列：remember_me |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Revocation timestamp; reuse detection revokes the whole family | 否 | — |
| revoke_reason | TEXT | TEXT | TEXT | 是 | — | logout / reuse_detected / admin / user | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Issuance timestamp | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last row modification timestamp | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_remember_me_families_expires_at | expires_at | 否 | — | — |
| idx_remember_me_families_org_user | organization_id, user_id | 否 | — | — |
| idx_remember_me_families_user_active | user_id, expires_at | 否 | — | revoked_at IS NULL |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_remember_me_families_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_remember_me_families_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
| fk_remember_me_families_application_id_applications | application_id | guliangiam.applications | id | SET_NULL | — |

## guliangiam.remember_me_tokens

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.remember_me_tokens |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR organization_id = guliangiam.current_organization_id() |
| partition | 无 |
| 生命周期登记 | remember_me（ttl=30d） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Remember-me token primary key (UUID) | 否 | — |
| family_id | UUID | UUID | CHAR(36) | 否 | — | Rotating family this token belongs to | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | Tenant that owns the token (RLS anchor) | 否 | — |
| token_hash | TEXT | TEXT | TEXT | 否 | — | SHA-256 hex of the plaintext token; plaintext is returned only once | 否 | — |
| token_prefix | TEXT | TEXT | TEXT | 否 | — | Non-sensitive prefix for management UIs | 否 | — |
| consumed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Single-use consumption timestamp; non-NULL means already rotated | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Token expiration (mirrors the family expiration) | 否 | 生命周期过期列：remember_me |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Issuance timestamp | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last row modification timestamp | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_remember_me_tokens_expires_at | expires_at | 否 | — | consumed_at IS NULL |
| idx_remember_me_tokens_family | family_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_remember_me_tokens_hash | unique | token_hash | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_remember_me_tokens_family_id_remember_me_families | family_id | guliangiam.remember_me_families | id | CASCADE | — |
| fk_remember_me_tokens_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.session_credentials

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.session_credentials |
| 注释 | External bearer credentials for session cookies, separated from the internal session primary key and OIDC sid (ADR-040). |
| PK | session_id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.sessions s JOIN guliangiam.users u ON u.id = s.user_id WHERE s.id = session_credentials.session_id AND u.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| session_id | UUID | UUID | CHAR(36) | 否 | — | Session primary key; one credential row per session | 否 | — |
| token_hash | TEXT | TEXT | TEXT | 否 | — | SHA-256 hex digest of the opaque session cookie bearer token; plaintext never persisted | 否 | — |
| hash_version | INTEGER | INTEGER | INT | 否 | 1 | Hash algorithm version; 1 = unsalted SHA-256 of a 256-bit random token | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Credential issuance timestamp | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_session_credentials_token_hash | unique | token_hash | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_session_credentials_session_id_sessions | session_id | guliangiam.sessions | id | CASCADE | — |

## guliangiam.sessions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.sessions |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | tokens |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Session primary key (UUID) | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | Owner user | 否 | — |
| application_id | UUID | UUID | CHAR(36) | 否 | — | Client application the session was issued for | 否 | — |
| session_state | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | Lifecycle: active / revoked / expired / idle_timeout | 否 | — |
| sid | TEXT | TEXT | TEXT | 是 | — | Opaque session identifier used for session management lookups | 否 | — |
| device_info | JSONB | JSONB | JSON | 否 | '{}'::jsonb | Client device fingerprint + OS/browser detail snapshot captured at login | 否 | — |
| ip | INET | INET | VARCHAR(45) | 是 | — | IP address observed at session creation / last-seen refresh | 否 | — |
| user_agent | TEXT | TEXT | TEXT | 是 | — | Raw User-Agent header captured at session creation | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Hard expiration timestamp; session becomes unusable after this point | 否 | — |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Explicit revocation timestamp (admin revoke or logout); NULL when active | 否 | — |
| last_seen_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last observed activity timestamp for session restore, idle timeout, and device management flows. | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Session creation timestamp | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last row modification timestamp | 否 | — |
| authentication_level | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | 'password' | How the user authenticated when this session was created: password / mfa / fido2. Used by concurrent-session policy (admin session exemption requires level >= mfa). | 否 | — |
| assurance_level | VARCHAR(10) | VARCHAR(10) | VARCHAR(10) | 否 | 'aal1' | NIST SP 800-63B authenticator assurance level: aal1 (password only) / aal2 (MFA or FIDO2 satisfied). step-up raises only the current session. | 否 | — |
| is_privileged | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | Session elevated through an approved IGA access request | 否 | — |
| lifecycle_id | UUID | UUID | CHAR(36) | 是 | — | IGA lifecycle that authorizes the privileged session | 否 | 逻辑引用：lifecycle |
| ticket_id | UUID | UUID | CHAR(36) | 是 | — | Access request that authorized the privileged session | 否 | 逻辑引用：lifecycle |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_sessions_application_id | application_id | 否 | — | — |
| idx_sessions_expires_at | expires_at | 否 | — | — |
| idx_sessions_expires_revoked | expires_at, revoked_at | 否 | — | — |
| idx_sessions_org_app_created | user_id, application_id, created_at DESC | 否 | — | — |
| idx_sessions_user_active | user_id, expires_at | 否 | — | revoked_at IS NULL |
| idx_sessions_user_app_active | user_id, application_id, expires_at | 否 | — | revoked_at IS NULL |
| idx_sessions_user_expires_revoked | user_id, expires_at, revoked_at | 否 | — | — |
| idx_sessions_user_id_created | user_id, created_at DESC | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_sessions_assurance_level | check | assurance_level IN ('aal1', 'aal2') | — |
| ck_sessions_state | check | session_state IN ('active', 'idle', 'expired', 'revoked') | — |
| uq_sessions_sid | unique | sid | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_sessions_application_id_applications | application_id | guliangiam.applications | id | CASCADE | — |
| fk_sessions_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.trusted_devices

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.trusted_devices |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR (organization_id = guliangiam.current_organization_id() AND EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id())) |
| partition | 无 |
| 生命周期登记 | trusted_devices（ttl=30d） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | Trusted device primary key (UUIDv7 generated by the application) | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | Tenant that owns the trust record; also the RLS anchor | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | User this device is trusted for | 否 | — |
| device_credential_id | TEXT | TEXT | TEXT | 否 | — | SHA-256 digest of the client device credential, stored as 64 lowercase hex characters; the plaintext credential is never persisted | 否 | — |
| device_public_key | BYTEA | BYTEA | BLOB | 否 | — | Device public key (PKIX DER) used to verify the trust ceremony signature | 否 | — |
| ua_hash | TEXT | TEXT | TEXT | 否 | — | SHA-256 hex of the User-Agent observed at registration; device trust is bound to the client profile, never to an IP address | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Registration timestamp | 否 | — |
| last_seen_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last time the device presented a valid trust proof | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | Hard expiration (created_at + 30 days); expired rows are no longer trusted | 否 | 生命周期过期列：trusted_devices |
| revoked_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Revocation timestamp; NULL while the device is trusted | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | Optimistic concurrency counter | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Last update timestamp (implied by revision / soft_delete) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_trusted_devices_expires_at | expires_at | 否 | — | — |
| idx_trusted_devices_org_user | organization_id, user_id | 否 | — | — |
| idx_trusted_devices_user_active | user_id, expires_at | 否 | — | revoked_at IS NULL |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_trusted_devices_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_trusted_devices_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.webauthn_challenges

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.webauthn_challenges |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | short_lived_credentials |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| challenge_hash | TEXT | TEXT | TEXT | 否 | — | SHA-256 (hex) of the challenge issued by begin. The plaintext challenge is never persisted, so a database leak cannot be replayed as a valid ceremony. | 否 | — |
| ceremony_type | TEXT | TEXT | TEXT | 否 | — | registration or authentication — the two ceremony kinds share one table but must not be interchangeable at finish. No TEXT default (check-schema-defaults.py freezes the legacy count of TEXT defaults; the service always sets this column). | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| relying_party_id | TEXT | TEXT | TEXT | 否 | — | RP ID captured at begin; finish verifies the assertion against this value rather than against whatever the client sends. No TEXT default for the same reason as ceremony_type. | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | — | — | 否 | — |
| consumed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | Set exactly once by the atomic consume UPDATE. NULL means pending — the one-time guarantee is the RowsAffected=0 check on that conditional update. | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_webauthn_challenges_expires_at | expires_at | 否 | — | — |
| idx_webauthn_challenges_user_id | user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_webauthn_challenges_ceremony_type | check | ceremony_type IN ('registration', 'authentication', 'web3_authentication') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_webauthn_challenges_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
| fk_webauthn_challenges_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | CASCADE |

## guliangiam.webauthn_credentials

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.webauthn_credentials |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.users u WHERE u.id = user_id AND u.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| credential_id | BYTEA | BYTEA | BLOB | 否 | — | — | 否 | — |
| public_key | BYTEA | BYTEA | BLOB | 否 | — | — | 否 | — |
| attestation_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| transport | VARCHAR(255)[] | VARCHAR(255)[] | JSON | 否 | '{}' | — | 否 | — |
| sign_count | BIGINT | BIGINT | BIGINT | 否 | 0 | — | 否 | — |
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| aaguid | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_webauthn_credentials_aaguid | aaguid | 否 | — | aaguid IS NOT NULL |
| idx_webauthn_credentials_user_id | user_id | 否 | — | — |
| uq_webauthn_credentials_credential_id | credential_id | 是 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_webauthn_credentials_status | check | status IN ('active', 'revoked', 'deactivated') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_webauthn_credentials_user_id_users | user_id | guliangiam.users | id | CASCADE | — |
