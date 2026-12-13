---
doc_id: GL-IAM-ADR-026
title: Workload Identity 联邦
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/workload/service.go, internal/app/auth/rfc8693_federation.go, internal/transport/http/api/v1/identitypools/routes.go, contracts/schema/20_identity.yaml, internal/app/auth/client_credentials.go, docs/architecture/security-architecture.md]
classification: internal
---

# ADR-026：Workload Identity 联邦

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 区分身份池/信任 CRUD、RFC 8693 与 Principal 模型缺口 | 待评审 |

**决策状态：Current**——identity pool、federation trust、service account 管理和部分 RFC 8693 校验存在；**Target**——外部 issuer 互操作、完整委托链、短期凭据和 SPIFFE；**Open**——非用户主体 token 落库受 ADR-038 未完成模型限制。

## 背景
云工作负载、CI 任务和服务账户不应依赖长期静态 secret。OIDC 联邦可把外部短期断言换成平台令牌，但必须验证 issuer、JWKS、audience、subject、租户和信任状态，并确保换发后的权限只能收敛。

## 决策
- Service Account、identity pool 和 federation trust 是一等管理对象，支持生命周期、密钥轮换、删除预检和审计；凭据存储位置以当前 Schema 为准，不虚构独立凭据表。
- 外部 OIDC issuer 必须精确匹配信任配置，校验签名/JWKS、`iss`、`aud`、`exp`、`nbf`、subject 白名单和状态；未知 issuer、跨租户或校验失败拒绝。
- RFC 8693 token exchange 校验 subject/actor token、client、audience、scope 和委托链；换发 scope 不得扩大，actor/subject 可区分。
- 联邦令牌短期化，长期静态 key 仅保留受控例外；SPIFFE 命名兼容和 SVID 验证是 Target，不宣称已实现完整 SPIFFE。
- client credentials、JWT bearer 与 workload 的 access token 主体建模统一由 ADR-038 裁决；未支持路径显式 `unsupported_grant_type`，不得伪成功。

## 理由与替代方案
联邦把共享密钥分发转为可审计的信任注册，减少长期凭据泄露。静态 SA key 只适合无法联邦的例外；为每个云厂商写专用协议会重复实现 issuer/JWKS 校验；全面先上 SPIFFE mesh 则要求所有调用方改造。复用 OIDC 与 RFC 8693 是渐进路径。

## 后果
信任配置错误可能允许错误主体进入，subject 通配和 JWKS 缓存必须严格治理。外部 issuer 不可用或 JWKS 轮换会影响换发；跨租户映射和删除预检需要事务与审计。现有 `access_tokens.user_id` 语义限制非用户主体，不能只开放 grant 而绕过外键和主体约束。

## 验证证据
- 代码事实：`internal/app/workload/service.go`、`rfc8693_federation.go`、identitypools 路由与 workload 仓储。
- 复验：`go test ./internal/app/workload ./internal/app/auth -run 'Workload|Federation|TokenExchange|RFC8693|ClientCredentials' -count=1`。
- 外部验收：使用真实或完整 OIDC 夹具验证 issuer/aud/subject 拒绝、JWKS 轮换、过期/重放、scope 收敛和跨租户。
- `ADR-038` 所述 `client_credentials`/jwt-bearer 临时封堵仍是当前边界；不得将路由存在解释为所有 grant 可签发。

## 复审条件
支持新断言类型、SPIFFE SVID、跨区域 issuer、完整 impersonation/delegation 或启用非用户 Principal 时复审。信任白名单放宽和长效 secret 例外须安全批准。
