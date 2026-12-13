---
doc_id: GL-IAM-ADR-019
title: 分布式限流与保守降级
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/middleware/ratelimit.go, internal/platform/middleware/ratelimit_redis.go, internal/bootstrap/wire_cache.go, contracts/registries/env.yaml, docs/operations/monitoring-and-alerting.md]
classification: internal
---

# ADR-019：分布式限流与保守降级

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确 Redis Lua、本地回退和未验证的多实例容量 | 待评审 |

**决策状态：Current**——Redis/Lua 限流器、请求错误拒绝和装配级本地回退存在；**Target**——多实例一致性、断连演练、阈值校准和告警。

## 背景
登录、验证码、令牌、密码重置和管理 API 需要按全局、租户、用户、IP 与端点限流。多副本进程内计数无法形成统一预算；Redis 故障时完全放行会放大暴力破解和凭据填充，直接全部拒绝又可能造成认证面整体不可用。

## 决策
- 多实例生产使用 Redis + Lua 原子完成令牌扣减与 TTL 续期，维度和阈值以配置/注册表为准。
- 超限返回 429 与 `Retry-After`，并记录不含秘密和敏感原文的结构化事件；限流键必须设置过期。
- 请求路径 Redis 出错按当前实现 fail-close；启动不可达或未配置时允许明确标记的本地回退，并按装配策略收紧阈值。
- 本地回退只代表单实例近似预算，不得在多副本部署中宣称全局限流；恢复后不得通过重置共享预算掩盖故障。
- 防枚举的等时响应、CAPTCHA 和锁定策略与限流叠加，不相互替代。

## 理由与替代方案
Lua 保证取令牌和过期操作的原子性，Redis 提供跨实例共享视图。纯本地计数器在副本数增加时放大总预算；同步调用外部限流服务增加新的可用性依赖；数据库逐次计数会给认证关键路径带来写压力。保守本地降级是可解释的最后防线。

## 后果
Redis 延迟或故障会影响被保护请求，需要超时、连接池和告警。IP 维度受代理与可信转发配置影响，不能盲信 `X-Forwarded-For`。阈值过低会误伤共享 NAT/企业出口，过高则失去防护，必须用真实流量校准。

## 验证证据
- 代码事实：`ratelimit_redis.go`、`ratelimit.go`、`wire_cache.go` 与环境变量注册表。
- 复验：`go test ./internal/platform/middleware ./internal/bootstrap -run 'RateLimit|Redis|RetryAfter|Fallback' -count=1`。
- 隔离演练：启动两个后端副本共享 Redis，验证总预算、429/Retry-After、Redis 中断、重启和键 TTL；核对可信代理 IP。
- 本轮未执行上述演练，不能宣称生产阈值或多实例效果已验证。

## 复审条件
更换算法/存储、调整故障姿态、引入按租户公平调度或服务网格全局限流时复审。任何为压测而关闭限流的配置只能用于明确隔离的测试环境，不能成为生产默认值。
