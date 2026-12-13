---
doc_id: GL-IAM-ADR-031
title: 区域驻留、国密能力位与审计证据链
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/schema/60_audit.yaml, internal/platform/crypto/chain_algo.go, internal/platform/crypto/suite.go, internal/platform/outbox/providers/audit/chain.go, cmd/audit-verify/main.go, cmd/audit-export/main.go, internal/transport/http/middleware/tenant_resolution.go, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-031：区域驻留、国密能力位与审计证据链

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确 PG-only 审计链、MySQL 边界、区域与 BYOK 未完成项 | 待评审 |

**决策状态：Current**——region 字段/跨区守卫、SM2/SM3/SM4 部分能力、审计哈希链/锚定/验证工具存在；**Target**——区域拆分与 RTO/RPO、国密独立交叉验证、WORM/证据包；**Open**——`OPEN-API-39` BYOK/HYOK 未接入，MySQL 不承诺合规审计链。

## 背景
数据驻留要求租户数据落到明确区域，国密采购要求可选算法而不破坏国际算法生态，审计则要求发现单点篡改并提供可验证证据。三者都涉及密钥、数据库和部署边界，不能用“有字段/有算法常量/有菜单”代替运行期能力。

## 决策
1. **区域桶**：`deployment_regions` 与 `organizations.region_code` 表达归属；显式跨租户 target 解析后比较双方 region，`REGION_RESIDENCY_MODE=off|observe|enforce`，默认 observe，enforce 下跨区或无绑定拒绝。区域表存在不等于多区域控制面/数据面已拆分。
2. **分级复制**：身份主数据、会话和令牌按区域自治；平台配置、审计合规汇聚与计量控制面采用不同复制策略。不得宣称跨区域多活，RTO/RPO 以真实演练和运维文档为准。
3. **密钥主权**：BYOK/HYOK 仍为 Target/Open；现有 `encryption_keys` 域模型和只读仓储不构成写入、轮换、管理面或运行期 KEK 读取。生产根密钥遵守 ADR-009。
4. **国密能力位**：AES-256-GCM/RS256 等国际算法保持默认，SM2-SM3 JWT/JWKS、SM3 链算法、SM4 字段信封按 `CRYPTO_PROFILE`/注册表和 token 头部选择；能力缺失拒绝启用，禁止静默降级。同一审计链继承链尾算法，不允许链内混用或回填改写。
5. **PG 审计链**：`records` 保存 chain/sequence/prev/entry hash，同组织链在业务事务内串行化，锚点写 `audit_chain_anchors`；`cmd/audit-verify` 重算并定位首个失配，导出包含 NDJSON 与清单校验和。canonical、锚定周期和断链处置以代码/审计设计为准。
6. **MySQL 边界**：合规审计链计算、锚定与校验仅 PostgreSQL；MySQL `records` 不参与该链，相关方法返回明确 unsupported。MySQL 自有 `authorization_audit` 的 prev/hash 链是另一能力，不得冒充 `records` 合规证据链。

## 理由与替代方案
区域桶和分级复制避免一开始承诺昂贵的多活；国密可选能力位兼顾采购与兼容；哈希链以较低成本发现局部篡改，无需自建可信时间戳。全量跨区域同步会模糊驻留，国密直接替换默认会破坏存量与互操作，自研 TSA 则引入不必要的资质和信任成本。

## 后果
PG 链写入增加锁、哈希和后台锚定开销，断链后需要受控修复与证据保全；`audit-rechain` 默认 dry-run，apply 需要额外环境许可。区域 observe 不阻断违规，只有 enforce 才形成拒绝。MySQL 部署不能提供同等 RISK 合规承诺。

## 验证证据
- 代码事实：`chain_algo.go`、`suite.go`、`internal/platform/outbox/providers/audit/chain.go`、审计命令、`tenant_resolution.go` 与 `60_audit.yaml`。
- 复验：`go test ./internal/platform/crypto ./internal/platform/outbox/providers/audit ./internal/infra/postgres/records -run 'SM|Chain|Audit|Tamper|Anchor' -count=1`。
- 工具复验：`go run ./cmd/audit-verify --help`，随后在隔离库验证单行篡改、断链、混链和导出清单；不得对生产审计执行 rechain。
- 区域回归：`go test ./internal/infra/postgres/regions ./internal/transport/http/middleware -run 'Region|Cross'`；`OPEN-API-38` 已关闭仅限其证据范围。
- 出口：SM 标准向量/第三方离线比对、RTO/RPO 演练、WORM/签名证据包、真实区域故障切换；本轮均未执行。

## 复审条件
改变默认算法、链 canonical/锚定方式、驻留复制策略，或 MySQL 成为需合规审计链的部署目标时复审。关闭 `OPEN-API-39` 必须满足 KMS、密钥写入/管理和存量密文双读条件。
