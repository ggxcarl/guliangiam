---
doc_id: GL-IAM-ARC-001
title: 架构导航与事实源
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-GOV-001
downstream:
- GL-IAM-ARC-002
- GL-IAM-ARC-003
- GL-IAM-ARC-004
- GL-IAM-ARC-005
- GL-IAM-ARC-006
- GL-IAM-ARC-007
- GL-IAM-ARC-008
- GL-IAM-ARC-009
- GL-IAM-DBD-001
related:
- docs/engineering/document-control.md
- docs/engineering/document-templates.md
- .trae/documents/sdlc-evidence/backend.md
- .trae/documents/sdlc-evidence/database.md
- .trae/documents/sdlc-evidence/frontend-delivery-history.md
- AGENTS.md
- contracts/schema
- contracts/registries/open-items.yaml
- docs/adr/README.md
- docs/acceptance-criteria.md
classification: internal
---

# 架构导航与事实源

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 建立 ARC-001 至 ARC-009 的新架构导航、证据口径与决策索引 | 待评审 |

## 七阶段中的位置与角色导航

七阶段文档集依次为：商业分析；需求与验收；架构、数据库与详细设计；开发配置；测试质量；部署运维；发布与验收。架构位于需求之后、详细设计与开发之前，负责把系统边界、组件职责、关键链路、安全不变量、运行与恢复约束变成可追溯的决策；它不替代字段级 Schema、端点契约、测试报告或生产操作手册。

| 角色 | 优先阅读 | 需要作出或复核的决定 |
|---|---|---|
| 产品与业务负责人 | [系统上下文](system-overview.md)、[数据流](data-flow-and-integration.md) | 产品边界、外部依赖、租户与区域承诺；不把菜单存在视为商业验收 |
| 架构与研发负责人 | 全部九份，重点为[运行时模块](runtime-and-modules.md)、[技术决策](technology-decisions.md) | 模块化单体边界、事务与一致性、同步/异步拆分、演进触发条件 |
| 安全与合规负责人 | [安全架构](security-architecture.md)、[威胁模型](threat-model.md) | 信任边界、失败关闭、敏感操作、密钥主权、残余风险与复评条件 |
| SRE 与 DBA | [可观测性](observability.md)、[韧性与多区域](resilience-and-multi-region.md) | 探针、告警、容量、备份恢复、故障注入和区域隔离；数值以 DR/SLO 注册表为准 |
| 测试与验收负责人 | 数据流、安全架构、威胁模型及 AC/OPEN 映射 | 正常、异常、并发、故障与外部依赖证据分层；未执行项不得记为通过 |

## 文档地图

| ID | 文档 | 回答的问题 |
|---|---|---|
| ARC-002 | [系统上下文与总览](system-overview.md) | 系统为谁提供什么，部署边界和技术基线是什么 |
| ARC-003 | [运行时与模块](runtime-and-modules.md) | 有哪些进程、域、后台 worker 和启动约束 |
| ARC-004 | [数据流与外部集成](data-flow-and-integration.md) | 读写如何穿过中间件、事务、仓储与 Outbox，外部系统如何交互 |
| ARC-005 | [安全架构](security-architecture.md) | 身份、租户、授权、密钥、审计和信任边界如何组合 |
| ARC-006 | [威胁模型](threat-model.md) | 资产、DFD、STRIDE、现有 AC/OPEN 与残余风险如何对应 |
| ARC-007 | [可观测性](observability.md) | 指标、日志、追踪、审计事件和告警的真实装配边界 |
| ARC-008 | [韧性、灾备与多区域](resilience-and-multi-region.md) | 故障如何暴露与降级，恢复目标和多区域哪些仍是目标态 |
| ARC-009 | [技术决策与 ADR 索引](technology-decisions.md) | 为什么采用当前技术，何时重评，40 份 ADR 在哪里 |

## 证据等级与基线

本套文档使用 `[代码事实]`、`[契约事实]`、`[实测证据]`、`[目标设计]`、`[外部输入]`、`[待确认]` 六类标签。代码事实只表示当前工作树存在实现；契约事实只表示 YAML、路由或注册表声明；历史实测证据必须保留其日期、隔离环境和“本轮未复跑”的限制；目标设计不得写成已交付能力。

三份优先证据为[后端静态核查](../../.trae/documents/sdlc-evidence/backend.md)、[数据库与方言核查](../../.trae/documents/sdlc-evidence/database.md)、[前端与交付史核查](../../.trae/documents/sdlc-evidence/frontend-delivery-history.md)。其共同基线为 `b90e114e4913ee56614696aa20f229e0beaaf761`，核查时工作树存在未提交改动，因此该基线不是“纯净 HEAD 全量验证”的证明。本轮仅编写文档，没有重新运行 Go、前端、数据库、浏览器、备份恢复或部署测试。

## 事实源与维护边界

| 事实类型 | 权威来源 | 架构文档的写法 |
|---|---|---|
| 表、列、索引、RLS、迁移 | `contracts/schema/*.yaml` 与 ADR-022 | 只引用域字典和生成迁移，不复制全量字段或表数 |
| 路由、权限、错误、环境变量、SLO、DR、开放项 | `contracts/registries/*.yaml`、路由声明、`openapi/openapi.yaml` | 引用稳定 ID 与关闭条件，不另建数值清单 |
| 运行期行为 | 当前源码及可复现测试 | 标明进程、符号和未验证边界 |
| 架构决策 | `docs/adr/ADR-*.md` | ARC-009 只做索引、理由摘要与状态提示 |
| 验收状态 | `docs/acceptance-criteria.md`、测试报告 | 区分 AC 设计存在、历史通过与本次未执行 |

旧 `docs/architecture/` 仅用于查找线索；本套文档按当前证据重写，不继承其中未经复核的评分、数量、完成态或多区域承诺。修改架构事实时，应先改对应权威源或 ADR，再更新本文引用；若改变信任边界、数据流或故障语义，必须同步复评 ARC-006。
