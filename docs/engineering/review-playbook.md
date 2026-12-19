---
doc_id: GL-IAM-ENG-008
title: 全链路审查、前端交互与开放项复核手册
version: 1.0.0
status: draft
owner: 架构负责人、测试负责人
approver: null
baseline: b1eec31
upstream: [GL-IAM-ENG-001, GL-IAM-ENG-005]
downstream: [GL-IAM-TST-001, GL-IAM-REL-003]
related: [AGENTS.md, docs/engineering/coding-and-review.md, docs/testing/test-strategy.md, contracts/registries/open-items.yaml, contracts/registries/known-red.yaml]
classification: internal
---

# 全链路审查、前端交互与开放项复核手册

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人、测试负责人 | 从根目录本地提示词迁入正式 SDLC 文档，更新证据口径、文档路径和适用范围 | 待评审 |

本手册用于全仓审查、跨域风险复核、开放项集中清理和前端全量交互审计。日常单点修改按 [AGENTS.md](../../AGENTS.md) 与[编码评审规范](coding-and-review.md)执行，不需要机械套用全部流程。

本手册不另设授权规则。删除或重命名 API、REQ/AC、菜单 key、i18n key，改变安全默认值，重开已关闭决策，以及生产或共享开发库写入，仍需按任务授权单独确认。当前代码、声明源、路由声明和真实测试证据优先；历史报告只提供线索，每次审查都要在当前 HEAD 重新核对。

## 1. 启动与授权

### 1.1 每次先读

1. `AGENTS.md`、[SDLC 文档治理](../engineering/document-control.md)与本文件。
2. `contracts/registries/open-items.yaml`、`known-red.yaml` 及与目标域相关的注册表。
3. 目标域的 `contracts/schema/*.yaml`、路由声明、现有实现与测试。
4. 最近同域变更和 `.trae/documents/` 中的历史证据；历史结论必须经当前 HEAD 复核。
5. 全页面任务读取最新 `*-ui-inventory.json` 和分域记录；没有则先运行 `scripts/audit_frontend_interactions.py` 建立路由、页面、表单、按钮和帮助入口清单。
6. 全文档任务以 [七阶段文档中心](../README.md)、[RTM](../traceability-matrix.md) 和 [交付校验报告](../release/delivery-validation-report.md) 为基线；旧 `docs-archive/` 只作历史参考。
7. 若任务来自 Spec Mode，同时读 `.trae/specs/<任务>/spec.md`、`tasks.md`，Review 阶段再读 `review.md`。

### 1.2 授权边界

| 变更类型 | 未获特别授权时 | 已获“兼容修复”明确授权时 |
| --- | --- | --- |
| 业务代码缺陷、测试、非破坏性内部重构 | 复现后可提出方案；是否直接修改按任务要求 | 可直接修复，必须带回归测试 |
| 兼容性 Schema 声明、前向迁移、DTO 可选字段 | 先给方案并确认 | 可直接实施，走生成器与迁移门禁 |
| OPEN 项状态/描述、生成物、CHANGELOG | 有充分证据时随修复同步 | 同左；不得为降低未关闭数量而无证据关闭 |
| 新增/修改路由、权限点、错误码、环境变量 | 先确认 | 仅在任务明确包含且契约兼容时实施，并同步注册表 |
| 删除/重命名 API、AC、需求、菜单 key、i18n 命名空间 | 必须单独确认 | 仍需单独确认 |
| 改变 S-*、设计不变量、默认安全策略，重开已关闭 ADR/OPEN | 必须单独确认 | 仍需单独确认；新证据先记录 |
| 生产/共享开发库写操作、重置、DROP/TRUNCATE、真实外部付费操作 | 禁止 | 仍禁止，除非另有明确目标与批准 |

不要因为旧版审查手册中的固定条目（如“所有注册表/Schema/代码修复一律停下”）重复请示。授权范围以用户当次指令和已批准 spec 为准；超出范围时再停止。

