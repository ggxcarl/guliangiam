---
doc_id: GL-IAM-ADR-020
title: SLO、错误预算与低基数观测
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/registries/slo.yaml, cmd/slo-budget/main.go, docs/architecture/observability.md, docs/operations/monitoring-and-alerting.md, .github/workflows/ci.yml]
classification: internal
---

# ADR-020：SLO、错误预算与低基数观测

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 以 SLO 注册表为唯一数值源并区分工具与连续测量 | 待评审 |

**决策状态：Current**——SLI/SLO 注册表、预算计算和告警/门禁入口存在；**Target**——真实 Prometheus 数据、分面看板和 L1/L2 连续测量；没有可证实的生产 SLA 或容量结论。

## 背景
单一“系统可用”数字会掩盖登录、令牌、管理 API、AI 数据面和支付回调的不同故障。错误预算需要与发布决策和告警关联，但不能用预算未耗尽掩盖严重安全事件，也不能在没有生产指标时编造达成率。

## 决策
- SLI/SLO 的分面、窗口、目标和排除规则以 `contracts/registries/slo.yaml` 为唯一事实源，ADR 不复制易漂移数值。
- `cmd/slo-budget` 从 Prometheus 和注册表计算预算；多窗口燃尽告警、发布门禁与看板按同一口径实现。
- 指标标签保持低基数，禁止把 user ID、session ID、request ID、token 或完整路径参数作为标签；trace 对错误和敏感操作优先采样。
- 安全事件走独立应急、证据保全和披露流程，不计入“用错误预算抵消”的可用性判断。
- 性能测试必须记录环境、数据规模、并发、持续时间和统计方法；历史单次 benchmark 不构成容量承诺。

## 理由与替代方案
分面 SLO 能区分认证面劣化与后台任务延迟，错误预算把可靠性转化为发布节奏。只看 CPU/存活探针无法反映业务成功率；手写多个目标表会产生口径漂移；高基数标签会显著增加 Prometheus 成本并可能泄露敏感标识。

## 后果
需要持续采集一致的请求、错误、延迟和任务指标，且 Prometheus 查询口径变更要重算历史。没有生产流量时只能验证算法和测试数据，不能声明 SLO 达成。发布门禁应防止在预算耗尽时继续高风险变更，同时保留紧急安全修复通道。

## 验证证据
- 代码事实：`contracts/registries/slo.yaml`、`cmd/slo-budget/main.go`、观测与告警配置。
- 单元复验：`go test ./cmd/slo-budget ./internal/platform/middleware`。
- 契约复验：`python3 scripts/gen_registry_md.py --check && python3 scripts/check-registry-sync.py --strict`。
- 实机出口：在目标 Prometheus 上核对查询、指标缺失、零流量窗口、燃尽率和告警；保存看板链接、时间范围和结果，不以 CI 静态检查替代。

## 复审条件
调整 SLO 目标/分面、引入新的信号源、改变采样策略或将预算用于正式发布审批时复审。任何数值变化须先改注册表并附真实数据依据，禁止只在文档中修改承诺。
