---
doc_id: GL-IAM-ARC-008
title: 故障降级、备份恢复、灾备与多区域边界
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ARC-001
downstream:
- GL-IAM-DES-001
related:
- docs/architecture/runtime-and-modules.md
- .trae/documents/sdlc-evidence/frontend-delivery-history.md
- scripts/operations/backup.sh
- scripts/operations/restore.sh
- contracts/registries/dr.yaml
- contracts/registries/open-items.yaml
- docs/operations/backup-and-dr.md
- docs/adr/ADR-010-redis-cache.md
- docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md
- docs/acceptance-criteria.md
classification: internal
---

# 韧性、灾备与多区域边界

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人、SRE 负责人 | 明确故障姿态、备份脚本能力、RTO/RPO 事实源与多区域 Target | 待评审 |

## 故障模型与降级原则

韧性设计必须区分“拒绝服务以保护安全”与“降级后继续提供有限功能”。认证、授权、租户上下文、字段解密、审计同事务写入和支付验签失败不得为了可用性而开放；可重建缓存、部分 provider 健康探测和非关键展示数据可以降级。每个降级都应产生指标/日志，并在恢复后对账，不能静默返回空列表或假成功。

| 故障 | 当前可确认的行为或风险 | 目标处置与验证 |
|---|---|---|
| 单 Pod/进程退出 | K8s 清单含多副本、PDB、滚动更新与 HPA；主进程收到信号后取消 worker | 未见显式 HTTP `Shutdown`，不得宣称优雅排空；验证 SIGTERM、在途 SSE/支付请求、长连接与退出码，再确定 terminationGracePeriod |
| PostgreSQL 不可用 | 认证/授权和业务事务通常失败关闭；`/readyz` 的 DB 检查失败 | 验证连接池耗尽、事务中断、启动完整性校验与副本切换；RTO/RPO 以 DR 注册表和实测为准 |
| MySQL 不可用或能力缺失 | 显式租户 SQL；部分仓储/调度仅 PG，缺失能力受控不可用 | 不把 PG 降级策略外推；补 OPEN-API-105 的组合根、worker 和跨租户矩阵 |
| Redis 不可用 | 会话缓存可回退 DB；验证码可回落本地；限流装配/请求错误有不同收紧或拒绝路径；DPoP nonce 可 fail-close；AI 共享额度受影响 | 按用途逐一验证多副本行为、阈值收紧、恢复后的缓存一致与额度对账；禁止把 Redis 当唯一身份真源 |
| Casbin/ReBAC 故障 | PEP 对 nil、Enforce 错误和 resolver 故障失败关闭 | 保持 403/503 而非 allow；验证角色投影延迟（OPEN-API-110）、缓存失效和恢复后的权限收敛 |
| KMS/Vault/密钥缺失 | 未知 provider、取钥或解密失败可阻止启动或请求；生产软件 KEK 默认需显式逃生 | 验证旧版本密钥解密、轮换窗口、KMS 限流和故障；不得生成临时新钥导致存量密文不可读 |
| 外部 IdP/模型/短信/支付不可用 | 适配器应有超时、错误映射和有限重试；AI 有路由/健康机制，支付有查询/对账 | 验证超时、取消、重试风暴、熔断与部分失败；登录提供可理解错误，支付不得把未知当失败/成功 |
| Outbox 积压或 worker 崩溃 | 租约到期可回收，owner+revision fencing 阻止旧 worker 确认；投递至少一次 | 验证毒消息、死信、断连、未知提交结果和双实例重复副作用；消费者幂等与人工重放需可操作 |
| 审计链异常 | 业务审计失败会回滚业务；ChainWorker 锚定/验证失败应告警 | 停止把异常链视为可信；保留证据、定位断链，`audit-rechain` 仅按受控 dry-run/apply 流程使用 |
| 区域网络分区 | 当前没有全局控制面仲裁或跨区域流量切换的已验证实现 | 单区域按局部故障处理；禁止擅自把身份写入另一区域或跨区恢复会话 |

## 发布、迁移与回滚安全

`[代码事实]` 服务默认启动不重放迁移或导入种子；显式迁移、回滚和播种由独立命令或开关执行。迁移账本记录版本与 checksum，校验连续性、未知新版本和漂移，生产禁止 checksum 漂移修复。回滚脚本与迁移由生成链维护，但“存在 down SQL”不等于所有破坏性变更均可无损回退；应用、数据库、配置和密钥必须按兼容顺序发布。

`[目标设计]` 发布流程应为：备份目标库并核对数据库身份；先执行向后兼容的扩展/迁移，再滚动发布应用；观察错误率、DB、Outbox、支付与审计；回滚时优先回退应用镜像和兼容配置，数据库收缩/回滚单独审批。涉及支付状态、审计链、密钥版本和租户组织树的变更必须准备数据修复与对账，不能只执行 deployment rollback。生产迁移不得使用开发库连接或允许 schema reset。

## 备份、灾备恢复与 PITR 边界

