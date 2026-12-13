---
doc_id: GL-IAM-TST-004
title: 测试执行报告
version: 1.0.0
status: draft
owner: 测试负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-TST-003
downstream:
- GL-IAM-REL-001
- GL-IAM-REL-003
related:
- docs/testing/test-plan.md
- docs/testing/test-case-matrix.md
- .github/workflows/ci.yml
- contracts/registries/known-red.yaml
- contracts/registries/open-items.yaml
- docs/release/delivery-validation-report.md
- .trae/documents/sdlc-evidence/backend.md
- .trae/documents/sdlc-evidence/frontend-delivery-history.md
- .trae/documents/sdlc-evidence/database.md
classification: internal
---

# 测试执行报告

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 测试负责人 | 建立只记录真实命令、退出码、覆盖率和未验证边界的报告结构 | 待评审 |

## 1. 报告状态与执行对象

**本轮文档重建相关验证已执行；完整 `RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh` 仍因既有 `check-error-semantics` 7 个站点返回 400/422 不一致而阻断，因此候选版本总体验证结论为“不通过当前总门禁”，不是全量验收通过。**

执行基线为 `b90e114`，验收时 HEAD 为 `cd44fc2`，工作树仍含其他会话的 Go/前端修改。以下 Go、Vitest 和构建结果对应这个混合工作树，不是纯净提交或隔离暂存副本证据。原始日志保存在执行机 `/tmp/final-*.log` 与 `/tmp/guliangiam-verify-docs-full-2.log`，过程摘要保存在 `.trae/documents/sdlc-evidence/command-results.md`。

| 项目 | 实际记录 |
|---|---|
| 候选版本 / release tag | 未创建；本次不发布、不提交 |
| 提交 SHA 与工作树状态 | 文档编写基线 `b90e114`；验收 HEAD `cd44fc2`；工作树含并行修改，未做隔离副本 |
| 镜像 digest / 构建 run | 未生成、未查询 |
| 测试环境与数据库 | macOS 本地；未提供真实 PostgreSQL/MySQL/Redis DSN，未执行数据库集成测试 |
| 测试数据批次与隔离库标识 | 无数据库写入；Python 单元测试使用临时目录和 mock |
| 执行人 / 复核人 | AI 执行并记录；测试负责人/安全/DBA 复核仍待签署 |

## 2. 执行记录

按下表逐批追加，不以历史报告中的 PASS 替代本轮结果。命令必须包含适用的包、项目、DSN 来源名称和过滤条件；退出码为 0 时还要确认没有因构建标签、条件跳过或“no tests to run”造成假执行。

| 批次 | 命令 / CI run / 用例范围 | 环境与版本 | 退出码 | 通过/失败/跳过 | 证据位置 | 备注 |
|---|---|---|---|---|---|---|
| 文档完整性 | `check_sdlc_docs.py --root docs` | 本地 Python | 0 | 当时 54 份；V5.1 新增审查手册后为 55 份并复核通过 | `/tmp/final-*` 与命令台账 | 元数据、版本、章节、上下游 |
| 文档链接/锚点/RTM | `check-doc-links.py`、`check-doc-anchors.py`、`gen_traceability.py --check` | 本地 Python | 0 | 415 链接、260 章节引用；280 REQ/230 AC | 同上 | 无断链、无未定义需求引用 |
| 生成链 | `check-generated-zero-diff.sh`、`gen_database_dictionary.py --check` | 本地 Python | 0 | 全部生成器一致；13 域/165 表 | `/tmp/final-zero-diff.log` | 含注册表、RTM、字典、OpenAPI、前端类型 |
| Go 构建/测试 | `go build ./...`；`go test ./... -count=1 -timeout=900s` | 本地 Go，无真实 DB DSN | 0 / 0 | 全量包完成，日志无 `FAIL` | `/tmp/final-go-build.log`、`/tmp/final-go-test.log` | 含并行未提交代码；集成用例可能按环境跳过 |
| Go vet | `go vet ./...` | 本地 Go | 未完成（终止） | 约 16 分钟无输出、无 CPU/子进程，疑似等待共享构建锁；未取得退出码 | `/tmp/final-go-vet.log` | 不视为通过；需在无并行 Go 任务时单独重跑 |
| 前端质量 | typecheck、lint、format:check、`vitest --run`、build | Node/pnpm | 0 | 272 文件、2842 用例通过；lint 15 警告/0 错误；build 成功 | `/tmp/final-web-*.log` | 当前工作树 |
| 分层/契约/API | layers、module boundaries、OpenAPI、i18n、UI wiring、form patterns | 本地 | 0 | 各项通过；OpenAPI 777 operations、0 dangling | `/tmp/final-module-boundaries.log` 等 | 静态与单元契约，不是外部互操作 |
| SQL 可移植性 | `bash scripts/check-sql-portability.sh` | 本地 | 0 | 补登记 MySQL idempotency 合法 upsert 后通过 | `/tmp/sql-portability.log` | 未修改 SQL 语义或提高基线 |
| 总门禁 | `RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh` | 本地 | 1 | `check-error-semantics` 7 个既有站点 400/422 不一致 | `/tmp/guliangiam-verify-docs-full-2.log` | 未修改这些业务错误映射 |
| 数据库与安全集成 | 真实 PG/MySQL/KingbaseES/GaussDB、迁移/RLS/故障注入 | 隔离实例 | NOT_RUN | 未执行 | 无 | 不能用静态检查或历史记录替代 |
| 浏览器/外部/性能/恢复 | Playwright、外部厂商、PITR、压测、发布冒烟 | 独立环境 | NOT_RUN | 未执行 | 无 | 需批准的目标环境与合成数据 |

