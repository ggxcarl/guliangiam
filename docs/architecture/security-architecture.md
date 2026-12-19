---
doc_id: GL-IAM-ARC-005
title: 信任边界、认证授权、租户与密钥审计架构
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ARC-001
downstream:
- GL-IAM-DES-001
related:
- docs/architecture/data-flow-and-integration.md
- docs/architecture/threat-model.md
- .trae/documents/sdlc-evidence/backend.md
- docs/architecture/security-architecture.md
- docs/acceptance-criteria.md
- contracts/registries/security-readiness.yaml
- internal/transport/http/api/v1/auth/context.go
- internal/platform/scopeauthorizer/allow_if_scoped.go
- internal/infra/postgres/uow/uow.go
- internal/platform/ssrf/ssrf.go
- docs/adr/ADR-016-rls-tenant-isolation.md
- docs/adr/ADR-036-scope-aware-rls-hybrid.md
- docs/adr/ADR-040-session-cookie-credential-hash.md
classification: internal
---

# 安全架构：信任边界与强制控制

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 重建可信租户、授权链、会话密钥、支付 AI 与审计边界 | 待评审 |

## 安全目标与信任边界

安全不变量依次为：租户归属不可由请求字段伪造；主体、客户端和应用身份必须区分；每次授权在服务端执行且默认失败关闭；数据库即使被应用谓词绕过也应有 PostgreSQL RLS 兜底；敏感凭据不明文回显；业务审计与业务写入同事务；外部网络输入默认不可信；密钥材料不进入日志、响应和前端构建产物。

```mermaid
flowchart TB
  subgraph Untrusted[不可信区]
    U[浏览器/协议客户端/工作负载]
    EXT[IdP/支付/模型/LDAP/DNS 与回调]
  end
  subgraph Edge[入口信任边界]
    LB[LB/Ingress/WAF/可信代理]
    MW[会话/CSRF/限流/请求体/租户解析]
  end
  subgraph App[应用信任区]
    PEP[Casbin + ReBAC + ScopeAuthorizer]
    UC[用例与状态机]
    JOB[Worker/系统作用域]
  end
  subgraph Data[数据与密钥边界]
    PG[(PG RLS/事务/审计链)]
    MY[(MySQL 显式租户谓词)]
    RD[(Redis 短状态)]
    KMS[KMS/Vault/Keyring]
  end
  U --> LB --> MW --> PEP --> UC
  EXT -->|验签/校验/超时| MW
  UC --> PG
  UC --> MY
  UC --> RD
  UC --> KMS
  JOB --> PG
```

LB 转发的 `X-Forwarded-*` 与客户端证书头只有来自可信代理 CIDR 才能采信。进程内 TLS 在生产最低 TLS 1.3；应用本身不提供 HTTP→HTTPS 301，重定向与 HSTS 通常由入口负责。`[待确认]` 部署方必须提供实际 Ingress、TLS 与网络策略证据，仓库示例不能证明这些控制已启用。

## 认证、会话与令牌

`[代码事实]` 浏览器会话可来自数据库支撑的 HttpOnly Cookie 或经验证的 Authorization/access token；历史无会话行的 HMAC Cookie 兼容已删除。生产安全模式使用 `__Host-session`、Secure、Path=/、无 Domain、SameSite=Strict；开发 HTTP 可退化为非 `__Host-` 与 Lax，不能外推到生产。ADR-040 后 Cookie 使用 `gl_sess_` 随机凭据，`session_credentials` 仅保存 SHA-256，内部会话 UUID 与 OIDC sid 分离。

OAuth2/OIDC 实现覆盖授权码、PKCE、state/nonce、refresh rotation 与 reuse detection、device flow、token exchange、introspection/revocation、DPoP 和 mTLS 客户端认证等；SAML/CAS/SCIM/LDAP 各有独立协议校验。`[代码事实]` 特殊登录入口的 Cookie/活性 E2E 尚未全部覆盖（OPEN-API-102）；`application` 与 `service_account` 的 client credentials 曾因 access token 的用户语义限制返回 `unsupported_grant_type`，Principal 模型仍属 ADR-038 Target，不能宣称所有主体均能签发访问令牌。

`[代码事实]` step-up 可签发 AAL2 并把 operationScope 绑定 challenge，但敏感业务执行点尚未消费该 scope；改密、MFA 整体替换/删除和 WebAuthn 恢复不能仅因存在 step-up API 就被视为已强制重认证，见 OPEN-API-108。remember-me 也未完成设备指纹绑定与 recovered 降级，见 OPEN-API-90。`[目标设计]` 经批准的敏感操作矩阵必须在应用执行节点校验 AAL2、最近认证时间、精确 scope、session/user/org 绑定及一次性/过期/重放，失败关闭。

## 可信租户与授权决策

请求 query/body/header/path 中的 `organizationId`、`tenantId` 或类似字段不是可信身份。`[代码事实]` 租户中间件先解析目标，普通用户跨租户 slug 会被拒绝并尽量表现为 404；`TrustedOrganizationID` 的权威来源是已验证 tenant scope/session，只有 super-admin/system 或经批准的跨租户 scope 才采用 requested org。region guard 可在 observe/enforce/off 间运行，默认 observe，因此跨区域阻断不能视为已普遍强制。

