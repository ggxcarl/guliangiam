---
doc_id: GL-IAM-ADR-000
title: 架构决策记录索引与治理规则
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [AGENTS.md, docs/engineering/document-control.md, scripts/gen_traceability.py, contracts/registries/open-items.yaml]
classification: internal
---

# 架构决策记录索引与治理规则

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 按代码与交付证据重建 ADR-001 至 ADR-040 的身份、状态和索引 | 待评审 |

## 文档身份与编号

- 本文件为 `GL-IAM-ADR-000`；ADR 编号为 `GL-IAM-ADR-001` 至 `GL-IAM-ADR-040`，三位编号稳定且不复用。
- 文件名沿用旧集合 `docs/adr/ADR-NNN-<slug>.md`，本目录是新 SDLC 文档集的 ADR 根；不得因标题润色改变文件名。
- 元数据 `status: draft` 只表示文档尚待元数据评审；正文“决策状态”独立使用 `Current`、`Target`、`Open` 及其组合。
- `owner` 固定为架构负责人，`approver: null` 表示没有真实批准记录；`baseline: b90e114` 是取证基线，不是纯净工作树或测试通过证明。

## 状态与证据规则

- **Current**：决策方向已在当前代码、契约或已登记证据中落地；不等于全部外部 E2E、性能、故障注入或生产验收完成。
- **Target**：方向已确定，但仍有明确建设、迁移或取证出口；不得写成已建成。
- **Open**：存在未决产品/安全裁决或未关闭风险。开放项只以 `contracts/registries/open-items.yaml` 为准，本索引不关闭任何 OPEN。
- 混合状态必须在正文分别列出边界。代码存在、DDL 可生成、历史报告 PASS、真实环境验收通过是不同证据等级。
- 每篇均含背景、决策、理由/替代方案、后果、验证证据和复审条件；结构事实引用机器可读源，不复制全量路由、字段或计数。

## 索引