### 1.3 批次规则

- 每批聚焦一个业务域、一个事实族或一组同根因问题；避免无关格式化和全局替换。
- 推荐单批 diff：代码 ≤ 800 行或同一根因族；文档 ≤ 800 行；跨域耦合修复可略大，但必须在报告中说明。
- 每批独立验证、独立报告。是否创建 commit 或推送由用户明确指令决定；允许提交时只 stage 明确文件清单，禁止 `git add -A`，不得纳入 `.qoder/`、临时探针或无关文件。
- 不为了通过测试放宽断言、known-red、RLS、SSRF、租户或凭据校验。
- 全量任务必须先定义“全量”的可复验口径：所有注册路由、页面模块、共享写控件和人工文档进入清单；不把“逐一点击所有按钮”作为唯一覆盖证明，也不得把静态扫描计数冒充浏览器 E2E。
- 子代理分域时必须写清拥有的文件，禁止并发修改同一 i18n 聚合资源、注册表、CHANGELOG 或生成器；主线统一整合、复跑门禁和核对实际 diff。

## 2. 事实校准与证据等级

### 2.1 基线实测

先记录 HEAD、工作树状态和实际环境，再按变更范围运行：

```bash
git status --short
git log -1 --oneline
go build ./...
go vet ./...
go test ./... -count=1 -timeout=600s
# 若设置 POSTGRES_TEST_DSN 运行 -tags=integration 或 TestDBTX_*Integration：
# 该 DSN 必须是一次性隔离库；SetupPostgres 会重放 V1，部分用例 TRUNCATE 全表。
# 多包共享同一 DSN 时使用 -p=1 串行，避免扩展/DDL 竞争；先核对 current_database()。
# 服务进程还会受根 .env 与 DB_DSN > POSTGRES_DSN > DATABASE_URL 优先级影响，
# 隔离 HTTP 验证须显式清空不用的高优先级变量并核对启动日志数据库名。

bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
bash scripts/check-migrations.sh
python3 scripts/check-registry-sync.py --strict

for dialect in postgresql mysql gaussdb kingbasees; do
  python3 scripts/gen_schema.py --dialect "$dialect" --check
done
python3 scripts/check-schema-parity.py
bash scripts/check-generated-zero-diff.sh

python3 scripts/gen_openapi.py --check
bash scripts/check-openapi-contract.sh
python3 scripts/check-ac-traceability.py
python3 scripts/gen_registry_md.py --check
python3 scripts/gen_traceability.py --check
python3 scripts/gen_database_dictionary.py --check
python3 scripts/check_sdlc_docs.py --root docs

bash scripts/check-doc-facts.sh
python3 scripts/check-doc-redlines.py
python3 scripts/check-doc-ac-anchors.py
python3 scripts/check-doc-anchors.py
python3 scripts/check-doc-links.py
python3 scripts/check-docs-root.py
bash scripts/check-generated-zero-diff.sh
git diff --check
```

前端有变更时：

```bash
pnpm --dir web typecheck
pnpm --dir web lint
pnpm --dir web format:check
pnpm --dir web test --run
pnpm --dir web build
```

前端全量/交互任务补充：

```bash
python3 scripts/audit_frontend_interactions.py \
  --json .trae/documents/<日期>-ui-inventory.json \
  --markdown .trae/documents/<日期>-ui-inventory.md
python3 scripts/check-frontend-coverage.py
python3 scripts/gen_frontend_registry.py --check
python3 scripts/check-ui-wiring.py
python3 scripts/check-form-detail-patterns.py --strict
python3 scripts/check-http-methods.py
python3 scripts/check-api-params.py
python3 scripts/check-i18n-keys.py
python3 scripts/gen-help-locales.py  # 仅修改帮助源后执行；随后必须确认零差异
```

