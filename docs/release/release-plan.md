---
doc_id: GL-IAM-REL-001
title: 候选发布计划、制品与 Go/No-Go 准则
version: 1.0.0
status: draft
owner: 发布负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-GOV-001
- GL-IAM-OPS-002
- GL-IAM-OPS-003
- GL-IAM-OPS-004
- GL-IAM-OPS-005
- GL-IAM-OPS-006
- GL-IAM-OPS-007
- GL-IAM-TST-004
downstream:
- GL-IAM-REL-002
related:
- .github/workflows/release.yml
- .goreleaser.yaml
- Dockerfile
- docker-entrypoint.sh
- k8s.yaml
- contracts/registries/env.yaml
- contracts/registries/open-items.yaml
- contracts/registries/known-red.yaml
- docs/operations/deployment.md
- docs/operations/backup-and-dr.md
- docs/operations/rollback.md
- docs/operations/monitoring-and-alerting.md
- docs/testing/test-report.md
classification: internal
---

# 候选发布计划、制品与 Go/No-Go 准则

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 发布经理 | 建立候选版本范围、不可变制品、迁移配置顺序、准入和观察计划 | 待评审 |

## 1. 发布范围、状态与候选边界

**当前状态：候选计划，未批准、未打 tag、未发布、未部署。**

候选版本号、release commit、CI run、镜像 digest、发布窗口和目标环境均由发布经理在实际发布前填写。基线 `b90e114` 只是文档编写参考，不自动成为 release commit；若工作树包含未提交改动，必须先形成可复现提交或明确的候选补丁，不能以本地目录证明线上制品来源。

### 1.1 候选包含

- 经确认的后端、前端、Schema/迁移、注册表、OpenAPI、测试和文档变更。
- 候选提交对应的 `web/dist`、Go 二进制/归档、production/debug 容器镜像和 SBOM。
- 必要的结构/数据迁移、回滚脚本、配置差异、密钥操作、事件与权限变更。
- TST-004 中已实际执行的测试证据，以及未验证外部依赖和 OPEN 的明确说明。

### 1.2 不默认包含

- 未获批准的 API 删除/重命名、安全默认值放宽、NCI 落地或已关闭决策重开。
- 未满足 `close_condition` 的 OPEN、未验证的数据库/厂商能力和未经批准的客户承诺。
- 生产数据重置、种子重放、批量历史数据修复或不可逆迁移，除非有独立变更批准和恢复方案。
- 所有外部支付、身份厂商、AI 上游和区域拓扑的完整兼容承诺。

需求范围以 REQ 和已批准 AC 为准；P1/P2 裁剪必须记录客户影响、替代措施和产品批准，不能在发布说明中把未交付能力写成已支持。

## 2. 制品与来源追踪

| 制品 | 生成入口 | 发布前必须核对 |
|---|---|---|
| 源码与 tag | semantic-release、GoReleaser | 候选 commit、tag、CHANGELOG、约定式提交和 CI 成功记录一致 |
| 前端 `web/dist` | 主 CI artifact 或 release fallback 构建 | 来自同一候选提交；`index.html` 存在；API 目标和公开配置不含秘密 |
| Go 发行归档 | GoReleaser，linux/windows/darwin 与 amd64/arm64 组合以实际配置为准 | 版本、归档、前端资源、校验和、SBOM 和签名/证明（若启用）完整 |
| production 镜像 | `Dockerfile` target `production`，GHCR 多架构 | 精确 tag、`sha256` digest、revision、非 root 运行、健康检查和 SBOM/provenance |
| debug 镜像 | `Dockerfile` target `debug` | 仅按受控运维权限分发，不作为常规业务容器或“更安全”的替代品 |
| 迁移与回滚 | `db/postgresql`、`db/rollback`、embed 副本及 `cmd/migrate` | 版本连续、校验和未漂移、回滚配对独立验证、目标库当前版本明确 |
| 配置与权限 | env/权限/事件/错误注册表和部署 Secret 清单 | 新增/废弃项、默认值、生产必填、密钥来源、权限点和事件消费者已核对 |

release workflow 的成功日志不能替代 digest 核验。部署记录应固定不可变 digest，而不是只写 `latest` 或可变的主次版本 tag。当前 release 作业固定 pnpm 10、主 CI 固定 12.18.0、`packageManager` 声明 12.29.0，发布经理必须核对该差异未影响 lockfile 和前端产物，必要时先修复可复现性再批准。

## 3. 发布前准备

### 3.1 责任与审批

| 角色 | 职责 | 实际签署 |
|---|---|---|
| 发布经理 | 版本、范围、制品、窗口、go/no-go 和记录 | 待签署 |
| 研发负责人 | 代码、兼容、迁移、配置和回滚技术判断 | 待签署 |
| 测试负责人 | 测试报告、失败/跳过、覆盖率和遗留风险 | 待签署 |
| 架构/安全负责人 | 高风险安全、租户、加密、协议和豁免 | 待签署 |
| DBA | 数据库版本、备份、迁移、锁、账本和回滚 | 待签署 |
| SRE | 容量、监控、告警、部署、备份恢复和值班 | 待签署 |
| 产品/业务负责人 | 需求范围、裁剪、客户通知和验收结论 | 待签署 |

### 3.2 环境与数据

- 核对目标环境名称、集群/命名空间、区域、数据库实例和当前版本，禁止仅凭 DSN 中的数据库名或默认上下文操作。
- 确认备份/恢复点、WAL 连续性、备份加密和恢复演练状态；迁移前估算锁时间、数据量和回填耗时。
- 在隔离环境用候选制品验证迁移、回滚、启动完整性和关键旅程；记录 Schema 账本版本及 checksum。
- 核对 Secret、KMS/HSM、JWT 密钥环、TLS、Issuer、Redis、外部回调地址和第三方配额。
- 确认监控指标、日志、追踪、告警、on-call、错误预算和客户沟通渠道可用。
- 明确发布窗口、暂停条件、回滚决策人以及数据库不可逆变更的单独批准。

