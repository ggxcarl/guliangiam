---
doc_id: GL-IAM-ENG-005
title: 编码规范、变更设计与评审清单
version: 1.0.0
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
- docs/GuliangIAM-开发规范.md
- docs/architecture/security-architecture.md
- docs/database/persistence-portability.md
- contracts/registries/errors.yaml
- contracts/registries/permissions.yaml
- contracts/registries/events.yaml
- scripts/check-layers.sh
- scripts/check-module-boundaries.sh
- scripts/check-errors.py
- scripts/check-naming.sh
- scripts/check-data-flow.sh
- docs/adr/ADR-018-unified-idempotency.md
- docs/adr/ADR-032-frontend-controller-view-separation.md
- docs/adr/ADR-039-iam-bounded-contexts-control-plane.md
classification: internal
---

# 编码规范、变更设计与评审清单

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 研发负责人、架构负责人 | 重组分层、命名、安全、API、前端、测试、提交和评审要求，引用机器可读门禁 | 待评审 |

## 1. 基本原则

变更应先满足可验证的业务行为和安全边界，再追求抽象与风格。优先复用同域现有模式和共享组件，做与任务相称的最小修改；不借缺陷修复重写无关模块，不为让测试通过而删除断言、放宽租户条件或提高已知红线。

机器事实源优先于本文：表和字段看 `contracts/schema/`，路由与权限看路由声明及 `contracts/registries/`，错误码、事件、环境变量和开放项看对应 YAML。本文只规定工程判断和评审方法，不复制全量清单。

## 2. 分层、模块与依赖方向

### 2.1 后端依赖

```text
transport → app → domain
     └────────→ infra（由 bootstrap 组合）
platform 提供横切能力；bootstrap 是组合根
```

- `domain` 定义实体、值对象、状态机、仓储端口和 UoW，不 import `app`、`infra`、`transport`。
- `app` 编排用例、事务、授权后的业务规则、审计和 Outbox，不 import 具体 infra 或 transport。
- `infra` 实现 PostgreSQL、MySQL、协议、KMS、消息和外部适配器；业务 SQL 只允许位于 `internal/infra/**` 及规范明确豁免的平台维护作业。
- `transport/http` 负责 DTO、输入绑定、协议错误映射和可信上下文获取，不直接写 SQL，不把客户端传入的租户字段当成授权依据。
- `bootstrap/wire_*.go` 负责依赖装配，不在业务函数中临时创建全局数据库、HTTP client 或 worker。

IAM 核心 UoW 不得反向依赖 AI/Commerce；三个上下文的端口和事务边界按 ADR-039 与现有扩展接口维护。跨上下文调用通过明确的应用接口或事件，不直接访问他域表和仓储。

必跑检查：

```bash
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
bash scripts/check-data-flow.sh
```

新增 import、跨域表访问或端口方法时，同时检查模块边界和接口实现；不能只让包编译通过。

### 2.2 事务与一致性

- 一个用例需要原子写入业务记录、审计和 Outbox 时，使用同一 UoW/事务及 `auditoutbox` 的现有嵌入方式；序列化或审计失败必须使事务回滚。
- 不为外部 HTTP 调用、消息等待或长耗时文件处理持有数据库事务。跨系统步骤通过状态机、Outbox、重试、对账或补偿恢复。
- 管理面 POST/PATCH 的幂等要求按 ADR-018 和当前中间件执行；key、请求指纹、主体、租户、路径和方法共同界定同一请求。
- 带 `revision` 的资源更新使用条件更新并检查影响行数；不得先读后无条件覆盖。并非所有实体都已有 revision，新增并发控制时按 Schema 与 API 契约补齐，不能声称共享中间件已解决所有丢失更新。
- Outbox 至少是投递语义；消费方仍需处理重复事件、租约回收和未知提交结果，不能把“有 SKIP LOCKED”理解为端到端恰好一次。

## 3. 命名、类型与代码风格

### 3.1 Go

- 包名使用简短、小写、与目录职责一致的名称；文件名沿用同域的 `service.go`、`handler.go`、`repository.go`、`*_test.go` 模式。
- 导出标识符使用准确的业务名称，避免 `Manager`、`Helper`、`Data` 等无边界后缀；错误变量、接口和构造函数遵循现有 Go 惯例。
- 上下文参数通常为第一个 `context.Context`，不得存入结构体长期持有；时间显式传递，测试使用可替换 clock。
- 错误处理保留原因和堆栈所需上下文，使用 `internal/platform/errors` 的分类、包装和状态映射；禁止丢弃 `%w`、重复造无状态错误类型或向客户端暴露内部错误。
- 禁止忽略未检查的关闭、回滚、序列化和外部响应错误；确有理由忽略时保持局部且注释说明安全影响。
- 使用 `gofmt`、`goimports`，并通过 `scripts/check-naming.sh` 与 `golangci-lint` 的当前增量规则。不得用全仓格式化掩盖无关变更。

### 3.2 TypeScript / React

