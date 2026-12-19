---
doc_id: GL-IAM-ADR-040
title: 会话 Cookie 凭据与内部会话主键分离
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/schema/40_session.yaml, internal/domain/sessions/credential.go, internal/transport/http/api/v1/auth/cookie.go, internal/infra/postgres/sessions/sql.go, internal/infra/mysql/sessions, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-040：会话 Cookie 凭据与内部会话主键分离

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留三标识、SHA-256 和特殊登录入口 OPEN-API-102 | 待评审 |

**决策状态：Current**——`gl_sess_` 随机 Cookie、`session_credentials` 哈希表、内部 UUID 与 OIDC sid 分离已实现；**Open**——`OPEN-API-102` 的特殊登录入口、真实 LDAP 禁用和多实例传播矩阵未完成。

## 背景
若 Cookie 直接携带 `sessions.id`，内部 UUID 同时成为 bearer、外键和审计关联标识，泄露后可被用于直接查询或伪造凭据，也无法在不改变主键的情况下轮换。历史 HMAC Cookie 兼容还会模糊服务端会话撤销边界。

## 决策
- 严格区分三值：`sessions.id` 是内部 UUIDv7；`sessions.sid` 是 OIDC 关联标识，用于 ID Token/back-channel logout；外部会话凭据为 `gl_sess_<256bit 随机值>`，只通过 Cookie 携带。
- 新建 1:1 `session_credentials`，以 `session_id` 为主键/FK，`token_hash` 保存 SHA-256 小写 hex 并唯一，`hash_version` 预留算法演进；不增加逐行 token prefix，不提供管理面读取 API。
- 解析时校验前缀/长度，对明文哈希后等值查询并 JOIN 会话；禁止范围/前缀扫描、日志、审计、Outbox 或 URL 记录明文。
- 登录成功创建新会话与凭据，撤销时删除/失效凭据并更新会话状态；外部凭据轮换不改变内部主键，也不增加 `sessions.revision` 竞争。
- 不保留 legacy UUID/HMAC Cookie 双读；历史无凭据行会话需重新认证。Cookie 的 `__Host-`、Secure、HttpOnly、SameSite 和 CSRF 约束按共享常量与环境策略执行。

## 理由与替代方案
独立凭据表可从第一行保持 NOT NULL，避免在高增长 sessions 表上回填大列，并把秘密哈希与设备/状态字段隔离。直接在 sessions 加 hash 会增加迁移和锁竞争；继续使用 UUID 作 bearer 使资源 ID 与认证凭据耦合；可逆加密 Cookie 会把撤销和密钥轮换复杂化。

## 后果
每次认证增加一次 JOIN/查询，缓存只能保存派生会话视图并以 DB 活性为权威。所有登录入口都必须调用同一签发函数，否则可能创建无凭据会话或退回旧 Cookie。数据库泄露不直接暴露可用 Cookie，但明文仍可能在客户端、内存和 TLS 终止边界出现。

## 验证证据
- 代码事实：`credential.go`、`cookie.go`、PG/MySQL sessions 仓储与 `40_session.yaml`。
- 复验：`go test ./internal/domain/sessions ./internal/app/auth ./internal/transport/http/api/v1/auth ./internal/infra/postgres/sessions -run 'Credential|Cookie|Session|Hash|Revoke' -count=1`。
- 真实服务断言：登录仅 Set-Cookie 出现明文、DB 只有 64 位哈希、旧 UUID 拒绝、登出/撤销后 401、用户禁用即时生效、跨组织不可读。
- `OPEN-API-102` 保持 open：password/LDAP/MySQL 等已取证不等于 social/Kerberos/Face ID/QR/WebAuthn/SAML/MFA 全部入口完成，也不替代真实双实例 Redis/MySQL 传播。

## 复审条件
引入 HMAC/KMS 哈希版本、可轮换多凭据、跨设备会话或改变 Cookie 名称/属性时复审。恢复旧 UUID 双读、记录明文或提供凭据管理 API 属于安全默认值变更，须单独批准。
