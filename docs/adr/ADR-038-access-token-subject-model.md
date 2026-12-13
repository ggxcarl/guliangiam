---
doc_id: GL-IAM-ADR-038
title: access_tokens 的多态 Principal 主体模型
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/schema/40_session.yaml, internal/domain/tokens, internal/app/auth/client_credentials.go, internal/app/auth/jwt_bearer_token.go, internal/app/auth/rfc8693_federation.go, docs/database/logical-model.md]
classification: internal
---

# ADR-038：access_tokens 的多态 Principal 主体模型

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确方向未定实施、临时封堵和迁移出口 | 待评审 |

**决策状态：Target**——多态 Principal 是目标模型，当前 Schema 与主体迁移尚未完成；**Open**——client credentials、jwt-bearer、token exchange 的非用户主体完整签发/刷新/撤销仍受现模型限制。

## 背景
`access_tokens` 的用户语义和外键使 service account、OAuth client、workload 等主体无法一致落库。简单把 `user_id` 改为可空不能解决主体类型、租户来源、委托链、撤销和 RLS 锚点；直接放开 grant 可能出现“返回令牌但没有可靠主体/组织”的假成功。

## 决策
- 目标采用显式 `organization_id` + `principal_type`/`principal_id`，支持 user、service_account、client、workload；`actor_type`/`actor_id` 表达 token exchange 委托链。
- `organization_id` 在签发时由用户组织、client 应用组织、subject token 或 federation trust 确定，作为查询与 RLS 的唯一租户锚点；不能从可伪造 subject 反推。
- `issued_via_client_id`、application、scopes、audience、token hash、过期/撤销和 metadata 保持明确语义；主体类型、actor 成对出现和关键查询由 CHECK/索引/领域校验约束。
- 跨表主体一致性在签发和读取时裁决：principal 与 token 同组织，user 未删除/可登录；数据库无法用普通 CHECK 表达跨表多态外键时，必须有事务、测试和补偿。
- 迁移前，无法可靠落库的 client credentials/jwt-bearer 等路径显式返回 `unsupported_grant_type`；不得为了功能表象绕过外键或伪造 user。
- 完整迁移须经声明式 Schema 流、PG 增量与回滚、MySQL 当前态、双写/回填/校验、token 兼容和撤销策略，不能只改 Go struct。

## 理由与替代方案
多态 Principal 统一审计、内省、撤销和委托，避免为每种主体新增平行 token 表。仅放宽 `user_id` 非空会丢失类型与租户不变量；每类主体一表会分裂刷新、 introspection 和清理；继续封堵则无法交付完整机器身份。目标模型接受迁移复杂度，但不允许半模型上线。

## 后果
签发、刷新、内省、资源服务器和管理端都要理解 principal/actor；历史用户 token 需要兼容或明确失效窗口。主体删除、组织迁移和委托链会影响实时活性检查。多态 ID 不能依赖数据库单一 FK，必须防止跨组织悬挂引用。

## 验证证据
- 代码事实：`client_credentials.go` 与 `jwt_bearer_token.go` 的显式 unsupported 分支；当前表结构以 `contracts/schema/40_session.yaml` 和生成类型为准，不能照抄旧 ADR 的目标 DDL。
- 复验：`go test ./internal/app/auth -run 'ClientCredentials|JWTBearer|TokenExchange|Principal|Introspect' -count=1`。
- 迁移出口：声明/迁移/回滚/零差异通过；历史 token 兼容、双写回填、跨组织主体拒绝、用户/SA/client/workload 签发刷新撤销、actor 链和 RLS 真实库用例全部通过。
- 本轮未执行 Schema 改造，也未关闭任何相关 OPEN。

## 复审条件
正式实施前必须批准主体枚举、历史 token 处置、回填窗口、跨表完整性和 API 兼容策略；若改为独立主体表或 JWT 无状态模型，应以新决策替代本 ADR 的目标方案。
