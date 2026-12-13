---
doc_id: GL-IAM-ENG-007
title: GuliangIAM 开发规范
version: 1.0.1
status: draft
owner: 研发负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ENG-001
downstream:
- GL-IAM-TST-001
related:
- AGENTS.md
- docs/engineering/development-environment.md
- docs/engineering/configuration-management.md
- docs/engineering/coding-and-review.md
- docs/engineering/ci-cd-and-quality-gates.md
- docs/requirements/README.md
- docs/architecture/security-architecture.md
- docs/database/persistence-portability.md
- contracts/schema
- contracts/registries
- openapi/openapi.yaml
- scripts/check-layers.sh
- scripts/check-errors.py
- scripts/check-rls.sh
- scripts/check-credential-masking.py
- scripts/check-openapi-contract.sh
- scripts/check-frontend-coverage.py
- scripts/check-form-detail-patterns.py
- docs/adr
classification: internal
---

# GuliangIAM 开发规范

**文档版本**：V5.1（文档集基线；单文档版本见上方元数据与版本表）

**适用团队**：全体后端、前端、测试、DBA、DevOps、安全与发布角色

**文档状态**：评审稿；批准人及生效日期以正式评审记录为准

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 / V5.0 | 2026-12-13 | 研发负责人、架构负责人 | 按七阶段 SDLC 重建工程不变量、开发流程和门禁索引 | 待评审 |
| 1.0.1 / V5.1 | 2026-12-13 | 架构负责人 | 对齐审查手册迁移、数据库开放项和最新文档入口 | 待评审 |

## 1. 规范定位与权威顺序

本规范规定 GuliangIAM 的后端、前端、数据库、接口、测试、提交和评审基线。具体操作见 [ENG-003](engineering/development-environment.md)、[ENG-004](engineering/configuration-management.md)、[ENG-005](engineering/coding-and-review.md) 和 [ENG-006](engineering/ci-cd-and-quality-gates.md)。

不同事实按来源裁决：

| 事实类型 | 权威来源 |
|---|---|
| 表、列、索引、约束、RLS、迁移 | `contracts/schema/*.yaml` 及 ADR-022；DDL、迁移、字典和前端结构类型是生成物 |
| 路由、权限、错误、事件、环境变量、开放项 | 路由声明与 `contracts/registries/*.yaml`；OpenAPI 由声明生成 |
| 架构与安全决策 | `docs/architecture/`、`docs/adr/`、`docs/database/` 与 `docs/design/` 中经评审的设计 |
| 当前运行行为 | 源码、配置和真实测试证据；代码存在不等于测试通过或外部系统已验收 |
| 发布与验收状态 | 实际命令记录、目标环境证据、审批和签署，不来自规划文档或历史摘要 |

文档不得维护第二份全量路由、错误码、环境变量、表字段或可生成计数。发现冲突时先判断事实类型，再修正权威源、生成物和必要治理文件，不能只改叙述使其看起来一致。

## 2. 开发工作流

1. 明确关联 REQ、AC、OPEN 或缺陷，确认授权范围、兼容性和是否涉及破坏性 API、Schema、安全默认值或共享环境。
2. 阅读同域实现、对应 ADR、契约和开放项；跨租户、支付、密钥、迁移和协议改动先明确异常路径。
3. 按“声明/注册表 → domain 端口 → app 用例与事务 → infra 适配 → transport/路由 → 前端与 i18n → 测试”的顺序实施。
4. 运行目标测试和适用门禁，核对生成物零差异；不要运行与任务无关的破坏性脚本或全量数据库重置。
5. 提交前检查 diff、敏感信息、兼容性、文档和回滚方案；提交与合并以用户授权和仓库流程为准。

未明确授权时，删除或重命名 API、AC/需求/菜单/i18n key、改变安全默认值、重开已关闭决策、写生产或共享开发库，必须另行确认。

## 3. 后端分层与模块化

