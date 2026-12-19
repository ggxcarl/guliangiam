# 数据库字典：support

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（82_support.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.forms

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.forms |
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
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| type | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 是 | '' | — | 否 | — |
| properties | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_forms_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_forms_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.ticket_messages

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.ticket_messages |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.tickets t WHERE t.id = ticket_id AND t.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| ticket_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| author_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| action | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| content | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_ticket_messages_ticket_created | ticket_id, created_at | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_ticket_messages_ticket_id_tickets | ticket_id | guliangiam.tickets | id | CASCADE | — |
| fk_ticket_messages_author_id_users | author_id | guliangiam.users | id | SET_NULL | — |

## guliangiam.tickets

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.tickets |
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
| name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| type | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 是 | '' | — | 否 | — |
| status | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | 'open' | — | 否 | — |
| priority | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 是 | '' | — | 否 | — |
| assignee | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| creator | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| requester_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：workflow |
| role_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：workflow |
| application_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：workflow |
| enforcer_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：workflow |
| resource | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| action | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | '' | — | 否 | — |
| starts_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| expires_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| workflow_state | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | — | — | 否 | — |
| manager_approved_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| sap_approved_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| lifecycle_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：workflow |
| attachment | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| resolved_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_tickets_status | check | status IN ('open', 'pending', 'resolved', 'closed') | — |
| uq_tickets_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_tickets_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
