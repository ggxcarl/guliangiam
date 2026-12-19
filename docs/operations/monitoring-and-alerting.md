---
doc_id: GL-IAM-OPS-004
title: 指标、日志、告警与 SLO
version: 1.0.0
status: draft
owner: SRE负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-OPS-001
downstream:
- GL-IAM-REL-001
related:
- docs/operations/README.md
- docs/operations/runbook.md
- docs/operations/incident-response.md
- contracts/registries/slo.yaml
- deploy/alertmanager-rules.yml
- internal/platform/middleware/prometheus.go
- internal/infra/postgres/shared/query_monitor.go
- internal/platform/outbox/providers/audit/metrics.go
- internal/platform/logging/logging.go
- internal/platform/middleware/access_log.go
- cmd/slo-budget/main.go
- docs/adr/ADR-020-slo-error-budget.md
- docs/architecture/observability.md
classification: internal
---

# 指标、日志、告警与 SLO

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | SRE负责人 | 建立监控接入、健康探针、日志检索、告警响应、SLO 预算和证据保留流程 | 待评审 |

## 1. 目标与责任

监控用于回答四个问题：服务是否存活、是否就绪、用户请求是否成功、数据与异步链路是否继续推进。值班工程师负责认领和初查，SRE 负责集群/指标管道，DBA 负责数据库与 WAL，域负责人负责认证、支付、AI、审计和 Outbox 的业务语义。

真实生产指标、Prometheus 保留、告警送达率、仪表盘和 SLO 达成情况均未由本稿验证。[外部输入] 包括 Prometheus/Alertmanager 地址、Grafana、日志平台、追踪后端、值班表、升级路线和通知渠道。

## 2. 健康探针与访问边界

| 端点 | 鉴权 | 实际语义 | 建议用途 |
|---|---|---|---|
| `/livez` | 公开 | 进程存活；固定成功响应 | liveness，不代表数据库或加密能力可用 |
| `/healthz` | 公开 | 存活并披露/检查部分加密能力；`CRYPTO_PROFILE=gm` 且必需能力缺失时可 503 | 需要能力位判断的健康检查；不能当作完整业务就绪 |
| `/readyz` | 配置 Token 时需 `X-Metrics-Token` 或 Bearer Token；生产必填，非生产未设时可能无鉴权 | 对当前 DB 连接池执行 ping；失败返回 503；可能包含软件 KEK 逃生姿态 | readiness；生产 Token 必须由 Secret 注入 |
| `/metrics` | 同上；非生产未设 Token 时可能无鉴权并告警 | Prometheus 指标 | 仅允许监控网络抓取，禁止经公网暴露 |
| `/debug/pprof/*` | 同上 | 性能分析 | 受控诊断；按需开放，不在公网 Ingress 暴露 |

[代码事实] 见 [`chi.go`](../../internal/bootstrap/chi.go) 与 [`env.yaml`](../../contracts/registries/env.yaml)。

**接入前置条件**：集群/网络允许抓取器访问应用端口；`METRICS_SCRAPE_TOKEN` 已由 Secret 同步；探针不会把 Token 写入日志；Ingress/NetworkPolicy 阻止公网访问 `/metrics`、`/readyz` 和 `/debug/pprof`。

**验证步骤**：分别请求无 Token 和正确 Token 的 `/readyz`、`/metrics`，再检查一次失败路径（可在隔离环境停止测试数据库）。

**预期结果**：无 Token 被拒绝；正确 Token 返回指标/就绪状态；数据库不可用时 readiness 失败而 liveness 的语义不被误改；访问日志不记录 Token、query 或请求体。

**失败处理**：

- 401/403：核对 Secret、请求头和滚动后的 Pod 版本；不要关闭鉴权。
- 200 但抓取器无数据：检查 Service 端口、NetworkPolicy、ServiceMonitor/Pod 注解和抓取目标状态。
- `/readyz` 503：按数据库故障处理，先区分连接、凭据、角色、网络和连接池耗尽。
- `/healthz` 503 且提示国密能力缺失：核对 `CRYPTO_PROFILE`、SM2/SM3/SM4 能力材料；不得通过切回默认档位掩盖未经批准的合规要求。

## 3. 指标体系

### 3.1 应用指标

已在代码中确认的核心指标包括：

