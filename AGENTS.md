# AGENTS.md — GuliangIAM 工程代理契约

> 适用对象：在本仓库内执行编码、审查、迁移、文档或发布任务的 AI Agent 与人类协作者。
> 权威源按事实类型分立：设计规范以 `docs/GuliangIAM-开发规范.md` 与 `docs/adr/` 为准；结构与接口事实以 `contracts/schema/*.yaml`、`contracts/registries/*.yaml` 及路由声明为准；运行期行为以代码和真实测试证据为准。生成物不得手改，也不得用文档替代事实源。
> 本文件是操作契约，不复制规范正文；冲突时先判定事实类型，再以对应权威源为准，并在同一变更中修正本文件。
> 全仓审查的 L1-L6 证据分级、七段闭环、前端 D1-D7、全量交互盘点与报告格式见 `docs/engineering/review-playbook.md`。该手册用于全仓/跨域审查和集中开放项复核，不另设一套与本文件冲突的授权规则；日常小改动按任务范围选用其中对应部分。

## 1. 项目速览

| 维度    | 事实                                                                                                       |
| ----- | -------------------------------------------------------------------------------------------------------- |
| 产品    | 多租户 IAM：身份、认证、授权、协议（OAuth2/OIDC/SAML/CAS/SCIM/LDAP）、商业、AI 网关、审计                                          |
| 后端    | Go 模块化单体，Clean Architecture：`domain → app → infra → transport`，`platform` 为横切                            |
| 前端    | React 19 + Vite + TypeScript + Ant Design 6，代码在 `web/`                                                   |
| 数据库   | PostgreSQL 18 是唯一产品与升级基线；MySQL 为独立 infra 方言，GaussDB/openGauss、KingbaseES 为 PG 复用部分适配；能力边界见 `open-items.yaml` 与 ADR-023 |
| 结构事实源 | `contracts/schema/*.yaml`（ADR-022）；DDL、迁移与前端结构类型均为生成物；OpenAPI 由路由声明生成（ADR-012/ADR-022） |
| 治理事实源 | `contracts/registries/*.yaml`、`openapi/openapi.yaml`、`CHANGELOG.md`；SDLC 文档身份与版本规则见 `docs/engineering/document-control.md` |
| 入口    | 后端 `main.go` → `internal/bootstrap`（启动参数 `-migrate`/`-seed`，默认关闭）；迁移 `cmd/migrate`；前端 `web/src/main.tsx` |

### 目录地图

```
internal/domain/<域>/        实体、端口接口、状态机（不 import app/infra）
internal/app/<域>/           用例编排、事务边界、审计/Outbox 嵌入
internal/infra/postgres/     主数据库仓储与适配器（SQL 仅限 internal/infra/**，见不变量 2）
internal/infra/mysql/        MySQL 独立仓储（能力边界见 OPEN-API-105/106）
internal/infra/dialect/      方言能力声明；GaussDB/KingbaseES 不等于完整实机适配
internal/transport/http/     路由、DTO、错误映射；路由声明见各模块 routes.go / chi.go
internal/platform/           横切：config、errors、clock、uuid、scopeauthorizer、outbox…
internal/bootstrap/          组合根：wire_*.go、迁移/种子执行器
web/src/pages/               页面（Controller/View 分离）
web/src/shared/{api,ui,lib}/ API client、共享组件、工具
contracts/schema/            声明式 Schema（唯一结构事实源）
contracts/registries/        路由/权限/错误/环境变量/开放项等注册表
db/postgresql/               生成的结构迁移（禁手改）
db/seeds/                    人工编写的种子（数据链唯一源）
db/rollback/                 生成的配对回滚
scripts/                     门禁、生成器、重放验证
```

## 2. 不可违反的不变量

