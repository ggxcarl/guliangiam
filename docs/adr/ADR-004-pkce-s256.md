---
doc_id: GL-IAM-ADR-004
title: Authorization Code + PKCE S256
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/auth/authorize.go, internal/app/auth/token_exchange.go, internal/app/auth/device_flow.go, internal/app/auth/dpop.go, internal/transport/http/api/v1/wellknown/routes.go, internal/app/auth/protocol_conformance_test.go]
classification: internal
---

# ADR-004：Authorization Code + PKCE S256

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 按协议实现与未完成的官方套件边界重建 | 待评审 |

**决策状态：Current**——授权码、PKCE、redirect URI 与一次性消费在代码中存在；**Target**——OIDC/OAuth 官方套件和全部客户端互操作尚未核实。

## 背景
授权码可能经浏览器历史、Referer 或恶意应用泄露。仅靠 client secret 无法保护公共客户端，隐式流程还会把令牌暴露在 URL 和前端历史中。redirect URI 通配和授权码重放会进一步扩大风险。

## 决策
- 浏览器和移动端使用 Authorization Code + PKCE，S256 为强制/首选挑战方式；禁止 implicit 响应类型。
- redirect URI 按应用登记值精确匹配，不使用前缀或任意通配；校验 client、response_type、scope、state、nonce 与应用组织。
- 授权码绑定 client、redirect URI、PKCE challenge、用户、组织、scope、nonce 和过期时间；兑换时原子消费，重放按授权码/刷新策略处置。
- 标准 OAuth 错误经协议错误响应写出，不套用管理面错误契约；设备码、client credentials、JWT bearer 等授权类型分别校验，不借授权码流程放行。

## 理由与替代方案
PKCE 将授权码兑换绑定到持有随机 verifier 的客户端，精确 redirect URI 阻止码被送往攻击者。隐式 flow 和纯 state 不能替代该绑定；允许 plain 或通配会削弱安全基线。机密客户端仍需客户端认证，PKCE 不是其唯一身份凭据。

## 后果
公共客户端必须安全保存 verifier 并正确处理 callback；旧客户端接入需要明确兼容策略。一次性消费和撤销要求数据库条件更新与事务，不能只靠缓存。协议实现存在不等于通过所有 OIDC 认证套件。

## 验证证据
- 代码事实：`internal/app/auth/authorize.go`、令牌兑换与刷新实现；`protocol_conformance_test.go`、`oidc_claims_conformance_test.go`、`token_endpoint_contract_test.go`。
- 复验：`go test ./internal/app/auth -run 'PKCE|Authorize|Token|OIDC|Conformance|Redirect' -count=1`。
- 路由与 Discovery 对照：`go test ./internal/bootstrap -run 'Route|Discovery|OpenAPI'`，并执行 `bash scripts/check-openapi-contract.sh`。
- 外部出口：保存官方 OIDC/OAuth 套件版本、客户端配置和结果；本 ADR 不宣称这些结果已取得。

## 复审条件
引入新的响应模式、原生应用跳转、跨设备 flow 或官方套件发现的不兼容时复审。放宽 redirect 匹配、允许 implicit/plain 或改变错误语义属于高风险变更，须单独安全评审。
