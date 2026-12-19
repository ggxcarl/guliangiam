# 数据库字典：commerce

> 生成器：`scripts/gen_database_dictionary.py`；结构事实源：`contracts/schema/*.yaml`（70_commerce.yaml）。
> 本文件为生成物，禁止手工修改；请修改声明式 Schema 后重新生成。

## 存储说明

- PostgreSQL：schema `guliangiam`；heap 访问方法与默认表空间须在目标实例核验，实际分区及存储参数以实例 catalog 为准。
- MySQL：InnoDB；字符集 utf8mb4；排序规则 utf8mb4_unicode_ci。
- KingbaseES/GaussDB：引擎、表空间、分区与兼容行为待真实实例核验。
- 本页类型和结构均来自声明文件，不代表已读取实际数据库 catalog。

## guliangiam.coupon_usage

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.coupon_usage |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR user_id IN (SELECT id FROM guliangiam.users WHERE organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| coupon_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| order_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| used_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_cu_coupon_id | coupon_id | 否 | — | — |
| idx_cu_order_id | order_id | 否 | — | — |
| idx_cu_user_id | user_id | 否 | — | — |

### 约束

无

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_coupon_usage_coupon_id_coupons | coupon_id | guliangiam.coupons | id | CASCADE | — |
| fk_coupon_usage_order_id_orders | order_id | guliangiam.orders | id | SET_NULL | — |
| fk_coupon_usage_user_id_users | user_id | guliangiam.users | id | CASCADE | — |

## guliangiam.coupons

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.coupons |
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
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| description | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| discount_type | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'percentage' | — | 否 | — |
| discount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| max_discount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| scope | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| products | JSONB | JSONB | JSON | 否 | '[]' | — | 否 | — |
| users | JSONB | JSONB | JSON | 否 | '[]' | — | 否 | — |
| quantity | INT | INT | INT | 否 | 0 | — | 否 | — |
| used_count | INT | INT | INT | 否 | 0 | — | 否 | — |
| max_usage_per_user | INT | INT | INT | 否 | 0 | — | 否 | — |
| start_time | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| expire_time | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| min_order_amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | '' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_coupons_org | organization_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_coupons_status | check | status IN ('active', 'disabled', 'expired') | — |
| uq_coupons_code | unique | code | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_coupons_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.entries

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.entries |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 是 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | entries（retention_days=180） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| name | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| provider | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| application | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| client_ip | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| user_agent | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| message | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_entries_application | application | 否 | — | — |
| idx_entries_type | type | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_entries_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_entries_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.orders

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.orders |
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
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| products | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| product_infos | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| payment | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| price | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 是 | '' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'created' | — | 否 | — |
| message | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 是 | '' | — | 否 | — |
| payment_url | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| trade_no | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| paid_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| coupon_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| coupon_discount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |
| idempotency_key | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_orders_created_at_desc | created_at DESC | 否 | — | — |
| idx_orders_org_status | organization_id, status | 否 | — | — |
| idx_orders_org_user | organization_id, user_id | 否 | — | — |
| idx_orders_status | status | 否 | — | — |
| idx_orders_trade_no | trade_no | 否 | — | — |
| idx_orders_user_id | user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_orders_paid_at | check | (status IN ('paid', 'completed', 'refunded', 'closed')) = (paid_at IS NOT NULL) | — |
| ck_orders_status | check | status IN ('created', 'payment_pending', 'paid', 'completed', 'failed', 'cancelled', 'refunded', 'closed') | — |
| uq_orders_idempotency_key | unique_partial | idempotency_key | idempotency_key IS NOT NULL |
| uq_orders_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_orders_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_orders_user_id_users | user_id | guliangiam.users | id | SET_NULL | — |

## guliangiam.pay_attempts

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.pay_attempts |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是 |
| partition | 无 |
| 生命周期登记 | commerce_evidence_logs（retention_days=1095） |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| organization_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| payment_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| refund_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| channel | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | — | — | 否 | — |
| attempt_type | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | — | — | 否 | — |
| attempt_no | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| channel_order_no | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| channel_request_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| state | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'pending' | — | 否 | — |
| amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 是 | — | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 是 | — | — | 否 | — |
| error_code | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 是 | — | — | 否 | — |
| error_message | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 是 | — | — | 否 | — |
| latency_ms | INTEGER | INTEGER | INT | 是 | — | — | 否 | — |
| occurred_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| raw_response | JSONB | JSONB | JSON | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | Creation timestamp (schema convention: every table has created_at) | 是 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_pay_attempts_occurred | occurred_at | 否 | — | — |
| idx_pay_attempts_payment | payment_id | 否 | — | — |
| idx_pay_attempts_refund | refund_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_pay_attempts_channel | check | channel IN ('alipay', 'wechat_pay', 'wxpay', 'stripe', 'paypal', 'adyen', 'airwallex', 'paddle', 'fastspring', 'lemonsqueezy', 'polar', 'balance', 'gc', 'dummy', 'square', 'checkout') | — |
| ck_pay_attempts_state | check | state IN ('pending', 'succeeded', 'failed', 'unknown', 'rejected') | — |
| ck_pay_attempts_type | check | attempt_type IN ('charge', 'query', 'refund', 'query_refund', 'close', 'callback') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_pay_attempts_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_pay_attempts_payment_id_payments | payment_id | guliangiam.payments | id | RESTRICT | CASCADE |
| fk_pay_attempts_refund_id_pay_refunds | refund_id | guliangiam.pay_refunds | id | SET_NULL | CASCADE |

## guliangiam.pay_callback_receipts

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.pay_callback_receipts |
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
| channel | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | — | — | 否 | — |
| payload_sha256 | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | — | — | 否 | — |
| payload | BYTEA | BYTEA | BLOB | 否 | — | — | 否 | — |
| headers | JSONB | JSONB | JSON | 是 | '{}' | — | 否 | — |
| received_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| client_ip | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 是 | — | — | 否 | — |
| process_state | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'received' | — | 否 | — |
| event_key | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| out_trade_no | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| raw_event | JSONB | JSONB | JSON | 是 | — | — | 否 | — |
| error_message | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_receipts_org | organization_id | 否 | — | — |
| idx_receipts_out_trade_no | out_trade_no | 否 | — | — |
| idx_receipts_process_state | process_state | 否 | — | — |
| idx_receipts_received_at | received_at | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_receipts_channel | check | channel IN ('alipay', 'wechat_pay', 'wxpay', 'stripe', 'paypal', 'adyen', 'airwallex', 'paddle', 'fastspring', 'lemonsqueezy', 'polar', 'balance', 'gc', 'dummy', 'square', 'checkout') | — |
| ck_receipts_process_state | check | process_state IN ('received', 'verified', 'rejected', 'duplicated', 'normalized', 'accepted') | — |
| uq_receipts_channel_event_key | unique | channel, event_key | event_key IS NOT NULL |
| uq_receipts_channel_sha256 | unique | channel, payload_sha256 | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_pay_callback_receipts_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |

## guliangiam.pay_channel_configs

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.pay_channel_configs |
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
| provider_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| channel | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | — | — | 否 | — |
| environment | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | 'production' | — | 否 | — |
| config_sealed | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| config_fingerprint | VARCHAR(16) | VARCHAR(16) | VARCHAR(16) | 否 | — | — | 否 | — |
| config_set | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| version_no | INTEGER | INTEGER | INT | 否 | 1 | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'draft' | — | 否 | — |
| test_passed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| activated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| disabled_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_pay_channel_configs_channel_env | channel, environment | 否 | — | — |
| idx_pay_channel_configs_org | organization_id | 否 | — | — |
| idx_pay_channel_configs_status | status | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_pay_channel_configs_channel | check | channel IN ('alipay', 'wechat_pay', 'wxpay', 'stripe', 'paypal', 'adyen', 'airwallex', 'paddle', 'fastspring', 'lemonsqueezy', 'polar', 'balance', 'gc', 'dummy', 'square', 'checkout') | — |
| ck_pay_channel_configs_env | check | environment IN ('sandbox', 'production') | — |
| ck_pay_channel_configs_status | check | status IN ('draft', 'testing', 'active', 'disabled') | — |
| uq_pay_channel_configs_one_active | unique_partial | provider_id | provider_id IS NOT NULL AND status = 'active' AND deleted_at IS NULL |
| uq_pay_channel_configs_org_channel_env_version | unique_partial | organization_id, channel, environment, version_no | deleted_at IS NULL |
| uq_pay_channel_configs_provider_version | unique_partial | provider_id, version_no | provider_id IS NOT NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_pay_channel_configs_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_pay_channel_configs_provider_id_providers | provider_id | guliangiam.providers | id | RESTRICT | CASCADE |

## guliangiam.pay_recon_batches

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.pay_recon_batches |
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
| channel | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | — | — | 否 | — |
| batch_date | DATE | DATE | DATE | 否 | — | — | 否 | — |
| status | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'pending' | — | 否 | — |
| diff_count | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| total_local | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| total_channel | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_pay_recon_batches_date | batch_date | 否 | — | — |
| idx_pay_recon_batches_org | organization_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_pay_recon_batches_status | check | status IN ('pending', 'processing', 'completed', 'failed') | — |
| uq_pay_recon_batches_org_channel_date | unique_partial | organization_id, channel, batch_date | deleted_at IS NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_pay_recon_batches_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |

## guliangiam.pay_recon_items

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.pay_recon_items |
| 注释 | — |
| PK | id |
| 软删除 | 否 |
| revision | 否 |
| RLS | 是；谓词：guliangiam.is_super_admin() OR EXISTS (SELECT 1 FROM guliangiam.pay_recon_batches b WHERE b.id = batch_id AND b.organization_id = guliangiam.current_organization_id()) |
| partition | 无 |
| 生命周期登记 | — |

### 字段

| 列 | 逻辑类型 | PG 类型 | MySQL 类型 | 可空 | 默认值 | 说明 | 是否隐式 | 登记标注 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| batch_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| diff_type | VARCHAR(30) | VARCHAR(30) | VARCHAR(30) | 否 | — | — | 否 | — |
| channel_order_no | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| local_payment_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | 逻辑引用：audit_trail |
| channel_amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 是 | — | — | 否 | — |
| local_amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 是 | — | — | 否 | — |
| channel_state | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 是 | — | — | 否 | — |
| local_state | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 是 | — | — | 否 | — |
| resolved | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| resolution_state | VARCHAR(20) | VARCHAR(20) | VARCHAR(20) | 否 | 'pending' | — | 否 | — |
| resolved_by | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| resolved_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| note | VARCHAR(1000) | VARCHAR(1000) | VARCHAR(1000) | 是 | '' | — | 否 | — |
| approved_by | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| approved_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_pay_recon_items_batch | batch_id | 否 | — | — |
| idx_pay_recon_items_resolved | resolved | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_pay_recon_items_diff_type | check | diff_type IN ('missing_local', 'missing_channel', 'amount_mismatch', 'state_mismatch', 'refund_mismatch') | — |
| ck_pay_recon_items_operator_distinct_approver | check | approved_by IS NULL OR approved_by::text <> resolved_by | — |
| ck_pay_recon_items_resolution_state | check | resolution_state IN ('pending', 'resolved', 'approved', 'rejected') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_pay_recon_items_batch_id_pay_recon_batches | batch_id | guliangiam.pay_recon_batches | id | CASCADE | CASCADE |
| fk_pay_recon_items_approved_by_users | approved_by | guliangiam.users | id | SET_NULL | — |

## guliangiam.pay_refunds

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.pay_refunds |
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
| payment_id | UUID | UUID | CHAR(36) | 否 | — | — | 否 | — |
| out_refund_no | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | — | — | 否 | — |
| channel | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 否 | — | — | 否 | — |
| amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | — | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | — | — | 否 | — |
| state | VARCHAR(32) | VARCHAR(32) | VARCHAR(32) | 否 | 'requested' | — | 否 | — |
| reason | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| channel_refund_no | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | — | — | 否 | — |
| error_code | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 是 | — | — | 否 | — |
| error_message | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 是 | — | — | 否 | — |
| requested_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| completed_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_pay_refunds_payment | payment_id | 否 | — | — |
| idx_pay_refunds_state | state | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_pay_refunds_channel | check | channel IN ('alipay', 'wechat_pay', 'wxpay', 'stripe', 'paypal', 'adyen', 'airwallex', 'paddle', 'fastspring', 'lemonsqueezy', 'polar', 'balance', 'gc', 'dummy', 'square', 'checkout') | — |
| ck_pay_refunds_state | check | state IN ('requested', 'processing', 'succeeded', 'failed', 'cancelled') | — |
| uq_pay_refunds_channel_out_no | unique_partial | channel, out_refund_no | deleted_at IS NULL |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_pay_refunds_organization_id_organizations | organization_id | guliangiam.organizations | id | RESTRICT | CASCADE |
| fk_pay_refunds_payment_id_payments | payment_id | guliangiam.payments | id | RESTRICT | CASCADE |

## guliangiam.payments

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.payments |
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
| provider | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| type | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 是 | '' | — | 否 | — |
| products | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| product_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| product_display_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| detail | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 是 | '' | — | 否 | — |
| price | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| person_name | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| person_id_card | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| person_email | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| person_phone | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| invoice_type | VARCHAR(100) | VARCHAR(100) | VARCHAR(100) | 是 | '' | — | 否 | — |
| invoice_title | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| invoice_tax_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| invoice_remark | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| invoice_url | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| order_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| out_order_id | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| pay_url | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 是 | '' | — | 否 | — |
| success_url | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 是 | '' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'created' | — | 否 | — |
| message | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 是 | '' | — | 否 | — |
| channel_order_no | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| attempt_count | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| refunded_amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| refunding_amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| last_error_code | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| last_error_message | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |
| idempotency_key | TEXT | TEXT | TEXT | 是 | — | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_payments_org_status | organization_id, status | 否 | — | — |
| idx_payments_user_id | user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_payments_refund_limit | check | refunded_amount >= 0 AND refunding_amount >= 0 AND refunded_amount + refunding_amount <= price | — |
| ck_payments_status | check | status IN ('created', 'processing', 'succeeded', 'failed', 'cancelled', 'refunded') | — |
| uq_payments_idempotency_key | unique_partial | idempotency_key | idempotency_key IS NOT NULL |
| uq_payments_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_payments_order_id_orders | order_id | guliangiam.orders | id | SET_NULL | — |
| fk_payments_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_payments_user_id_users | user_id | guliangiam.users | id | SET_NULL | — |

## guliangiam.plans

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.plans |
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
| description | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| price | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 是 | '' | — | 否 | — |
| period | VARCHAR(50) | VARCHAR(50) | VARCHAR(50) | 是 | '' | — | 否 | — |
| product | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| payment_providers | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'draft' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| is_exclusive | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| role | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_plans_period | check | period IS NULL OR period IN ('daily', 'weekly', 'monthly', 'quarterly', 'yearly', 'lifetime') | — |
| ck_plans_status | check | status IN ('draft', 'active', 'archived') | — |
| uq_plans_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_plans_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.pricings

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.pricings |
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
| description | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| plans | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| is_enabled | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | true | — | 否 | — |
| trial_duration | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| application | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| uq_pricings_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_pricings_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.products

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.products |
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
| image | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| detail | VARCHAR(2000) | VARCHAR(2000) | VARCHAR(2000) | 是 | '' | — | 否 | — |
| description | VARCHAR(500) | VARCHAR(500) | VARCHAR(500) | 是 | '' | — | 否 | — |
| tag | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 是 | '' | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | 'USD' | — | 否 | — |
| price | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | 0 | — | 否 | — |
| quantity | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| sold | INTEGER | INTEGER | INT | 否 | 0 | — | 否 | — |
| is_recharge | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| recharge_options | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| disable_custom_recharge | BOOLEAN | BOOLEAN | TINYINT(1) | 否 | false | — | 否 | — |
| providers | JSONB | JSONB | JSON | 是 | '[]' | — | 否 | — |
| success_url | VARCHAR(1000) | VARCHAR(1000) | VARCHAR(1000) | 是 | '' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'draft' | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

无

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_products_status | check | status IN ('draft', 'active', 'discontinued') | — |
| uq_products_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_products_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |

## guliangiam.subscriptions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.subscriptions |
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
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| plan_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| pricing_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'active' | — | 否 | — |
| start_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| end_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| expire_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | NOW() | — | 否 | — |
| deleted_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 是 | — | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_subscriptions_user_id | user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_subscriptions_status | check | status IN ('pending', 'trialing', 'active', 'past_due', 'expired', 'cancelled') | — |
| uq_subscriptions_org_name | unique | organization_id, name | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_subscriptions_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_subscriptions_plan_id_plans | plan_id | guliangiam.plans | id | SET_NULL | — |
| fk_subscriptions_pricing_id_pricings | pricing_id | guliangiam.pricings | id | SET_NULL | — |
| fk_subscriptions_user_id_users | user_id | guliangiam.users | id | SET_NULL | — |

## guliangiam.transactions

| 属性 | 值 |
| --- | --- |
| 表名 | guliangiam.transactions |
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
| user_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| order_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| payment_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| transaction_type | TEXT | TEXT | TEXT | 否 | — | — | 否 | — |
| amount | DECIMAL(19, 4) | DECIMAL(19, 4) | DECIMAL(19, 4) | 否 | — | — | 否 | — |
| currency | VARCHAR(3) | VARCHAR(3) | VARCHAR(3) | 否 | 'USD' | — | 否 | — |
| status | VARCHAR(64) | VARCHAR(64) | VARCHAR(64) | 否 | 'pending' | — | 否 | — |
| provider_type | VARCHAR(255) | VARCHAR(255) | VARCHAR(255) | 否 | '' | — | 否 | — |
| provider_id | UUID | UUID | CHAR(36) | 是 | — | — | 否 | — |
| metadata | JSONB | JSONB | JSON | 否 | '{}'::jsonb | — | 否 | — |
| created_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| updated_at | TIMESTAMPTZ | TIMESTAMPTZ | TIMESTAMP(6) | 否 | now() | — | 否 | — |
| revision | BIGINT | BIGINT | BIGINT | 否 | 1 | — | 否 | — |

### 索引

| 名 | 列 | 唯一 | using | predicate |
| --- | --- | --- | --- | --- |
| idx_transactions_order | order_id | 否 | — | — |
| idx_transactions_org | organization_id | 否 | — | — |
| idx_transactions_payment | payment_id | 否 | — | — |
| idx_transactions_status | status | 否 | — | — |
| idx_transactions_user | user_id | 否 | — | — |

### 约束

| 名 | 类型 | 列/表达式 | predicate |
| --- | --- | --- | --- |
| ck_transactions_status | check | status IN ('pending', 'completed', 'failed', 'cancelled') | — |
| ck_transactions_type | check | transaction_type IN ('payment', 'refund', 'cancellation') | — |

### 外键

| 名 | 列 | 引用 | 引用列 | on_delete | on_update |
| --- | --- | --- | --- | --- | --- |
| fk_transactions_order_id_orders | order_id | guliangiam.orders | id | SET_NULL | — |
| fk_transactions_organization_id_organizations | organization_id | guliangiam.organizations | id | CASCADE | — |
| fk_transactions_payment_id_payments | payment_id | guliangiam.payments | id | SET_NULL | — |
| fk_transactions_provider_id_providers | provider_id | guliangiam.providers | id | SET_NULL | — |
| fk_transactions_user_id_users | user_id | guliangiam.users | id | SET_NULL | — |
