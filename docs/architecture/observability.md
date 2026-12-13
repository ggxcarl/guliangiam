---
doc_id: GL-IAM-ARC-007
title: 指标、日志、追踪、审计与告警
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
- docs/architecture/system-overview.md
- .trae/documents/sdlc-evidence/backend.md
- internal/bootstrap/telemetry.go
- internal/bootstrap/chi.go
- internal/platform/middleware/access_log.go
- internal/platform/middleware/prometheus.go
- internal/platform/logging/sanitizer.go
- contracts/registries/slo.yaml
- contracts/registries/env.yaml
- deploy/alertmanager-rules.yml
- docs/adr/ADR-020-slo-error-budget.md
- docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md
classification: internal
---

# 可观测性：指标、日志、追踪与告警

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人、SRE 负责人 | 按真实装配区分已存在遥测、目标管道和未验证告警 | 待评审 |

## 运行时观测面

`[代码事实]` `/healthz`、`/livez` 提供精确公开的存活检查；`/readyz`、`/metrics` 与 pprof 位于独立 ops 组，由 `MetricsTokenMiddleware` 校验 `METRICS_SCRAPE_TOKEN`，不走租户会话 PEP。`/readyz` 检查当前数据库驱动活性，并可投影生产软件 KEK 逃生姿态；它不是覆盖 Redis、全部外部 provider、支付渠道和区域依赖的完整业务就绪裁决。五个 system 运行时管理端点已移入会话与 `system:read` 授权链，不应再与 ops token 组混写。

```mermaid
flowchart LR
  APP[HTTP/Worker/DB/Redis] --> M[Prometheus 注册表]
  APP --> L[slog + 脱敏 + 访问日志]
  APP --> T[OpenTelemetry TracerProvider]
  APP --> A[records 审计与哈希链]
  M --> P[受 token 保护的 /metrics]
  P --> PM[Prometheus/Alertmanager 目标]
  L --> LG[日志采集与留存目标]
  T --> X[OTLP Exporter 目标：当前未见显式接线]
  A --> AV[审计查询/导出/ChainWorker/Syslog 目标]
  PM --> SLO[SLO 与错误预算]
  PM --> AL[分级告警与升级]
```

## 指标与 SLI/SLO

`[代码事实]` 指标由 `internal/platform/middleware/prometheus.go` 注册，覆盖 HTTP 请求量、耗时、在途请求、登录结果，以及 DB、Casbin、JWT、Argon2、JWKS、provider 解析等专项指标。HTTP 标签使用 `surface=management/authentication/protocol` 闭集和路由模板；指标不得携带组织 ID、用户 ID、provider ID、客户端 ID、令牌或原始 URL，以免高基数与敏感信息泄露。Worker 还应暴露领取、成功、重试、死信、租约丢失、处理耗时和审计链 pending/验证失败等运行信号，具体名称以代码注册表为准，不在本文复制第二份清单。

`[契约事实]` `contracts/registries/slo.yaml` 是 28 天滚动窗口 SLI/SLO、错误预算动作和告警响应级别的唯一事实源，`slo-budget` 从 Prometheus 查询计算。管理面、认证面、认证业务成功率和协议面分别定义分子、分母及 4xx/429 排除口径；不能把所有 4xx 或所有登录失败都算作服务故障。错误预算剩余 50%/25%/0 对应预警、收紧非修复发布和仅应急修复等动作。`[目标设计]` 分面看板、连续 L1/L2 测量与多窗口燃烧率告警需在真实 Prometheus 数据上验收；注册表存在不等于看板已部署或阈值已持续达标。

建议按以下顺序排查：先看 per-surface 请求率、5xx 与 P95/P99，再看 DB 连接/慢查询、租户事务失败、Redis 错误、Casbin/ReBAC 拒绝与超时，最后看 Outbox 积压/重试/死信、支付状态未知、AI 上游错误和审计链失败。`/metrics` 不可抓取本身应作为告警，否则“没有错误曲线”可能只是监控失联。

## 日志与请求关联

`[代码事实]` 应用使用结构化 slog 和脱敏 Handler；访问日志包含 `request_id`、`trace_id`、Chi 路由模板、状态、耗时、字节数和 surface，5xx 记 Error，其余通常记 Info；健康、就绪和 metrics 等高频探针不写访问日志。响应包装器需保留 Flush/Hijack/Unwrap 能力，否则 SSE、流式 AI 或 WebSocket 会被日志中间件破坏。