1. **结构只改声明层**：不要手改 `db/postgresql/*.sql`、`internal/bootstrap/schema_sql/*.sql` 或前端生成类型；改 `contracts/schema/*.yaml` 后跑生成器与零差异门禁。
2. **分层单向**：`domain` 不 import `app/infra/transport`；`app` 不 import `infra/transport`；`transport` 不直接写 SQL；业务 SQL 只在 `internal/infra/**`（`platform/db`、`platform/outbox`、`platform/crypto` 维护作业豁免，边界见 `docs/architecture/runtime-and-modules.md` 与 `docs/GuliangIAM-开发规范.md` §3；`app/transport/domain` 非测试 SQL 语句字面量基线 0，Rule 10 固化）。门禁：`bash scripts/check-layers.sh`。**上下文边界**（IAM 控制面 / AI / Commerce，见 ADR-039）门禁：`bash scripts/check-module-boundaries.sh --strict`。
3. **错误统一**：返回/包装只用 `internal/platform/errors`；管理面/认证面应用错误只经 `route.WriteError`，OAuth 协议错误经 `WriteOAuthError` / `WriteProtocolError` / `WriteResourceError`，SCIM 协议错误经 `WriteSCIMError` / `WriteSCIMErrorWithType`，不得混用响应契约（见 `docs/GuliangIAM-开发规范.md` §4 与 `docs/generated/errors-registry.md`）。禁止 `fmt.Errorf` 丢失 `%w` 或自造无状态错误类型。
4. **租户来源可信**：请求 query/body/header 的 `organizationId` 不是可信输入。handler 一律用 `authtransport.TrustedOrganizationID` 或 tenantctx；仓储显式 `organization_id` 过滤（MySQL 无 RLS）。
5. **凭据与敏感字段**：不写固定生产密钥/真实凭据/真实个人信息到仓库；读接口凭据必须脱敏（`XxxSet` + `XxxMasked`）。开发引导口令仅存在于种子哨兵与文档。
6. **种子数据链**：只改 `db/seeds/V1__guliangiam_seed_init.sql`；禁止新增种子版本；每条 INSERT 幂等、外键用业务键子查询；改完运行 `bash scripts/sync-seed-mirror.sh` 并提交镜像。服务启动默认不重放迁移、不导入种子；只有 `-migrate`/`-seed` 或显式 `AUTO_MIGRATE`/`AUTO_SEED` 才执行（见 §4.3）。**data-enrich 例外**：`internal/bootstrap/seed_sql/V2__admin_profile_enrich.sql` 是历史数据富化版本（migrate.go 直接声明，无 db/seeds 对应源；镜像门禁按「版本严格大于种子最大版本」接受），已应用版本受账本校验和不可变约束（`internal/platform/db/migrate.go`），删改均 fatal；其演示个人信息已按用户显式批准替换为明显合成的占位数据（示例公司 / `+8613800000000` / `DEMO000000000000` / 示例地址，不对应真实个人；`OPEN-API-88` 已关闭），该文件自此仍不得再编辑（含注释）；新增 data-enrich 版本（V3+）仍禁止，如需引入须另行显式裁决。
   **结构迁移内兼容 DML 例外**：原则上结构版本只含 DDL；`V31` 的 `organization_id` 确定性回填和 `V32` 的 `built-in-admin/users/admin` 精确策略补齐，是用户分别于 2026-12-15 明确批准的窄例外，声明在 `contracts/schema/20_identity.yaml`（`migration_backfill`）与 `30_authz.yaml`（`migration_dml.versions:[32]`），由 `check-migrations.sh` 逐语句限定。禁止借此在结构迁移中新增其他业务 DML、扩大角色授权或编辑已应用的历史迁移；其他类似需求仍须单独批准并优先走正式数据迁移裁决。
7. **契约登记**：新增/修改路由、权限点、错误码、环境变量、表、枚举，必须同步对应注册表与生成物；禁止只改一处。
8. **文档治理**（`docs/README.md`、`docs/engineering/document-control.md`）：不手写可生成事实（全量字段、路由、错误码、环境变量和注册表数值）；每份 SDLC 受控文档必须有唯一 ID、元数据、责任角色、状态、上下游引用和自身版本记录表；文档集级变化写入 `CHANGELOG.md`。关键结论使用代码事实/契约事实/实测证据/目标设计/外部输入/待确认标签，禁止把规划或历史报告写成已验收事实。旧版全文只读归档于 `docs-archive/pre-sdlc-20261213/`，不参与当前链接与 RTM 扫描。
9. **开放项关闭必须有证据**：`contracts/registries/open-items.yaml` 的 `closed: true`/`status: closed` 只能在实现、测试或正式裁决满足 `close_condition` 后设置；未验证的外部 E2E、缺少审批的安全能力和大型规划不得为降低数量而关闭。保留 open 时必须写清当前缺口、阻塞原因与可复验的下一步。
10. **授权随任务明确**：用户批准“兼容修复可直接做”时，可实施向后兼容的代码、Schema 声明/前向迁移、DTO 可选字段及有证据的注册表状态更新；删除/重命名 API、AC/需求/菜单/i18n key、改变安全默认值、重开已关闭决策、生产或共享开发库写操作仍须单独确认。未明确授权时按只读审查或先方案后实施处理。

