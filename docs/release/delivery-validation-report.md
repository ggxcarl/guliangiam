---
doc_id: GL-IAM-REL-004
title: 交付物完整性与最终校验报告
version: 1.0.0
status: draft
owner: 发布负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-REL-003
downstream: []
related:
- AGENTS.md
- docs/engineering/ci-cd-and-quality-gates.md
- docs/testing/test-report.md
- docs/release/release-record.md
- docs/release/acceptance-report.md
- scripts/check_sdlc_docs.py
- scripts/check-generated-zero-diff.sh
- scripts/check-registry-sync.py
- scripts/check-openapi-contract.sh
- scripts/check-frontend-coverage.py
- contracts/registries/open-items.yaml
- CHANGELOG.md
classification: internal
---

# 交付物完整性与最终校验报告

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 发布经理、研发负责人 | 建立代码、制品、契约、测试、文档和遗留风险的最终交付核对表 | 待评审 |

## 1. 报告状态

**当前结论：FAIL（完整总门禁存在 7 个既有错误语义阻断）且 NOT_VALIDATED（真实数据库、浏览器、恢复、性能、生产与签署未完成）。文档与生成工具交付本身通过完整性、链接、RTM、零差异和 80% 变更覆盖率检查。**

主要测试执行时 HEAD 为 `cd44fc2`，收尾时已前进到 `5561ea5`；文档编写基线为 `b90e114`。工作树持续含其他会话的 Go/前端修改，未提交、未回滚、未使用隔离暂存目录；因此 Go/Vitest 结果只代表对应时刻的混合工作树。`docs/generated/open-item-registry.md` 存在其他会话的暂存内容与本任务再生成的工作树差异，本任务未操作共享索引。原始证据见 `docs/testing/test-report.md` 与 `.trae/documents/sdlc-evidence/command-results.md`。

## 2. 交付清单

| 类别 | 应交付内容 | 权威位置/版本 | 实际状态 | 证据 |
|---|---|---|---|---|
| 源码 | 候选 commit、变更说明、依赖锁 | 仓库与 `go.sum`、`web/pnpm-lock.yaml` | 待核对 | 待填写 |
| 后端制品 | 服务二进制/归档、`cmd/migrate` 及发布配置 | GoReleaser/CI artifact | 待核对 | 待填写 |
| 前端制品 | `web/dist`、入口 index、source map 策略（如适用） | CI `frontend-dist` / release artifact | 待核对 | 待填写 |
| 容器镜像 | production/debug、多架构、digest、SBOM/provenance | GHCR 或目标镜像仓库 | 待核对 | 待填写 |
| 数据库 | Schema 声明、V* 迁移、回滚、embed 副本、种子镜像 | `contracts/schema/`、`db/`、`internal/bootstrap/` | 静态检查通过；真实迁移未执行 | `check-migrations.sh` 0；隔离库 replay/回滚/NOT_RUN |
| API 与权限 | OpenAPI、路由、权限点、错误码、事件和 env 注册表投影 | `openapi/`、`contracts/registries/` | 已生成并校验 | OpenAPI 生成/契约、registry strict、零差异均 0 |
| 测试 | 自动化结果、覆盖率、用例矩阵、失败/跳过和未验证边界 | TST-001～004、命令台账 | 已记录；总门禁阻断 | `docs/testing/test-report.md`、92.6% Python 变更行覆盖 |
| 运维 | 部署、迁移、备份恢复、回滚、监控、应急和值班信息 | `docs/operations/` | 文档已交付；演练未执行 | 部署/回滚/应急已编写，PITR/回滚实测 NOT_RUN |
| 发布与验收 | 发布记录、审批、上线结果、REQ/AC 验收和签署 | REL-001～003 | 待核对 | 待填写 |
| 文档 | 七阶段 55 份受控文档（V5.1 起含审查手册）、开发规范、ADR 40 篇、需求 280 条、AC 230 条、RTM、CHANGELOG | `docs/`、`CHANGELOG.md` | 已生成并校验 | SDLC/链接/锚点/RTM 通过；ADR 为重新核定草稿，仍需责任评审 |
| 数据库设计 | 概念/逻辑/物理模型、持久化规范、13 域完整字典 | `docs/database/`、`docs/generated/database/` | 已生成并校验 | 165 表；`gen_database_dictionary.py --check` 0 |
| 旧文档归档 | 旧 `docs/` 127 文件、根文件快照、HEAD 与 SHA256 清单 | `docs-archive/pre-sdlc-20261213/` | 完整只读归档 | 134 个文件 SHA256 校验通过（清单自身除外） |
| GaussDB 审查 | 应用层适配链路、15 模块审查、冻结范围与解除条件 | `.trae/documents/sdlc-evidence/gaussdb-review.md`、`OPEN-API-112` | 已登记 open | 结论为 PG 复用部分适配、真实兼容未核实；本批未改 Go 适配代码 |
| 安全证据 | 漏洞扫描、SBOM、秘密检查、高危例外和客户通知（如适用） | CI、安全系统、风险批准 | 待核对 | 待填写 |