按任务需要补充 `check-gate-coverage.py`、`check-lifecycle-coverage.py`、`check-tenant-isolation.py`、`check-rls.sh`、`check-rls-policy-content.py`、`check-security-readiness.py`、`check-credential-masking.py` 与 `SQL_CHECK_DSN=<隔离库> RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh`。

注意：`.sh` 用 `bash` 执行，`.py` 用 `python3` 执行。历史快照中的数量、版本和“已知风险”不是当前事实。失败必须区分：真实回归、环境缺失、脚本调用错误、known-red 已登记基线。

### 2.2 证据分级

| 等级 | 证据 | 可支持的结论 |
| --- | --- | --- |
| L1 | 当前代码/文档锚点、可重跑搜索 | 静态事实与问题定位 |
| L2 | 注册表同步、权限/错误/环境变量一致性检查 | 契约登记一致 |
| L3 | OpenAPI、Schema、迁移、生成零差异、AC 追溯 | 声明与生成物自洽 |
| L4 | 需求→设计→AC→页面/API→应用→仓储/DB→审计/授权的逐段路径 | 功能闭环推演；不能替代运行期通过 |
| L5 | 安全不变量、威胁模型、拒绝路径和绕过分析，可含自动化安全测试 | 安全设计符合度与已执行的安全测试范围 |
| L6 | 隔离环境真实进程、HTTP/浏览器、DB/Redis/LDAP 等实测 | 运行期行为、租户隔离、迁移、审计与撤销 |

- 一致性结论至少 L1+L2+L3；功能闭环推演至少 L4；安全设计审查至少 L5。
- 涉及授权、租户、RLS、迁移、审计链、会话撤销和数据修复的“运行期已验证”结论必须有 L6 或可复核的现有真实测试证据。L5 的静态绕过分析不能写成 L6 实测。
- 无法提供隔离 DSN、外部服务或浏览器时，标记 `blocked`/`PARTIAL`，不得写成 PASS。skipped 测试不计为通过。
- 报告只摘录必要的请求状态、错误码和非敏感字段；不得记录密码、完整 Cookie、token、密钥材料、个人信息或完整敏感哈希。

## 3. 审查工作流

### 第 0 步：建立清单

输出五类清单并去重：

1. **OPEN 清单**：全部 ID、状态、严重度、当前 gap、关闭条件；未关闭项优先。
2. **审查发现清单**：P0-P3、领域、文件锚点、复现方式、根因、建议动作。
3. **验证矩阵**：每项准备使用的 L1-L6 证据和环境依赖。
4. **页面/控件清单**：路由、页面/Controller/View、Form.Item、Button、placeholder、Tooltip/帮助入口、mutation、提交与 query 失效；每项标 `pending / verified-static / fixed / finding-open / blocked / not-applicable`。
5. **文档清单**：每份受控 Markdown 的文档 ID、阶段、事实源、版本、上下游、复核状态和问题；`docs/generated` 只登记生成器，不逐字手改，`docs-archive/` 不进入当前整改清单。

静态盘点的空 handler、TODO 和 placeholder 只是**候选**。局部变量名 `todo`、只读表格的 `onChange={() => {}}`、预览表单的 no-op、合法协议示例和业务“占位字段”设计器必须经语义核实后标为 `not-applicable`，不得为清零扫描数字而修改。

严重度：

- **P0**：安全绕过、跨租户泄露、凭据泄露、数据破坏/丢失、生产不可用。
- **P1**：主流程不可完成、事务不回滚、错误被吞导致误判成功、审计/会话/权限关键链路失效。
- **P2**：功能缺陷但有绕行路径、状态不同步、反馈缺失、兼容性或性能明显问题。
- **P3**：文案、样式、可读性和低风险一致性问题。

### 第 1 步：七段闭环审查与文档反校验

对每个关键工作流核对：

