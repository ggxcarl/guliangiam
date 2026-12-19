---
doc_id: GL-IAM-ARC-003
title: 进程、模块与后台 Worker 运行时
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
- main.go
- internal/bootstrap/run.go
- internal/bootstrap/runtime.go
- internal/bootstrap/wire_outbox.go
- cmd/outbox-worker/main.go
- cmd/migrate/main.go
- cmd/reencrypt-worker/main.go
- internal/app/iga/worker.go
- docs/adr/ADR-001-modular-monolith.md
- docs/adr/ADR-039-iam-bounded-contexts-control-plane.md
classification: internal
---

# 进程、模块与后台 Worker 运行时

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 区分主进程、独立命令、后台任务及未验证的生命周期边界 | 待评审 |

## 进程模型与启动顺序

`[代码事实]` 根 `main.go` 只调用 `bootstrap.RunServer()`。主进程组合 HTTP router、DB/UoW、服务、仓储和 worker；默认 HTTP 地址为 `:8000`。启动先解析配置、KMS/软件 KEK 策略、字段加密能力和环境变量，再按显式开关执行迁移或播种，随后校验数据库角色、迁移账本连续性、核心种子与管理员凭据，最后开始监听。生产禁止软件 KEK 未显式逃生的配置，也禁止以开发哨兵完成迁移播种。

```mermaid
flowchart LR
  M[main / RunServer] --> C[配置与密钥能力裁决]
  C --> D{显式 -migrate / -seed?}
  D -->|是| MG[迁移与可选种子]
  D -->|否| I[schema/账本/种子/管理员完整性校验]
  MG --> I
  I --> R[组合 UoW/服务/路由/Worker]
  R --> H[HTTP Server :8000]
  R --> W[进程内后台 goroutine]
  R --> U[可选 UDP RADIUS :1812]
```

`[代码事实]` HTTP server 设置读头 5 秒、读 30 秒、写 30 秒、空闲 90 秒和 1 MiB 请求头上限；生产或显式配置证书时最低 TLS 1.3。收到 SIGINT/SIGTERM 或监听错误后，`runServer` 返回并通过 `runtime.Close()` 取消 worker 上下文。当前返回路径未见显式 `http.Server.Shutdown`，因此**不得宣称 HTTP 优雅排空**；长连接、SSE、在途支付/AI 请求在退出时的实际行为需要故障注入验证。`[待确认]` 由 SRE 与架构负责人在目标编排器验证终止宽限期、连接排空和退出码，关闭条件是有在途请求与流式连接的滚动更新证据。

## 模块与所有权

| 模块群 | 主要职责 | 运行时依赖与边界 |
|---|---|---|
| IAM 核心 | 用户、组织、组、角色、应用、Provider、会话、令牌、MFA、WebAuthn | 经核心 UoW 与 PostgreSQL/MySQL；Casbin、ReBAC、Redis、KMS 为外部/共享组件 |
| 协议与联邦 | OAuth2/OIDC、SAML、CAS、SCIM、LDAP、RADIUS、Kerberos、Workload federation | 协议错误契约不同于管理 API；外部 IdP/KDC/LDAP 的真实互操作需独立验收 |
| 身份治理 | IGA、JML、访问申请、JIT、PAM、Campaign、SoD、DSAR | 到期回收由后台 worker 执行；外部连接器供给闭环未全部验证 |
| AI 上下文 | Provider、模型、别名、路由、API Key、配额、价格、用量、健康、Agent/MCP | 使用独立 AI UoW 扩展；数据面可同步代理上游，不等于独立 AI 服务进程 |
| Commerce 上下文 | 商品、订单、订阅、支付、退款、对账、交易、计量 | 使用 Commerce UoW 扩展；支付渠道回调与主动查询/对账是不同入口 |
| 平台横切 | 租户上下文、错误映射、审计/Outbox、加密、限流、scope、遥测 | 不承载业务用例；平台维护 SQL 的豁免不能扩散到 App/Transport |