## 4. 标准发布顺序

具体命令以 [OPS-002](../operations/deployment.md) 和目标环境 runbook 为准，本计划不提供可直接用于生产的通用 DSN 或审批绕过命令。

```text
1. 冻结候选范围，确认 commit / CI / 制品 digest
2. 完成测试、安全、OPEN 豁免和发布审批
3. 核对目标环境、配置差异、Secret 和当前迁移版本
4. 创建并验证备份/恢复点，记录开始时间
5. 在隔离或预发布环境演练迁移、回滚和冒烟
6. 生产执行显式迁移 Job/命令（仅在需要时），核对账本和数据安全
7. 部署固定 digest，按滚动策略控制批次并观察就绪状态
8. 执行健康、版本、登录、权限、租户、审计/Outbox 和受影响域冒烟
9. 观察错误率、延迟、 saturation、支付/计量/AI、Worker 和数据库指标
10. 固化发布记录、测试/验收链接、配置版本和遗留问题
```

应用镜像默认不自动迁移或播种。禁止在生产开启 `AUTO_SEED`，不得以 `BOOTSTRAP_INTEGRITY_STRICT=false`、checksum 漂移修复或开发哨兵绕过启动检查。Compose 开发默认值不是生产配置依据。

## 5. Go/No-Go 准则

### 5.1 Go 必须同时满足

- 候选 commit 的适用 CI 成功，或每个失败都有经核实的环境原因、重跑证据和发布经理/测试负责人联合接受；known-red 不超登记范围。
- P0 正常、异常、权限、租户和审计路径有真实通过证据；P1 按批准范围完成，裁剪有产品决定。
- Go 覆盖率按 `./internal/...` CI 口径不低于 38%；未通过项没有被改分母、跳测试或删断言掩盖。
- 无阻断级未处置缺陷；高危 OPEN 已满足关闭条件，或有安全/业务有权角色签署的期限化风险接受和补偿控制。
- Schema、OpenAPI、注册表和生成物零差异；迁移、回滚、启动完整性在隔离库验证。
- 制品来源、SBOM、漏洞扫描、镜像健康和 digest 已核对；高危漏洞有修复或正式例外。
- 备份恢复点、监控告警、值班、回滚应用/配置/数据库步骤和沟通方案就绪。

### 5.2 No-Go / 暂停条件

出现任一情况应停止发布或暂停下一批次：

- 目标数据库、区域、集群或配置来源无法确认；迁移账本/checksum 异常。
- 出现真实或疑似跨租户读写、认证绕过、秘密泄露、审计缺失或数据损坏。
- 迁移锁等待、错误率、5xx、延迟、连接池、Outbox 积压或支付/计量差异超过批准阈值并持续恶化。
- 关键 Secret、KMS、JWT 签名、TLS、Redis 共享语义或外部回调不可用。
- 备份不可用、恢复点未验证、回滚制品/脚本缺失，或回滚需要未准备好的不可逆数据修复。
- 关键测试被跳过且无替代证据，候选制品与已测 commit 不一致。

## 6. 观察与验证计划

观察窗口时长由发布经理结合业务低峰、迁移类型和 SLO 批准，不虚构统一分钟数。至少覆盖一个完整的关键流量周期，并在窗口结束后记录结论。

| 维度 | 观察内容 | 异常动作 |
|---|---|---|
| 用户体验 | 登录、MFA、强制改密、控制台关键页面、401/403/429 和前端错误 | 暂停流量批次，保留 request ID/trace，必要时回滚前端/应用 |
| 服务 | `/healthz`、`/readyz`、重启、退出码、滚动可用性、P95/P99 和 5xx | 停止扩批，按回滚触发条件处理 |
| 数据库 | 连接池、慢查询、锁、死锁、RLS/权限、复制/WAL、迁移账本 | 评估迁移暂停/回滚和数据一致性，升级 DBA |
| 后台一致性 | Outbox 取件/重试/dead、审计链、清理、支付查询/对账、计量、IGA 回收 | 防止重复副作用，暂停相关任务并按 runbook 恢复 |
| 外部依赖 | IdP、支付、AI、KMS、短信、LDAP/SCIM 的超时、限流和签名失败 | 启用批准的降级/熔断，不把外部失败记为业务成功 |
| 安全 | 跨租户拒绝、WAF/限流、异常登录、密钥和审计事件 | 疑似越权或泄露立即按安全事件遏制并保全证据 |

上线后只执行批准的低风险冒烟，不创建真实支付、不修改真实客户权限或批量数据。验证结果写入 [REL-002](release-record.md)，业务和安全验收写入 [REL-003](acceptance-report.md)，最终交付核对写入 [REL-004](delivery-validation-report.md)。

## 7. 回滚与收尾

回滚触发、应用回退、配置/密钥恢复、数据库回滚和验证步骤以 [OPS-006](../operations/rollback.md) 为准。应用回滚不等于数据库回滚；向前兼容扩展通常可退回旧应用，破坏性迁移、数据回填和状态机变更可能需要前向修复而非直接 down migration。

发布结束后：

- 记录实际版本、digest、迁移版本、配置变更、开始/结束时间、验证结果和回滚决策。
- 核对错误预算、OPEN、缺陷、客户反馈和遗留外部验证项。
- 只有实际完成并签署后，才能把发布结果和验收结论改为通过/有条件通过；否则保持未发布、待验收或如实标记失败/回滚。
