---
doc_id: GL-IAM-ADR-008
title: Outbox 与幂等 Worker
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/auditoutbox/embed.go, internal/infra/postgres/outbox/sql.go, internal/infra/mysql/outbox/repository.go, internal/platform/outbox, cmd/outbox-worker/main.go, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-008：Outbox 与幂等 Worker

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 补充租约 fencing、至少一次语义和 OPEN-API-106 | 待评审 |

**决策状态：Current**——同事务审计/Outbox、租约领取与重试链路存在；**Open**——`OPEN-API-106` 的死锁、断连、未知提交和生产双实例证据未完成；**Target**——全写路径覆盖与外部副作用幂等逐域核验。

## 背景
数据库提交后直接调用 Webhook、支付、SCIM、通知或 AI 计量，会出现“业务已提交但消息未发出”或“消息发出但事务回滚”。后台轮询若没有租约与 fencing，还会重复领取、崩溃滞留或让旧 worker 覆盖新租约状态。

## 决策
- 业务事实、审计记录与 Outbox 行在同一 UoW 事务写入；序列化/审计失败必须使事务回滚，不能先提交再补事件。
- Worker 按批次领取，使用租约、`FOR UPDATE SKIP LOCKED` 或 MySQL 等价事务、owner/revision fencing、退避、重试、死信和受控重放。
- 投递语义为 at-least-once；消费者和外部副作用必须以 event ID、业务幂等键、状态谓词或对账去重，fencing 不能撤销已发生的外部重复调用。
- 主进程 worker 与 `cmd/outbox-worker` 的 handler 集合不同，部署时必须明确实际注册表；system 上下文不得由外部 HTTP 伪造。
- 独立 Worker 不是所有域 handler 的等价副本，未装配的事件不得宣称已投递。

## 理由与替代方案
Outbox 以数据库事务消除双写窗口，避免引入新的消息中间件作为事实源。直接同步调用会放大外部故障；CDC 需要额外基础设施且仍需消费幂等；仅用内存队列会在重启时丢事件。至少一次加业务幂等比追求不可证明的 exactly-once 更可行。

## 后果
Outbox 表会增长，需要归档、清理、积压指标和死信处置。跨上下文不共享事务时，事件是最终一致性边界；事件顺序不保证等同于业务时间顺序。MySQL 无 PG 同等锁与审计链语义，必须独立验证。

## 验证证据
- 代码事实：`auditoutbox.EmbedAuditOutboxPlain`、PG `internal/infra/postgres/outbox/sql.go`、MySQL `internal/infra/mysql/outbox/*`、`internal/platform/outbox`。
- 复验：`go test ./internal/platform/outbox ./internal/infra/postgres/outbox ./internal/infra/mysql/outbox -count=1`。
- MySQL 真实入口：`MYSQL_DSN='user:pass@tcp(...)/<隔离库>' go test ./internal/infra/mysql/outbox -run 'Lease|Fence|Integration' -count=1`。
- `OPEN-API-106` 明确保持 open；不得将已登记的并发/过期租约结果外推为故障注入和生产双实例通过。

## 复审条件
引入 Kafka/CDC、独立事件服务、跨区域事件或改变投递保证时复审。若正式裁决 MySQL 不运行 Outbox worker，也须显式禁用并返回不支持，而不是保留默认可启动的半能力状态。