1. 需求与设计是否存在且一致。
2. AC 是否覆盖成功、拒绝、越权、重复、并发、依赖不可用和审计。
3. 前端入口、路由、权限守卫与请求映射是否真实可达。
4. HTTP 路由、DTO、错误契约和可信租户来源是否正确。
5. App 用例的事务、幂等、并发、审计/Outbox 是否完整。
6. 仓储 SQL、Schema、RLS/组织过滤、迁移与多方言行为是否一致。
7. 运行期持久化、缓存失效、撤销和关联页面是否反映结果。

任何一段缺失都要记录具体断点，不能以“整体架构完整”覆盖。

文档反校验双向进行：代码→文档核对路由、DTO、权限、错误码、环境变量、Schema/迁移和组件行为；文档→代码抽查当前规范中的命令、路径、状态机、默认值和“必须/已实现”陈述。按 [文档证据规则](../engineering/document-control.md) 区分 `[代码事实]`、`[契约事实]`、`[实测证据]`、`[目标设计]`、`[外部输入]` 和 `[待确认]`。ADR 与 CHANGELOG 的历史语境不改写成当时已实现；目标态设计不得与运行期事实混写。

### 第 2 步：安全与数据专项

- 匿名/系统事务是否限定在认证等固有职责内；可信租户是否来自会话或 `tenantctx`。
- 管理面和认证面是否使用 `route.WriteError`；协议错误是否使用对应协议 writer。
- 凭据是否只存哈希或受控信封；读接口是否脱敏；masked 值是否可能被原样回传。
- 事务是否覆盖业务行、审计和 Outbox；失败是否回滚；失败计数是否在独立事务补写。
- 缓存是否仅为投影而非撤销事实源；MySQL 是否显式组织过滤且无 RLS 假设。
- 外部目标是否经过 SSRF 校验；不得为本地测试默认关闭私网限制。内网 allowlist 必须有独立授权记录。

### 第 3 步：修复与回归

每个修复按以下顺序：

1. 能复现的先在旧实现复现；不能运行时给出静态根因。
2. 写最小回归测试，优先让测试在旧实现失败。
3. 修改同根因代码；不做无关重构。
4. 运行目标包及必要的跨包测试、分层和模块边界检查。
5. 涉及 Schema/API/注册表时更新声明源并重生成，禁止手改生成物。
6. 必要时用隔离 PG/MySQL/Redis 或真实 HTTP/浏览器验证。
7. 更新 OPEN 状态/证据、ADR 验证证据和 `CHANGELOG.md`，重新生成渲染层。
8. 报告“修复了什么、如何验证、哪些边界仍未验证”。

### 第 4 步：开放项重新裁决

对每个 OPEN 项选择且仅选择一种主处置：

| 分类 | 关闭/保留规则 |
| --- | --- |
| 已实现可关闭 | 当前代码锚点 + 测试或 L6 证据满足原 close_condition；更新 `closed: true`、status/impact/current_disposition/close_condition |
| 本批已修复 | 同上，并附修复提交或工作树证据 |
| 外部依赖阻塞 | 保留 open；写明缺少的具体账号/沙箱/设备/网络与可执行的解除条件 |
| 待产品/安全裁决 | 保留 open；列出选项、推荐、影响面和批准人要求，不擅自选择破坏性语义 |
| 大型后续能力 | 保留 open；拆出最小可独立交付阶段和依赖，不做半成品入口 |
| 明确不解决 | 只有正式裁决或 ADR 依据才能标 wont-fix/closed，并记录批准证据 |
| 证据不足 | 保持原状态；不得把“未复现”写成“已修复” |

`gap` 只写当前仍存在的缺口，`current_disposition` 写本轮证据与决策，`close_condition` 必须可由第三方复验。已关闭项只有出现新的可复现反例才重开；修正过时文字不等于重议决策。

## 4. 前端 D1-D7 与帮助文案专项

每个表单、列表写操作和跨页工作流按下列维度审查：