依赖方向为 `transport → app → domain`，`infra` 实现 domain 端口并由 `bootstrap` 组合，`platform` 提供横切能力。禁止：

- `domain` import `app`、`infra`、`transport`；
- `app` import 具体 `infra` 或 `transport`；
- `transport` 直接执行 SQL 或绕过应用用例；
- 绕过 UoW 自行提交、回滚或跨事务复用仓储；
- IAM 核心 UoW 反向依赖 AI/Commerce，或绕过 ADR-039 的上下文边界直接访问他域数据。

业务 SQL 仅位于 `internal/infra/**`，以及分层规范明确豁免的平台维护作业。`app`、`transport`、`domain` 的非测试 SQL 字面量保持零基线。新增跨域调用优先使用明确端口、应用服务或事件，不以“同仓编译通过”替代模块评审。

门禁：`bash scripts/check-layers.sh`、`bash scripts/check-module-boundaries.sh --strict`、`bash scripts/check-data-flow.sh`。

## 4. 错误处理与协议响应

- 应用错误的返回、包装和分类统一使用 `internal/platform/errors`；保留 `%w` 和可定位上下文，禁止丢失原因或自造无状态错误类型。
- 管理面和认证面应用错误只经 `route.WriteError`；OAuth 使用 `WriteOAuthError`/`WriteProtocolError`/`WriteResourceError`，SCIM 使用 `WriteSCIMError`/`WriteSCIMErrorWithType`，不得混用响应契约。
- 错误码及其 HTTP 状态、协议命名空间以 `contracts/registries/errors.yaml` 与 `internal/platform/errors/errors.go` 为准，不在本规范复制全量错误表。
- 对外错误不包含 SQL、堆栈、内部地址、秘密或不必要的资源存在性信息；内部日志通过 request ID 关联，不对客户端泄露内部细节。
- 400 与 422、401 与 403、404 与跨租户隐藏、409、412、428、429 的使用遵循当前 API 契约；不得为了前端方便把所有失败改成 200 或统一 400。

门禁：`python3 scripts/check-errors.py`、`bash scripts/check-openapi-contract.sh`，并按域执行协议契约测试。

## 5. 数据库、SQL 与迁移

### 5.1 声明和迁移

结构变更只修改 `contracts/schema/*.yaml`，随后运行 Schema 生成器、迁移快照、回滚和字典相关流程。禁止手改 `db/postgresql/*.sql`、`internal/bootstrap/schema_sql/*.sql`、`db/rollback/*.sql` 和前端生成类型。

已应用迁移及校验和不得修改；`db/seeds/V1__guliangiam_seed_init.sql` 是唯一人工种子源，禁止新增种子版本。data-enrich V2 是不可变历史例外，不得再编辑。种子修改后运行 `bash scripts/sync-seed-mirror.sh`，并在隔离库验证幂等重放和启动完整性。

服务默认不重放迁移、不导入种子；只有 `-migrate`、`-seed` 或显式 `AUTO_MIGRATE`/`AUTO_SEED` 才执行，`-seed` 隐含 `-migrate`。生产迁移和回滚按 OPS runbook 显式执行，不依赖每次启动。

### 5.2 SQL 与并发

- 所有 SQL 使用参数绑定；动态排序、列名和表名必须经过允许列表。
- 列表必须分页并限制页大小；批量清理和过期回收必须分批、幂等、可续跑。
- 写操作评估 revision/CAS、幂等键、唯一约束、锁和影响行数；影响行数为 0 时区分不存在、跨租户和并发冲突。
- 业务写入、审计和 Outbox 需要原子性时使用同一事务和现有嵌入函数；外部调用不得被包进长事务。
- 多方言 SQL 在 infra 内隔离。PostgreSQL RLS 不能替代所有显式组织条件；MySQL 必须显式过滤 `organization_id`，其能力边界不能由 PG 测试外推。