| 编号与标题 | 决策状态 | 主要关联 |
|---|---|---|
| [ADR-001 模块化单体优先](ADR-001-modular-monolith.md) | Current/Target | 分层与组合根 |
| [ADR-002 PostgreSQL 作为身份事实源](ADR-002-postgresql-source-of-truth.md) | Current | 数据事实源 |
| [ADR-003 Casbin 与租户边界分工](ADR-003-casbin-tenant-boundary.md) | Current/Open | 授权与拒绝路径 |
| [ADR-004 Authorization Code + PKCE S256](ADR-004-pkce-s256.md) | Current/Target | OAuth/OIDC |
| [ADR-005 端口接口隔离基础设施](ADR-005-port-interfaces.md) | Current/Target | 依赖倒置 |
| [ADR-006 pgx/raw SQL 而非 ORM](ADR-006-no-orm.md) | Current | SQL 与事务 |
| [ADR-007 UUIDv7 主键策略](ADR-007-uuidv7.md) | Current/Target | 标识与写入 |
| [ADR-008 Outbox 与幂等 Worker](ADR-008-outbox.md) | Current/Target/Open | 最终一致性 |
| [ADR-009 KMS/Vault 根密钥托管](ADR-009-kms-vault.md) | Current/Target/Open | 密钥主权 |
| [ADR-010 Redis 仅作可重建缓存](ADR-010-redis-cache.md) | Current/Target | 派生状态 |
| [ADR-011 高增长表时间分区](ADR-011-time-partitioning.md) | Target | 容量与归档 |
| [ADR-012 OpenAPI 作为 API 契约源](ADR-012-openapi-source.md) | Current/Target | 路由与 DTO |
| [ADR-013 会话状态机与固定防护](ADR-013-session-state-machine.md) | Current/Open | 会话生命周期 |
| [ADR-014 令牌绑定 DPoP 与 mTLS](ADR-014-token-binding.md) | Current/Target/Open | 发送方约束 |
| [ADR-015 密钥版本与轮换状态机](ADR-015-key-version-rotation.md) | Current/Target/Open | 信封与重加密 |
| [ADR-016 PostgreSQL RLS 多租户隔离](ADR-016-rls-tenant-isolation.md) | Current/Target | 数据库强制隔离 |
| [ADR-017 领域事件与事件总线](ADR-017-domain-events.md) | Current/Target/Open | Outbox 载荷 |
| [ADR-018 统一幂等性](ADR-018-unified-idempotency.md) | Current/Target/Open | 管理面重试 |
| [ADR-019 分布式限流](ADR-019-distributed-rate-limit.md) | Current/Target | Redis 与降级 |
| [ADR-020 SLO 与错误预算](ADR-020-slo-error-budget.md) | Current/Target | 可靠性治理 |
| [ADR-021 环境变量语义](ADR-021-environment-variable-semantics.md) | Current | 配置契约 |
| [ADR-022 声明式 Schema 与版本化迁移](ADR-022-declarative-schema-versioned-migration.md) | Current/Target | 结构唯一源 |
| [ADR-023 多方言抽象与 MySQL 镜像边界](ADR-023-multi-dialect-abstraction.md) | Current/Target/Open | MySQL、GaussDB、KingbaseES |
| [ADR-024 ReBAC 关系元组授权](ADR-024-rebac-relation-tuple-authz.md) | Current/Target | 对象级授权 |
| [ADR-025 IGA 与 JIT 访问生命周期](ADR-025-iga-jit-access-lifecycle.md) | Current/Target | 访问治理 |
| [ADR-026 Workload Identity 联邦](ADR-026-workload-identity-federation.md) | Current/Target/Open | 非人主体 |
| [ADR-027 自适应认证与持续评估](ADR-027-adaptive-auth-continuous-eval.md) | Current/Target/Open | 风险与 step-up |
| [ADR-028 多级组织与域名联邦](ADR-028-multi-level-org-domain-federation.md) | Current/Target/Open | 组织树与 B2B |
| [ADR-029 Identity Actions 沙箱](ADR-029-identity-actions-sandbox.md) | Current/Target | 认证扩展点 |
| [ADR-030 SCIM 出站与 JML 编排](ADR-030-scim-outbound-jml-provisioning.md) | Current/Target | 身份供给 |
| [ADR-031 区域驻留、国密与审计链](ADR-031-region-residency-sm-crypto-audit-chain.md) | Current/Target/Open | 合规与证据 |
| [ADR-032 前端 Controller/View 分离](ADR-032-frontend-controller-view-separation.md) | Current/Target | 前端架构 |
| [ADR-033 Face ID Provider SPI](ADR-033-face-id-provider-spi.md) | Current/Target | 扩展适配器 |
| [ADR-034 AI 网关部署拓扑](ADR-034-aigateway-deployment-topology.md) | Current/Target | 同进程数据面 |
| [ADR-035 支付 ChannelGateway SPI](ADR-035-payment-channel-spi.md) | Current/Target/Open | 支付渠道 |
| [ADR-036 Scope-aware RLS 混合模式](ADR-036-scope-aware-rls-hybrid.md) | Current/Open | 跨租户精确过滤 |
| [ADR-037 Provider 注册边界](ADR-037-provider-registry-boundary.md) | Current | 双轨归属 |
| [ADR-038 access_tokens 主体模型](ADR-038-access-token-subject-model.md) | Target/Open | 多态 Principal |
| [ADR-039 IAM 控制面与有界上下文](ADR-039-iam-bounded-contexts-control-plane.md) | Current/Target | 模块边界 |
| [ADR-040 会话 Cookie 与凭据哈希](ADR-040-session-cookie-credential-hash.md) | Current/Open | 会话凭据 |

## 变更与追溯

新决策先分配下一个未使用编号并说明取代关系，不覆盖历史编号。修订已批准 ADR 必须提升版本并保留版本表；若改变安全默认值、删除公开契约或重开已关闭裁决，仍需单独授权。`scripts/gen_traceability.py` 当前从 `docs/adr` 推导旧 ADR 区间，本目录重建后须由后续获授权批次切换扫描根；本次不修改该脚本或旧文件。