## 3. 最终校验结果表

以下命令按候选变更和发布范围选择。完整命令的参数、DSN 和隔离要求见 ENG-003、ENG-006 与 TST-002；本表不授权对共享库执行重置或全量测试。

| 校验项 | 命令 / workflow | 适用范围 | 结果 | 退出码/run | 证据与备注 |
|---|---|---|---|---|---|
| SDLC 文档身份与章节 | `python3 scripts/check_sdlc_docs.py --root docs` | 文档 | PASS | 0；当前 55 份（V5.1 复核） | 元数据、版本、章节、上下游有效 |
| 文档链接与锚点 | `check-doc-links.py`、`check-doc-anchors.py`、`check-doc-facts.sh`、`check-doc-redlines.py` | 文档 | PASS | 0 | 415 链接、260 章节引用、V5.0 |
| 追溯生成/检查 | `gen_traceability.py --check`、`check-ac-traceability.py`、`check-doc-ac-anchors.py` | REQ/AC/RTM | PASS（规格映射） | 0 | 280/280 REQ 有 AC；不代表已执行验收 |
| 数据库字典与零差异 | `gen_database_dictionary.py --check`、`check-generated-zero-diff.sh` | 数据库/契约 | PASS | 0 | 13 域、165 表；全部生成器零差异 |
| Python 单元测试与覆盖率 | 5 个测试文件；coverage.py 变更行统计 | 新增/修改脚本 | PASS | 0；92.6%（609/658） | 所有统计文件 ≥80%；不是全仓覆盖率 |
| Go build / test | `go build ./...`、`go test ./... -count=1` | 后端 | PASS（当前工作树） | 0 / 0 | 无真实 DB DSN；含并行修改 |
| Go vet | `go vet ./...` | 后端 | NOT_RUN（未完成） | 无退出码 | 等待共享构建锁约 16 分钟后终止，需空闲环境重跑 |
| Go 总覆盖率/race | CI 同口径 `go test -cover -race ... ./internal/...` | 后端 | NOT_RUN | 未执行 | 本轮未测量总覆盖率，也未宣称 38% 门槛通过 |
| 分层与模块边界 | `check-layers.sh`、`check-module-boundaries.sh --strict` | 后端 | PASS | 0 / 0 | 分层全部通过，模块基线违规为 0 |
| 错误、命名、数据流 | `python3 scripts/check-errors.py`、`bash scripts/check-naming.sh`、`bash scripts/check-data-flow.sh` | 后端 | 待执行 | 待填写 | 待填写 |
| Schema 生成与 parity | `python3 scripts/gen_schema.py --dialect postgresql --check`、`python3 scripts/check-schema-parity.py` | 数据库 | 待执行 | 待填写 | 其他方言按范围追加 |
| 迁移与回滚 | `bash scripts/check-migrations.sh`；隔离库 replay/rollback/startup 脚本 | 数据库/运维 | 待执行 | 待填写 | 记录隔离库、版本和 checksum |
| SQL 可移植/列漂移/RLS | `check-sql-portability.sh`、`check-sql-columns.py`、`check-rls*.py` 及目标库测试 | 数据库/安全 | 待执行 | 待填写 | PG/MySQL 分别记录 |
| OpenAPI 与 API 契约 | `gen_openapi.py --check`、`check-openapi-contract.sh` | API | PASS | 0 / 0 | 777 operations，0 dangling；`check-api-params` 的总门禁前段亦通过 |
| 注册表与生成物零差异 | `check-registry-sync.py --strict`、`check-generated-zero-diff.sh` | 全仓契约 | PASS | 0 / 0 | 所有生成器零差异 |
| 前端质量 | typecheck、lint、format:check、`test --run`、build | 前端 | PASS（当前工作树） | 均为 0 | 272 文件/2842 用例；15 lint 警告；构建成功 |
| Go 构建与全量测试 | `go build ./...`、`go test ./... -count=1 -timeout=900s` | 后端 | PASS（当前工作树） | 0 / 0 | 日志无 FAIL；无真实 DB DSN；含并行修改 |
| 总门禁 | `RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh` | 全仓 | FAIL | 1 | `check-error-semantics` 7 个既有站点 400/422 不一致；未改业务断言或上调基线 |
| 前端接线与 i18n | `check-frontend-coverage.py`、`check-ui-wiring.py`、`check-i18n-keys.py`、`check-form-detail-patterns.py --strict` | 前端 | PASS | 均为 0 | 路由/菜单、i18n 键、323 页面接线和严格表单检查通过 |
| 浏览器 E2E | `ENABLE_E2E=true` 的 Playwright 项目及关键旅程 | 前端/API | 待执行或 NOT_RUN | 待填写 | 未满足环境时不得计通过 |
| 安全扫描 | gosec、govulncheck、pnpm audit、Trivy、dependency review 及秘密检查（按实际 workflow） | 供应链 | 待执行 | 待填写 | 记录严重度、忽略项和例外 |
| 镜像与容器健康 | Docker build、SBOM、Compose config、DB+Redis+App `/healthz` | 制品 | 待执行 | 待填写 | 健康检查不替代业务冒烟 |
| 性能与 SLO | vegeta 回归、目标环境压测；配置 Prometheus 时 `slo_gate` | 非功能 | 待执行或 NOT_RUN | 待填写 | 记录环境、数据量和分位口径 |
| 备份恢复与回滚演练 | 备份校验、恢复/PITR、应用和配置回滚 | 运维/灾备 | 待执行或 NOT_RUN | 待填写 | 实测 RTO/RPO 和数据一致性 |
| 发布后冒烟与观察 | 固定 digest、登录/权限/租户/审计/Outbox、错误率和告警 | 生产/预发布 | 待执行或 NOT_RUN | 待填写 | 记录观察窗口，不夸大覆盖 |