| 指标 | 用途 | 注意事项 |
|---|---|---|
| `guliangiam_http_requests_total` | 按 `method`、路由模板、`status`、`surface` 统计请求 | SLO 使用 `surface` 与 `status`；原始路径可能退化为高基数标签，需遵循路由模板口径 |
| `guliangiam_http_request_duration_seconds` | 请求延迟分布 | 用直方图分位数，不用平均值替代 P99 |
| `guliangiam_http_requests_in_flight` | 当前并发和饱和趋势 | 按实例观察，避免只看求和掩盖单 Pod 热点 |
| `guliangiam_auth_login_total` / `..._errors_total` | 登录尝试和错误类型 | 用户凭错与服务端故障必须按 SLI 定义区分 |
| `guliangiam_db_query_duration_seconds` | 数据库查询耗时 | 不能替代 DB 主机级 CPU、IO、锁、复制和连接指标 |
| `guliangiam_audit_chain_pending_entries` | 审计链待处理条目 | 持续增长提示构建/锚定链路异常 |
| `guliangiam_audit_chain_build_duration_seconds` | 审计链任务耗时 | 结合失败日志和链验证，不单独证明完整性 |
| `guliangiam_audit_denial_dropped_total` | 审计拒绝事件丢弃 | 增长属于安全与审计风险，不得静默忽略 |

其他支付、AI、Outbox、缓存、限流和外部供应商指标以代码实际注册和抓取结果为准；不要假设旧文档中的每个指标名在当前版本都存在。上线前用 `/metrics` 的实际输出建立“指标名—标签—用途—负责人”映射。

### 3.2 必须补充的外部指标

**前置条件**：平台、数据库和 Kubernetes 指标由对应基础设施 exporter/云监控提供，采集器具备最小只读权限，且已约定环境和实例标签。

应用指标不能覆盖基础设施。至少接入：

- PostgreSQL：连接数、池等待、事务/长查询、锁等待、 deadlock、CPU/内存/磁盘/IO、WAL 生成与归档、复制延迟和同步状态、备份成功/失败与容量；
- Redis：可达性、内存、淘汰、连接、延迟、主从/哨兵状态和错误率；
- Kubernetes：Pod Ready/重启、CPU/内存、HPA、PDB 中断、调度失败、Endpoint 变化、事件和卷容量；
- 外部依赖：身份 Provider、LDAP/SCIM、KMS、支付渠道、AI 上游、短信/邮件/Webhook 的延迟、错误、限流和配额；
- 备份：最近成功代次、校验结果、上传/复制状态、可恢复性演练年龄和 WAL 连续覆盖。

接入后的**预期结果**：每个生产实例有 `service`、`env`、`version`、`instance/pod` 等一致维度；告警能定位环境、版本和故障面，敏感值和完整 URL 不进入标签。

**失败处理**：指标缺失时先修复采集和标签；不得用日志条数或单一健康检查代替 SLO。基础设施指标暂时无法接入时，保留人工数据库/集群巡检并将监控覆盖缺口登记为发布风险。

## 4. 日志、追踪与审计证据

### 4.1 日志行为

[代码事实] 应用使用结构化 JSON 日志，包含 `service.name`、`service.version`、`env`、调用方以及 `request_id`、`trace_id`、`span_id` 等关联字段；单条记录有大小上限。访问日志记录方法、路由模板、surface、状态、耗时、字节数，不记录 query 和请求体。

正常 INFO 访问日志按 trace ID 哈希固定采样；慢请求、WARN/ERROR、安全事件和探活失败应保留，成功探活不写访问日志。采样意味着“没有某条 INFO”不等于请求未发生；HTTP 指标和审计记录用于计数与合规核对。

### 4.2 查询步骤

**前置条件**：已知环境、时间窗和至少一个 request/trace/用户/租户关联标识；查询者具备日志和审计数据权限；不导出不必要的个人信息。

**操作**：

1. 从告警或 HTTP 指标确定故障面、实例和时间窗。
2. 用 `trace_id` 或 `request_id` 检索同一请求的日志；没有 ID 时按路由模板、状态码、Pod 和短时间窗收敛。
3. 对照应用错误、数据库错误、审计记录和外部渠道回执；保留原始日志的只读链接或加密导出。
4. 需要跨租户调查时，使用受控审计/维护通道并记录查询理由，不直接遍历生产租户数据。

**预期结果**：能串联入口、应用错误、数据库/外部依赖和审计事件；日志中的路由、状态和版本与指标一致。

**失败处理**：

- 日志采集中断：检查采集器、节点磁盘和容器日志轮转；同时保留 Pod 日志与重启前现场，不能等平台恢复后假定历史完整。
- 时间不一致：核对 NTP/UTC 和日志管道时区；修正前在事件时间线中注明时钟偏差。
- 敏感信息疑似入日志：立即限制日志访问、保留证据并按密钥/个人信息事件处理；不要在工单复制敏感片段。

## 5. 仪表盘建议

按从全局到依赖的顺序组织，而不是只展示 CPU：

