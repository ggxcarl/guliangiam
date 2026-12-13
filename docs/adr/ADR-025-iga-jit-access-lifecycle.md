---
doc_id: GL-IAM-ADR-025
title: IGA、JIT 与访问生命周期
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/iga/worker.go, internal/app/iga/access.go, internal/app/iga/service.go, internal/transport/http/api/v1/iga/routes.go, contracts/schema/80_governance.yaml, .trae/documents/sdlc-evidence/backend.md]
classification: internal
---

# ADR-025：IGA、JIT 与访问生命周期

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 区分治理流程、到期回收和外部连接器闭环 | 待评审 |

**决策状态：Current**——Campaign、申请/审批、SoD、JIT/PAM 与到期 worker 的代码和路由存在；**Target**——逾期处置、证据包、SCIM/同步器 SoD 全矩阵和外部供给闭环。

## 背景
长期累积的角色、临时授权和特权会话需要持续复核与自动回收。仅有审批工单不能证明权限仍必要；仅做到期删除又无法回答“谁批准了什么、为什么保留”。自动化 SCIM/LDAP 写入同样不能绕过职责分离。

## 决策
- Campaign 与逐项 approve/revoke/delegate 承载定期访问复核，结果关联审计；审计员只读查看授权链、SoD 与豁免。
- JIT/JEA 授权带生效窗口、申请人、批准人、范围和到期时间；PAM 会话与凭据属于回收对象，最小权限和超范围申请拒绝。
- 到期回收由后台 worker 分批、幂等执行并重试/告警，使用行锁避免多实例重复处理；不在 HTTP 请求内同步完成全部回收。
- SoD 在申请和角色变更时校验，并覆盖 SCIM/同步器等自动写入路径；豁免需双人审批和期限。
- 审批复用平台设施；跨系统实际 provision/deprovision 必须经 Outbox/连接器并接受对账，不能把本地状态改为 revoked 当作外部已回收。

## 理由与替代方案
Campaign 提供持续证明，JIT 和回收减少权限暴露时间，SoD 防止不相容职责组合。全人工表格缺少机器可读证据；外购 IGA SaaS 引入数据驻留和第二授权真值源；只做回收无法完成审计闭环。先落地核心治理、再补外部连接器是可分期路径。

## 后果
审批、豁免和复核增加管理成本；回收延迟取决于扫描周期、worker 可用性和外部系统响应。JIT 权限声明需与令牌/会话刷新联动，否则旧令牌可能继续持有权限。证据包导出还需校验和与独立验证。

## 验证证据
- 代码事实：`internal/app/iga/worker.go` 的每分钟/批 100 回收实现，`access.go`、`service.go` 与 IGA 路由。
- 复验：`go test ./internal/app/iga ./internal/transport/http/api/v1/iga ./internal/infra/postgres/iga ./internal/infra/mysql/iga -count=1`。
- 集成场景：到期重复扫描、行锁竞争、部分外部失败、SoD 负向路径、Campaign 逾期 auto action、证据包校验和。
- 外部连接器的端到端供给/回收未由静态证据证明，需真实或完整协议夹具逐项验收。

## 复审条件
引入外部审批引擎、改变回收时效/授权模型、启用新的自动写入通道或承诺完整 IGA 证据认证时复审。任何跳过 SoD 或让管理员绕过到期回收的例外都须显式审计和批准。
