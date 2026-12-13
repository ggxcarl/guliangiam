---
doc_id: GL-IAM-ADR-013
title: 会话状态机与固定防护
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/schema/40_session.yaml, internal/domain/sessions, internal/app/auth/get_session_context.go, internal/app/auth/refresh_token_grant.go, internal/transport/http/api/v1/auth/middleware.go, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-013：会话状态机与固定防护

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 增加用户实时活性、缓存权威和特殊登录 E2E 边界 | 待评审 |

**决策状态：Current**——会话状态、过期/撤销、登录轮换和 back/front-channel logout 存在；**Open**——`OPEN-API-102` 的特殊登录入口与多实例传播矩阵未完成。

## 背景
会话固定、 Cookie 窃取、禁用用户仍持旧会话、刷新令牌重放和应用侧登出不一致，都会使“已登录”状态失去可信度。仅检查 Cookie 签名不能证明会话仍 active，也不能及时反映用户禁用或组织策略变化。

## 决策
- 会话具备显式状态与时间字段，非法状态迁移拒绝；登录成功创建新会话与新外部凭据并撤销旧会话，防止固定。
- 每次请求校验会话存在、未过期、未撤销、组织/用户匹配和用户实时可登录状态；缓存仅作派生加速，PG 权威活性可否决缓存命中。
- idle/absolute timeout、remember-me、trusted device 和 IP/UA 绑定按组织策略执行；绑定变化按策略重新认证。
- 撤销、用户禁用/删除、组织移动和 refresh reuse 应在同一业务事务或明确的联动机制中传播相关会话与令牌，并写审计/Outbox。
- OIDC `sid` 用于 back/front-channel logout，不作为 bearer；Cookie 凭据与内部 ID 的分离遵守 ADR-040。

## 理由与替代方案
服务端可撤销状态机比无状态 JWT 会话更适合 IAM 的即时吊销要求；仅依赖短 access token 会留下较长的会话窗口。纯 Cookie 内编码用户和组织无法及时封禁；只在登录时检查用户状态会让禁用前签发的会话继续有效。

## 后果
每请求回源或缓存失效带来性能与一致性成本；撤销传播在 Redis/多副本/MySQL 下需分别验证。特殊协议登录入口若漏接统一活性校验，会形成旁路。后台清理不能代替实时状态判断。

## 验证证据
- 代码事实：`internal/domain/sessions`、`get_session_context.go`、`refresh_token_grant.go`、用户禁用与会话撤销联动。
- 目标复验：`go test ./internal/app/auth ./internal/transport/http/api/v1/auth ./internal/infra/postgres/sessions -run 'Session|Disabled|Revoke|Refresh|Logout' -count=1`。
- 真实 PG/MySQL 用例分别验证禁用后旧 Cookie、用户信息、refresh 和跨组织拒绝；不能用 sqlmock 代替真实 HTTP。
- `OPEN-API-102` 保持 open：social/Kerberos/Face ID/QR/WebAuthn/SAML/MFA 等入口及真实多实例传播仍需补证。

## 复审条件
改变 Cookie 会话为纯 token、放宽用户活性检查、调整 idle/绑定默认值或引入跨区域会话复制时复审。安全默认值和公开认证错误码变更需单独批准。