门禁：`bash scripts/check-migrations.sh`、`bash scripts/check-db-conventions.sh`、`bash scripts/check-sql-portability.sh`、`python3 scripts/check-sql-columns.py`、`python3 scripts/check-schema-parity.py`，以及隔离库 SQL runtime/RLS 测试。

## 6. 租户、授权与安全

### 6.1 可信上下文

请求 query、body、header 或 path 中的 `organizationId` 不是可信授权依据。handler 使用 `authtransport.TrustedOrganizationID` 或 tenantctx；仓储执行显式组织过滤，PG 事务设置租户 GUC，无上下文时 fail-closed。

授权依次验证认证主体、API 权限、可信租户、组织子树/scope、ReBAC/对象关系和业务状态。Casbin 错误、主体不明确、ReBAC 故障或必需 scope/票据缺失必须拒绝；自助和公开端点只能有明确登记的例外。跨租户资源尽量表现为不可发现，拒绝事件按审计契约记录。

### 6.2 输入、外部依赖与审计

所有输入和外部回调均不可信：验证 schema、大小、分页、重定向 URI、签名、issuer/audience、时效、重放、金额/币种、网络目标和重定向。SSRF、路径穿越、上传、反序列化和模板执行按安全设计检查。

认证失败、授权拒绝、跨租户尝试、凭据和密钥操作、审批、支付、导出及重要配置变更必须按事件和审计注册表留痕。需要同事务保证时，审计与 Outbox 随业务数据一起提交；不得静默丢弃审计错误。

门禁：`bash scripts/check-rls.sh`、安全/跨租户测试、`go test ./internal/platform/scopeauthorizer` 及相关域拒绝路径用例。

## 7. 凭据与敏感数据

- 不提交固定生产密钥、真实凭据、真实个人信息或可用第三方账户；测试只使用一次性假值和合成数据。
- 密码、恢复码、client secret 等按既定算法单向哈希；可逆凭据使用批准的字段加密、KMS/HSM 和密钥版本。
- 读接口不得返回明文秘密，使用 `XxxSet` 与 `XxxMasked` 等脱敏投影；更新时空值/未修改语义必须明确。
- 日志、异常、审计 diff、Outbox、追踪、URL、前端存储和测试快照不得泄露秘密、完整 DSN、Cookie、Authorization 或不必要的个人数据。
- 密钥轮换必须保留旧密文解密和旧令牌验证所需的重叠窗口，并验证多副本一致性；生产临时签名密钥或软件 KEK 逃生开关只能按正式风险批准使用。

门禁：`python3 scripts/check-credential-masking.py`，并人工检查新增日志、DTO、 fixture 和错误响应。

## 8. API、OpenAPI 与事件

路由、方法、认证、权限、请求/响应 DTO 和错误映射必须一致。新增或变更 API 时同步路由声明、OpenAPI、权限注册表、前端 client/生成类型和契约测试；删除或重命名已发布 API 需要单独授权及兼容/弃用方案。

统一遵守当前契约中的 JSON 命名、时间、分页、排序过滤、PATCH merge、批量逐项结果、幂等键、ETag/If-Match、revision 和限流响应头。管理面幂等中间件的挂载范围以当前路由为准，协议握手和回调不得强行套用不适用的管理面要求。

事件名、版本、载荷和敏感字段以 `contracts/registries/events.yaml` 为准。消费者按 at-least-once、重复、乱序、延迟和部分失败设计；不得宣称所有跨系统流程天然同事务或恰好一次。

门禁：`python3 scripts/gen_openapi.py --check`、`bash scripts/check-openapi-contract.sh`、`python3 scripts/check-api-params.py`、`python3 scripts/check-permission-keys.py`。

## 9. 前端与交互