| 维度 | 必查问题 | 运行期证据 |
| --- | --- | --- |
| D1 数据交互 | 字段名/类型/必填与契约一致；编辑回填完整；masked/空密码不被误提交；PATCH 未提交字段语义正确 | 请求体、响应、刷新后值、隔离库只读核对 |
| D2 反馈 | loading/防重复提交；错误可见；422 字段映射；无 silent catch；成功提示与实际结果一致 | 400/401/403/404/409/422/5xx、断网与双击 |
| D3 操作路径 | 入口与权限守卫可达；取消/重置干净；危险操作确认；删除后路由有兜底 | 创建→编辑→删除/取消完整路径 |
| D4 流程闭环 | 无空 handler/TODO/假提交；状态机按钮与后端一致；跳转目标存在；列表/详情缓存正确失效 | 操作后无需手动刷新即可看到正确状态 |
| D5 跨模块关联 | 组织/应用/Provider 切换后数据重新加载；选择器过滤与引用一致；A 写后 B 缓存失效；URL state 缺失有降级 | 跨页、跨租户与被引用删除场景 |
| D6 全链路数据 | DTO↔OpenAPI↔App command↔仓储列一致；错误体统一；持久化值与提交一致 | HTTP 状态码 + DB 行 + 审计记录 |
| D7 帮助与提示 | 每个字段/开关/独立功能点至多一个有效问号；键随当前路由和字段解析；无空说明、重复图标、错误概念键、未完成占位；placeholder 给出真实格式/约束，帮助解释用途、后果和权限边界 | 帮助键解析测试 + 路由 DOM 巡检 + 三语语义抽查 |

统一壳层已保证的 loading/catch 等能力可继承，但必须审查壳层外差异；修改共享壳层时要回归全部主要同族页面。

### 4.1 placeholder / help 文案分类

| 分类 | 判定 | 处置 |
| --- | --- | --- |
| 合法格式示例 | URL、CIDR、JSON、日期、协议字段等可直接参照的输入样例 | 保留；确认不含真实个人数据/秘密，必要时补格式约束 |
| 字段指导 | 说明应填什么、单位、范围、留空后果 | 保留并核对与后端校验一致 |
| 未完成/占位文案 | `Placeholder text`、`示例文本`、`待补充`、`TODO/TBD`、空泛 `请输入xxx` 且无格式/约束/后果 | 结合真实字段语义替换；不得只换一种空泛说法 |
| 业务占位功能 | 报名项/表单设计器中的 placeholder、预览占位块、模板变量 | 保留功能；说明它是用户配置的一部分，不是开发未完成标记 |
| 需产品/安全裁决 | 字段含义或默认行为本身未定义 | 保留并登记，不编造业务规则 |

帮助文案以 `web/src/shared/i18n/help/descriptions.json` 为人工源，`gen-help-locales.py` 生成各语言 `help.json`。概念层复用只适用于真正同义字段；不得把 `name` 同时解释成 UUID、slug 和显示名。全局 fallback 只保证“有说明”，不能作为语义正确的证据；审计需列出 fallback 键并优先补齐高频字段。

### 4.2 覆盖口径

核心路径至少覆盖：认证/会话、用户、组织/组/邀请、应用与 Provider、角色权限/审计、一个商业或治理抽样。全量任务还需让每个注册路由和页面模块进入清单；路由级浏览器巡检覆盖页面加载、控制台错误、帮助图标和主要空/错/权限态，关键写路径执行创建→编辑→刷新→删除/撤销。无法执行的浏览器用例标 BLOCKED/PARTIAL，并用组件测试/HTTP/静态锚点补足可覆盖部分，但不得宣称真实 UI 已验证。

## 5. 隔离环境红线