日志必须避免密码、token、Cookie、Authorization、客户端 secret、支付完整卡号、AI 上游 key、个人敏感正文和完整请求体。供应商错误、DNS 解析错误和数据库驱动错误也可能带连接串或 URL，需经同一脱敏边界。`[目标设计]` 日志采集应在可信运维域设置最小读取权限、保留期、防篡改与查询审计；request ID 可跨 HTTP、worker 和外部投递关联，但不能单独充当跨租户追踪凭证。

## 追踪与前端遥测

`[代码事实]` `internal/bootstrap/telemetry.go` 创建 TracerProvider 并设置 `service.name=guliangiam`，但没有配置 OTLP exporter 或 sampler；文件注释明确生产应配置 OTLP，开发使用 no-op。因此“已初始化 OTel SDK”不能写成“trace 已发送到 Jaeger/Tempo”或“错误 100% 保留”。W3C Trace Context 中间件与 propagation 的实际覆盖应以代码和导出 span 验证。

`[目标设计]` 生产需要显式配置 OTLP endpoint、认证、TLS、部署环境、服务版本、基础采样和错误感知/尾部采样；跨 DB、Redis、Casbin、Outbox 与外部 HTTP 的 span 应携带低基数属性，不记录敏感 payload。前端存在 Sentry、Web Vitals 和错误边界，但 DSN、采样、发布版本、Source Map 上传与数据驻留需由部署配置确认；浏览器错误不能包含会话令牌或个人数据。

## 审计不是普通应用日志

审计 `records` 是安全证据，不是可随意采样的 debug 日志。`[代码事实]` 业务审计与业务写入在同一数据库事务中，包含 surface/request_id/trace_id；哈希链 worker 定期锚定与验证。审计查询、导出和特权旁路均应留痕，`audit-verify`/`audit-export` 是独立受控命令。`[目标设计]` WORM 或异地只写归档、签名导出、保留期和时钟同步需由运维环境提供；日志平台中的副本不能自动替代数据库哈希链或 WORM 证据。

## 告警与升级

`[契约事实]` SLO 注册表定义严重、高、中、信息四级响应与升级：严重级 5 分钟认领，未认领依次升级备 on-call、值班经理/架构组，安全事件同步安全组；高级 30 分钟响应，超时升级。触发示例包括 SLO 快速燃烧、503 率超阈值、token reuse、审计链中断、P99 恶化、登录错误率、授权执行失败与暴力破解。具体阈值、表达式和持续时间以注册表及 `deploy/alertmanager-rules.yml` 为准；规则文件存在不代表每条均已在 Alertmanager 加载并完成通知演练。

| 类别 | 必须可观测的信号 | 首要处置方向 |
|---|---|---|
| 入口/认证 | 5xx、延迟、登录服务端错误、锁定、token reuse、CSRF/租户拒绝突增 | 区分攻击、用户凭错、IdP 故障与内部故障；必要时限流/封禁而不绕过审计 |
| 数据/授权 | DB 连接池/慢查询、RLS 零行异常、Casbin/ReBAC 错误、scope 拒绝、审计回滚 | 授权故障保持 fail-close；禁止通过临时放开公网白名单或 RLS 恢复可用性 |
| 异步 | Outbox 最老未处理年龄、积压、重试/死信、租约丢失、handler 错误 | 先暂停重复副作用或隔离毒消息，再按 event ID 对账与重放 |
| 支付/AI | 未知支付状态、回调验签失败、退款冲突、上游 4xx/5xx、流式中断、配额与用量异常 | 支付以渠道查询/对账收敛；AI 区分配额拒绝、上游故障和计量丢失 |
| 安全/密钥 | KMS 失败、软件 KEK 逃生、密钥轮换超时、审计断链、备份失败 | 保护证据与密钥材料；按安全事件升级，不在日志打印秘密 |

`[待确认]` 本轮未连接生产 Prometheus、日志、OTLP、Sentry 或 Alertmanager。SRE 与安全负责人应在目标环境验证：指标可抓取且 token 正确、告警可送达并升级、仪表盘按版本对比、trace 能导出且采样符合预期、日志脱敏样本通过、审计链告警能触发。关闭证据是一次包含故障注入的端到端告警与响应演练，而非配置文件静态存在。
