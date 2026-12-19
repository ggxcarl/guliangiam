---
doc_id: GL-IAM-ADR-010
title: Redis 仅作可重建缓存
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/bootstrap/wire_cache.go, internal/infra/cache/session_cache.go, internal/platform/middleware/ratelimit.go, contracts/registries/env.yaml, docs/architecture/data-flow-and-integration.md]
classification: internal
---

# ADR-010：Redis 仅作可重建缓存

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确可选 Redis、派生数据和跨实例语义缺口 | 待评审 |

**决策状态：Current**——Redis 适配器、会话缓存和可选装配存在；**Target**——宕机、多实例共享、TTL 与容量演练；不得把 Redis 当作身份事实源。

## 背景
会话活性、权限策略、限流、验证码和短期挑战需要低延迟共享状态，但 Redis 故障或丢键不应直接造成身份数据丢失。不同数据对一致性的要求不同：缓存可回源，限流宁可收紧，会话吊销则必须最终传播且不能绕过数据库权威校验。

## 决策
- PostgreSQL 是身份、授权、会话与令牌事实源；Redis 只保存可重建缓存、短期状态、共享限流和派生会话视图。
- 缓存键包含可信组织/租户维度并设置 TTL；禁止跨租户复用不隔离的键，查询结果不得因命中缓存跳过用户禁用或会话撤销检查。
- Redis 未配置时允许单实例/进程内回退，并明确提示跨实例语义缺失；启动 ping 失败时按装配策略采用保守限流，不静默宣称分布式能力。
- 缓存故障不得绕过认证、授权或 CSRF；高风险操作回源数据库或拒绝。
- CAPTCHA、SAML replay、AI 额度和会话吊销等共享语义在 Redis 缺失时需逐项评估，不能统一写成“无影响”。

## 理由与替代方案
把 Redis 限制为派生状态，使持久化、备份和审计仍以 PG 为中心，同时保留低延迟和跨实例协调。让 Redis 存唯一会话/令牌会导致重启或驱逐造成大面积登出与不可恢复状态；完全不用 Redis 则无法支撑多实例限流和共享重放防护。

## 后果
回源增加 PG 压力，TTL 与失效广播会影响撤销传播窗口；本地回退在多副本下不是全局限流。Redis 键设计、内存淘汰和时钟必须监控，敏感值不得未经保护写入或进入日志。

## 验证证据
- 代码事实：`internal/bootstrap/wire_cache.go`、`internal/infra/cache/session_cache.go`、限流与挑战存储实现。
- 复验：`go test ./internal/infra/cache ./internal/platform/middleware ./internal/bootstrap -run 'Redis|Cache|RateLimit|Session' -count=1`。
- 故障演练：在隔离环境分别验证 Redis 未配置、启动不可达、运行中断连和恢复；核对登录、撤销、限流与 AI 额度，而非只测 ping。
- 历史双实例撤销证据只覆盖已测路径，不能外推到 MySQL 双实例或所有特殊登录入口。

## 复审条件
若 Redis 开始承载不可重建事实、引入持久化/多区域复制，或多实例部署要求所有共享状态强一致时复审。改变失败开放/关闭默认值须安全批准并同步环境变量契约。