## 3. 开发引导口令（仅本地/测试）

| 项      | 值                                                                                           |
| ------ | ------------------------------------------------------------------------------------------- |
| 管理员账号  | `admin`（`built-in` 组织，platform admin + `all` 租户 scope）                                      |
| 开发哨兵口令 | `Guliang@Dev2026`                                                                              |
| 强制改密   | `user_credentials.need_update_password = true`                                              |
| 生效前提   | 先导入种子（服务启动 `-seed` 或 `migrate up --seed`）；裸启动不写入任何管理员凭据                                     |
| 覆盖规则   | 设置 `BOOTSTRAP_ADMIN_PASSWORD` 后执行 `migrate up --seed` 或服务启动 `-seed`：环境口令替换哨兵，用户自定义的非空哈希不被覆盖 |
| 生产边界   | `APP_ENV=production` 且执行迁移/播种时检测到哨兵则失败（必须注入 Secret 口令）；staging 由策略禁止，代码不拦截                  |

禁止把该口令用于 staging/production；禁止把它写入日志、API 响应或前端构建产物。

## 4. 能力与工作流

### 4.1 能力矩阵

| 能力          | 触发信号             | 先读                                                         | 执行步骤                                                                      | 最小验证                                                                            |
| ----------- | ---------------- | ---------------------------------------------------------- | ------------------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| Schema/迁移变更 | 新增表/列/索引/约束      | `contracts/schema/*.yaml`、ADR-022、`scripts/gen_schema.py`  | 改声明 → 生成 V{N} 与回滚 → 更新快照 → 重生成四方言                                         | `check-migrations.sh`、`check-schema-parity.py`、`check-generated-zero-diff.sh`   |
| 种子变更        | 内置组织/管理员/目录/测试数据 | `db/seeds/V1…sql`、本文件 §2 不变量 6                                 | 改 V1 → `sync-seed-mirror.sh` → 隔离库重放两次 → 启动组合回归                           | `check-migrations.sh`、`validate_schema_replay.sh`、`verify_startup_scenarios.sh` |
| 后端领域/接口     | 新端点、新用例、新仓储      | 目标域 `domain/app/infra/transport` 现有实现                      | Domain 端口 → App 用例（事务/审计/Outbox） → Infra SQL → Transport + routes/OpenAPI | `go build/vet/test`、`check-layers.sh`、`check-module-boundaries.sh`、`check-openapi-contract.sh`               |
| 前端页面/表单     | 新页面、表单/选择器/宽度/帮助提示 | `web/src/pages` 同族页面、`shared/ui/ResourceFormPage.tsx`、`docs/design/frontend/console.md` §8 | Controller/View 分离 → 语义宽度类 → 复用选择器 → i18n/help → registry；写操作必须可提交、可反馈、可刷新 | `pnpm --dir web typecheck/lint/format:check/test/build`、`check-frontend-coverage.py`、`gen_frontend_registry.py --check`、`check-i18n-keys.py`、`check-ui-wiring.py`、`check-form-detail-patterns.py --strict` |
| 全量交互/帮助审查 | 全页面遍历、按钮/提示/placeholder 审计 | `.trae/documents/` 最新交互清单、`web/src/shared/i18n/help/descriptions.json` | 运行 `audit_frontend_interactions.py` → 按路由/模块逐项判定 → 修复真实断点 → 更新清单状态；帮助源经 `gen-help-locales.py` 生成 | 清单覆盖全部页面模块、`check-i18n-keys.py`、help 生成零差异、目标组件/E2E 回归 |
| 安全/租户       | 认证、授权、跨租户、凭据     | `docs/architecture/security-architecture.md`、`docs/architecture/threat-model.md`、`tenant_resolution.go`、scopeauthorizer | 可信租户裁决 → 授权前置 → 审计嵌入 → 回归拒绝路径                                             | `check-rls.sh`、`check-credential-masking.py`、安全用例                               |
| 缺陷修复        | 复现失败、运行期 5xx、回归  | 相关模块 + 最近报告                                                | 复现 → 最小修复 → 回归用例 → 记录未验证边界                                                | 对应门禁 + 目标用例                                                                     |
| 文档/注册表治理    | 七阶段 SDLC 文档、注册表 YAML | `docs/README.md`、`docs/engineering/document-control.md`、`contracts/registries` | 改 YAML/正文 → 重新生成注册表、RTM 与数据库字典 → SDLC/链接/锚点/覆盖门禁 | `check_sdlc_docs.py`、`gen_registry_md.py`、`gen_traceability.py`、`gen_database_dictionary.py --check`、`check-doc-*` |
| 环境变量契约      | 新增/修改 `env.yaml` 变量 | `contracts/registries/env.yaml`、`scripts/gen_env_vars.py` | 改 `internal/**` 读取点与注册表 → `python3 scripts/gen_env_vars.py` 重生成 `.env.example` | `check-registry-sync.py --strict`、`check-generated-zero-diff.sh`                |
| 发布/回滚       | 部署、迁移 Job、回滚演练   | `docs/operations/{deployment,runbook,backup-and-dr,rollback,incident-response}.md` | 先迁移后应用 → 备份快照 → 观察窗口 → 回滚脚本配对；验收与发布记录分离 | `verify-docs.sh`、`docs/release/release-plan.md`、部署检查清单 |