授权链包含四个互补层次：

1. **APIAuthorization/PEP**：无会话、主体为空、Casbin nil、Enforce 错误或 enforcer 解析失败均拒绝；Casbin allow 后可由 ReBAC Check 覆盖，ReBAC 故障返回 503。公开与自助端点必须走精确白名单/单独分支，不能用宽松前缀放行。
2. **ScopeAuthorizer**：system 跳过；普通跨租户须平台管理员、有效 membership、same-tenant/active scope；critical 始终要求已批准 ticket，high-risk 还校验 ticket。无产品内票据申请审批通路是 OPEN-API-94，不应通过放宽 Gate-8 解决。
3. **TenantFilter/UoW**：PostgreSQL 事务 GUC 与 FORCE RLS 限定组织；无作用域默认失败关闭，跨租户只读为 member + 单一 target。MySQL 依赖显式谓词，需独立跨租户回归。
4. **领域约束**：应用状态机、组织祖先 lock、资源归属、revision/状态条件和对象级关系检查处理“有权限执行此类操作，但不能操作此对象/此状态”的问题。

`[代码事实]` ReBAC 已有 namespace/tuple CRUD、check/expand/batch、zookie 与内存 BFS，但通配符未实现、每次求值读取全部 tuple 建索引，因此不是完整 OpenFGA/Zanzibar，也没有大规模性能证明。角色绑定与 Casbin 投影在事务后同步，失败可能造成旧权限继续生效，见 OPEN-API-110；权限查询缓存不能替代请求 PEP。

## 数据保护、密钥与审计

密码使用 Argon2id 等口令哈希与锁定策略，敏感配置读取必须脱敏并支持“掩码回写保持原值”；私钥、客户端 secret、访问令牌、会话凭据和恢复码不得在详情响应中回显。`[代码事实]` 生产软件 KEK 默认被启动策略拒绝，显式逃生时告警并在 `/readyz` 与系统信息中只投影 provider 姿态；真实 Vault/云 KMS 与轮换演练仍属 ADR-009/015 Target。`encryption_keys` 表和只读仓储不等于 BYOK/HYOK 可用，OPEN-API-39 明确其无写入方、无管理面，实际字段加密仍由部署期密钥源承载。`keys` 管理页也不等于 ID Token 签发使用该记录，见 OPEN-API-96。

`[代码事实]` 审计 `records` 含 surface/request_id/trace_id、租户、Actor 与哈希链字段；业务审计与业务写入同事务，失败使写操作回滚。后台 ChainWorker 只锚定和验证，不补写业务审计。审计查询/导出由 `audit:read` 等权限控制，导出本身写审计；syslog 等外发通道不能替代本地不可篡改链。MySQL 审计链和 UoW 失败回滚需按 OPEN-API-105、ADR-031 的独立证据验证，不能直接继承 PG 结论。

## Provider、支付与 AI 的附加边界

所有管理员配置的 `jwks_uri`、Webhook、SCIM 下游、CAS 回调、LDAP/IdP 地址和存储端点均按潜在 SSRF 输入处理：仅允许安全 scheme，解析全部地址并阻断 loopback、私网、链路本地、元数据和其他保留段，重定向重新检查，拨号使用已验证 IP 防 rebinding。确需内网 allowlist 时必须独立安全审批，元数据段不得因业务便利进入 allowlist。

支付回调必须验证渠道签名、时间戳/重放、商户与订单绑定、金额币种和状态机；主动查询与对账用于处理未知状态，不能把 dummy 网关或测试回调当真实渠道验收。AI 数据面必须校验 AI API Key、租户、模型路由、配额和用量；provider 管理密钥只由服务端使用，流式错误与用量记录不得把上游 Authorization、提示词或敏感响应写入普通日志。MCP/工具调用与 Identity Actions 需额外的执行权限、网络出口和资源限制，不能因有管理配置页就视为沙箱逃逸验收完成。

## 安全验收映射与残余风险

基础验收包括 AC-AUTH-001/002、AC-TENANT-001/002/003、AC-RLS-001/002、AC-SEC-001/002/003/005/006、AC-KEY-001..004、AC-OUTBOX-001..003、AC-PAY-001..010 与 AC-AIGW-007/008。它们的正文与验证锚点在 [acceptance-criteria.md](../../docs/acceptance-criteria.md)，当前是否通过应以对应测试报告和本轮复跑为准。

优先残余风险为：敏感操作未消费 AAL2/scope（OPEN-API-108）、Casbin 投影非事务一致（OPEN-API-110）、组织树移动剩余双方言/并发故障矩阵（OPEN-API-107）、邮件唯一性歧义（OPEN-API-109）、跨租户高风险 ticket 无产品内闭环（OPEN-API-94）、MySQL 与 Outbox 故障证据不完整（OPEN-API-105/OPEN-API-106）、BYOK/HYOK 与签发钥匙表未接通（OPEN-API-39/OPEN-API-96）、区域驻留默认 observe 且多区域控制面未落地（OPEN-API-38 已有守卫，OPEN-API-78 为控制面缺口）。这些风险的攻击场景、映射和复评触发条件见 ARC-006。