## 4. 版本与生成物一致性

| 核对项 | 实际值 | 是否一致 | 证据 |
|---|---|---|---|
| release commit 与测试 commit | 待填写 | 待核对 | 待填写 |
| 镜像 revision 与候选 commit | 待填写 | 待核对 | OCI label / 镜像清单 |
| 镜像 digest 与部署 digest | 待填写 | 待核对 | 部署记录 |
| 前端 artifact 与候选提交 | 待填写 | 待核对 | CI run / 校验和 |
| Schema 声明、迁移和运行目录 | 待填写 | 待核对 | parity 与 catalog 证据 |
| OpenAPI、路由和前端类型 | 待填写 | 待核对 | 生成器和契约测试 |
| env.yaml、读取点和 `.env.example` | 待填写 | 待核对 | registry sync / 零差异 |
| 文档 baseline 与代码事实 | `b90e114`（编写参考） | 待复核 | 候选变更后需更新受影响文档 |

## 5. 遗留风险与未验证边界

汇总时逐项链接 `contracts/registries/open-items.yaml`、known-red、缺陷、风险接受和外部依赖，不把“未发现问题”写成“不存在风险”。

| 编号/类别 | 当前状态 | 对交付的影响 | 责任人/到期 | 补偿控制与复验步骤 |
|---|---|---|---|---|
| `check-error-semantics` 7 站点 | 应用参数错误契约 | 总门禁阻断，不能宣称候选版本全绿 | 各域研发负责人；无风险批准 | 修复为 422 或经正式裁决调整规则并补回归；不得修改测试掩盖 |
| `OPEN-API-112` | GaussDB/KingbaseES 与信创承诺 | 仅 PG 复用部分适配，不能宣称无缝切换 | 架构/DBA/产品 | 冻结扩张；取得精确版本隔离实例后按 close_condition 验证 |
| `OPEN-API-105/106` 等 | MySQL 组合根、调度、跨租户与 Outbox 故障恢复 | MySQL 不是全能力等价基线 | 后端/SRE | 按各 OPEN 条件补真实 MySQL 证据 |
| 未执行的真实环境验收 | PG/MySQL、浏览器、外部厂商、PITR、性能、K8s、生产 | 不得发布或签署生产验收 | 测试/SRE/DBA/安全 | 在隔离环境逐项执行并关联同一候选提交 |
| 并行工作树 | 当前含其他会话修改 | 测试结果不能归因于纯净文档提交 | 研发负责人 | 提交前按路径/hunk 拆分，在隔离暂存目录复验 |