- 运行期验证使用独立数据库、独立 Redis DB/实例和合成数据；先固定 `host/port + database + user`，避免把另一个库的结果当成目标库证据。
- 禁止对共享开发库 `guliangiam` 做 DROP、TRUNCATE、批量 UPDATE/DELETE 或 schema reset；只允许明确的只读查询。
- 不执行 `FLUSHDB`/`FLUSHALL`；需要清缓存时只删除本次测试的明确 key。
- 测试口令、加密密钥和 LDAP/IdP 配置仅用于临时环境；不得写入仓库、日志或报告。
- 外部公共测试服务只使用公开测试账号，不进行压力、枚举、修改数据或其他滥用。
- 清理本轮启动的进程、容器、临时数据库和临时探针；不要清理用户已有的 6379/3306/5432 等共享服务。

## 6. 交付报告与遗留格式

过程报告写入 `.trae/documents/`，Spec Mode 产物只写入 `.trae/specs/<任务>/`；不要把审计快照写到 `docs/` 根目录。

每批报告固定包含：

```markdown
## 批次与状态
- 范围 / 非范围 / 承接的 OPEN 或发现 ID
- 当前状态：DONE | PARTIAL | BLOCKED

## 变更
- 文件与事实源类型
- 数据/API/权限/文档影响
- 是否有破坏性变化（应为“无”，或附单独批准）

## 证据
| 等级 | 命令/锚点/操作 | 结果 | 覆盖项 |
| --- | --- | --- | --- |

## 失败与修复
- 复现、根因、修复、回归测试

## 门禁
- 必跑项退出码；未执行项与原因；known-red 是否变化

## 未验证边界与遗留
- 外部依赖、待裁决、未覆盖 UI/协议、生产风险

## 下一批建议
- 最小可执行动作与优先级
```

结构化遗留：

```yaml
- id: LEFT-{DOMAIN}-{NNN}
  open_id: OPEN-API-NNN  # 如适用
  severity: P0|P1|P2|P3
  dimension: backend|schema|frontend|runtime|docs|external
  location: path:line 或页面路由
  description: 具体且可观察的缺口
  evidence: L1..L6 与命令/记录
  impact: 受影响工作流或租户/安全边界
  blocking_reason: 缺外部依赖/裁决/大型排期/证据
  next_action: 可执行的最小下一步
  close_condition: 可复验的完成条件
  needs_confirmation: true|false
```

## 7. 反模式与终止条件

以下任一出现即退回修复，不得交付：

- 无证据声称完成，把“未复现”当“不存在”，把 skipped 当 PASS。
- 手改 DDL、迁移、schema 镜像、OpenAPI 生成段、前端生成类型、`docs/generated` 或追溯矩阵。
- 为门禁通过而改弱断言、提高 known-red、绕过 RLS/CSRF/SSRF/租户校验。
- 只改 UI 文案掩盖流程断点，或只改注册表状态而没有满足 close_condition。
- 一次混合多个无关域、引入大范围格式化、提交临时文件或真实凭据。
- 在 Mermaid/设计文档中虚构路由、常量、状态或中间件豁免；时序图块不闭合。
- 对开发库执行破坏性验证，或未经批准推送、强推、重置 Git 历史。

整体审查只有在以下条件满足时才能结束：

1. 本轮 spec 的 AC 均有独立证据，任务队列无 pending/in_progress/blocked。
2. 全部 OPEN ID 已复核；未关闭项都有准确缺口、阻塞原因和下一步。
3. P0 清零；P1 已修复或经明确批准转为带关闭条件的遗留。
4. 必跑门禁通过，known-red 未上调，生成物零差异。
5. 主要工作流的 D1-D7 已记录，页面/控件与文档清单均有最终状态，未测路径明确标为未验证。
6. 未完成帮助/placeholder 已清零或逐项标明合法示例、业务功能、需裁决；不存在重复/空帮助图标。
7. 独立 Review 的最新结果为 pass，actionable finding 均已闭环。

“所有 OPEN 都关闭”不是终止条件；真实、可复验的处置状态才是。
