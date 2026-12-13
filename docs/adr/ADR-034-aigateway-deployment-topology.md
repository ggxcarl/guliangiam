---
doc_id: GL-IAM-ADR-034
title: AI 网关部署拓扑与拆分触发条件
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/infra/aigateway/topology_stub.go, internal/app/aigateway/gateway_exec.go, internal/transport/http/api/v1/aigateway/routes.go, internal/bootstrap/wire_domains.go, docs/architecture/runtime-and-modules.md]
classification: internal
---

# ADR-034：AI 网关部署拓扑与拆分触发条件

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 标明 Stub 永不触发，独立数据面尚未实现 | 待评审 |

**决策状态：Current**——AI 数据面与主服务同进程，TopologyPolicy 接口和阈值声明存在；**Target**——真实指标探测、独立部署、流式计量和拆分演练。

## 背景
AI 网关的流式响应、长连接、上游重试和高吞吐可能与登录、令牌和管理 API 争夺 goroutine、连接池与网络。另一方面，项目尚无真实 QPS、并发或 SLO 数据，过早拆分只会增加部署、鉴权和计量复杂度。

## 决策
- 首版采用同进程 embedded 数据面，复用 IAM 控制面的 Provider、配额、审计和管理 API；AI 数据面使用独立 AI API Key 认证链，不套用 IAM 会话中间件。
- 预留 TopologyPolicy 和独立数据面扩展点。旧 ADR 的评估阈值为认证面 P99 > 500ms/SLO 跌破、非流式 QPS > 5000 或流式并发 > 500、客户要求 VPC 内数据面；这些是**复审触发线**，不是实测容量承诺。
- 任一信号出现时先采集真实指标和隔离压测，再决定是否拆分；StubPolicy 的 `Evaluate()` 固定不触发，不得用于自动扩缩容或证明阈值未达到。
- 独立化前需解决内部鉴权、租户/API key 解析、配额原子性、用量/Outbox、mTLS/introspection、数据驻留、迁移所有权和可观测性。
- 上游失败、流式中断和重复重试必须准确记录 usage 与错误，不能把代理请求成功等同于供应商计费成功。

## 理由与替代方案
同进程降低初期运维和分布式一致性成本，触发线防止无限期耦合。直接独立部署缺少需求证据并引入网络安全与重复计量；完全不设拆分信号会让认证面风险累积。独立进程不是“新目录”，而是完整的运行与契约工程。

## 后果
AI 流量故障仍可能影响主进程，需要限流、超时、并发舱壁和资源隔离。拆分后跨进程配额与用量将从本地事务变为分布式最终一致，必须重新设计。当前 K8s 清单也不代表已有独立 AI Deployment。

## 验证证据
- 代码事实：`internal/infra/aigateway/topology_stub.go` 明确 `Evaluate()` 永远 false；`gateway_exec.go`、AI 路由与 health worker。
- 复验：`go test ./internal/app/aigateway ./internal/transport/http/api/v1/aigateway -count=1`。
- 数据面验收：使用隔离上游验证 chat/embeddings/models、流式中断、超时/重试、配额、usage 和租户隔离；保存真实延迟/并发/资源数据。
- 拓扑出口：Prometheus 或等价探针真实计算三条触发信号，并完成独立数据面的鉴权、计量、回滚和驻留验证。

## 复审条件
达到任一触发线、出现 AI 影响认证面的事故、客户提出 VPC/托管控制面要求或需要独立发布时复审。不得仅凭 Stub 返回 false 认定无需拆分。