至少单独核对：未执行的外部厂商互操作、MySQL/国产数据库边界、性能容量与 SLA、备份恢复/PITR、多实例和故障注入、HTTP 优雅排空、未覆盖的页面/语言/视口，以及未满足 close condition 的安全 OPEN。

## 6. 最终交付结论

结论只允许 **PASS、CONDITIONAL PASS、FAIL、NOT_VALIDATED**。当前为 **FAIL + NOT_VALIDATED**：FAIL 来自完整总门禁的 7 个错误语义阻断；NOT_VALIDATED 来自真实环境、恢复、性能、发布和签署缺失。本文档集及本次 Python 工具的交付检查本身通过，不与候选产品版本结论混写。

- **PASS**：所有阻断校验通过，交付清单完整，测试/发布/验收证据对应同一版本，无未批准的高危遗留。
- **CONDITIONAL PASS**：存在经有权角色批准、期限明确且有补偿控制的非阻断遗留；不适用范围和客户影响已写入发布说明。
- **FAIL**：任一阻断项失败、制品不可追溯、存在安全/数据风险或交付证据与版本不一致。
- **NOT_VALIDATED**：命令尚未执行、环境不完整或报告仍为草稿，不能据此发布或验收。

| 角色 | 结论/签署 | 日期 | 证据 |
|---|---|---|---|
| 研发负责人 | 待签署 | 待填写 | 构建、契约和代码证据 |
| 测试负责人 | 待签署 | 待填写 | TST-004 |
| 发布经理 | 待签署 | 待填写 | REL-002 与制品记录 |
| 产品/验收负责人 | 待签署 | 待填写 | REL-003 |
| SRE/DBA/安全（适用时） | 待签署 | 待填写 | 专项证据与风险接受 |

## 7. 受控文档交付清单

当前共 55 份；ADR 与生成字典/注册表另有独立清单，不在此重复。完整机器可读清单见 `.trae/documents/sdlc-evidence/deliverable-inventory.tsv`。

