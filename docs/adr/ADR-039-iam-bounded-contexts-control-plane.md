---
doc_id: GL-IAM-ADR-039
title: IAM 控制面与 AI/Commerce 有界上下文
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/domain/uow/uow.go, internal/app/uow/ai, internal/app/uow/commerce, internal/app/orders/payment_port.go, internal/app/providers/ai_port.go, scripts/check-module-boundaries.sh, .trae/documents/iam-extraction-B-readiness.md]
classification: internal
---

# ADR-039：IAM 控制面与 AI/Commerce 有界上下文

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 固定 A 档边界成果与 B 档物理拆分 no-go 条件 | 待评审 |

**决策状态：Current**——逻辑有界上下文、窄 UoW、两条直连边切断和导入图门禁已落地；**Target**——资源服务器拒绝路径全量用例及物理拆分 B 档就绪评审，当前不得宣称可直接拆库拆服务。

## 背景
AI 网关与 Commerce 已包含独立的数据、用例和外部适配器。历史巨型 `domain/uow.UnitOfWork` 聚合数十个仓储，使 IAM 认证和审计包被动依赖 AI/Commerce；共享 providers 内核又反向读取 AI 明细和订单/支付业务，导致上下文循环和未来拆分困难。

## 决策
- AI、Commerce 不是独立身份源，不建立第二套用户/组织/租户；IAM 提供认证、令牌、introspection/decision、scope 与 SCIM 生命周期控制面。
- IAM Core 不得反向依赖 AI/Commerce，AI 与 Commerce 不得直接或传递依赖；`app/orders → domain/payments`、`app/providers → domain/aigateway` 两条直连边保持为零。
- `internal/domain/uow` 只保留 IAM 窄接口；AI/Commerce 分别使用 `internal/app/uow/ai`、`internal/app/uow/commerce` 扩展，共享事务设施但不共享巨型接口。
- `domain/providers` 与 `app/providers` 是族中立连接内核；AI 明细经 `AIProviderPort` 委派，支付 `domain/payments` 仅因连接配置属于显式例外，不得承载订单/结算编排。
- 边界以 `go list` 真实导入图为准，`scripts/check-module-boundaries.sh --strict` 计算 A/B/C/D 违规；新增依赖必须说明方向，不得放宽基线。
- 跨上下文写不再假设共享大事务，使用端口、Outbox/事件、幂等和对账；物理拆分另需新 ADR。

## 理由与替代方案
有界上下文保留单进程事务和部署简单性，同时切断最糟的传递依赖；控制面统一避免双身份和审计断裂。插件化身份会制造第二真值源，直接删除模块破坏既有功能，维持巨型 UoW 则使依赖继续扩散。仅按目录判断边界不够，必须检查真实导入图。

## 后果
跨域一致性从本地事务转为最终一致，订单支付等流程需要补偿和状态查询。共享 provider 例外若继续吸收业务逻辑会再次污染内核。包依赖归零不等于数据可拆：跨域 FK、网络 SPI、独立 worker/迁移所有权、指标和回滚仍是阻塞项。

## 验证证据
- 代码事实：`domain/uow/uow.go` 注释明确禁止反向依赖；AI/Commerce UoW 门面包、`payment_port.go`、`ai_port.go`。
- 门禁复验：`bash scripts/check-module-boundaries.sh --strict && bash scripts/check-layers.sh`。
- 导入图复验：`go list -f '{{join .Imports "\n"}}' ./internal/domain/uow`，并运行 `go test ./internal/app/orders ./internal/app/payments ./internal/app/providers`。
- B 档依据：`.trae/documents/iam-extraction-B-readiness.md` 中跨域物理外键、异步化、网络契约、独立迁移和观测/回滚缺口仍需逐项关闭；本轮未重新评估为 go。

## 复审条件
支付内核承载订单/退款编排、新增跨上下文直连、需要独立数据库/服务或资源服务器协议扩展时复审。物理拆分必须先完成数据所有权、网络契约、mTLS/introspection、迁移、SLO、回滚与故障演练，并另立 ADR。
