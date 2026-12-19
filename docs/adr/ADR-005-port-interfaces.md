---
doc_id: GL-IAM-ADR-005
title: 端口接口隔离基础设施
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/domain/uow/uow.go, internal/app/uow/ai, internal/app/uow/commerce, internal/bootstrap/wire_domains.go, scripts/check-layers.sh, docs/architecture/runtime-and-modules.md]
classification: internal
---

# ADR-005：端口接口隔离基础设施

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 补充窄 UoW、上下文事务门面和组合根证据 | 待评审 |

**决策状态：Current**——Domain 端口、应用服务和构造函数注入是现行结构；**Target**——外部执行器的完整端口化与物理拆分就绪仍需按域推进。

## 背景
直接在应用用例中实例化 pgx、Redis、Casbin、KMS 或外部 HTTP 客户端，会使业务规则绑定驱动和厂商，也使单元测试只能依赖真实基础设施。相反，把所有仓储聚合到巨型 UoW 又会造成上下文反向依赖。

## 决策
- Domain 定义实体、仓储、UoW 与能力端口；App 编排事务、授权和审计，只依赖 Domain/App 端口。
- Infra 实现数据库、缓存、Casbin、协议和厂商适配器；Transport 负责 DTO、认证上下文和错误映射，不直接写 SQL。
- `internal/bootstrap` 是生产组合根；测试可替换 fake/mock，但不得把测试替身的行为当成真实数据库或外部系统证据。
- UoW 按 IAM 窄能力拆分，AI/Commerce 分别由 `internal/app/uow/ai`、`internal/app/uow/commerce` 扩展，不回流到核心 `domain/uow`。
- 外部能力未注入或未实现时返回明确 unavailable/unimplemented，禁止以恒真或假成功适配器静默上线。

## 理由与替代方案
端口使用例可测试、驱动可替换，并使 MySQL 镜像和 KMS/Vault 等差异局限在 Infra。替代方案“App 直接调用 pgx/SDK”会固化依赖；“全部靠全局变量注入”会隐藏组合关系并导致 nil panic；“为每个小操作建立通用总线”则增加无收益抽象。

## 后果
接口和构造函数数量增加，新增仓储需同步实现、gomock/手写 fake 与双方言；接口过宽仍会形成隐式耦合。端口只保证依赖方向，不保证语义等价，尤其 MySQL 与外部厂商必须独立验证。

## 验证证据
- 代码事实：`internal/domain/<域>/repository.go`、`internal/domain/uow/uow.go`、`internal/app/uow/{ai,commerce}`、`internal/bootstrap/wire_*.go`。
- 依赖复验：`bash scripts/check-layers.sh && bash scripts/check-module-boundaries.sh --strict`。
- 编译与定向测试：`go build ./... && go test ./internal/domain/... ./internal/app/uow/...`。
- 新增 Repository 方法时同步 pgx/MySQL、生成 mock 和手写测试 mock；不能只用编译通过替代 SQL 集成。

## 复审条件
端口泄漏 SQL/厂商类型、UoW 再次膨胀、跨上下文直接依赖或拆分服务需要网络 SPI 时复审。物理服务化还需定义版本化网络契约，而不是把 Go 接口直接当作远程 API。