- 页面位于 `web/src/pages/<域>/`，共享 API、UI、i18n 和生成类型位于 `web/src/shared/`，会话、导航和主题等 feature 状态位于 `web/src/features/`。
- 新页面按 ADR-032 分离 Controller 与 View：数据请求、mutation、权限和页面状态放在 controller/hook，展示组件保持可测试；不要求无关旧页面在同一修复中全部重写。
- 组件、hook、类型和文件采用现有 PascalCase/camelCase 约定；API 字段与后端 DTO 的 snake_case/camelCase 映射以生成类型和契约为准，不在页面私自改名。
- 服务端状态优先由 TanStack Query 管理，租户、筛选和资源 ID 必须进入 query key；Zustand 只管理适合客户端共享的状态，不复制一份易过期的服务端列表。
- URL 路径统一经 `shared/api/paths.ts`，禁止在页面散落 `/api/v1` 字面量；文案使用 i18n key，帮助文本进入既定权威源。
- 通过 `pnpm --dir web typecheck`、`lint`、`format:check`；无障碍、表单和详情页同时遵守共享模式检查。

## 4. 安全、租户与数据访问

### 4.1 认证、授权与可信租户

每次请求都要回答四个问题：主体是谁、可信租户是什么、是否有功能权限、是否有该对象/范围的权限。

- 使用 `authtransport.TrustedOrganizationID`、tenantctx 或等价的已验证上下文；query/body/header/path 中的 `organizationId` 只能作为待解析目标，不能直接信任。
- Casbin/RBAC 允许后仍需组织子树、scope、ReBAC、对象归属和业务状态检查；策略引擎错误、主体不明确或必需关系检查不可用时 fail-closed。
- 跨租户、模拟登录、高风险授权和敏感操作按当前 scope、票据、step-up/AAL 要求执行；未覆盖项以 `open-items.yaml` 为准，不在代码注释中宣称已完成。
- 自助端点、公开端点和协议端点必须在路由白名单中有明确理由，不得为方便测试加入公开路径。

### 4.2 SQL 与多方言

- PostgreSQL 依赖事务局部租户 GUC 和 RLS，仓储仍应准确表达组织条件；MySQL 没有同等 RLS，所有相关查询、更新、删除和批量操作必须显式带 `organization_id` 或经批准的租户谓词。
- 查询使用参数绑定，禁止拼接用户输入作为 SQL、排序字段、表名或列名；排序和过滤字段使用允许列表。
- 列表必须分页并设置上限；批量删除、清理和过期回收使用 LIMIT、批次和幂等条件，禁止无界全表操作。
- 新 SQL 同时检查 PG/MySQL 可移植性、列漂移、索引、软删除、revision 和生命周期。方言差异在 infra 适配层解决，不向 domain/app 泄漏驱动细节。
- 结构变更只改声明层并生成迁移；已应用迁移、data-enrich V2 和校验和不得修改。

### 4.3 敏感数据、日志与审计

- 密码、恢复码和 client secret 使用既定单向哈希；可逆 Provider/渠道密钥使用字段加密和密钥版本，禁止明文落库。
- 读模型和 DTO 对凭据返回 `XxxSet`/`XxxMasked`，编辑时空值通常表示“不修改”，具体语义按 API 契约；不得借更新响应回传旧秘密。
- 日志、错误、审计 diff、事件、追踪和测试快照不记录口令、令牌、Cookie、完整 DSN、私钥、支付敏感数据或不必要的个人信息。
- 认证失败、授权拒绝、跨租户尝试、密钥操作、审批、支付、导出和重要配置变更按事件注册表和审计要求留痕；审计失败是否阻断业务由该用例的安全等级决定，不得静默吞错。

## 5. API、协议与异步事件

- 管理 API、OAuth/OIDC、SAML、CAS、SCIM、AI 数据面使用各自正确的响应和错误写入函数；不得把管理面统一错误结构强加到协议回调。
- 新增或修改路由、方法、权限、请求/响应字段、错误码和枚举时，同步路由声明、OpenAPI、注册表、前端生成类型和契约测试。
- 校验输入长度、类型、枚举、分页、时间窗、重定向 URI、回调 URL、上传大小和 Content-Type；外部 URL 还要考虑 SSRF、重定向和私网限制。
- 时间、JSON 命名、ETag/If-Match、412/428/409、422/400、批量逐项结果、PATCH merge 和分页语义以当前开发规范根文件及 OpenAPI 为准，不另创局部方言。
- Webhook、支付回调、SAML/OIDC、SCIM/LDAP、DNS 和 AI 上游均视为不可信输入，验证签名/来源、受众、时效、重放、金额或权限，再更新业务状态。
- 事件名、版本、载荷和敏感字段以 `contracts/registries/events.yaml` 为准；消费者必须能处理重复、乱序、延迟和失败重试。

## 6. 前端交互与可访问性

