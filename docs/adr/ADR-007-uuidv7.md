---
doc_id: GL-IAM-ADR-007
title: UUIDv7 主键策略
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/uuid/generator.go, internal/bootstrap/runtime.go, scripts/schema_common.py, contracts/schema/00_infra.yaml, web/src/shared/types/generated/schema-types.ts]
classification: internal
---

# ADR-007：UUIDv7 主键策略

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确应用生成、无库函数默认及证据边界 | 待评审 |

**决策状态：Current**——UUIDv7 生成器和应用显式写入存在；**Target**——全仓每条 INSERT 与各方言真实库的显式 ID 约束仍需持续门禁和抽验。

## 背景
主键需要跨 PG/MySQL/国产方言、可离线生成、避免暴露连续业务序号，并兼顾 B-tree 局部性。数据库函数或扩展会把结构基线绑定到特定引擎，随机 UUIDv4 又会造成索引随机写。

## 决策
- 业务表主键使用 UUID，应用通过 `uuid.Generator` 端口和 `V7Generator` 生成 RFC 9562 UUIDv7，并在 INSERT 中显式提供 `id`。
- 声明式 Schema 不依赖 `uuidv7()`、序列或方言专有主键默认值；内部自增 ID 不得替代跨协议稳定标识。
- `sessions.id` 等内部 UUID 可用于外键和管理关联，但不得直接作为 Cookie bearer；外部凭据遵守 ADR-040。
- 请求中的 UUID 必须经过解析、租户与资源授权；知道 ID 不等于拥有访问权。

## 理由与替代方案
UUIDv7 保留 UUID 的全局唯一和不可枚举性，同时具有时间有序前缀。UUIDv4 的随机性损害索引局部性；BIGSERIAL 暴露规模且不利于分布式生成；雪花 ID 需要号段/时钟治理；数据库 `uuidv7()` 扩展不利于多方言和升级基线。

## 后果
时钟回拨和同一毫秒并发由生成器/随机位处理，业务不应把 UUID 当作可信时间戳。批量导入、迁移和原始 SQL 必须自行提供 ID；历史数据中的非 UUID 标识需在协议边界兼容，而不能破坏主键约束。

## 验证证据
- 代码事实：`internal/platform/uuid/generator.go`；组合根注入 `platformuuid.V7Generator{}`；`scripts/schema_common.py` 统一补列但不添加主键默认函数。
- 静态复验：`grep -R "DEFAULT .*uuidv7" db/postgresql db/mysql || true`，并运行 `python3 scripts/gen_schema.py --dialect postgresql --check`。
- 单元复验：`go test ./internal/platform/uuid ./internal/infra/postgres/users -run 'UUID|Create|Insert' -count=1`。
- 真实库验证应在隔离 PG/MySQL 检查 INSERT 显式 ID、跨组织读取和索引行为；编译与 DDL 零差异不证明所有手写 INSERT 已供值。

## 复审条件
更换 ID 标准、引入外部系统分配主键、需要可逆业务编码或发现时钟/索引问题时复审。不得为兼容某一数据库而悄悄恢复库函数默认值或混用连续主键。
