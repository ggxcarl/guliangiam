---
doc_id: GL-IAM-DES-001
title: 详细设计导航与锚点规则
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ARC-002
- GL-IAM-ARC-003
- GL-IAM-ARC-004
- GL-IAM-ARC-005
- GL-IAM-ARC-006
- GL-IAM-ARC-007
- GL-IAM-ARC-008
- GL-IAM-ARC-009
downstream:
- GL-IAM-DES-002
- GL-IAM-DES-003
- GL-IAM-DES-004
- GL-IAM-DES-005
- GL-IAM-DES-006
- GL-IAM-DES-007
- GL-IAM-DES-008
- GL-IAM-DES-009
related:
- docs/engineering/document-control.md
- docs/engineering/document-templates.md
- docs/requirements/README.md
- docs/requirements/functional.md
- docs/requirements/data.md
- docs/architecture/runtime-and-modules.md
- docs/architecture/data-flow-and-integration.md
- docs/architecture/security-architecture.md
- docs/database/README.md
- .trae/documents/sdlc-evidence/backend.md
- .trae/documents/sdlc-evidence/database.md
- .trae/documents/sdlc-evidence/frontend-delivery-history.md
- scripts/gen_traceability.py
- contracts/schema
- contracts/registries/state-machines.yaml
- contracts/registries/open-items.yaml
classification: internal
---

# 详细设计导航与锚点规则

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 建立 DES-001 至 DES-009 的域级详细设计导航、需求映射与唯一锚点规则 | 待评审 |

## 设计集的位置

详细设计把需求中的行为约束、架构中的信任边界和数据库中的持久化规则落实到模块、用例、状态、接口、事务及失败处理。它面向修改代码、编写测试和处理运行故障的工程师，不复制 OpenAPI、Schema、错误码、权限点、环境变量或状态枚举的全量清单，也不把静态代码入口写成验收结论。

本版基于 `b90e114` 和三份 SDLC 静态证据重建。证据核查时工作树存在未提交改动；本轮只新增本文档集，没有复跑 Go、前端、数据库、浏览器、外部渠道或部署测试。各文件中的 `[代码事实]` 表示当前源码存在相应入口，`[契约事实]` 表示机器可读契约有相应声明，`[目标设计]` 表示必须补齐或持续保持的设计约束，`[待确认]` 表示需要责任人提供环境、裁决或实测证据。

## 文档地图

| ID | 文件 | 域负责人 | 覆盖范围与主要需求 |
|---|---|---|---|
| DES-002 | [IAM 核心](iam/core.md) | IAM 技术负责人 | 组织、用户、组、角色、权限、应用、Provider、邀请、资源与身份目录；ORG、USER、APP、PROV、PERM |
| DES-003 | [认证与会话](auth/authentication.md) | 认证技术负责人 | 密码、验证码、MFA、WebAuthn/Passkey、QR、Face ID、社交与外部登录、步骤增强、令牌和会话；AUTH 中交互式认证及 USER 凭据 |
| DES-004 | [协议与目录集成](protocol/protocols.md) | 协议技术负责人 | OAuth2/OIDC、SAML、CAS、SCIM、LDAP、RADIUS、Kerberos、Workload 协议边界；AUTH 中协议条目、PROV、INFRA、SEC |
| DES-005 | [商业、支付与计量](commerce/commerce.md) | 商业技术负责人 | 商品、价格、计划、优惠券、订单、支付、退款、交易、订阅、对账、计量与配额；COMM、METER、ORG 套餐映射 |
| DES-006 | [AI 网关与 Agent 接入](ai-gateway/ai-gateway.md) | AI 网关技术负责人 | Provider、模型、别名、路由、密钥、配额、价格、用量、健康、MCP、Agent；关联 INFRA-016/017、METER 与新增需求缺口 |
| DES-007 | [平台基础设施](infrastructure/platform.md) | 平台技术负责人 | UoW、幂等、审计、Outbox、缓存、密钥、通知、Webhook、存储、同步器、任务与可观测支撑；INFRA、SEC、DATA、PRIV |
| DES-008 | [身份治理与企业身份](governance/identity-governance.md) | 治理技术负责人 | ReBAC、IGA/JIT/SoD/PAM、JML、B2B、Workload、风险、SSF、隐私、Actions；REBAC、IGA、B2B、WLI、RISK、PRIV、EXT |
| DES-009 | [管理控制台](frontend/console.md) | 前端技术负责人 | 路由、菜单、会话状态、服务端状态、API、权限、i18n、帮助、交互、可视化与测试；FE 及各域页面合同 |