### 4.2 调用逻辑（决策树）

1. 请求涉及 `contracts/schema`、DDL、迁移 → **Schema 流**；不要先改代码。
2. 请求涉及 `db/seeds`、内置管理员/目录 → **种子流**；禁止新增种子版本。
3. 请求涉及 `internal/transport`、`openapi`、权限点 → **API 流**；先查现有路由声明与注册表。
4. 请求涉及 `web/src/pages`、`shared/ui` → **前端流**；先找同族页面与共享壳。
5. 请求涉及认证/授权/租户/凭据/审计 → **安全流**；先确认可信租户与拒绝路径。
6. 请求是"审阅/分析/报告" → **只读流**；不改代码，只产出证据与缺口。若同一请求明确要求“审查并修复/优化”，则按已批准 spec 和授权进入修复流，审查台账写入 `.trae/documents/`。
7. 请求范围、凭据、目标环境、是否允许破坏性操作不明确 → **先提问**，不猜测执行。
8. 全仓审查或开放项复核 → 先建立 ID 台账、证据分级和风险队列，按 `docs/engineering/review-playbook.md` 执行；全页面任务还必须建立路由/模块级表单、按钮、帮助和 placeholder 清单。优先 P0/P1 与同根因兼容修复，外部依赖/产品裁决/大型能力分别登记，不以“关闭全部 OPEN”作为唯一完成标准。
9. 每批结束核对：目标回归、Go/前端适用门禁、分层/模块边界、Schema/OpenAPI/注册表/文档生成物、`CHANGELOG.md` 与未验证边界；是否提交/commit 以用户当次指令为准。
10. 帮助与 placeholder 先分类再修改：合法格式示例保留；TODO/TBD/“待补充”/无意义复述等未完成提示必须替换；业务上的“占位字段”设计器是真实功能，不得按占位文案删除。zh-CN/zh-TW/en 维护真实语义，其余语言由 help 生成器回退英语并记录未翻译覆盖。

### 4.3 启动参数（服务进程）

服务进程默认不重放迁移、不导入种子；裸启动仍校验 schema 存在性与基线完整性。重放与导入必须显式开启。

| 参数         | 作用                      | 默认                      |
| ---------- | ----------------------- | ----------------------- |
| `-migrate` | 启动前应用待执行的结构迁移（幂等）       | 取 `AUTO_MIGRATE`，未设置则关闭 |
| `-seed`    | 启动前导入种子数据；隐含 `-migrate` | 取 `AUTO_SEED`，未设置则关闭    |