- 写操作提交中禁用重复提交并展示进行中状态；成功后使相关列表、详情、权限和统计 query 失效，核对返回 ID、revision 和最新状态。
- 失败保留用户输入，展示可理解的字段错误、request ID、Retry-After 或重试入口；401、强制改密、403、409、412、428、429 不得都按普通网络错误处理。
- 批量操作明确选择范围和数量，逐项报告成功、失败和跳过；部分失败不得汇总为全部成功，当前页合计不得冒充服务端全量汇总。
- 切换租户、组织、筛选或分页时取消或隔离旧响应，避免短暂显示上一上下文数据；权限变化后同时更新路由和按钮状态，但不能代替后端授权。
- 表单标签、帮助、必填和错误提示可被辅助技术识别；键盘可达、焦点顺序、对比度和窄屏布局按共享 UI 与 a11y 检查执行。
- zh-CN、zh-TW、en 维护真实语义，其他语言的回退状态必须如实记录；键存在不代表完成人工翻译。

## 7. 测试与证据要求

每个行为变更至少覆盖与其风险相称的正常流、异常流和边界：

| 变更类型 | 必要证据 |
|---|---|
| 业务用例 | 成功、校验失败、状态冲突、未找到/无权限、重复请求、事务回滚和审计 |
| 租户与授权 | 同租户允许、跨租户读写拒绝、伪造组织、无权限、scope/ReBAC 失败和策略引擎异常 |
| 数据库 | 仓储测试、租户谓词、迁移/回滚；PG RLS 或 MySQL 显式隔离分别取证 |
| 并发/异步 | 重复消息、租约、revision、乱序、重试、部分失败和恢复后的幂等 |
| 前端 | 组件/控制器测试覆盖加载、空、错误、提交、成功刷新、部分失败和上下文切换；关键旅程补 E2E |
| 外部协议/渠道 | 对应版本的签名、重放、回调、超时和真实沙箱/对端证据；mock 不能替代互操作 |

测试必须断言可观察结果，而不只是函数被调用。缺陷修复先写能复现问题的回归测试；无法自动化时记录人工步骤、环境和结果。覆盖率只作为辅助，禁止通过排除核心包、空测试或只测 getter 提高百分比。详见 [TST-001](../testing/test-strategy.md)。

## 8. 提交、分支与变更说明

提交信息采用约定式提交，例如 `feat(auth): ...`、`fix(users): ...`、`test(...)`、`docs(...)`；类型和 scope 应反映实际变更。提交前自行审阅 diff，不提交密钥、本地环境文件、无关格式化、调试输出、测试残留数据库或临时报告。本代理契约不要求在文档任务中执行 commit，是否提交由用户当次指令决定。

变更说明至少包含：

- 业务/安全动机及关联 REQ、AC、OPEN 或缺陷；
- 关键设计取舍、事务/租户/兼容性影响；
- Schema、API、权限、配置、事件和迁移变化；
- 实际执行的命令、结果和未验证边界；
- 回滚方式、配置/密钥依赖和需要协同发布的组件。

## 9. 评审流程与检查清单

评审人应覆盖对应域技术负责人；安全、Schema、迁移、支付/计量、AI 数据面、跨模块边界和高风险运维变更需要相应专业角色参与。作者先完成自检并提供证据，评审意见区分阻塞、建议和疑问；阻塞项关闭后再合并，不在评论中以“后续再补”代替当前 P0 安全修复。

### 9.1 正确性与兼容性

- 需求和 AC 是否可验证，正常、异常、边界是否齐全？
- 是否改变已发布 API、错误码、枚举、状态、数据库或事件语义？是否获得所需授权并提供迁移/兼容方案？
- 空值、零值、分页上限、重复提交、并发修改、超时、取消和部分失败是否处理？
- 是否存在 N+1 查询、无界重试、大事务、内存全量加载或资源泄漏？

### 9.2 安全与数据

- 可信租户、对象授权、scope、CSRF、认证和 fail-close 是否在服务端生效？
- 所有读写和批量 SQL 是否带正确租户条件，RLS/MySQL 差异是否分别验证？
- 秘密是否可能出现在 DTO、日志、审计、异常、URL 或前端包？
- 外部输入、回调、重定向、文件和网络目标是否验证？审计与 Outbox 是否同事务或有明确补偿？

### 9.3 可维护性与交付

- 依赖方向、命名、模块边界和现有模式是否一致？是否引入重复事实源？
- 声明层、注册表、生成物、OpenAPI、i18n 和文档是否同步？
- 测试是否真正断言风险，失败日志能否定位 request ID 和目标资源？
- 发布顺序、配置差异、迁移/回滚、监控和告警是否明确？
- 是否修改了生成物、已冻结迁移、种子 V1 或 data-enrich V2 而未遵守专门授权？

## 10. 豁免与例外

门禁失败不得通过 `--no-verify`、删除检查、放宽全局基线或伪造登记来规避。确需豁免时，必须说明范围、原因、风险、到期时间和补偿控制，并按 `CHANGELOG.md`、`known-red.yaml` 或 `open-items.yaml` 的既定治理路径取得批准。例外只覆盖明确条目，不自动扩散到其他模块或后续版本。