- 技术栈和版本以 `web/package.json` 为准；开发端口固定为 7101，后端默认 8000，`VITE_API_TARGET` 可覆盖代理目标。
- 页面按 Controller/View 方向组织，服务端状态使用 TanStack Query；query key 包含租户、资源、筛选、分页和版本相关上下文，切换后防止旧响应回写。
- API 路径集中在 `shared/api/paths.ts`，结构类型使用生成物，i18n 键和帮助文本进入权威源；禁止硬编码 `/api/v1` 和散落的新词典。
- 写操作必须可提交、可反馈、可重试且防止重复提交；成功后刷新相关查询，失败保留输入并呈现字段/ request ID / Retry-After 等适用信息。
- 批量和部分失败逐项展示；资源 ID、revision、最新状态和选择范围必须核对，不能把部分成功显示为全部成功，也不能把当前页合计显示为全量汇总。
- 路由和按钮权限只是体验控制，后端授权不可省略；401、403、强制改密、409、412、428、429 按统一 HTTP 层和页面规则处理。
- 表单、详情、窄屏、键盘、焦点、对比度和加载/空/错误状态遵守共享组件与交互规范；zh-CN、zh-TW、en 保持真实语义，其他语言回退状态如实记录。

门禁：`pnpm --dir web typecheck|lint|format:check|test|build`、`python3 scripts/check-frontend-coverage.py`、`python3 scripts/check-ui-wiring.py`、`python3 scripts/check-form-detail-patterns.py --strict`、`python3 scripts/check-i18n-keys.py`。

## 10. 测试与质量证据

测试分层包括单元、仓储/契约、真实数据库集成、API/安全、前端组件、浏览器 E2E、协议/外部系统互操作、性能与恢复演练。每个需求按风险覆盖正常流、异常流和边界，并建立 `REQ → AC → TEST/证据 → 缺陷/OPEN` 关联方法。

真实 PostgreSQL 测试使用新建隔离库；共享 DSN 时 `-p=1` 串行，禁止指向开发库。MySQL、国产数据库、Redis 多实例、外部支付/IdP/KMS/AI 和生产部署分别取证，不得相互替代。

CI 的 Go 总覆盖率门槛为 `./internal/...` 的 **38%**，不是全仓或前端统一覆盖率。前端路由/菜单闭合检查也不是代码覆盖率。测试报告只记录实际执行的命令、提交、环境、退出码和结果；未执行项写未验证及原因，不得把历史 PASS 复制为当前结论。

详见 [TST-001](testing/test-strategy.md)、[TST-002](testing/test-plan.md)、[TST-003](testing/test-case-matrix.md) 和 [TST-004](testing/test-report.md)。

## 11. 提交、评审与例外

提交信息采用约定式提交，scope 使用实际域；一个提交聚焦一个可解释的变更。不得提交秘密、本地环境文件、无关格式化、调试残留、临时数据库或生成漂移。是否 commit 由用户当次指令决定，禁止擅自推送、强推、跳过 hooks 或改写共享历史。

评审至少检查：需求与 AC、异常和边界、分层和模块、可信租户与对象授权、SQL 和迁移、秘密与日志、事务/幂等/并发、API 兼容、前端真实反馈、测试证据、配置和回滚。高风险域由相应安全、架构、DBA、SRE 或产品角色参与。

门禁失败不得通过删除断言、放宽全局基线、`--no-verify` 或伪造开放项状态规避。例外必须记录范围、原因、风险、到期时间和补偿控制；开放项只有在实现、测试或正式裁决满足 `close_condition` 后才能关闭。

## 12. 特定边界

除非另行显式批准，不在 `internal/`、`web/src/`、`db/`、`contracts/schema/`、`openapi/` 或注册表中落地国家网络身份认证（NCI）的端口、适配器、表、路由、条目或前端入口；当前仅保留规划设计。

AI、Commerce、IGA、ReBAC、Workload 和外部协议的“存在入口”不等于全部生产能力已验收。发布说明必须按 `open-items.yaml` 和真实测试证据描述限制，不把 Dummy 支付、mock 上游、未配置 KDC、固定策略 stub 或页面按钮宣传为完整外部能力。