- 优先级：命令行 > 显式 `AUTO_MIGRATE`/`AUTO_SEED`（`true`/`1`/`yes`/`on`） > 默认关闭；`-migrate=false` 可覆盖环境变量。
- 空库裸启动 fail-fast（`schema is empty and AUTO_MIGRATE is not enabled`）；已初始化库裸启动不重放、不导入，但仍校验结构/数据迁移账本连续、核心种子表非空与 `admin@built-in` 凭据非空，校验无法执行或任一项失败默认拒绝监听。
- 完整性边界：`BOOTSTRAP_INTEGRITY_STRICT` 默认严格；仅非生产可显式 `false`/`0` 跳过校验并告警，生产禁止关闭，不可解析值 fail-fast。校验只报告、不修复或重建账本/种子/凭据；变量语义以 `contracts/registries/env.yaml` 为准。
- 日志：`startup database switches resolved`（开关及来源 `flag`/`env`/`default`）、`database bootstrap skipped|start|finished`（finished 带 `applied_now`/`elapsed_ms`）。
- 实现：`internal/bootstrap/startup_flags.go`（解析与裁决）、`internal/bootstrap/migrate.go`（迁移执行、日志与完整性裁决）、`internal/bootstrap/integrity.go`（账本连续性、种子与管理员校验）；以函数和当前代码为准，不依赖易漂移的行号；`cmd/migrate up [--seed]` 语义不变。
- 回归：`ALLOW_SCHEMA_RESET=1 DATABASE_URL=<隔离库维护 DSN> APP_DATABASE_URL=<同库非 superuser 服务 DSN> MIGRATION_DATABASE_URL=<同库非 superuser 迁移 DSN> APP_DATABASE_ROLE=<服务角色> MIGRATION_DATABASE_ROLE=<迁移角色> bash scripts/dev/verify_startup_scenarios.sh`。`APP_DATABASE_URL`、`MIGRATION_DATABASE_URL` 与 `MIGRATION_DATABASE_ROLE` 均为脚本必填项；`APP_DATABASE_ROLE` 可省略，省略时脚本不调整其数据授权。

## 5. 边界与禁行项

- 不编辑生成物（`db/postgresql`、`schema_sql`、`openapi/openapi.yaml` 生成段、前端契约 TS、`docs/generated`）。
- 不把过程报告/审计快照写入 `docs/` 根目录；过程证据写入 `.trae/documents/`（门禁 `scripts/check-docs-root.py`）。`docs/release/test-report` 等正式测试、验收和发布记录属于受控交付物，不受此限；`docs-archive/` 只允许只读查阅，不得修改或作为当前事实源。
- 不新增种子版本，不在种子中写结构 DDL，不把 `AUTO_SEED` 用于生产。
- 不让服务启动默认重放/导入：裸启动执行 schema 存在性与基线完整性校验；重放与导入必须显式 `-migrate`/`-seed` 或环境变量开启。
- 不在 `app/transport/domain` 写 SQL；不跨层 import；不绕过 `UnitOfWork` 事务。
- 不跳过 hooks/门禁（`--no-verify`）；不推送远端；不执行 `git reset --hard`、`push --force`、删除开发库等破坏性操作。
- 不在日志、响应、测试快照中暴露凭据；不把真实密钥写进 `.env` 提交。
- 不为了让测试通过而放宽门禁基线；基线调整必须写 `CHANGELOG` 并附证据。
- 除非另行显式指令，不得在代码落地国家网络身份认证（NCI）能力（`internal/`、`web/src/`、`db/`、`contracts/schema/`、`openapi/`、`contracts/registries/` 中的端口、适配器、表、路由、注册表条目与前端入口均属代码落地；规划边界见 `docs/design/auth/authentication.md` §7 与 §11）。

## 6. 验证矩阵（按变更类型取最小集）