“负责人”是内容责任角色，不代表仓库已有人员任命，也不替代 `approver`。所有文件当前均为 `draft`、`approver: null`；完成域评审、安全评审和证据核验后，才能按文档治理规则批准。

## 唯一设计锚点规则

每份分组文件在一级标题之后放置一行“设计锚点”，且全文只能出现一次。锚点值按以下规则生成：

1. 以 `docs/design/` 为根，取文件的相对路径。
2. 删除末尾 `.md`，保留子目录和连字符。
3. 例如 `iam/core.md` 的值为 `iam/core`，`ai-gateway/ai-gateway.md` 的值为 `ai-gateway/ai-gateway`。
4. 本 README 是导航文件，不设置设计锚点。正文、代码示例、YAML 和 related 字段都不得额外携带锚点标记。
5. 需求或测试需要引用某份设计时，使用该唯一值；不得在旧 `docs/design/`、代码注释或另一篇文档中复制同一锚点形成第二定义。

`scripts/gen_traceability.py` 当前固定扫描旧 `docs/design/`，尚无切换到 `docs/design/` 的参数，不能把它的运行结果当成本目录的直接校验。本版已按上述规则逐项核对新目录的锚点数量和值；待追溯工具支持新根目录或完成旧文档归档后，再接入同一门禁并生成 RTM。旧 `docs/design/` 仅用于查找历史线索，不参与本目录的新锚点定义；在引用迁移完成前，本版不宣称全仓 RTM 已闭环。

## 跨域设计约定

各分组文件独立说明本域模块，但以下裁决只引用权威来源，不在各域复制成互相冲突的数值表：

- 表、列、索引、外键、RLS、隐式列和迁移以 `contracts/schema/*.yaml` 及 [数据库字典](../generated/database/) 为准。
- 路由、权限、错误、事件、环境变量、限流、生命周期、短状态和状态迁移以 `contracts/registries/`、路由声明及 `openapi/openapi.yaml` 为准。
- 需求编号的唯一定义在 [功能性需求](../requirements/functional.md)、[非功能性需求](../requirements/non-functional.md) 和 [数据需求](../requirements/data.md)。设计文件只写映射，不改写需求语义。
- 可信租户、默认拒绝、对象级授权、敏感字段脱敏、业务审计、Outbox 和管理写幂等适用于所有适用模块。协议端点、公开认证端点和 AI 数据面使用各自登记的专门链路，不能套用管理面响应格式或幂等头要求。
- PostgreSQL 是产品、安全和升级基线；MySQL 使用独立 SQL 与显式租户条件。GaussDB、openGauss、KingbaseES 属于 PostgreSQL 复用部分适配候选，具体边界见 [持久化与可移植性](../database/persistence-portability.md)。
- 外部 IdP、KDC、支付渠道、短信/邮件、AI 上游、对象存储和真实浏览器互操作必须保留“未验证”状态，直到对应版本、账户、网络和用例的证据被归档。

## 维护顺序

修改行为时，先确认需求编号、开放项和机器可读契约是否需要变化，再修改对应分组设计；若改变信任边界、数据流、事务语义或区域策略，还需同步架构与威胁模型。结构变更不能从设计文档直接进入 DDL，必须沿声明式 Schema 生成链执行。

评审一份设计至少核对：需求映射是否覆盖正常、拒绝、重复、并发和故障路径；模块边界是否符合 [运行时模块](../architecture/runtime-and-modules.md) 与 ADR-039；租户、权限、审计和敏感数据是否落实到具体执行点；状态与生命周期是否引用当前注册表；测试是否区分静态检查、单元、隔离数据库、浏览器、外部系统和生产证据。开放项只有满足自身 `close_condition` 才能关闭，不能因为设计稿写明目标就改变状态。