失败用例另列：用例 ID、REQ/AC、复现步骤、预期与实际、严重度、缺陷/OPEN、修复提交和复验结果。重试后通过的 flaky 用例必须保留首次失败证据，不能只记录最后一次绿色结果。

## 3. 覆盖率与需求追溯

| 指标 | 统计范围与命令 | 实际值 | 门槛/目标 | 结论与证据 |
|---|---|---|---|---|
| Python 变更行覆盖率 | coverage.py + Git 新增行；`.trae/documents/sdlc-evidence/changed-line-coverage.md` | 92.6%（609/658），各文件 ≥80% | 80% | 达到本次变更代码口径；不是全仓覆盖率 |
| Go 总覆盖率 | `./internal/...`，CI cover+race 口径 | 未测量 | 38% | 本轮未加 cover，不引用历史百分比 |
| 前端单元覆盖率 | 仅在实际启用 coverage provider 后报告 | 未测量 | 当前无统一百分比门槛 | 2842 用例通过不等于覆盖率百分比 |
| 前端 coverage closure | `check-frontend-coverage.py` | 通过 | 路由/菜单闭合门禁 | 结构闭合，不是代码覆盖率 |
| REQ→AC 映射 | `gen_traceability.py` 的 AC 块扫描 | 280/280 REQ 均有 AC 链接 | 全部需求有验收规格 | 只证明规格映射，不证明已执行；30 条通用 AC 无逐号 REQ，作为独立质量项保留 |
| 实际 AC 执行率 | 需逐条关联命令、环境和证据 | 未统计为通过 | 按候选发布范围 | 新增 AC-COV 与既有 AC 均为验收规格，不能把矩阵行数当成通过率 |

覆盖率报告需保留生成文件或 CI artifact 链接。若只运行目标包，必须标明“目标包覆盖率”，不得与 CI 总覆盖率混用。REQ/AC 统计还应区分“已定义用例”“已执行”“真实通过”“有外部联调证据”，不能把用例矩阵行数当作通过率。

## 4. 缺陷、跳过与重测

| 编号 | 关联用例/REQ | 严重度 | 当前状态 | 修复提交或风险批准 | 复验证据 |
|---|---|---|---|---|---|
| `check-error-semantics` 7 站点 | 应用参数校验；对应 422 规范 | 高（契约一致性） | 未修复，总门禁阻断 | 需各域负责人确认错误语义后统一修复并补回归；不得改断言放宽 | `/tmp/guliangiam-verify-docs-full-2.log`；文件为 providers/validation.go、verifications/mfa_code.go、mfa/radius.go、keys/validation.go、ldaps/validation.go、invitations/create_invitation.go |

所有 SKIP、条件跳过、未运行和环境阻塞单独列出，说明触发条件、责任角色和补测计划。`ENABLE_E2E` 未开启、`MYSQL_DSN` 未提供、外部沙箱不可用或性能脚本未找到时，只能记为未执行/未验证，不得计入通过。

## 5. 未验证边界

本节必须随实际执行结果更新。即使全部计划内用例通过，也仍需逐项说明未覆盖的厂商、版本、拓扑和生产条件；当前已知边界至少包括：

- 外部身份厂商、支付渠道、AI 上游、KMS/HSM、短信和真实 KDC 的全量互操作未由本报告证明。
- 真实 PostgreSQL/MySQL/国产数据库的版本矩阵、迁移账本、跨租户和并发行为必须以各自执行记录为准，不能互相外推。
- 生产规模性能、容量、SLA、多实例故障、滚动优雅排空、备份恢复和 PITR 未由单元测试或容器健康检查证明。
- 未纳入本轮的页面、语言、视口、角色组合、外部协议套件和历史客户配置仍属于覆盖边界。
- `contracts/registries/open-items.yaml` 中尚未满足关闭条件的项目继续保持开放，不因本报告草稿或候选发布而关闭。

## 6. 测试结论

候选版本结论只允许“通过、有条件通过、不通过、待测试”。当前状态为：**不通过当前总门禁，真实环境验收未执行**。文档与本次 Python 工具交付的检查通过，Go/前端全量测试在当前工作树通过，但 `check-error-semantics` 的 7 个既有失败必须修复或经正式风险裁决后才能重新判断候选版本。

结论须由测试负责人依据 TST-001 的出口准则给出；“自动化检查通过”“真实环境验收通过”“责任人签署”是三个独立条件。测试结论不替代产品验收、安全风险接受、发布审批或生产上线确认。