| 文档 ID | 路径 | 版本 | 状态 | 责任角色 |
|---|---|---|---|---|
| `GL-IAM-ENG-007` | `docs/GuliangIAM-开发规范.md` | 1.0.0 | draft | 研发负责人 |
| `GL-IAM-ENG-008` | `docs/engineering/review-playbook.md` | 1.0.0 | draft | 架构负责人、测试负责人 |
| `GL-IAM-GOV-001` | `docs/README.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-REQ-005` | `docs/acceptance-criteria.md` | 1.0.0 | draft | 测试负责人 |
| `GL-IAM-ARC-001` | `docs/architecture/README.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-004` | `docs/architecture/data-flow-and-integration.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-007` | `docs/architecture/observability.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-008` | `docs/architecture/resilience-and-multi-region.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-003` | `docs/architecture/runtime-and-modules.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-005` | `docs/architecture/security-architecture.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-002` | `docs/architecture/system-overview.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-009` | `docs/architecture/technology-decisions.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ARC-006` | `docs/architecture/threat-model.md` | 1.0.0 | draft | 安全负责人 |
| `GL-IAM-BIZ-001` | `docs/business/business-case.md` | 1.0.0 | draft | 产品负责人 |
| `GL-IAM-BIZ-002` | `docs/business/stakeholders-scope.md` | 1.0.0 | draft | 产品负责人 |
| `GL-IAM-DBD-001` | `docs/database/README.md` | 1.0.0 | draft | DBA/架构 |
| `GL-IAM-DBD-002` | `docs/database/conceptual-model.md` | 1.0.0 | draft | DBA/架构 |
| `GL-IAM-DBD-003` | `docs/database/logical-model.md` | 1.0.0 | draft | DBA/架构 |
| `GL-IAM-DBD-005` | `docs/database/persistence-portability.md` | 1.0.0 | draft | DBA/架构 |
| `GL-IAM-DBD-004` | `docs/database/physical-model.md` | 1.0.0 | draft | DBA/架构 |
| `GL-IAM-DES-001` | `docs/design/README.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-DES-006` | `docs/design/ai-gateway/ai-gateway.md` | 1.0.0 | draft | AI 网关技术负责人 |
| `GL-IAM-DES-003` | `docs/design/auth/authentication.md` | 1.0.0 | draft | 认证技术负责人 |
| `GL-IAM-DES-005` | `docs/design/commerce/commerce.md` | 1.0.0 | draft | 商业技术负责人 |
| `GL-IAM-DES-009` | `docs/design/frontend/console.md` | 1.0.0 | draft | 前端技术负责人 |
| `GL-IAM-DES-008` | `docs/design/governance/identity-governance.md` | 1.0.0 | draft | 身份治理技术负责人 |
| `GL-IAM-DES-002` | `docs/design/iam/core.md` | 1.0.0 | draft | IAM 技术负责人 |
| `GL-IAM-DES-007` | `docs/design/infrastructure/platform.md` | 1.0.0 | draft | 平台技术负责人 |
| `GL-IAM-DES-004` | `docs/design/protocol/protocols.md` | 1.0.0 | draft | 协议技术负责人 |
| `GL-IAM-ENG-006` | `docs/engineering/ci-cd-and-quality-gates.md` | 1.0.0 | draft | 研发负责人 |
| `GL-IAM-ENG-005` | `docs/engineering/coding-and-review.md` | 1.0.0 | draft | 研发负责人 |
| `GL-IAM-ENG-004` | `docs/engineering/configuration-management.md` | 1.0.0 | draft | 研发负责人 |
| `GL-IAM-ENG-003` | `docs/engineering/development-environment.md` | 1.0.0 | draft | 研发负责人 |
| `GL-IAM-ENG-001` | `docs/engineering/document-control.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-ENG-002` | `docs/engineering/document-templates.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-OPS-001` | `docs/operations/README.md` | 1.0.0 | draft | SRE负责人 |
| `GL-IAM-OPS-003` | `docs/operations/backup-and-dr.md` | 1.0.0 | draft | SRE负责人 |
| `GL-IAM-OPS-002` | `docs/operations/deployment.md` | 1.0.0 | draft | SRE负责人 |
| `GL-IAM-OPS-007` | `docs/operations/incident-response.md` | 1.0.0 | draft | SRE负责人 |
| `GL-IAM-OPS-004` | `docs/operations/monitoring-and-alerting.md` | 1.0.0 | draft | SRE负责人 |
| `GL-IAM-OPS-006` | `docs/operations/rollback.md` | 1.0.0 | draft | SRE负责人 |
| `GL-IAM-OPS-005` | `docs/operations/runbook.md` | 1.0.0 | draft | SRE负责人 |
| `GL-IAM-GOV-002` | `docs/registries/README.md` | 1.0.0 | draft | 架构负责人 |
| `GL-IAM-REL-003` | `docs/release/acceptance-report.md` | 1.0.0 | draft | 发布负责人 |
| `GL-IAM-REL-004` | `docs/release/delivery-validation-report.md` | 1.0.0 | draft | 发布负责人 |
| `GL-IAM-REL-001` | `docs/release/release-plan.md` | 1.0.0 | draft | 发布负责人 |
| `GL-IAM-REL-002` | `docs/release/release-record.md` | 1.0.0 | draft | 发布负责人 |
| `GL-IAM-REQ-001` | `docs/requirements/README.md` | 1.0.0 | draft | 产品负责人、测试负责人 |
| `GL-IAM-REQ-004` | `docs/requirements/data.md` | 1.0.0 | draft | 产品负责人、架构负责人、DBA |
| `GL-IAM-REQ-002` | `docs/requirements/functional.md` | 1.0.0 | draft | 产品负责人、测试负责人 |
| `GL-IAM-REQ-003` | `docs/requirements/non-functional.md` | 1.0.0 | draft | 产品负责人、测试负责人、安全负责人 |
| `GL-IAM-TST-003` | `docs/testing/test-case-matrix.md` | 1.0.0 | draft | 测试负责人 |
| `GL-IAM-TST-002` | `docs/testing/test-plan.md` | 1.0.0 | draft | 测试负责人 |
| `GL-IAM-TST-004` | `docs/testing/test-report.md` | 1.0.0 | draft | 测试负责人 |
| `GL-IAM-TST-001` | `docs/testing/test-strategy.md` | 1.0.0 | draft | 测试负责人 |