1. **业务总览**：各 surface 请求量、5xx、429、延迟、登录成功/服务端错误、活跃租户影响范围。
2. **发布对比**：按 `version` 对比错误率、延迟、重启和数据库耗时；标注迁移、配置和开关变更时间。
3. **数据库**：连接池、等待查询、锁、磁盘、WAL 归档、复制和备份年龄。
4. **认证与协议**：登录错误类型、MFA/WebAuthn、token 刷新、IdP 延迟、SAML replay/nonce 拒绝。
5. **审计与 Outbox**：同事务写入失败、待处理最老年龄、重试/死信、链 pending、锚定/验证失败。
6. **商业与 AI**：支付回调验签/金额错误、查询/对账停滞、退款失败、AI 上游错误/限流、流式中断、配额与计量延迟。
7. **备份与灾备**：最近成功备份、校验、异地副本、WAL 缺口和最近真实恢复演练。

仪表盘阈值应标记“登记目标”“历史参考”或“实测基线”，不得把未经当前环境验证的容量数值写成 SLA。

## 6. 告警接入与处置

### 6.1 接入步骤

**前置条件**：Prometheus Operator/抓取配置或等价代理可用；Alertmanager 路由、 inhibition、静默权限和值班表由 [外部输入] 提供。

**操作**：

1. 通过受控部署流程配置抓取 Token 和抓取任务，先在非生产验证。
2. 将 [`deploy/alertmanager-rules.yml`](../../deploy/alertmanager-rules.yml) 作为现有规则示例审查后加载；该文件不会因存在于仓库而自动生效。
3. 按当前代码指标、流量特征和 SLO 注册表校对表达式。尤其 `ThroughputBelowThreshold` 对低流量/空环境可能产生误报，不能不加区分地用于所有客户环境。
4. 配置严重/高/中/信息级路由、升级、静默和维护窗口；进行一次测试通知和一次测试页面。
5. 记录规则版本、部署位置、接收人和最近送达验证。

**预期结果**：目标为 `up`，规则无语法/查询错误，测试告警送达正确值班渠道，维护静默有到期时间和审批。

**失败处理**：规则表达式引用不存在指标时先修正映射，不能长期保持“规则加载但永远无数据”；通知失败时启用备用联系方式并修复 Alertmanager/外部集成。

### 6.2 告警分级和响应

响应 SLA、渠道和升级路线的权威定义在 [`slo.yaml`](../../contracts/registries/slo.yaml) 的 `alert_levels`。值班必须按该表和客户值班协议执行，不在本文另造承诺。

通用初查要求：

| 告警类别 | 首要动作 | 禁止动作 |
|---|---|---|
| 5xx / SLO 快速燃烧 | 固定时间窗和 top 路由/版本，暂停发布，检查 DB/依赖；达到条件回滚 | 只重启所有 Pod；盲目重试非幂等写 |
| Pod not ready / 重启 | 查看事件、退出原因、探针、启动日志和资源 | 放大探针阈值掩盖数据库不可用 |
| 认证/授权拒绝异常 | 区分用户凭错、攻击、配置错误和授权基础设施故障；检查跨租户拒绝 | 全局关闭 CSRF、Casbin、Scope 或租户校验 |
| DB 延迟/连接耗尽 | 检查慢查询、锁、连接池、复制和磁盘；保护主库 | 直接杀全部连接、删 WAL 或无审批清理数据 |
| WAL 归档失败 | 检查归档出口和 `pg_stat_archiver`，监控 `pg_wal` 容量 | 删除 `pg_wal`、重置归档或宣称仍可 PITR |
| 审计链/Outbox 停滞 | 检查最老待办、失败原因、死信和 worker 版本；保留证据 | 手工把状态改成成功、删除死信或重放全部副作用 |
| 支付/AI 异常 | 暂停可疑渠道/上游，核对回执、金额、幂等和供应商状态 | 对全部订单重复扣款、退款或重放计量 |
| 备份失败/损坏 | 确认最后可信恢复点，立即修复并补做真实恢复验证 | 把最近一次“脚本启动”视为成功，或覆盖旧备份 |

安全类告警（跨租户、token reuse、认证绕过、密钥泄露、审计删除）直接同步安全负责人并按 [OPS-007](incident-response.md) 升级，不等普通工单 SLA。

**预期结果**：每条告警均被认领、分级、定位到受影响面，并得到修复、回退、隔离或明确的观察结论；通知和升级链路有送达证据。

**失败处理**：告警持续恶化、超出值班处置能力或触及安全/数据/资金红线时，按 `slo.yaml` 升级备 on-call、值班经理、架构和安全负责人；通知系统本身失效时使用备用电话/IM 渠道并记录盲区。