## 主进程 worker 与独立命令

`[代码事实]` 多数后台任务是主进程内 goroutine，而非统一调度平台：

| 任务 | 已观察到的职责与节奏 | 关键边界 |
|---|---|---|
| Outbox 分发 | 约 5 秒轮询、退避、租约；覆盖 webhook、推送 MFA、SSF、Provider 一致性、AI 计量/配额/健康、收件箱和部分领域事件 | 至少一次；多实例依赖数据库领取与 fencing。独立 `cmd/outbox-worker` 的注册表只装配部分 handler，不是主进程等价副本 |
| 审计链 | PostgreSQL 下每 5 分钟锚定、15 分钟验证 | 不替代业务事务内审计写入；失败按链告警 |
| 过期清理 | 会话、WebAuthn challenge、幂等记录、remember-me、trusted-device 分批删除 | 间隔与批量由配置和代码决定；不是所有生命周期表都有清理器 |
| AI 健康探测 | 随 runtime 启动 Provider 健康检查 | 探测结果不等于真实推理成功或上游计费准确 |
| Commerce | 计量聚合 5 分钟；支付查询 60 秒/批 50；对账 5 分钟/批 10；Provider 一致性 24 小时 | 支付查询、对账和 Provider 一致性仅在 PostgreSQL 分支启动，MySQL 显式告警跳过 |
| IGA | 生命周期过期回收约每分钟、每批 100，使用行锁 | 回收 JIT/PAM 产物；外部系统副作用仍需幂等与对账 |
| LDAP/通知等 | LDAP 同步调度、通知 worker 等 | 调度存在不代表所有外部厂商或同步规模已验证 |

独立命令的职责必须与主进程区分：`cmd/migrate` 提供 `up`、`rollback`、`status` 和密钥/凭据/租户等维护子命令；`cmd/reencrypt-worker` 执行显式 KEK/字段重加密并支持 checkpoint，不会由主服务隐式启动；`cmd/scim-reconcile` 对下游做期望态对账；`cmd/audit-verify`、`audit-export`、`audit-rechain` 分别用于验证、导出和受控修复；`cmd/slo-budget` 查询 Prometheus 计算错误预算。生产应为这些命令分配独立身份、审计和执行窗口，尤其回滚、重链和重加密不能作为普通应用线程触发。

## 特殊协议运行边界

`[代码事实]` `RADIUS_ENABLED=true` 时主进程可启动 UDP server，默认 `:1812`，并要求 `RADIUS_SECRET`；但该自启动分支注入的认证回调恒返回 `false`，仅计费 handler 接入真实服务。因此“打开环境变量即获得完整 RADIUS 认证”不成立，管理面启动路径或其他装配也不能在未核查时外推到该分支。

`[代码事实]` Kerberos 有 negotiate/login 路由；成功加载 keytab 时执行 AP-REQ 解密验证，未 ready 时保留的默认 `validateSPNEGOToken` 仅按 `@` 拆分字符串。故未配置有效 keytab/KDC 时不能宣称完成密码学 Kerberos 验证。`[待确认]` 由协议负责人在真实 KDC 或完整测试夹具下验证拒绝路径、票据重放和跨租户映射；在此之前部署应对外关闭相应入口或明确标注不可用。

## 故障与一致性职责

请求事务、后台任务和外部副作用必须分别审查：HTTP 成功只代表该用例事务提交；Outbox 成功领取不代表外部方已处理；worker 失去租约后旧持有者不得继续确认状态，但 fencing 不能消除已经发生的外部重复副作用。MySQL 的 Outbox 故障注入、双实例投递，以及支付/对账 worker 缺口由 OPEN-API-105/106 跟踪。进程退出、数据库断连、Redis 故障和 worker 重复执行的预期行为见 ARC-004 与 ARC-008。
