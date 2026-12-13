---
doc_id: GL-IAM-ADR-014
title: 令牌绑定（DPoP 与 mTLS）
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/auth/dpop.go, internal/platform/dpop, internal/platform/mtls, internal/app/auth/client_auth.go, contracts/registries/open-items.yaml, .trae/documents/sdlc-evidence/backend.md]
classification: internal
---

# ADR-014：令牌绑定（DPoP 与 mTLS）

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 区分绑定实现、跨实例重放和 MySQL 专项验证 | 待评审 |

**决策状态：Current**——DPoP proof/nonce/jti/ath 与 mTLS 客户端证书绑定代码存在；**Target**——跨实例重放、证书轮换和真实客户端互操作；**Open**——MySQL/DPoP 等专项属于 `OPEN-API-105` 未完成范围。

## 背景
Bearer token 一旦被窃取即可被任意持有方重放。DPoP 将令牌与客户端密钥绑定，mTLS 将令牌与证书绑定；资源服务器必须验证证明和绑定值，而不能只验证签名、过期时间和 audience。

## 决策
- 浏览器/移动或适用公共客户端采用 DPoP（RFC 9449 方向），校验 proof 签名、算法白名单、`htm`、`htu`、`iat`、`jti`、nonce 和 access token hash。
- mTLS 客户端认证与证书 SAN/指纹绑定按 OAuth mTLS 语义处理；令牌记录 `cnf.jkt` 或 `cnf.x5t#S256`，内省/资源访问按对应方式校验。
- nonce/jti 重放缓存需有 TTL、容量和跨实例共享语义；Redis 不可用时的失败策略不得静默关闭重放防护。
- refresh token 不得跨绑定类型或不同客户端密钥复用；绑定失败、证书不匹配、proof 过期均拒绝并记录可审计原因，但不泄露 token。
- 客户端认证、token exchange 和资源服务器是不同验证点，须分别覆盖。

## 理由与替代方案
发送方约束显著降低 token 重放价值，且 DPoP 不要求所有客户端部署证书，mTLS 适合机器到机器。仅缩短 token TTL 不能阻止有效期内重放；把绑定信息只放在文档或 discovery 中而不在资源端验证，等于没有绑定。

## 后果
客户端需要生成和保护密钥、处理 nonce 与证书轮换；时钟偏差和缓存故障会影响可用性。多实例重放防护依赖共享存储，MySQL 与 Redis 组合需要独立证据。代理终止 TLS 时必须谨慎传递经过验证的客户端证书链。

## 验证证据
- 代码事实：`internal/app/auth/dpop.go`、`internal/platform/dpop`、`internal/platform/mtls`、`dpop_conformance_test.go`。
- 复验：`go test ./internal/app/auth ./internal/platform/dpop ./internal/platform/mtls -run 'DPoP|MTLS|Certificate|Replay|Nonce' -count=1`。
- 协议回归：`go test ./internal/app/auth -run 'TokenExchange|Introspect|ClientAuth'`。
- 真实客户端/代理与跨实例重放尚未由本轮验证；`OPEN-API-105` 的 DPoP/region/crypto MySQL HTTP 专项不能关闭。

## 复审条件
支持新的 proof 算法、改变 nonce 失败姿态、引入证书轮换/代理模式或将绑定扩展到所有协议入口时复审。不得为通过外部客户端测试而关闭签名、htu/ath 或重放校验。
