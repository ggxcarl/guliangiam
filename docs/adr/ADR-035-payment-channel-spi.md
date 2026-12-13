---
doc_id: GL-IAM-ADR-035
title: 支付 ChannelGateway SPI 与交易状态边界
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/domain/payments/channel.go, internal/infra/payment, internal/app/payments, internal/app/orders/payment_port.go, internal/bootstrap/wire_commerce_workers.go, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-035：支付 ChannelGateway SPI 与交易状态边界

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留 Domain 端口并补充真实渠道、回调 CAS 与 MySQL 调度边界 | 待评审 |

**决策状态：Current**——`ChannelGateway` Domain 接口、多渠道适配器、支付回调/对账和状态 CAS 存在；**Target**——真实渠道开通/退款/结算 E2E、双 worker 故障矩阵；**Open**——`OPEN-API-103/105` 的剩余范围未关闭。

## 背景
支付渠道的下单、回调、查询、退款和签名机制差异很大。若订单或支付用例直接依赖 Stripe/支付宝等 SDK，渠道变更会侵入交易状态逻辑；回调重复、迟到或并发查询还可能覆盖已成功/已退款状态并造成重复扣款或发货。

## 决策
- `ChannelGateway` 定义在 `internal/domain/payments/channel.go`，Infra 各渠道实现，App 编排只依赖 Domain 端口；组合根按配置选择渠道，不得让 `app/providers` 反向依赖 Commerce 业务域。
- 支付尝试、渠道流水、回调回执、退款和对账分别持久化；金额、币种、商户/应用、组织和幂等键必须校验，回调验签与 amount/order 核对先于状态推进。
- 状态推进使用 from-state、revision 或等价并发谓词；迟到/重复回调不得覆盖 succeeded/failed/refunded 等较新状态，竞争失败按 duplicated/stale 处理。
- 主动查询、对账和 Provider 一致性是独立任务，不能仅依赖回调；当前这些后台任务在 MySQL 分支存在显式跳过，不能宣称双方言等价。
- Dummy 网关只用于测试/模拟，不得在生产作为真实支付；明确 unimplemented 的退款渠道必须返回不支持，不能伪造成功。

## 理由与替代方案
SPI 隔离协议差异，交易状态机和 CAS 保证并发结果可裁决。直接在 Orders 中调用渠道会造成上下文反向依赖；仅靠回调会遗漏丢失/乱序通知；把“接口返回成功”当作支付完成会混淆渠道受理、扣款、结算和退款。对账是最终发现差异的必要防线。

## 后果
新增渠道需实现并测试下单、查询、回调、退款、错误分类和敏感字段处理；本地状态与渠道最终一致仍需查询/对账。跨上下文订单与支付不能假设共享大 UoW，需端口和 Outbox/补偿。真实资金测试必须使用沙箱和合成数据。

## 验证证据
- 代码事实：`channel.go`、`internal/infra/payment/*`、`internal/app/payments`、`wire_commerce_workers.go`。
- 复验：`go test ./internal/app/payments ./internal/app/orders ./internal/infra/payment -count=1`；PG/MySQL 并发用例使用隔离库。
- 回调安全：覆盖伪造签名、错误金额/币种/组织、重复/迟到回调、并发 Charge、断连和未知提交结果。
- `OPEN-API-103` 与 `OPEN-API-105` 保持 open；历史真实库结果只覆盖登记场景，不代表渠道真实资金或生产双 worker 已验收。

## 复审条件
新增结算/分账/发票模型、改变订单与支付事务边界、启用新渠道或让 MySQL 运行完整对账 worker 时复审。任何放宽金额校验、回调验签或状态谓词的变更须安全/资金评审。
