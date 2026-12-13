---
doc_id: GL-IAM-GOV-001
title: GuliangIAM 七阶段 SDLC 文档中心
version: 1.0.1
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream:
- GL-IAM-ARC-001
- GL-IAM-BIZ-001
- GL-IAM-DBD-001
- GL-IAM-ENG-003
- GL-IAM-OPS-001
- GL-IAM-REL-001
- GL-IAM-REQ-001
- GL-IAM-TST-001
related:
- AGENTS.md
- CHANGELOG.md
- contracts/schema
- contracts/registries
- openapi/openapi.yaml
classification: internal
---

# GuliangIAM 七阶段 SDLC 文档中心

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 建立全新七阶段文档导航、角色入口和事实源规则 | 待评审 |
| 1.0.1 | 2026-12-13 | 架构负责人 | 将全链路审查手册纳入开发配置阶段 | 待评审 |

## 七阶段导航

这套文档面向 GuliangIAM 的企业多租户身份平台，覆盖 IAM、协议接入、身份治理、AI Gateway 与 Commerce。正文依据当前代码、声明式契约、测试和部署资产重新编写；旧版全文保存在 `docs-archive/pre-sdlc-20261213/`，只作历史参考。

| 阶段 | 核心文档 | 回答的问题 |
|---|---|---|
| 1. 商业分析 | [商业章程](business/business-case.md)、[干系人与范围](business/stakeholders-scope.md) | 为什么建设、服务谁、范围到哪里、商业与合规假设是什么 |
| 2. 需求分析 | [需求总纲](requirements/README.md)、[功能需求](requirements/functional.md)、[非功能需求](requirements/non-functional.md)、[数据需求](requirements/data.md)、[验收条件](acceptance-criteria.md)、[RTM](traceability-matrix.md) | 必须具备什么行为、如何验收、需求与设计和 AC 如何关联 |
| 3. 架构设计 | [架构导航](architecture/README.md)、[系统总览](architecture/system-overview.md)、[运行时模块](architecture/runtime-and-modules.md)、[数据流与集成](architecture/data-flow-and-integration.md)、[安全架构](architecture/security-architecture.md)、[威胁模型](architecture/threat-model.md)、[数据库说明书](database/README.md)、[详细设计](design/README.md)、[ADR](adr/README.md) | 系统如何组织、关键流程为何这样设计、数据与安全不变量如何保证 |
| 4. 开发配置 | [文档治理](engineering/document-control.md)、[开发环境](engineering/development-environment.md)、[配置管理](engineering/configuration-management.md)、[编码与评审](engineering/coding-and-review.md)、[全链路审查手册](engineering/review-playbook.md)、[CI/CD 门禁](engineering/ci-cd-and-quality-gates.md)、[开发规范](GuliangIAM-开发规范.md) | 如何准备环境、生成契约、按层实现、评审并通过流水线 |
| 5. 测试质量 | [测试策略](testing/test-strategy.md)、[测试计划](testing/test-plan.md)、[用例矩阵](testing/test-case-matrix.md)、[测试报告](testing/test-report.md) | 测什么、在什么环境测、覆盖哪些正常/异常/边界、实际结果如何 |
| 6. 部署运维 | [运维导航](operations/README.md)、[部署](operations/deployment.md)、[备份与灾备](operations/backup-and-dr.md)、[监控告警](operations/monitoring-and-alerting.md)、[故障手册](operations/runbook.md)、[回滚](operations/rollback.md)、[应急预案](operations/incident-response.md) | 如何发布、迁移、观测、恢复、回滚和处理安全或运行事故 |
| 7. 发布收尾 | [发布计划](release/release-plan.md)、[发布记录](release/release-record.md)、[验收报告](release/acceptance-report.md)、[交付校验报告](release/delivery-validation-report.md)、[CHANGELOG](../CHANGELOG.md) | 发布什么、谁批准、验收结论是什么、还遗留哪些风险 |

## 角色导航

| 角色 | 建议阅读顺序 |
|---|---|
| 项目发起人、产品与商务 | 商业章程 → 干系人与范围 → 功能/非功能需求 → 验收报告 → 发布计划 |
| 架构师、后端与前端研发 | 系统总览 → 运行时模块 → 数据流 → 所属域详细设计 → 数据库说明书 → 开发规范 |
| 测试与安全 | 需求与 AC → 威胁模型 → 测试策略/计划 → 安全架构 → 应急预案 → 测试报告 |
| DBA 与 SRE | 数据库概念/逻辑/物理模型 → 数据字典 → 持久化可移植性 → 部署 → 备份恢复 → 回滚与应急 |
| 发布经理与审计员 | 发布计划 → 发布记录 → 验收报告 → RTM → 交付校验报告 → CHANGELOG 与 ADR |

## 事实源与生成内容

文档不维护第二份全量结构、路由、错误码、环境变量或 SLO 清单。下列事实源优先于正文摘要：

| 事实 | 权威来源 | 生成/校验入口 |
|---|---|---|
| 数据库结构 | `contracts/schema/*.yaml` | `python3 scripts/gen_schema.py --check`、`python3 scripts/gen_database_dictionary.py --check` |
| API 与路由 | 路由声明、`openapi/openapi.yaml` | `python3 scripts/gen_openapi.py --check` |
| 错误码、权限、环境变量、状态机、事件、SLO、开放项 | `contracts/registries/*.yaml` | `python3 scripts/gen_registry_md.py --check`、`python3 scripts/check-registry-sync.py --strict` |
| 需求、设计、AC、ADR、OPEN 关系 | 新需求表、设计锚点、AC 标题、ADR 文件和 OPEN 注册表 | `python3 scripts/gen_traceability.py --check` |
| 前端路由、菜单和页面 | 前端路由/菜单代码及页面注册表 | `python3 scripts/check-frontend-coverage.py`、`python3 scripts/gen_frontend_registry.py --check` |

`generated/database/` 是完整物理数据字典，`generated/` 中其他文件是注册表渲染层；两者都禁止手改。ADR 保留独立编号和决策状态，元数据中的 `draft` 只表示文档评审状态，不替代 ADR 的 Current/Target/Open 决策状态。

## 证据与当前边界

`[代码事实]` 和 `[契约事实]` 只说明实现或声明存在；`[实测证据]` 必须对应本次实际执行的命令与报告；`[目标设计]` 表示应然约束；`[外部输入]` 和 `[待确认]` 必须有责任角色与关闭条件。

PostgreSQL 是产品、安全和升级基线。MySQL 镜像能力受 `OPEN-API-105`、`OPEN-API-106` 等开放项约束；GaussDB/openGauss 与 KingbaseES 属于 PG 复用部分适配，真实应用兼容仍需精确版本实例验证。文档交付、自动化检查、真实环境验收和责任人签署是四种不同状态，不能相互替代。

## 文档维护

每份受控文档包含唯一 `doc_id`、SemVer、状态、责任角色、代码基线、上下游引用、关联工件和版本记录表。编写规则见[文档治理](engineering/document-control.md)，章节模板见[文档模板](engineering/document-templates.md)。

```bash
python3 scripts/check_sdlc_docs.py --root docs
python3 scripts/check-doc-links.py
python3 scripts/gen_traceability.py --check
```

文档集级变化写入根 `CHANGELOG.md`；单文档修改写入自身版本表。过程盘点和审计证据保存在 `.trae/documents/sdlc-evidence/`，不作为正式需求或验收事实源。
