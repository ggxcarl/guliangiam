---
doc_id: GL-IAM-OPS-001
title: 运维导航与操作总则
version: 1.0.0
status: draft
owner: SRE负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-GOV-001
downstream:
- GL-IAM-OPS-002
- GL-IAM-OPS-003
- GL-IAM-OPS-004
- GL-IAM-OPS-005
- GL-IAM-OPS-006
- GL-IAM-OPS-007
related:
- docs/engineering/document-control.md
- docs/engineering/document-templates.md
- AGENTS.md
- contracts/registries/env.yaml
- contracts/registries/dr.yaml
- contracts/registries/slo.yaml
- contracts/registries/open-items.yaml
- k8s.yaml
- docker-compose.yml
- scripts/operations/backup.sh
- scripts/operations/restore.sh
classification: internal
---

# 运维导航与操作总则

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | SRE负责人 | 建立部署、备份、监控、故障、回滚和应急运维入口 | 待评审 |

## 1. 文档地图

| ID | 文档 | 使用场景 | 主要责任角色 |
|---|---|---|---|
| GL-IAM-OPS-001 | [运维导航与操作总则](README.md) | 选择 SOP、确认目标环境和共同操作边界 | SRE负责人 |
| GL-IAM-OPS-002 | [部署、迁移与上线验证](deployment.md) | 新环境、版本发布、显式迁移、部署验收 | SRE负责人、DBA、发布经理 |
| GL-IAM-OPS-003 | [备份、恢复、PITR 与演练](backup-and-dr.md) | 基备、WAL、逻辑备份、隔离恢复、灾备演练 | DBA、SRE负责人 |
| GL-IAM-OPS-004 | [指标、日志、告警与 SLO](monitoring-and-alerting.md) | 监控接入、告警处置、错误预算和值班 | SRE负责人、值班工程师 |
| GL-IAM-OPS-005 | [常见故障 Runbook](runbook.md) | 数据库、Redis、认证、Outbox、支付、AI 等故障定位与恢复 | 值班工程师、对应域负责人 |
| GL-IAM-OPS-006 | [应用、配置、数据库与密钥回滚](rollback.md) | 触发回滚、回退版本、恢复数据与验证 | 发布经理、SRE、DBA、安全负责人 |
| GL-IAM-OPS-007 | [安全与重大事件应急响应](incident-response.md) | 跨租户、认证绕过、密钥泄露、数据损坏和外部渠道事件 | 事件指挥官、安全负责人、SRE负责人 |

## 2. 事实源与证据边界

运维文档描述操作流程，不复制会漂移的全量配置。以下事实发生冲突时，按类型回到权威源：

| 事实类型 | 权威入口 |
|---|---|
| 环境变量、必填项和默认值 | [`contracts/registries/env.yaml`](../../contracts/registries/env.yaml) 与 [`docs/generated/env-registry.md`](../../docs/generated/env-registry.md) |
| 表、列、索引、RLS 和迁移版本 | [`contracts/schema/`](../../contracts/schema/)、[`db/postgresql/`](../../db/postgresql/)、[`db/rollback/`](../../db/rollback/) |
| 开放风险及关闭条件 | [`contracts/registries/open-items.yaml`](../../contracts/registries/open-items.yaml) |
| SLI、SLO、错误预算和响应等级 | [`contracts/registries/slo.yaml`](../../contracts/registries/slo.yaml) |
| RTO/RPO 目标及演练频率 | [`contracts/registries/dr.yaml`](../../contracts/registries/dr.yaml) |
| 路由、权限和错误码 | [`openapi/openapi.yaml`](../../openapi/openapi.yaml)、[`contracts/registries/`](../../contracts/registries/) |
| 启动、迁移和健康检查行为 | [`internal/bootstrap/`](../../internal/bootstrap/)、[`cmd/migrate/`](../../cmd/migrate/)、[`docker-entrypoint.sh`](../../docker-entrypoint.sh) |
| 备份与恢复行为 | [`scripts/operations/backup.sh`](../../scripts/operations/backup.sh)、[`scripts/operations/restore.sh`](../../scripts/operations/restore.sh) 及其测试 |

本稿依据基线 `b90e114` 的静态代码、仓库证据报告和部署文件编写；除编写文档外，本轮未执行构建、真实数据库迁移、Kubernetes 部署、备份恢复或生产验证。[实测证据] 必须在目标环境操作后记录，不能由“脚本存在”“配置通过静态检查”或历史 PASS 推断。

`[外部输入]` 表示必须由客户、生产负责人、DBA、安全负责人或采购方提供，包括生产域名、集群和命名空间、镜像 digest、审批人、值班联系方式、对象存储、KMS、真实 RTO/RPO 验收结论。仓库不提供也不猜测这些值。

## 3. 环境与角色

| 角色 | 职责边界 |
|---|---|
| 值班工程师 | 认领告警、保存证据、执行已批准的只读诊断和标准恢复动作；无权独自扩大数据破坏面 |
| SRE负责人 | 应用与配置发布、容量、监控、集群和回滚指挥 |
| DBA | 数据库目标核对、备份恢复、时间点选择、迁移与数据库回滚 |
| 安全负责人 | 跨租户、认证绕过、密钥泄露的定级、遏制、证据保全和合规判断 |
| 发布经理 | 变更窗口、审批、错误预算门禁、发布/回滚决策和记录 |
| 支付/AI/身份域负责人 | 外部渠道、对账、供应商和领域数据一致性判断 |
| 事件指挥官 | 重大事件的统一协调、沟通、升级和复盘；不替代专业操作人 |

目标环境至少记录：

