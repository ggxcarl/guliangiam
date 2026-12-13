---
doc_id: GL-IAM-ADR-001
title: 模块化单体优先
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [AGENTS.md, main.go, internal/bootstrap/run.go, internal/domain/uow/uow.go, scripts/check-layers.sh, scripts/check-module-boundaries.sh, .trae/documents/sdlc-evidence/backend.md]
classification: internal
---

# ADR-001：模块化单体优先

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 按当前组合根、分层门禁和 B 档拆分证据重建 | 待评审 |

**决策状态：Current**——单进程交付与模块化边界有效；**Target**——任何物理拆分必须另立 ADR。

## 背景
IAM 的用户、组织、会话、授权、审计与 Outbox 存在本地事务和一致的租户上下文需求。项目没有已证实的独立团队、容量瓶颈或故障域收益，直接微服务化会先引入分布式事务、网络安全和跨服务运维成本。

## 决策
- 后端以一个 Go 二进制交付，`main.go` 进入 `internal/bootstrap`；组合根集中完成配置、数据库、UoW、仓储、服务、路由和 worker 装配。
- `domain → app → infra → transport` 单向依赖，`platform` 提供横切能力；业务 SQL 限于 `internal/infra/**`，维护豁免以分层脚本为准。
- 模块可在同一数据库内拥有表和事务门面，但不得以“同进程”为由绕过端口、租户过滤或上下文边界。
- 进程内 worker 与独立维护命令可以共存；它们不是已拆出的业务微服务。

## 理由与替代方案
模块化单体保留 ACID 事务、本地调试和单一制品，同时用端口与导入图防止退化。替代方案“先拆认证服务”缺少现实收益；“仅靠目录约定”无法阻断反向依赖；“直接上微服务”把一致性和运维成本提前。未来若拆分，应先证明数据所有权、网络契约、独立迁移和回滚能力。

## 后果
热点模块只能随主进程整体扩容，单进程故障影响面较大；边界需要持续由门禁维护。AI/Commerce 的独立事务门面不等于独立服务，跨上下文副作用仍需 Outbox/事件。HTTP 在途请求的优雅排空未由当前返回路径证明，不能宣称具备零中断发布。

## 验证证据
- 代码事实：`main.go`、`internal/bootstrap/run.go`、`internal/bootstrap/runtime.go`；`internal/domain/uow/uow.go` 禁止核心 UoW 反向依赖 AI/Commerce。
- 静态复验：`bash scripts/check-layers.sh` 与 `bash scripts/check-module-boundaries.sh --strict`；本轮未执行，不能沿用历史 PASS 作为当前结果。
- 构建复验：`go build ./... && go test ./internal/bootstrap/...`。
- 拆分准备度见 `.trae/documents/iam-extraction-B-readiness.md`；其中跨域外键、异步化、网络端口和迁移所有权缺口仍未构成 B 档 no-go 的反证。

## 复审条件
出现可量化的独立扩容、故障隔离或发布需求，且跨域数据、SPI、迁移、观测、mTLS/introspection 与回滚演练就绪时复审。物理拆分、改变核心事务边界或引入第二身份源必须形成新 ADR。