### 6.3 单条告警处理记录

每条有效告警至少记录：认领时间、当前影响、查询/日志链接、假设、执行动作、结果、升级对象、恢复时间和后续问题。误报需记录规则缺陷和修改审批，不能只静默。

## 7. SLO 与错误预算

### 7.1 口径

SLI、排除项、28 天窗口、各 surface 的目标、错误预算分钟数、预算动作和告警等级以 [`slo.yaml`](../../contracts/registries/slo.yaml) 为准；人类可读视图为 [`docs/generated/slo-registry.md`](../../docs/generated/slo-registry.md)。本文不维护第二份数值表。

注意：

- 管理面、认证面、协议面和认证业务成功率不是同一指标；用户凭错、4xx、429 和未进入业务路由的限流/ WAF 拒绝按注册表处理。
- `status<500` 不代表业务成功；登录业务 SLI 需剔除用户凭错，保留依赖故障、5xx、超时和解密失败。
- 错误预算用于发布风险决策，不是事后修饰可用性的工具。

### 7.2 查询预算

**前置条件**：能访问 Prometheus HTTP API；注册表与当前制品一致；查询时间范围内有完整指标。

**操作**：

```bash
go run ./cmd/slo-budget \
  -registry contracts/registries/slo.yaml \
  -prometheus '[外部输入：Prometheus Base URL]'
```

需要调整阻断阈值时显式评估 `-min-remaining`，不能为让发布通过而任意降低。该命令未提供认证参数；若 Prometheus 需要鉴权，应通过受控查询网关或由平台补充受保护的查询方式，禁止把 Token 写入命令行历史。

**预期结果**：输出各 surface 的目标、剩余预算和 `OK/BLOCK`；退出码 0 表示未低于指定阈值。

**失败处理**：

- 查询失败或注册表读取失败：不得解释为预算充足；发布经理应暂停依赖预算结论的决策并修复查询。
- 无流量或指标缺失：标记为数据不足，而不是 100% 成功；检查抓取和 surface 分类。
- 剩余预算触发收紧/冻结：按注册表 `budget_actions` 执行；豁免必须有对应批准和台账。

### 7.3 发布前检查

**前置条件**：本次发布的 surface、变更版本、观察窗口和发布决策人已明确，预算查询数据完整。

1. 查询当前错误预算和正在燃烧的告警。
2. 对比本次变更 surface；预算不足时只允许注册表允许的修复/安全/合规变更。
3. 发布中按同一 SLI 观察，不以 CPU 正常代替用户成功率。
4. 发布后记录预算消耗和 top 坏事件；若发生回滚，保留回滚前后指标。

**预期结果**：发布决策与当前预算等级一致，观察期间能按同一 SLI 对比版本和回滚前后变化。

**失败处理**：预算数据不足、查询失败或燃烧异常时暂停发布决策并升级 SRE/发布经理；不得将无流量或查询错误解释为预算充足。

## 8. 告警规则与真实环境校准

现有 [`deploy/alertmanager-rules.yml`](../../deploy/alertmanager-rules.yml) 包含性能、可用性和 SLO 燃烧规则，但其中部分阈值来自历史非功能要求，且规则可能依赖 `kube_pod_*` 等 kube-state-metrics；本稿不证明其在目标集群已加载、表达式有数据或阈值适合实际流量。

接入时必须逐项验证：

- 指标存在且标签一致；
- 低流量、批处理、AI 流式长请求和支付异步回调不会造成错误分类；
- P99 聚合保留正确的实例/路由维度，避免不恰当的 `sum(rate())` 或分位数聚合；
- `for`、持续时间和重复通知不会遗漏短时大面积故障；
- 严重告警能电话/页面到主备 on-call；
- 维护静默有审批、固定期限和自动到期；
- 备份、WAL、Outbox、审计、支付、AI 和证书到期有独立规则，不只依赖 HTTP 5xx。

**预期结果**：每条启用规则都有负责人、测试证据、运行手册和升级路径。

**失败处理**：无法验证的规则标为“未启用/待校准”，不得在发布验收单上写成“监控全覆盖”。

## 9. 监控验收记录

```text
环境 / 版本：
Prometheus / Alertmanager / 日志平台：[外部输入]
抓取目标与指标连续性：
Token/网络暴露检查：
日志关联 ID 与采样验证：
规则版本、测试告警和值班送达：
SLO 查询时间窗、数据完整性和预算结果：
缺失指标/未校准规则及负责人：
```

本轮未连接任何生产监控系统，也未执行 `slo-budget`；上述结果均待目标环境验证。
