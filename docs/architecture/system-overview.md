---
doc_id: GL-IAM-ARC-002
title: 系统上下文、总体架构与技术基线
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ARC-001
- GL-IAM-REQ-001
- GL-IAM-REQ-002
- GL-IAM-REQ-003
- GL-IAM-REQ-004
downstream:
- GL-IAM-DES-001
related:
- docs/architecture/README.md
- .trae/documents/sdlc-evidence/backend.md
- .trae/documents/sdlc-evidence/frontend-delivery-history.md
- AGENTS.md
- internal/bootstrap/run.go
- internal/bootstrap/chi.go
- web/package.json
- go.mod
- docs/adr/ADR-001-modular-monolith.md
- docs/adr/ADR-039-iam-bounded-contexts-control-plane.md
classification: internal
---

# 系统上下文、总体架构与技术基线

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 按当前源码重建上下文、模块化单体与部署边界 | 待评审 |

## 系统上下文与边界

GuliangIAM 的可证实定位是“多租户 IAM 控制面、协议网关与管理控制台”，并包含 AI 网关、Commerce 计费和身份治理扩展。`[代码事实]` 后端存在身份、组织、应用、会话、令牌、策略、审计、IGA、ReBAC、Workload、AI 与支付等域；前端存在按 dashboard、identity、access-control、infra、security、AI、commerce、support、system 聚合的路由。`[契约事实]` 产品需求与上述边界一致，但不证明每个页面、外部渠道或高级能力均达到生产验收。

```mermaid
flowchart LR
  U[管理员/最终用户] --> B[React 控制台与登录页]
  C[OAuth/OIDC/SAML/CAS/SCIM/LDAP 客户端] --> H[HTTP 协议与管理面]
  W[工作负载/服务账号] --> H
  B --> H
  H --> A[IAM 用例与协议服务]
  H --> G[AI Gateway 数据面]
  H --> P[Commerce/支付用例]
  A --> DB[(PostgreSQL 主基线)]
  G --> DB
  P --> DB
  A -.可重建状态/共享短状态.-> R[(Redis)]
  G --> LLM[外部模型上游]
  P --> PAY[支付渠道]
  A --> IDP[外部 IdP/LDAP/短信/邮件等]
  A --> KMS[KMS/Vault 或部署期密钥源]
  A --> OBS[Prometheus/日志/OTLP 目标管道]
```

边界内的核心是身份与租户策略、协议执行、会话令牌、授权、审计和管理 API；AI 与 Commerce 是受 ADR-039 约束的有界上下文，不是已拆分的独立服务。外部 IdP、模型、支付、KMS、邮件短信和可观测平台均属于信任边界外依赖。浏览器只持有会话或短期凭据，不能把前端菜单、按钮隐藏或租户字段当作安全边界。

## 架构原则与逻辑结构

`[代码事实]` 后端为 Go 模块化单体，依赖方向为 `domain → app → infra → transport`，`platform` 提供配置、错误、租户、加密、中间件、Outbox 和 scopeauthorizer 等横切能力，`internal/bootstrap` 是组合根。Domain 定义实体、仓储端口和 UnitOfWork；App 负责用例、事务、审计与 Outbox；Infra 实现 PostgreSQL、MySQL、Casbin、协议和外部适配器；Transport 使用 Chi 暴露路由与 DTO。业务 SQL 仅允许位于 Infra 及少量获豁免的平台维护作业。

```mermaid
flowchart TB
  T[Transport: Chi handlers/DTO/协议响应] --> APP[App: 用例/事务编排/审计与事件]
  APP --> DOM[Domain: 实体/状态/端口/UoW]
  INFRA[Infra: PG/MySQL/Casbin/外部适配器] -.实现端口.-> DOM
  BOOT[Bootstrap: wire_* 组合根与生命周期] --> T
  BOOT --> APP
  BOOT --> INFRA
  PLAT[Platform: tenant/errors/crypto/outbox/middleware] --- T
  PLAT --- APP
  PLAT --- INFRA
```

