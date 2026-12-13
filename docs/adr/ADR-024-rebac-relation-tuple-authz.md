---
doc_id: GL-IAM-ADR-024
title: ReBAC 关系元组授权
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/rebac/evaluator.go, internal/app/rebac/evaluator_test.go, internal/domain/rebac, internal/transport/http/api/v1/rebac/routes.go, internal/infra/postgres/rebac, internal/infra/mysql/rebac]
classification: internal
---

# ADR-024：ReBAC 关系元组授权

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 记录精确匹配、全量取元组和性能/一致性缺口 | 待评审 |

**决策状态：Current**——namespace/tuple CRUD、check/expand/batch-check 与叠加授权链存在；**Target**——完整关系语义、Zookie 一致性、规模和性能；不得称为完整 OpenFGA/Zanzibar 实现。

## 背景
Casbin 适合端点级角色和动作，却不适合表达“用户属于某组、组继承文件夹角色、资源共享给某主体”等对象级关系。需要关系元组、namespace 规则、递归展开和写后读一致性，同时避免再引入独立身份或租户真值源。

## 决策
- API 采用 OpenFGA 兼容方向：check、expand、batch-check、元组写入和 namespace/version 管理；真实路由与权限以注册表为准。
- 元组和 namespace 存于 PG/MySQL 仓储，复用组织列、事务和备份；不部署独立 OpenFGA 服务。
- Casbin allow 后执行对象级 ReBAC；deny 覆盖 allow，引擎或 namespace 故障 fail-closed/503。ReBAC 不负责租户边界、字段权限或替代 RLS。
- 组嵌套复用现有 groups 与 `subject_relation`，不重建第二套组身份。
- 当前求值器的通配符、继承深度、环检测和 Zookie 行为必须以实际测试为准；未实现语义应明确拒绝或标注，而不是返回 allow。

## 理由与替代方案
OpenFGA 兼容 API 提供成熟术语和未来外迁可能，PG 存储避免新有状态组件。纯自研 DSL 缺少测试向量；Cedar 的策略模型不替代关系元组存储；直接引入 OpenFGA 服务会增加跨存储一致性和运维成本。先在单体内实现可验证子集是当前选择。

## 后果
每次 check 可能读取并构造全部元组索引，数据量增大后延迟和内存压力明显；namespace 不兼容变更需要版本治理。Zookie 若只有格式而无真实快照语义，不能承诺写后读一致。通配符精确匹配等缺口可能让预期共享失败，但不得因此默认放行。

## 验证证据
- 代码事实：`internal/app/rebac/evaluator.go`；`evaluator_test.go` 明确断言 `wildcard matching not implemented yet — exact match only`；每次求值 `FetchAllTuples`。
- 复验：`go test ./internal/app/rebac ./internal/transport/http/api/v1/rebac ./internal/infra/postgres/rebac ./internal/infra/mysql/rebac -count=1`。
- 授权链回归：`go test ./internal/transport/http/api/v1/auth ./internal/bootstrap -run 'ReBAC|Authorization|Tenant'`。
- 性能出口需万级元组、并发 batch/check、P99 和写后读一致性数据；本轮未压测，不采用旧报告中的目标值作为达成事实。

## 复审条件
实现通配符/完整 namespace 展开、Zookie 快照、独立 OpenFGA、更换存储或达到元组规模瓶颈时复审。修改“deny 覆盖 allow”或故障姿态必须安全评审并补跨租户负向用例。