```bash
# 通用（python 门禁依赖先装：清单唯一来源 scripts/requirements.txt）
python3 -m pip install -r scripts/requirements.txt
go build ./... && go vet ./... && go test ./...
# 真实 PG 集成测试：POSTGRES_TEST_DSN 必须指向新建的隔离库；SetupPostgres 会重放
# V1，部分用例会 TRUNCATE 全部业务表。多个包共享同一 DSN 时必须 -p=1 串行执行，
# 禁止并行重放同一库；先用 SELECT current_database() 核对目标，禁止指向开发库。
# 服务 DSN 另受 DB_DSN > POSTGRES_DSN > DATABASE_URL 优先级与根 .env 注入影响，
# 隔离启动须显式清空未使用的高优先级变量并核对启动日志中的数据库名。
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
bash scripts/check-migrations.sh

# 种子/迁移（下列 DATABASE_URL 必须指向隔离库，勿指向开发库）
export DATABASE_URL='postgres://.../guliangiam_seed_audit'
bash scripts/sync-seed-mirror.sh
ALLOW_SCHEMA_RESET=1 BOOTSTRAP_ADMIN_PASSWORD='...' \
  bash scripts/dev/validate_schema_replay.sh
go run ./cmd/migrate up --seed -dsn "$DATABASE_URL"

# 服务启动的显式开关（默认关闭；-seed 隐含 -migrate，命令行优先于环境变量）
# DATABASE_URL 继续指向上面的隔离库。
go run . -migrate
go run . -migrate -seed

# 四场景回归（隔离库：空库拒绝 / 已初始化库跳过 / 仅重放 / 重放+导入）
ALLOW_SCHEMA_RESET=1 DATABASE_URL=postgres://operator@.../guliangiam_startup_verify \
  APP_DATABASE_URL=postgres://guliangiam@.../guliangiam_startup_verify \
  MIGRATION_DATABASE_URL=postgres://guliangiam_migrator@.../guliangiam_startup_verify \
  APP_DATABASE_ROLE=guliangiam \
  MIGRATION_DATABASE_ROLE=guliangiam_migrator \
  bash scripts/dev/verify_startup_scenarios.sh

# 前端
pnpm --dir web typecheck && pnpm --dir web lint && pnpm --dir web format:check
pnpm --dir web test --run && pnpm --dir web build

# 文档/生成物全量（只检查，不改写生成物）
python3 scripts/gen_registry_md.py --check && python3 scripts/gen_traceability.py --check && python3 scripts/gen_database_dictionary.py --check && python3 scripts/check_sdlc_docs.py --root docs
SQL_CHECK_DSN=postgres://... RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh
```

E2E（需要真实后端 + 隔离库 + 显式测试限流覆盖）：

```bash
CI= VITE_API_TARGET=http://localhost:8001 ENABLE_E2E=true \
E2E_USERNAME=admin E2E_PASSWORD='<测试口令>' \
pnpm --dir web e2e:pw --project=viewport-1440 --workers=2
```

## 7. 当前记忆与开放项

- 数据库方言的能力边界与开放项状态以 `contracts/registries/open-items.yaml` 为准。早期 `OPEN-API-35/36/37/73/74` 关闭不等于 MySQL 全能力等价；`OPEN-API-105`、`OPEN-API-106` 仍约束组合根覆盖、调度、跨租户矩阵与 Outbox 故障恢复。GaussDB/openGauss、KingbaseES 属于 PG 复用部分适配，真实实例兼容未核实，冻结与复验条件见 `OPEN-API-112`。不得仅凭 DDL 可生成或进程可启动宣称生产可用。
- known-red 基线见 `contracts/registries/known-red.yaml`；不得静默提高基线。
- ADR-023（多方言边界）、ADR-031（MySQL 审计链边界）、ADR-022（声明式 Schema/迁移）。
- 开发引导口令规则见 §3；种子哨兵检测与 `BOOTSTRAP_ADMIN_PASSWORD` 覆盖逻辑在 `internal/bootstrap/migrate.go`。
- 种子 data-enrich V2 边界见不变量 6 例外口径：演示个人信息已替换为合成占位值（`OPEN-API-88` 已关闭），V2 文件此后不可变；再次改写属破坏性操作，须另行显式批准。
- 启动参数与完整性边界（`-migrate`/`-seed`、`BOOTSTRAP_INTEGRITY_STRICT`、优先级与日志）见 §4.3；重放/导入默认关闭，`cmd/migrate` 仍是运维迁移入口。
- NCI 边界：国家网络身份认证（NCI）仅为规划态需求与设计（`AUTH-077`～`AUTH-080`，见 `docs/design/auth/authentication.md`）；未获外部依赖与同批批准前，`internal/`、`web/src/`、`db/`、`contracts/schema/`、`openapi/`、`contracts/registries/` 不落地端口、适配器、表、路由、注册表条目或前端入口（除非另行显式指令）。

## 8. 交接/报告模板

```markdown
## 变更
- 范围：
- 涉及文件：
- 数据/接口/文档影响：

## 证据
- 命令与结果：
- 失败用例与修复：
- 未验证边界：

## 风险与下一轮
- 遗留项（登记编号）：
- 建议下一轮：
```