`[契约事实]` IAM 核心 UoW 不允许反向依赖 AI/Commerce，后两者使用各自扩展 UoW；`check-module-boundaries.sh --strict` 与分层门禁固化方向。模块边界正确不等于可以立即物理拆库：跨域外键、支付与计量异步化、网络端口契约、独立 worker 和迁移所有权仍是拆分前置条件。`[目标设计]` 只有在这些事实收敛、独立 SLO 与回滚演练具备后，才评估把高负载数据面或 AI 网关拆为独立进程；当前没有已验证的独立 AI 拓扑。

## 运行时部署形态

`[代码事实]` 默认主进程监听 `:8000`，可由 `HTTP_ADDR`/`HTTP_PORT` 覆盖；前端 `dist` 可由 Go embed 打入单镜像。浏览器开发服务器当前端口为 `7101` 并代理到后端。镜像使用非 root 用户和 tini，Compose 提供 PostgreSQL、Redis 与 app；仓库中的 K8s 清单包含双副本 Deployment、探针、PDB、HPA 等对象，但不等于已部署到生产集群。

`[代码事实]` 服务启动前检查密钥环境、字段加密能力、数据库角色和 schema/账本完整性。`-migrate`、`-seed` 与 `AUTO_MIGRATE`/`AUTO_SEED` 只控制显式迁移播种，默认关闭；已初始化库的裸启动仍执行完整性校验。Redis 不是所有路径的启动硬依赖，但缺少共享 Redis 会削弱多副本限流、验证码、DPoP nonce、SAML replay、会话撤销广播和 AI 额度等语义，具体降级因组件而异。

`[目标设计]` 生产推荐由可信入口终止 TLS 并统一配置转发头，至少运行多个应用副本、托管 PostgreSQL 与 Redis、独立迁移 Job、密钥管理、网络策略、指标日志追踪管道和备份演练。Ingress、Secret、数据库集群、网络策略与区域流量切换并未由仓库内一份清单完整交付，不能将示例 Compose 或 K8s 文件当作生产就绪证明。

## 技术选型与理由

| 层 | 当前选择 | 主要理由与代价 |
|---|---|---|
| 后端 | Go、Chi、`net/http`、pgx/database-sql | 原生中间件兼容、端口与分层清晰；不使用 ORM，SQL 与方言维护成本由项目承担 |
| 前端 | React、TypeScript、Vite、Ant Design、TanStack Query、Zustand | 复杂管理表格/表单生态完整；服务端状态与客户端 UI 状态分离。精确版本以 `web/package.json` 和锁文件为准 |
| 主数据库 | PostgreSQL | 事务、RLS、SKIP LOCKED、JSONB、约束和迁移链构成安全与一致性基线 |
| 镜像方言 | MySQL 8.4 路径 | 独立 SQL 与显式租户谓词；能力、worker 和验证矩阵不等价，见 OPEN-API-105/106 |
| 短状态 | Redis 协议实现 | 可重建缓存、限流、nonce/replay、额度与撤销广播；不是身份事实源 |
| 异步 | 同事务 Outbox + 轮询 worker | 避免双写数据库与消息系统；当前不是 Kafka 事件平台，投递为 at-least-once |
| 授权 | Casbin + ScopeAuthorizer + PostgreSQL RLS，ReBAC 叠加 | 端点策略、跨租户 scope 与数据库隔离分层；ReBAC 为自研关系求值，不是完整 OpenFGA/Zanzibar |
| 契约与结构 | 声明式 Schema、路由/注册表生成 OpenAPI 与类型 | 单一事实源、零差异门禁；生成通过不等于真实数据库或外部系统验收 |

`[实测证据]` 数据库证据文档记录了 165 张声明表及生成器、FK、生命周期检查的本地结果；这些是声明对象计数，不是生产库目录或容量实测。`[待确认]` 真实版本性能、容量、可用性、外部厂商互操作和生产部署均需在目标环境复验，责任人为架构负责人、SRE 与测试负责人；关闭条件是隔离环境 L2/L3 测量及部署证据，而不是依据历史文档推断。