`[代码事实]` `scripts/operations/backup.sh` 使用 `pg_basebackup`、流式 WAL、tar、AES-GCM 与 SHA-256；`restore.sh` 校验哈希、解密、检查危险路径与 `backup_label`，还原物理基备目录。该恢复脚本不拉取后续 WAL、不自动完成 recovery 配置，也不自动执行完整 PITR；连续 WAL 归档、恢复目标时间、表空间重映射、对象存储保留和定期演练属于运维流程。

```mermaid
flowchart LR
  DB[(PostgreSQL)] -->|pg_basebackup + WAL| BASE[加密物理基备]
  DB -->|连续 WAL 归档目标：部署需提供| WAL[WAL 归档]
  BASE --> HASH[SHA-256/密钥与副本校验]
  HASH --> OFFSITE[异地/不可变存储目标]
  BASE --> RESTORE[restore.sh 解密与基备校验]
  WAL --> PITR[显式恢复目标与 recovery 配置]
  RESTORE --> PITR
  PITR --> ISOLATED[隔离实例：catalog/RLS/账本/业务验证]
  ISOLATED --> CUTOVER[DBA 与业务批准后切换]
```

恢复演练至少覆盖：备份加密密钥可用、备份未被篡改、隔离实例能启动、迁移账本连续、RLS 角色非超级、核心种子与管理员凭据完整、审计链可验证、抽样租户读写和支付/Outbox 状态可解释。`[实测证据]` 证据文档明确本轮未执行真实备份、恢复或 PITR；历史脚本存在和静态检查不能证明 RPO/RTO。恢复目标必须在隔离环境实测，禁止直接对开发或生产库执行恢复/清理。

## RTO/RPO 与容量口径

`[契约事实]` `contracts/registries/dr.yaml` 定义 L1 Pod/单实例、L2 数据库主库故障、L3 数据库损坏三档的 RTO、RPO、机制和演练频率，并要求人工签署。`contracts/registries/slo.yaml` 定义服务可用性 SLO；二者不能互相替代，也不能由历史测试推断已经达标。

容量规划采用测量而非虚构数字：从活跃用户、峰值请求、列表复杂度、DB 连接池、审计与计量日增量、AI 流式并发和 Outbox 积压推导实例与存储。每增加副本必须满足 `实例数 × 单实例连接池 ≤ 数据库可用连接预算`，并重新评估锁竞争、Casbin/ReBAC 全量 tuple 读取、worker 重复领取和审计链争用。L0 benchmark 只用于同环境回归，不能除以或乘以 HTTP 链路延迟来声称生产容量；L2 API 与 L3 多实例/故障压测才是发布依据。当前没有经复核的生产容量、吞吐或显著性性能结论，`[待确认]` 由 SRE、DBA 与架构负责人在固定数据规模和目标版本下补证。

## 多区域现状与目标设计

`[代码事实]` 组织已有 `region_code`、区域解析和跨区域驻留守卫；`REGION_RESIDENCY_MODE` 支持 off/observe/enforce，默认 observe。observe 只记录违规而不阻断，因此不能宣称数据已强制驻留或跨区域访问已被拒绝。`[契约事实]` AC-DR-002 描述区域桶与数据面驻留验收；OPEN-API-78 明确全局控制面租户注册表、迁移中状态和路由仲裁尚未实现。

`[目标设计]` 多区域采用“全局控制面元数据 + 每区域独立数据面”：控制面只保存租户注册、区域归属、路由和策略摘要；身份、会话、令牌、个人数据与区域审计默认不跨区复制；跨区访问须显式授权、驻留检查与审计；区域故障不应把写流量自动切换到另一个区域并造成双主。租户迁移需经过预检查、只读/冻结、备份与校验、复制或导出、双写/比对（若采用）、控制面原子切换和旧区域保留期，切换前仍路由原区域。

当前**没有**已验证的多活、全局强一致租户注册表、跨区域故障自动切换、身份/会话跨区复制、异地审计 WORM 或区域级 RTO/RPO。BYOK/HYOK 也未接入运行链（OPEN-API-39）。这些能力只有在 Schema、控制面、路由、密钥主权、数据复制、DNS/入口切换、脑裂防护和恢复演练分别落地并取证后才能对外承诺；跨区域 RTO/RPO 不得优于实际演练结果，也不得直接套用 L1–L3 数值。

## 上线前韧性验收清单

1. 滚动更新与 SIGTERM：验证在途普通请求、SSE、WebAuthn/支付回调和 worker 租约，确认无假成功或重复扣款。
2. 依赖故障：分别注入 PG、Redis、KMS、Casbin、模型、IdP、支付和 DNS 故障，核对失败关闭/降级与告警。
3. 数据恢复：在新建隔离环境完成物理备份恢复、WAL PITR、账本/RLS/审计验证，并记录实测 RTO/RPO。
4. Outbox 与支付：重复、乱序、崩溃、断连和未知提交结果后按 event/order/refund ID 对账，确认外部副作用可识别且可人工收敛。
5. 区域：在 enforce 模式验证同区放行、跨区与无绑定拒绝；没有控制面和迁移演练前，不进行生产跨区切换承诺。