```text
环境名称：[外部输入：staging/production/客户专有环境]
集群/上下文：[外部输入]
命名空间：[外部输入]
地域与租户范围：[外部输入]
应用版本与镜像 digest：[外部输入：本次发布单]
数据库实例与数据库名：[外部输入：由 DBA 核对，不在工单中粘贴 DSN 口令]
变更单/审批记录：[外部输入]
值班与事件指挥官：[外部输入]
```

## 4. 所有 SOP 的共同前置条件

1. **确认授权**：变更、恢复、回滚或应急隔离具有对应审批；紧急安全遏制按预案事后补齐记录，但不能把紧急授权扩大为任意数据修改。
2. **确认目标**：核对 `APP_ENV`、集群上下文、命名空间、容器镜像、数据库主机/库名和租户范围。禁止仅凭“默认命名空间”“最近登录的集群”或 DSN 中的猜测执行写操作。
3. **确认版本**：记录应用版本、迁移版本、配置版本和上一稳定版本。使用固定镜像 tag 与 digest，不把 `latest` 当作可追溯发布证据。
4. **确认退路**：已有可用且经过完整性校验的备份；数据库变更前明确恢复点或回滚产物；密钥操作保留旧密钥的安全恢复路径。
5. **确认观测**：能够查看部署状态、Pod 日志、HTTP 指标、数据库连接与复制/WAL 状态；操作前后保存关键证据。
6. **确认维护窗口和沟通**：说明影响面、预计中断、决策人和下一次同步时间。支付回调、协议登录和跨租户操作需通知相关业务方。

**预期结果**：授权、目标、版本、退路、观测和沟通均有可复核证据，操作人与决策人明确。

**失败处理**：任一项不满足时，停止写操作并升级；不得用关闭 RLS、关闭租户校验、放宽鉴权、删除数据或跳过完整性检查来“先恢复服务”。

## 5. 命令约定与执行记录

- `$GULIANGIAM_NAMESPACE`、`$GULIANGIAM_DEPLOYMENT`、`$GULIANGIAM_CONTEXT` 由部署环境注入；未设置时先向 SRE负责人取得 [外部输入]。
- `$TARGET_DSN` 只表示由 Secret 注入、经 DBA 核对的目标库连接。避免把含口令的 DSN 放在命令行参数、工单、聊天、日志或截图中；优先使用工作负载已注入的 Secret 或短期凭据。
- `migrate` 在容器内指 `/app/migrate`；在源码验证环境可替换为 `go run ./cmd/migrate`。生产不得临时从开发工作树构建“修复版”迁移工具。
- `kubectl` 命令必须显式带 `--context "$GULIANGIAM_CONTEXT"` 与 `--namespace "$GULIANGIAM_NAMESPACE"`，或在每次命令前明确展示已固定的上下文和命名空间。
- `psql`、`pg_basebackup`、`pg_dump`、`pg_restore`、`patronictl`、`redis-cli` 等工具的版本必须与目标数据库/中间件兼容；具体路径由 DBA 提供。
- 每条写命令执行前再次核对目标，执行后记录开始/结束时间、操作人、命令摘要、退出码、影响行数或资源版本、验证结果。不要记录秘密值或个人敏感数据。

建议记录格式：

```text
操作编号：OPS-xxx-事件/变更号
目标：环境 / 集群 / 命名空间 / 数据库名 / 租户范围
前置检查：通过项与证据位置
操作：命令摘要或变更单步骤
预期结果：
实际结果与退出码：
验证：健康检查、关键旅程、数据/审计/Outbox 证据
失败处理与回退：
遗留风险和下一步：
```

## 6. 全局禁止事项

- 禁止在未核对隔离库的情况下运行会重放 V1、清表、重置 Schema、删除卷或恢复整库的脚本。
- 禁止把 PostgreSQL 的 RLS 结论外推到 MySQL、KingbaseES、GaussDB 或 openGauss；MySQL 无同等 RLS，依赖显式租户谓词，信创库的兼容边界见 [部署文档](deployment.md#7-数据库与信创边界)。
- 禁止把当前态 MySQL/KingbaseES/GaussDB/openGauss V1 全量 DDL 当作既有库的增量升级包。
- 禁止直接编辑数据库迁移、迁移账本、审计哈希链或 Outbox 状态来掩盖故障；修复必须经过评审、备份和可审计命令。
- 禁止删除尚未被基备和恢复目标覆盖的 WAL，禁止在归档断裂时清理 `pg_wal`。
- 禁止把开发哨兵口令、真实密钥、生产 DSN、支付私钥或个人敏感信息写入仓库、镜像、日志和报告。
- 禁止在没有备份和恢复决策的情况下执行破坏性数据库操作；禁止无审批执行生产结构回滚。
- 禁止仅恢复应用 Pod 就宣称灾难恢复完成；还必须验证数据、租户隔离、密钥、审计、Outbox、支付与 AI 关键链路。

## 7. 未验证项的统一表述

以下项目在取得目标环境证据前均为“未验证”：生产 SLA/SLO 达成、真实 RTO/RPO、PITR、跨区灾备切换、KMS/HSM 注入、对象存储复制、Kubernetes Ingress/TLS/NetworkPolicy、外部身份厂商、支付渠道退款与回调、AI 上游流式计量、MySQL 全能力等价及信创数据库实机兼容。

`contracts/registries/dr.yaml` 中的 RTO/RPO 是登记目标，不是本次实测结果。每次演练必须记录检测、决策、备份获取、恢复、数据核对、流量切换和观察窗口的实际耗时；未达标时登记差距、负责人和复验日期，不得修改数值来制造达标。
