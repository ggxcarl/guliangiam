# GuliangIAM 需求追溯矩阵

**生成方式**：`python3 scripts/gen_traceability.py`（自动扫描全仓文档锚点）

## 锚点格式约定

| 类型 | 格式 | 示例 |
|------|------|------|
| 需求（定义） | `docs/requirements/**` 表格行（首列为需求编号） | `AUTH-001` 行 |
| 需求（引用） | `[REQ:FAM-XXX]` / AC 标题括号 / `SRS FAM-XXX` | `[REQ:AUTH-001]` |
| 设计 | `[DESIGN:path]` | `[DESIGN:auth/oauth2]` |
| 验收条件 | `[AC:MODULE-XXX]` | `[AC:AUTH-001]` |
| ADR | `[ADR:NNN]` | `[ADR:004]` |
| 开放项 | `[OPEN:xxx-XXX]` | `[OPEN:API-05]` |

> 逐号定义只来自 `docs/requirements/**/*.md` 的表格行；章节 `[REQ:… ~ …]` 仅声明编号空间。

## 锚点统计

| 类型 | 数量 | 锚点前缀 |
|------|------|---------|
| 需求（已定义） | **280** | `AUTH/ORG/USER/APP/PROV/PERM/COMM/INFRA/SEC/FE/REBAC/IGA/RISK/B2B/WLI/EXT/METER/PRIV/DR/DATA/DB-REQ` |
| 设计 | **8** | `path 或 section 编号 (如 auth/oauth2, 14.6.3)` |
| 验收条件 | **230** | `AC-AUTH/AC-TOKEN/AC-PROTO/AC-JWKS/AC-SESSION/AC-...` |
| ADR | **40** | `ADR-001 ~ ADR-040` |
| 开放项 | **132** | `OPEN-API/OPEN-DESIGN/OPEN-...` |

## 需求（已定义）清单（280 项）

| 锚点 | 出现文件 |
|------|---------|
| `APP-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/iam/core.md`, `docs/testing/test-case-matrix.md` |
| `APP-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `APP-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/requirements/non-functional.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-013` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-014` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-015` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-016` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-017` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md`, `docs/testing/test-case-matrix.md`, `docs/testing/test-strategy.md` |
| `AUTH-018` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-019` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-020` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-021` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-022` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-023` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/requirements/non-functional.md` |
| `AUTH-024` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-025` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-026` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-027` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-028` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `AUTH-029` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-030` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-031` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-032` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `AUTH-033` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-034` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `AUTH-035` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-036` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-037` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-038` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-039` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `AUTH-040` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-041` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-042` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-043` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-044` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-045` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-046` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-047` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-048` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-049` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-050` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-051` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-052` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-053` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-054` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-055` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-056` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-057` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-058` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-059` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-060` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-061` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-062` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-063` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-064` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-065` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `AUTH-066` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-067` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-068` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-069` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-070` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-071` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-072` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `AUTH-073` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `AUTH-074` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-075` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-076` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-077` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md`, `docs/design/governance/identity-governance.md` |
| `AUTH-078` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-079` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-080` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-093` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/requirements/README.md` |
| `AUTH-094` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `AUTH-095` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-096` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-097` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-098` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-099` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-100` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-101` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-102` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-104` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `AUTH-105` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `B2B-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/business/stakeholders-scope.md`, `docs/design/governance/identity-governance.md`, `docs/design/iam/core.md` ... (+1) |
| `B2B-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `B2B-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `B2B-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `B2B-005` | `docs/requirements/functional.md` |
| `B2B-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `COMM-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md` |
| `COMM-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `COMM-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md` |
| `COMM-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md`, `docs/testing/test-case-matrix.md` |
| `COMM-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `COMM-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md` |
| `COMM-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `COMM-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md`, `docs/testing/test-case-matrix.md` |
| `COMM-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `COMM-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md`, `docs/testing/test-case-matrix.md` |
| `COMM-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `COMM-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md` |
| `COMM-013` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `DATA-AS-001` | `docs/requirements/data.md`, `docs/acceptance-criteria.md` |
| `DATA-AU-001` | `docs/requirements/data.md`, `docs/acceptance-criteria.md` |
| `DATA-MT-001` | `docs/requirements/data.md`, `docs/acceptance-criteria.md` |
| `DATA-RD-001` | `docs/requirements/data.md`, `docs/acceptance-criteria.md` |
| `DATA-WR-001` | `docs/requirements/data.md`, `docs/acceptance-criteria.md` |
| `DB-REQ-005` | `docs/requirements/data.md`, `docs/acceptance-criteria.md`, `docs/requirements/README.md`, `docs/testing/test-case-matrix.md` |
| `DR-001` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md`, `docs/release/acceptance-report.md`, `docs/requirements/data.md` |
| `DR-002` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `DR-003` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md`, `docs/design/infrastructure/platform.md` |
| `DR-004` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md` |
| `DR-005` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `EXT-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md` |
| `EXT-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `EXT-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `EXT-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/frontend/console.md`, `docs/release/acceptance-report.md`, `docs/testing/test-case-matrix.md` |
| `FE-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/frontend/console.md` |
| `FE-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/frontend/console.md`, `docs/testing/test-case-matrix.md` |
| `FE-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `FE-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/frontend/console.md` |
| `FE-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/frontend/console.md`, `docs/testing/test-case-matrix.md` |
| `FE-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-013` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-014` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/frontend/console.md`, `docs/design/protocol/protocols.md` |
| `FE-015` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-016` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `FE-017` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `IGA-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md`, `docs/testing/test-case-matrix.md` |
| `IGA-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `IGA-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `IGA-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `IGA-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md`, `docs/requirements/README.md` |
| `IGA-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `IGA-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `IGA-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/infrastructure/platform.md`, `docs/testing/test-case-matrix.md` |
| `INFRA-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `INFRA-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `INFRA-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `INFRA-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/infrastructure/platform.md`, `docs/testing/test-case-matrix.md` |
| `INFRA-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/infrastructure/platform.md`, `docs/design/protocol/protocols.md`, `docs/requirements/README.md` |
| `INFRA-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-013` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-014` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-015` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/infrastructure/platform.md` |
| `INFRA-016` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/README.md`, `docs/design/ai-gateway/ai-gateway.md` |
| `INFRA-017` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/ai-gateway/ai-gateway.md` |
| `INFRA-018` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-019` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/infrastructure/platform.md` |
| `INFRA-020` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-021` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `INFRA-022` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `METER-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/ai-gateway/ai-gateway.md`, `docs/design/commerce/commerce.md`, `docs/testing/test-case-matrix.md` |
| `METER-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `METER-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md`, `docs/testing/test-strategy.md` |
| `METER-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `METER-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `ORG-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/iam/core.md` |
| `ORG-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/business/stakeholders-scope.md` |
| `ORG-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `ORG-016` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/requirements/data.md` |
| `ORG-019` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/commerce/commerce.md` |
| `ORG-020` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/iam/core.md` |
| `PERM-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `PERM-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `PERM-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `PERM-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PERM-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `PRIV-001` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md`, `docs/release/acceptance-report.md`, `docs/testing/test-case-matrix.md` |
| `PRIV-009` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md`, `docs/release/acceptance-report.md`, `docs/testing/test-case-matrix.md` |
| `PRIV-010` | `docs/requirements/non-functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md`, `docs/release/acceptance-report.md`, `docs/requirements/data.md` |
| `PROV-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/iam/core.md` |
| `PROV-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PROV-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PROV-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `PROV-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PROV-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PROV-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PROV-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `PROV-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `PROV-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md`, `docs/design/protocol/protocols.md`, `docs/requirements/README.md` |
| `PROV-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `REBAC-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md` |
| `REBAC-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `REBAC-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `REBAC-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `REBAC-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `REBAC-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `REBAC-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `REBAC-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `REBAC-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `RISK-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md` |
| `RISK-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `RISK-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `RISK-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `RISK-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `RISK-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `RISK-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `RISK-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md`, `docs/design/governance/identity-governance.md`, `docs/requirements/non-functional.md` |
| `RISK-013` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md` |
| `RISK-014` | `docs/requirements/functional.md` |
| `SEC-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/infrastructure/platform.md` |
| `SEC-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `SEC-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `SEC-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `SEC-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `SEC-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `SEC-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `SEC-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/ai-gateway/ai-gateway.md`, `docs/testing/test-case-matrix.md` |
| `SEC-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `SEC-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `SEC-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `SEC-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/iam/core.md`, `docs/testing/test-case-matrix.md`, `docs/testing/test-strategy.md` |
| `USER-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/testing/test-case-matrix.md` |
| `USER-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/iam/core.md` |
| `USER-007` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-008` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-009` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `USER-010` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-011` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-012` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `USER-013` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-014` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-015` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-016` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-017` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-018` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `USER-019` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `USER-020` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/auth/authentication.md` |
| `USER-021` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `WLI-001` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/governance/identity-governance.md`, `docs/testing/test-case-matrix.md` |
| `WLI-002` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `WLI-003` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `WLI-004` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |
| `WLI-005` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md`, `docs/design/protocol/protocols.md` |
| `WLI-006` | `docs/requirements/functional.md`, `docs/acceptance-criteria.md` |

## 设计清单（8 项）

| 锚点 | 出现文件 |
|------|---------|
| `ai-gateway/ai-gateway` | `docs/design/ai-gateway/ai-gateway.md` |
| `auth/authentication` | `docs/design/auth/authentication.md` |
| `commerce/commerce` | `docs/design/commerce/commerce.md` |
| `frontend/console` | `docs/design/frontend/console.md` |
| `governance/identity-governance` | `docs/design/governance/identity-governance.md` |
| `iam/core` | `docs/design/iam/core.md` |
| `infrastructure/platform` | `docs/design/infrastructure/platform.md` |
| `protocol/protocols` | `docs/design/protocol/protocols.md` |

## 验收条件清单（230 项）

| 锚点 | 出现文件 |
|------|---------|
| `AC-AIGW-001` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-AIGW-002` | `docs/acceptance-criteria.md` |
| `AC-AIGW-003` | `docs/acceptance-criteria.md` |
| `AC-AIGW-004` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-AIGW-005` | `docs/acceptance-criteria.md` |
| `AC-AIGW-006` | `docs/acceptance-criteria.md` |
| `AC-AIGW-007` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md` |
| `AC-AIGW-008` | `docs/acceptance-criteria.md` |
| `AC-AIGW-009` | `docs/acceptance-criteria.md` |
| `AC-AIGW-010` | `docs/acceptance-criteria.md` |
| `AC-API-001` | `docs/acceptance-criteria.md` |
| `AC-API-002` | `docs/acceptance-criteria.md` |
| `AC-API-003` | `docs/acceptance-criteria.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/threat-model.md` |
| `AC-API-004` | `docs/acceptance-criteria.md` |
| `AC-API-005` | `docs/acceptance-criteria.md` |
| `AC-API-006` | `docs/acceptance-criteria.md` |
| `AC-API-007` | `docs/acceptance-criteria.md` |
| `AC-API-008` | `docs/acceptance-criteria.md` |
| `AC-API-009` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-API-010` | `docs/acceptance-criteria.md` |
| `AC-API-011` | `docs/acceptance-criteria.md` |
| `AC-APP-001` | `docs/acceptance-criteria.md` |
| `AC-APP-002` | `docs/acceptance-criteria.md` |
| `AC-ARCH-001` | `docs/acceptance-criteria.md` |
| `AC-ARCH-002` | `docs/acceptance-criteria.md` |
| `AC-ARCH-003` | `docs/acceptance-criteria.md` |
| `AC-AUDIT-DENIAL-001` | `docs/acceptance-criteria.md` |
| `AC-AUDITCHAIN-001` | `docs/acceptance-criteria.md` |
| `AC-AUDITCHAIN-002` | `docs/acceptance-criteria.md` |
| `AC-AUTH-001` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md` |
| `AC-AUTH-002` | `docs/acceptance-criteria.md` |
| `AC-AUTH-003` | `docs/acceptance-criteria.md` |
| `AC-AUTH-004` | `docs/acceptance-criteria.md` |
| `AC-AUTH-005` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-AUTH-006` | `docs/acceptance-criteria.md` |
| `AC-AUTH-007` | `docs/acceptance-criteria.md` |
| `AC-AUTH-008` | `docs/acceptance-criteria.md` |
| `AC-AUTH-009` | `docs/acceptance-criteria.md` |
| `AC-AUTH-010` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-AUTH-011` | `docs/acceptance-criteria.md` |
| `AC-AUTH-012` | `docs/acceptance-criteria.md` |
| `AC-AUTH-013` | `docs/acceptance-criteria.md` |
| `AC-AUTH-014` | `docs/acceptance-criteria.md` |
| `AC-AUTH-015` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-AUTH-016` | `docs/acceptance-criteria.md` |
| `AC-B2B-001` | `docs/acceptance-criteria.md` |
| `AC-B2B-002` | `docs/acceptance-criteria.md` |
| `AC-COMM-001` | `docs/acceptance-criteria.md` |
| `AC-COMM-002` | `docs/acceptance-criteria.md` |
| `AC-COMM-003` | `docs/acceptance-criteria.md` |
| `AC-COMM-004` | `docs/acceptance-criteria.md` |
| `AC-COMM-005` | `docs/acceptance-criteria.md` |
| `AC-COMM-006` | `docs/acceptance-criteria.md` |
| `AC-COMM-007` | `docs/acceptance-criteria.md` |
| `AC-COV-001` | `docs/acceptance-criteria.md` |
| `AC-COV-002` | `docs/acceptance-criteria.md` |
| `AC-COV-003` | `docs/acceptance-criteria.md` |
| `AC-COV-004` | `docs/acceptance-criteria.md` |
| `AC-COV-005` | `docs/acceptance-criteria.md` |
| `AC-COV-006` | `docs/acceptance-criteria.md` |
| `AC-COV-007` | `docs/acceptance-criteria.md` |
| `AC-COV-008` | `docs/acceptance-criteria.md` |
| `AC-COV-009` | `docs/acceptance-criteria.md` |
| `AC-COV-010` | `docs/acceptance-criteria.md` |
| `AC-COV-011` | `docs/acceptance-criteria.md` |
| `AC-COV-012` | `docs/acceptance-criteria.md` |
| `AC-COV-013` | `docs/acceptance-criteria.md` |
| `AC-COV-014` | `docs/acceptance-criteria.md` |
| `AC-COV-015` | `docs/acceptance-criteria.md` |
| `AC-COV-016` | `docs/acceptance-criteria.md` |
| `AC-COV-017` | `docs/acceptance-criteria.md` |
| `AC-COV-018` | `docs/acceptance-criteria.md` |
| `AC-COV-019` | `docs/acceptance-criteria.md` |
| `AC-COV-020` | `docs/acceptance-criteria.md` |
| `AC-COV-021` | `docs/acceptance-criteria.md` |
| `AC-COV-022` | `docs/acceptance-criteria.md` |
| `AC-COV-023` | `docs/acceptance-criteria.md` |
| `AC-COV-024` | `docs/acceptance-criteria.md` |
| `AC-COV-025` | `docs/acceptance-criteria.md` |
| `AC-COV-026` | `docs/acceptance-criteria.md` |
| `AC-COV-027` | `docs/acceptance-criteria.md` |
| `AC-CRYPTO-001` | `docs/acceptance-criteria.md` |
| `AC-CRYPTO-002` | `docs/acceptance-criteria.md` |
| `AC-CRYPTO-003` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-CRYPTO-004` | `docs/acceptance-criteria.md` |
| `AC-DATA-001` | `docs/acceptance-criteria.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/threat-model.md` |
| `AC-DATA-002` | `docs/acceptance-criteria.md` |
| `AC-DATA-003` | `docs/acceptance-criteria.md` |
| `AC-DATA-004` | `docs/acceptance-criteria.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/threat-model.md` |
| `AC-DATA-005` | `docs/acceptance-criteria.md` |
| `AC-DATA-006` | `docs/acceptance-criteria.md` |
| `AC-DATA-007` | `docs/acceptance-criteria.md` |
| `AC-DATA-008` | `docs/acceptance-criteria.md` |
| `AC-DATA-015` | `docs/acceptance-criteria.md` |
| `AC-DR-001` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-DR-002` | `docs/acceptance-criteria.md`, `docs/architecture/resilience-and-multi-region.md` |
| `AC-EVENT-001` | `docs/acceptance-criteria.md` |
| `AC-EVENT-002` | `docs/acceptance-criteria.md` |
| `AC-EXT-001` | `docs/acceptance-criteria.md` |
| `AC-EXT-002` | `docs/acceptance-criteria.md` |
| `AC-FE-001` | `docs/acceptance-criteria.md` |
| `AC-FE-002` | `docs/acceptance-criteria.md` |
| `AC-FE-003` | `docs/acceptance-criteria.md` |
| `AC-FE-004` | `docs/acceptance-criteria.md` |
| `AC-FE-005` | `docs/acceptance-criteria.md` |
| `AC-FE-006` | `docs/acceptance-criteria.md` |
| `AC-FE-007` | `docs/acceptance-criteria.md` |
| `AC-FE-008` | `docs/acceptance-criteria.md` |
| `AC-FE-009` | `docs/acceptance-criteria.md` |
| `AC-FE-010` | `docs/acceptance-criteria.md` |
| `AC-FE-011` | `docs/acceptance-criteria.md` |
| `AC-FE-012` | `docs/acceptance-criteria.md` |
| `AC-FE-013` | `docs/acceptance-criteria.md` |
| `AC-FE-014` | `docs/acceptance-criteria.md` |
| `AC-FE-015` | `docs/acceptance-criteria.md` |
| `AC-FE-016` | `docs/acceptance-criteria.md` |
| `AC-FE-017` | `docs/acceptance-criteria.md` |
| `AC-FE-018` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-001` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-002` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-003` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-004` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-007` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-008` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-010` | `docs/acceptance-criteria.md` |
| `AC-FEGOV-011` | `docs/acceptance-criteria.md` |
| `AC-IDEM-001` | `docs/acceptance-criteria.md` |
| `AC-IDEM-002` | `docs/acceptance-criteria.md` |
| `AC-IDEM-003` | `docs/acceptance-criteria.md` |
| `AC-IGA-001` | `docs/acceptance-criteria.md` |
| `AC-IGA-002` | `docs/acceptance-criteria.md` |
| `AC-JWKS-001` | `docs/acceptance-criteria.md` |
| `AC-JWKS-002` | `docs/acceptance-criteria.md` |
| `AC-KEY-001` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md` |
| `AC-KEY-002` | `docs/acceptance-criteria.md` |
| `AC-KEY-003` | `docs/acceptance-criteria.md` |
| `AC-KEY-004` | `docs/acceptance-criteria.md` |
| `AC-METER-001` | `docs/acceptance-criteria.md` |
| `AC-METER-002` | `docs/acceptance-criteria.md`, `docs/requirements/functional.md` |
| `AC-MIGRATE-001` | `docs/acceptance-criteria.md` |
| `AC-MIGRATE-002` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-001` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-002` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-003` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-004` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-005` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-006` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-007` | `docs/acceptance-criteria.md` |
| `AC-NCIDAS-008` | `docs/acceptance-criteria.md` |
| `AC-OAUTH-001` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-OUTBOX-001` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md` |
| `AC-OUTBOX-002` | `docs/acceptance-criteria.md` |
| `AC-OUTBOX-003` | `docs/acceptance-criteria.md` |
| `AC-PAY-001` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md` |
| `AC-PAY-002` | `docs/acceptance-criteria.md` |
| `AC-PAY-003` | `docs/acceptance-criteria.md` |
| `AC-PAY-004` | `docs/acceptance-criteria.md` |
| `AC-PAY-005` | `docs/acceptance-criteria.md` |
| `AC-PAY-006` | `docs/acceptance-criteria.md` |
| `AC-PAY-007` | `docs/acceptance-criteria.md` |
| `AC-PAY-008` | `docs/acceptance-criteria.md` |
| `AC-PAY-009` | `docs/acceptance-criteria.md` |
| `AC-PAY-010` | `docs/acceptance-criteria.md` |
| `AC-PERM-001` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-PERM-002` | `docs/acceptance-criteria.md` |
| `AC-PERM-003` | `docs/acceptance-criteria.md` |
| `AC-PERM-004` | `docs/acceptance-criteria.md` |
| `AC-PERM-005` | `docs/acceptance-criteria.md` |
| `AC-PRIV-001` | `docs/acceptance-criteria.md` |
| `AC-PRIV-002` | `docs/acceptance-criteria.md` |
| `AC-PROTO-001` | `docs/acceptance-criteria.md` |
| `AC-PROTO-002` | `docs/acceptance-criteria.md` |
| `AC-PROTO-003` | `docs/acceptance-criteria.md` |
| `AC-PROTO-004` | `docs/acceptance-criteria.md` |
| `AC-PROTO-005` | `docs/acceptance-criteria.md` |
| `AC-PROTO-006` | `docs/acceptance-criteria.md` |
| `AC-PROTO-007` | `docs/acceptance-criteria.md` |
| `AC-PROV-001` | `docs/acceptance-criteria.md` |
| `AC-RATE-001` | `docs/acceptance-criteria.md` |
| `AC-RATE-002` | `docs/acceptance-criteria.md` |
| `AC-RATELIMIT-001` | `docs/acceptance-criteria.md` |
| `AC-RATELIMIT-002` | `docs/acceptance-criteria.md` |
| `AC-REBAC-001` | `docs/acceptance-criteria.md` |
| `AC-REBAC-002` | `docs/acceptance-criteria.md` |
| `AC-RELEASE-001` | `docs/acceptance-criteria.md` |
| `AC-RELEASE-002` | `docs/acceptance-criteria.md` |
| `AC-RISK-001` | `docs/acceptance-criteria.md` |
| `AC-RISK-002` | `docs/acceptance-criteria.md` |
| `AC-RISK-003` | `docs/acceptance-criteria.md` |
| `AC-RLS-001` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md` |
| `AC-RLS-002` | `docs/acceptance-criteria.md` |
| `AC-SEC-001` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md` |
| `AC-SEC-002` | `docs/acceptance-criteria.md` |
| `AC-SEC-003` | `docs/acceptance-criteria.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/threat-model.md` |
| `AC-SEC-004` | `docs/acceptance-criteria.md` |
| `AC-SEC-005` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-SEC-006` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-SESSION-001` | `docs/acceptance-criteria.md` |
| `AC-SESSION-002` | `docs/acceptance-criteria.md` |
| `AC-SESSION-003` | `docs/acceptance-criteria.md` |
| `AC-SESSION-004` | `docs/acceptance-criteria.md` |
| `AC-SLO-001` | `docs/acceptance-criteria.md` |
| `AC-SLO-002` | `docs/acceptance-criteria.md` |
| `AC-TENANT-001` | `docs/acceptance-criteria.md`, `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md` |
| `AC-TENANT-002` | `docs/acceptance-criteria.md` |
| `AC-TENANT-003` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-TENANT-004` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-TOKEN-001` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-002` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-003` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-004` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-005` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-006` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-007` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-008` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-009` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-010` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-011` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-012` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-013` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-014` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md` |
| `AC-TOKEN-015` | `docs/acceptance-criteria.md` |
| `AC-TOKEN-016` | `docs/acceptance-criteria.md` |
| `AC-USER-001` | `docs/acceptance-criteria.md` |
| `AC-USER-002` | `docs/acceptance-criteria.md` |
| `AC-USER-003` | `docs/acceptance-criteria.md` |
| `AC-WEBHOOK-001` | `docs/acceptance-criteria.md` |
| `AC-WEBHOOK-002` | `docs/acceptance-criteria.md` |
| `AC-WLI-001` | `docs/acceptance-criteria.md` |
| `AC-WLI-002` | `docs/acceptance-criteria.md` |

## ADR清单（40 项）

| 锚点 | 出现文件 |
|------|---------|
| `001` | `docs/adr/ADR-001-modular-monolith.md`, `docs/architecture/runtime-and-modules.md`, `docs/architecture/system-overview.md`, `docs/architecture/technology-decisions.md` |
| `002` | `docs/adr/ADR-002-postgresql-source-of-truth.md`, `docs/architecture/technology-decisions.md` |
| `003` | `docs/adr/ADR-003-casbin-tenant-boundary.md`, `docs/architecture/technology-decisions.md`, `docs/design/iam/core.md` |
| `004` | `docs/adr/ADR-004-pkce-s256.md`, `docs/architecture/technology-decisions.md`, `docs/design/protocol/protocols.md` |
| `005` | `docs/adr/ADR-005-port-interfaces.md`, `docs/architecture/technology-decisions.md` |
| `006` | `docs/adr/ADR-006-no-orm.md`, `docs/architecture/technology-decisions.md` |
| `007` | `docs/adr/ADR-007-uuidv7.md`, `docs/architecture/technology-decisions.md` |
| `008` | `docs/acceptance-criteria.md`, `docs/adr/ADR-008-outbox.md`, `docs/adr/ADR-030-scim-outbound-jml-provisioning.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/technology-decisions.md` ... (+2) |
| `009` | `docs/adr/ADR-009-kms-vault.md`, `docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md`, `docs/architecture/security-architecture.md`, `docs/architecture/technology-decisions.md`, `docs/design/infrastructure/platform.md` |
| `010` | `docs/adr/ADR-010-redis-cache.md`, `docs/architecture/resilience-and-multi-region.md`, `docs/architecture/technology-decisions.md`, `docs/design/infrastructure/platform.md`, `docs/requirements/functional.md` |
| `011` | `docs/adr/ADR-011-time-partitioning.md`, `docs/architecture/technology-decisions.md`, `docs/requirements/data.md` |
| `012` | `docs/adr/ADR-012-openapi-source.md`, `docs/architecture/technology-decisions.md` |
| `013` | `docs/adr/ADR-013-session-state-machine.md`, `docs/architecture/technology-decisions.md`, `docs/design/auth/authentication.md` |
| `014` | `docs/acceptance-criteria.md`, `docs/adr/ADR-014-token-binding.md`, `docs/architecture/technology-decisions.md`, `docs/design/auth/authentication.md` |
| `015` | `docs/acceptance-criteria.md`, `docs/adr/ADR-009-kms-vault.md`, `docs/adr/ADR-015-key-version-rotation.md`, `docs/architecture/technology-decisions.md`, `docs/design/infrastructure/platform.md` ... (+3) |
| `016` | `docs/acceptance-criteria.md`, `docs/adr/ADR-016-rls-tenant-isolation.md`, `docs/architecture/security-architecture.md`, `docs/architecture/technology-decisions.md`, `docs/architecture/threat-model.md` |
| `017` | `docs/adr/ADR-017-domain-events.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/technology-decisions.md`, `docs/design/infrastructure/platform.md` |
| `018` | `docs/acceptance-criteria.md`, `docs/adr/ADR-018-unified-idempotency.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/technology-decisions.md`, `docs/design/frontend/console.md` ... (+5) |
| `019` | `docs/acceptance-criteria.md`, `docs/adr/ADR-019-distributed-rate-limit.md`, `docs/architecture/technology-decisions.md` |
| `020` | `docs/adr/ADR-020-slo-error-budget.md`, `docs/architecture/observability.md`, `docs/architecture/technology-decisions.md`, `docs/operations/monitoring-and-alerting.md` |
| `021` | `docs/adr/ADR-021-environment-variable-semantics.md`, `docs/architecture/technology-decisions.md` |
| `022` | `docs/GuliangIAM-开发规范.md`, `docs/acceptance-criteria.md`, `docs/adr/ADR-006-no-orm.md`, `docs/adr/ADR-022-declarative-schema-versioned-migration.md`, `docs/architecture/README.md` ... (+8) |
| `023` | `docs/adr/ADR-023-multi-dialect-abstraction.md`, `docs/architecture/technology-decisions.md`, `docs/business/business-case.md`, `docs/database/README.md`, `docs/database/persistence-portability.md` ... (+4) |
| `024` | `docs/acceptance-criteria.md`, `docs/adr/ADR-024-rebac-relation-tuple-authz.md`, `docs/architecture/technology-decisions.md`, `docs/design/governance/identity-governance.md`, `docs/requirements/functional.md` |
| `025` | `docs/adr/ADR-025-iga-jit-access-lifecycle.md`, `docs/architecture/technology-decisions.md`, `docs/design/governance/identity-governance.md` |
| `026` | `docs/adr/ADR-026-workload-identity-federation.md`, `docs/architecture/technology-decisions.md`, `docs/design/governance/identity-governance.md`, `docs/design/protocol/protocols.md`, `docs/requirements/functional.md` |
| `027` | `docs/acceptance-criteria.md`, `docs/adr/ADR-027-adaptive-auth-continuous-eval.md`, `docs/architecture/technology-decisions.md`, `docs/design/auth/authentication.md`, `docs/design/governance/identity-governance.md` ... (+1) |
| `028` | `docs/adr/ADR-028-multi-level-org-domain-federation.md`, `docs/architecture/technology-decisions.md`, `docs/design/governance/identity-governance.md`, `docs/design/iam/core.md`, `docs/design/protocol/protocols.md` ... (+1) |
| `029` | `docs/adr/ADR-029-identity-actions-sandbox.md`, `docs/architecture/technology-decisions.md`, `docs/design/commerce/commerce.md`, `docs/design/governance/identity-governance.md`, `docs/requirements/functional.md` |
| `030` | `docs/adr/ADR-030-scim-outbound-jml-provisioning.md`, `docs/architecture/technology-decisions.md`, `docs/design/governance/identity-governance.md`, `docs/design/protocol/protocols.md` |
| `031` | `docs/acceptance-criteria.md`, `docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md`, `docs/architecture/observability.md`, `docs/architecture/resilience-and-multi-region.md`, `docs/architecture/security-architecture.md` ... (+7) |
| `032` | `docs/adr/ADR-032-frontend-controller-view-separation.md`, `docs/architecture/technology-decisions.md`, `docs/design/frontend/console.md`, `docs/engineering/coding-and-review.md` |
| `033` | `docs/adr/ADR-033-face-id-provider-spi.md`, `docs/architecture/technology-decisions.md`, `docs/design/auth/authentication.md` |
| `034` | `docs/adr/ADR-034-aigateway-deployment-topology.md`, `docs/architecture/technology-decisions.md`, `docs/design/ai-gateway/ai-gateway.md` |
| `035` | `docs/adr/ADR-035-payment-channel-spi.md`, `docs/architecture/technology-decisions.md`, `docs/design/commerce/commerce.md` |
| `036` | `docs/acceptance-criteria.md`, `docs/adr/ADR-016-rls-tenant-isolation.md`, `docs/adr/ADR-036-scope-aware-rls-hybrid.md`, `docs/architecture/security-architecture.md`, `docs/architecture/technology-decisions.md` |
| `037` | `docs/adr/ADR-033-face-id-provider-spi.md`, `docs/adr/ADR-037-provider-registry-boundary.md`, `docs/architecture/technology-decisions.md`, `docs/design/iam/core.md`, `docs/design/infrastructure/platform.md` |
| `038` | `docs/adr/ADR-026-workload-identity-federation.md`, `docs/adr/ADR-038-access-token-subject-model.md`, `docs/architecture/security-architecture.md`, `docs/architecture/technology-decisions.md`, `docs/design/governance/identity-governance.md` ... (+1) |
| `039` | `docs/GuliangIAM-开发规范.md`, `docs/adr/ADR-039-iam-bounded-contexts-control-plane.md`, `docs/architecture/runtime-and-modules.md`, `docs/architecture/system-overview.md`, `docs/architecture/technology-decisions.md` ... (+3) |
| `040` | `docs/adr/ADR-007-uuidv7.md`, `docs/adr/ADR-013-session-state-machine.md`, `docs/adr/ADR-040-session-cookie-credential-hash.md`, `docs/architecture/security-architecture.md`, `docs/architecture/technology-decisions.md` ... (+1) |

## 开放项清单（132 项）

| 锚点 | 出现文件 |
|------|---------|
| `OPEN-API-05` | `contracts/registries/open-items.yaml` |
| `OPEN-API-100` | `docs/adr/ADR-018-unified-idempotency.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-101` | `contracts/registries/open-items.yaml` |
| `OPEN-API-102` | `docs/acceptance-criteria.md`, `docs/adr/ADR-013-session-state-machine.md`, `docs/adr/ADR-040-session-cookie-credential-hash.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/security-architecture.md` ... (+4) |
| `OPEN-API-103` | `docs/adr/ADR-006-no-orm.md`, `docs/adr/ADR-018-unified-idempotency.md`, `docs/adr/ADR-035-payment-channel-spi.md`, `docs/architecture/data-flow-and-integration.md`, `docs/architecture/threat-model.md` ... (+5) |
| `OPEN-API-104` | `contracts/registries/open-items.yaml` |
| `OPEN-API-105` | `docs/README.md`, `docs/adr/ADR-002-postgresql-source-of-truth.md`, `docs/adr/ADR-014-token-binding.md`, `docs/adr/ADR-023-multi-dialect-abstraction.md`, `docs/adr/ADR-035-payment-channel-spi.md` ... (+18) |
| `OPEN-API-106` | `docs/README.md`, `docs/adr/ADR-008-outbox.md`, `docs/adr/ADR-017-domain-events.md`, `docs/adr/ADR-023-multi-dialect-abstraction.md`, `docs/architecture/security-architecture.md` ... (+7) |
| `OPEN-API-107` | `docs/adr/ADR-003-casbin-tenant-boundary.md`, `docs/adr/ADR-028-multi-level-org-domain-federation.md`, `docs/architecture/security-architecture.md`, `docs/architecture/technology-decisions.md`, `docs/design/iam/core.md` ... (+1) |
| `OPEN-API-108` | `docs/adr/ADR-003-casbin-tenant-boundary.md`, `docs/adr/ADR-027-adaptive-auth-continuous-eval.md`, `docs/architecture/security-architecture.md`, `docs/design/auth/authentication.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-109` | `docs/architecture/security-architecture.md`, `docs/design/iam/core.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-11` | `contracts/registries/open-items.yaml` |
| `OPEN-API-110` | `docs/architecture/data-flow-and-integration.md`, `docs/architecture/resilience-and-multi-region.md`, `docs/architecture/security-architecture.md`, `docs/design/iam/core.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-111` | `contracts/registries/open-items.yaml` |
| `OPEN-API-112` | `docs/database/persistence-portability.md`, `docs/release/delivery-validation-report.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-113` | `contracts/registries/open-items.yaml` |
| `OPEN-API-114` | `contracts/registries/open-items.yaml` |
| `OPEN-API-115` | `contracts/registries/open-items.yaml` |
| `OPEN-API-116` | `contracts/registries/open-items.yaml` |
| `OPEN-API-117` | `contracts/registries/open-items.yaml` |
| `OPEN-API-118` | `contracts/registries/open-items.yaml` |
| `OPEN-API-119` | `contracts/registries/open-items.yaml` |
| `OPEN-API-12` | `contracts/registries/open-items.yaml` |
| `OPEN-API-120` | `contracts/registries/open-items.yaml` |
| `OPEN-API-121` | `contracts/registries/open-items.yaml` |
| `OPEN-API-13` | `contracts/registries/open-items.yaml` |
| `OPEN-API-14` | `contracts/registries/open-items.yaml` |
| `OPEN-API-15` | `contracts/registries/open-items.yaml` |
| `OPEN-API-16` | `contracts/registries/open-items.yaml` |
| `OPEN-API-17` | `contracts/registries/open-items.yaml` |
| `OPEN-API-18` | `contracts/registries/open-items.yaml` |
| `OPEN-API-19` | `contracts/registries/open-items.yaml` |
| `OPEN-API-20` | `contracts/registries/open-items.yaml` |
| `OPEN-API-21` | `contracts/registries/open-items.yaml` |
| `OPEN-API-22` | `contracts/registries/open-items.yaml` |
| `OPEN-API-23` | `contracts/registries/open-items.yaml` |
| `OPEN-API-24` | `contracts/registries/open-items.yaml` |
| `OPEN-API-25` | `contracts/registries/open-items.yaml` |
| `OPEN-API-26` | `contracts/registries/open-items.yaml` |
| `OPEN-API-27` | `contracts/registries/open-items.yaml` |
| `OPEN-API-28` | `contracts/registries/open-items.yaml` |
| `OPEN-API-29` | `contracts/registries/open-items.yaml` |
| `OPEN-API-30` | `contracts/registries/open-items.yaml` |
| `OPEN-API-31` | `contracts/registries/open-items.yaml` |
| `OPEN-API-32` | `contracts/registries/open-items.yaml` |
| `OPEN-API-33` | `contracts/registries/open-items.yaml` |
| `OPEN-API-34` | `contracts/registries/open-items.yaml` |
| `OPEN-API-35` | `contracts/registries/open-items.yaml` |
| `OPEN-API-36` | `docs/acceptance-criteria.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-37` | `contracts/registries/open-items.yaml` |
| `OPEN-API-38` | `docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md`, `docs/architecture/security-architecture.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-39` | `docs/acceptance-criteria.md`, `docs/adr/ADR-009-kms-vault.md`, `docs/adr/ADR-015-key-version-rotation.md`, `docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md`, `docs/architecture/data-flow-and-integration.md` ... (+5) |
| `OPEN-API-40` | `contracts/registries/open-items.yaml` |
| `OPEN-API-41` | `contracts/registries/open-items.yaml` |
| `OPEN-API-42` | `docs/adr/ADR-003-casbin-tenant-boundary.md`, `docs/adr/ADR-036-scope-aware-rls-hybrid.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-43` | `contracts/registries/open-items.yaml` |
| `OPEN-API-44` | `contracts/registries/open-items.yaml` |
| `OPEN-API-45` | `contracts/registries/open-items.yaml` |
| `OPEN-API-47` | `docs/acceptance-criteria.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-48` | `contracts/registries/open-items.yaml` |
| `OPEN-API-49` | `contracts/registries/open-items.yaml` |
| `OPEN-API-50` | `contracts/registries/open-items.yaml` |
| `OPEN-API-51` | `contracts/registries/open-items.yaml` |
| `OPEN-API-52` | `contracts/registries/open-items.yaml` |
| `OPEN-API-53` | `contracts/registries/open-items.yaml` |
| `OPEN-API-54` | `contracts/registries/open-items.yaml` |
| `OPEN-API-55` | `contracts/registries/open-items.yaml` |
| `OPEN-API-56` | `contracts/registries/open-items.yaml` |
| `OPEN-API-57` | `contracts/registries/open-items.yaml` |
| `OPEN-API-58` | `contracts/registries/open-items.yaml` |
| `OPEN-API-59` | `contracts/registries/open-items.yaml` |
| `OPEN-API-60` | `contracts/registries/open-items.yaml` |
| `OPEN-API-61` | `contracts/registries/open-items.yaml` |
| `OPEN-API-62` | `contracts/registries/open-items.yaml` |
| `OPEN-API-63` | `contracts/registries/open-items.yaml` |
| `OPEN-API-64` | `contracts/registries/open-items.yaml` |
| `OPEN-API-65` | `contracts/registries/open-items.yaml` |
| `OPEN-API-66` | `contracts/registries/open-items.yaml` |
| `OPEN-API-67` | `contracts/registries/open-items.yaml` |
| `OPEN-API-68` | `contracts/registries/open-items.yaml` |
| `OPEN-API-69` | `contracts/registries/open-items.yaml` |
| `OPEN-API-70` | `docs/architecture/data-flow-and-integration.md`, `docs/architecture/threat-model.md`, `docs/design/ai-gateway/ai-gateway.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-71` | `docs/architecture/data-flow-and-integration.md`, `docs/architecture/threat-model.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-72` | `contracts/registries/open-items.yaml` |
| `OPEN-API-73` | `contracts/registries/open-items.yaml` |
| `OPEN-API-74` | `contracts/registries/open-items.yaml` |
| `OPEN-API-75` | `docs/acceptance-criteria.md`, `docs/architecture/threat-model.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-76` | `docs/architecture/threat-model.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-77` | `docs/architecture/data-flow-and-integration.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-78` | `docs/architecture/resilience-and-multi-region.md`, `docs/architecture/security-architecture.md`, `docs/architecture/technology-decisions.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-79` | `docs/architecture/threat-model.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-80` | `contracts/registries/open-items.yaml` |
| `OPEN-API-81` | `contracts/registries/open-items.yaml` |
| `OPEN-API-82` | `contracts/registries/open-items.yaml` |
| `OPEN-API-83` | `docs/acceptance-criteria.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-84` | `contracts/registries/open-items.yaml` |
| `OPEN-API-85` | `contracts/registries/open-items.yaml` |
| `OPEN-API-86` | `contracts/registries/open-items.yaml` |
| `OPEN-API-87` | `contracts/registries/open-items.yaml` |
| `OPEN-API-88` | `contracts/registries/open-items.yaml` |
| `OPEN-API-89` | `contracts/registries/open-items.yaml` |
| `OPEN-API-90` | `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md`, `docs/design/auth/authentication.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-91` | `contracts/registries/open-items.yaml` |
| `OPEN-API-92` | `contracts/registries/open-items.yaml` |
| `OPEN-API-93` | `contracts/registries/open-items.yaml` |
| `OPEN-API-94` | `docs/architecture/security-architecture.md`, `docs/architecture/threat-model.md`, `docs/design/governance/identity-governance.md`, `docs/design/infrastructure/platform.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-95` | `contracts/registries/open-items.yaml` |
| `OPEN-API-96` | `docs/architecture/security-architecture.md`, `docs/design/infrastructure/platform.md`, `docs/design/protocol/protocols.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-97` | `contracts/registries/open-items.yaml` |
| `OPEN-API-98` | `contracts/registries/open-items.yaml` |
| `OPEN-API-99` | `docs/acceptance-criteria.md`, `contracts/registries/open-items.yaml` |
| `OPEN-API-NNN` | `docs/engineering/review-playbook.md` |
| `OPEN-DESIGN-01` | `contracts/registries/open-items.yaml` |
| `OPEN-DESIGN-02` | `contracts/registries/open-items.yaml` |
| `OPEN-DESIGN-03` | `contracts/registries/open-items.yaml` |
| `OPEN-DESIGN-04` | `contracts/registries/open-items.yaml` |
| `OPEN-DESIGN-05` | `contracts/registries/open-items.yaml` |
| `OPEN-DESIGN-06` | `contracts/registries/open-items.yaml` |
| `OPEN-DESIGN-07` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-01` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-02` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-03` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-04` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-05` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-06` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-07` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-08` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-09` | `docs/design/frontend/console.md`, `docs/design/infrastructure/platform.md`, `contracts/registries/open-items.yaml` |
| `OPEN-FE-10` | `docs/acceptance-criteria.md`, `contracts/registries/open-items.yaml` |
| `OPEN-FE-11` | `contracts/registries/open-items.yaml` |
| `OPEN-FE-12` | `contracts/registries/open-items.yaml` |
| `OPEN-PERF-01` | `contracts/registries/open-items.yaml` |

## 需求 ↔ 验收条件 交叉索引

| 需求编号 | 关联 AC | 需求定义文件 |
|---------|---------|-------------|
| `APP-001` | `AC-APP-001` | `docs/requirements/functional.md` |
| `APP-002` | `AC-APP-001` | `docs/requirements/functional.md` |
| `APP-003` | `AC-APP-001` | `docs/requirements/functional.md` |
| `APP-004` | `AC-APP-001` | `docs/requirements/functional.md` |
| `APP-005` | `AC-APP-001`、`AC-TOKEN-014` | `docs/requirements/functional.md` |
| `APP-006` | `AC-APP-002` | `docs/requirements/functional.md` |
| `APP-007` | `AC-APP-002` | `docs/requirements/functional.md` |
| `APP-008` | `AC-COV-010` | `docs/requirements/functional.md` |
| `APP-009` | `AC-APP-002` | `docs/requirements/functional.md` |
| `APP-010` | `AC-APP-001` | `docs/requirements/functional.md` |
| `APP-011` | `AC-COV-011` | `docs/requirements/functional.md` |
| `APP-012` | `AC-COV-011` | `docs/requirements/functional.md` |
| `AUTH-001` | `AC-AUTH-001`、`AC-SESSION-002` | `docs/requirements/functional.md` |
| `AUTH-002` | `AC-AUTH-001` | `docs/requirements/functional.md` |
| `AUTH-003` | `AC-AUTH-001` | `docs/requirements/functional.md` |
| `AUTH-004` | `AC-AUTH-003` | `docs/requirements/functional.md` |
| `AUTH-005` | `AC-AUTH-003` | `docs/requirements/functional.md` |
| `AUTH-006` | `AC-AUTH-003` | `docs/requirements/functional.md` |
| `AUTH-007` | `AC-AUTH-003` | `docs/requirements/functional.md` |
| `AUTH-008` | `AC-AUTH-003` | `docs/requirements/functional.md` |
| `AUTH-009` | `AC-COV-001` | `docs/requirements/functional.md` |
| `AUTH-010` | `AC-AUTH-012` | `docs/requirements/functional.md` |
| `AUTH-011` | `AC-AUTH-012` | `docs/requirements/functional.md` |
| `AUTH-012` | `AC-COV-002` | `docs/requirements/functional.md` |
| `AUTH-013` | `AC-COV-002` | `docs/requirements/functional.md` |
| `AUTH-014` | `AC-COV-002` | `docs/requirements/functional.md` |
| `AUTH-015` | `AC-COV-002` | `docs/requirements/functional.md` |
| `AUTH-016` | `AC-COV-002` | `docs/requirements/functional.md` |
| `AUTH-017` | `AC-OAUTH-001`、`AC-TOKEN-012` | `docs/requirements/functional.md` |
| `AUTH-018` | `AC-OAUTH-001` | `docs/requirements/functional.md` |
| `AUTH-019` | `AC-TOKEN-009` | `docs/requirements/functional.md` |
| `AUTH-020` | `AC-TOKEN-001`、`AC-TOKEN-005` | `docs/requirements/functional.md` |
| `AUTH-021` | `AC-TOKEN-010` | `docs/requirements/functional.md` |
| `AUTH-022` | `AC-TOKEN-011` | `docs/requirements/functional.md` |
| `AUTH-023` | `AC-COV-003` | `docs/requirements/functional.md` |
| `AUTH-024` | `AC-AUTH-005`、`AC-TOKEN-003`、`AC-TOKEN-015` | `docs/requirements/functional.md` |
| `AUTH-025` | `AC-TOKEN-013` | `docs/requirements/functional.md` |
| `AUTH-026` | `AC-TOKEN-002`、`AC-TOKEN-004` | `docs/requirements/functional.md` |
| `AUTH-027` | `AC-TOKEN-006` | `docs/requirements/functional.md` |
| `AUTH-028` | `AC-TOKEN-007` | `docs/requirements/functional.md` |
| `AUTH-029` | `AC-CRYPTO-002`、`AC-JWKS-001`、`AC-JWKS-002`、`AC-TOKEN-007` | `docs/requirements/functional.md` |
| `AUTH-030` | `AC-TOKEN-001`、`AC-TOKEN-005` | `docs/requirements/functional.md` |
| `AUTH-031` | `AC-TOKEN-008` | `docs/requirements/functional.md` |
| `AUTH-032` | `AC-COV-004` | `docs/requirements/functional.md` |
| `AUTH-033` | `AC-SESSION-004`、`AC-TOKEN-016` | `docs/requirements/functional.md` |
| `AUTH-034` | `AC-PROTO-001` | `docs/requirements/functional.md` |
| `AUTH-035` | `AC-PROTO-005` | `docs/requirements/functional.md` |
| `AUTH-036` | `AC-PROTO-001` | `docs/requirements/functional.md` |
| `AUTH-037` | `AC-PROTO-001` | `docs/requirements/functional.md` |
| `AUTH-038` | `AC-PROTO-001`、`AC-PROTO-005` | `docs/requirements/functional.md` |
| `AUTH-039` | `AC-PROTO-004` | `docs/requirements/functional.md` |
| `AUTH-040` | `AC-PROTO-004` | `docs/requirements/functional.md` |
| `AUTH-041` | `AC-AUTH-007` | `docs/requirements/functional.md` |
| `AUTH-042` | `AC-AUTH-008` | `docs/requirements/functional.md` |
| `AUTH-043` | `AC-AUTH-007` | `docs/requirements/functional.md` |
| `AUTH-044` | `AC-AUTH-004`、`AC-AUTH-011` | `docs/requirements/functional.md` |
| `AUTH-045` | `AC-AUTH-012` | `docs/requirements/functional.md` |
| `AUTH-046` | `AC-AUTH-012` | `docs/requirements/functional.md` |
| `AUTH-047` | `AC-AUTH-013` | `docs/requirements/functional.md` |
| `AUTH-048` | `AC-AUTH-007` | `docs/requirements/functional.md` |
| `AUTH-049` | `AC-AUTH-004` | `docs/requirements/functional.md` |
| `AUTH-050` | `AC-AUTH-004` | `docs/requirements/functional.md` |
| `AUTH-051` | `AC-AUTH-014` | `docs/requirements/functional.md` |
| `AUTH-052` | `AC-COV-005` | `docs/requirements/functional.md` |
| `AUTH-053` | `AC-COV-005` | `docs/requirements/functional.md` |
| `AUTH-054` | `AC-COV-005` | `docs/requirements/functional.md` |
| `AUTH-055` | `AC-COV-005` | `docs/requirements/functional.md` |
| `AUTH-056` | `AC-COV-005` | `docs/requirements/functional.md` |
| `AUTH-057` | `AC-COV-005` | `docs/requirements/functional.md` |
| `AUTH-058` | `AC-COV-005` | `docs/requirements/functional.md` |
| `AUTH-059` | `AC-COV-006` | `docs/requirements/functional.md` |
| `AUTH-060` | `AC-COV-006` | `docs/requirements/functional.md` |
| `AUTH-061` | `AC-COV-006` | `docs/requirements/functional.md` |
| `AUTH-062` | `AC-COV-006` | `docs/requirements/functional.md` |
| `AUTH-063` | `AC-AUTH-007` | `docs/requirements/functional.md` |
| `AUTH-064` | `AC-AUTH-008` | `docs/requirements/functional.md` |
| `AUTH-065` | `AC-COV-007` | `docs/requirements/functional.md` |
| `AUTH-066` | `AC-AUTH-007` | `docs/requirements/functional.md` |
| `AUTH-067` | `AC-AUTH-016` | `docs/requirements/functional.md` |
| `AUTH-068` | `AC-AUTH-016` | `docs/requirements/functional.md` |
| `AUTH-069` | `AC-AUTH-003` | `docs/requirements/functional.md` |
| `AUTH-070` | `AC-AUTH-003` | `docs/requirements/functional.md` |
| `AUTH-071` | `AC-AUTH-002`、`AC-AUTH-006` | `docs/requirements/functional.md` |
| `AUTH-072` | `AC-PROTO-002`、`AC-PROTO-006` | `docs/requirements/functional.md` |
| `AUTH-073` | `AC-PROTO-003` | `docs/requirements/functional.md` |
| `AUTH-074` | `AC-PERM-004`、`AC-TOKEN-007` | `docs/requirements/functional.md` |
| `AUTH-075` | `AC-AUTH-012` | `docs/requirements/functional.md` |
| `AUTH-076` | `AC-PROTO-001`、`AC-SESSION-004` | `docs/requirements/functional.md` |
| `AUTH-077` | `AC-NCIDAS-001`、`AC-NCIDAS-003` | `docs/requirements/functional.md` |
| `AUTH-078` | `AC-NCIDAS-002`、`AC-NCIDAS-008` | `docs/requirements/functional.md` |
| `AUTH-079` | `AC-NCIDAS-004` | `docs/requirements/functional.md` |
| `AUTH-080` | `AC-NCIDAS-005`、`AC-NCIDAS-006`、`AC-NCIDAS-007` | `docs/requirements/functional.md` |
| `AUTH-093` | `AC-TOKEN-011` | `docs/requirements/functional.md` |
| `AUTH-094` | `AC-B2B-002` | `docs/requirements/functional.md` |
| `AUTH-095` | `AC-PROTO-005` | `docs/requirements/functional.md` |
| `AUTH-096` | `AC-B2B-002` | `docs/requirements/functional.md` |
| `AUTH-097` | `AC-B2B-002` | `docs/requirements/functional.md` |
| `AUTH-098` | `AC-B2B-002` | `docs/requirements/functional.md` |
| `AUTH-099` | `AC-AUTH-008` | `docs/requirements/functional.md` |
| `AUTH-100` | `AC-AUTH-008` | `docs/requirements/functional.md` |
| `AUTH-101` | `AC-AUTH-007` | `docs/requirements/functional.md` |
| `AUTH-102` | `AC-AUTH-008` | `docs/requirements/functional.md` |
| `AUTH-104` | `AC-AUTH-014` | `docs/requirements/functional.md` |
| `AUTH-105` | `AC-AUTH-015`、`AC-RISK-001` | `docs/requirements/functional.md` |
| `B2B-001` | `AC-B2B-001` | `docs/requirements/functional.md` |
| `B2B-002` | `AC-B2B-001` | `docs/requirements/functional.md` |
| `B2B-003` | `AC-B2B-001` | `docs/requirements/functional.md` |
| `B2B-004` | `AC-B2B-002` | `docs/requirements/functional.md` |
| `B2B-005` | `AC-B2B-002` | `docs/requirements/functional.md` |
| `B2B-006` | `AC-COV-025` | `docs/requirements/functional.md` |
| `COMM-001` | `AC-API-005` | `docs/requirements/functional.md` |
| `COMM-002` | `AC-COMM-001`、`AC-COMM-004`、`AC-PAY-010` | `docs/requirements/functional.md` |
| `COMM-003` | `AC-COMM-001`、`AC-PAY-010` | `docs/requirements/functional.md` |
| `COMM-004` | `AC-COMM-007` | `docs/requirements/functional.md` |
| `COMM-005` | `AC-COMM-001` | `docs/requirements/functional.md` |
| `COMM-006` | `AC-COMM-002` | `docs/requirements/functional.md` |
| `COMM-007` | `AC-COMM-004` | `docs/requirements/functional.md` |
| `COMM-008` | `AC-COMM-002`、`AC-METER-002` | `docs/requirements/functional.md` |
| `COMM-009` | `AC-COMM-002` | `docs/requirements/functional.md` |
| `COMM-010` | `AC-COMM-003`、`AC-COMM-004`、`AC-COMM-005`、`AC-PAY-001`、`AC-PAY-002`、`AC-PAY-003`、`AC-PAY-005`、`AC-PAY-006`、`AC-PAY-007`、`AC-PAY-008`、`AC-PAY-009` | `docs/requirements/functional.md` |
| `COMM-011` | `AC-COMM-004`、`AC-COMM-005`、`AC-COMM-006`、`AC-PAY-004`、`AC-PAY-010` | `docs/requirements/functional.md` |
| `COMM-012` | `AC-COMM-006` | `docs/requirements/functional.md` |
| `COMM-013` | `AC-COMM-006` | `docs/requirements/functional.md` |
| `DATA-AS-001` | `AC-DATA-006`、`AC-EVENT-001`、`AC-EVENT-002`、`AC-IDEM-001`、`AC-OUTBOX-001`、`AC-OUTBOX-003` | `docs/requirements/data.md` |
| `DATA-AU-001` | `AC-AUDITCHAIN-001`、`AC-AUDITCHAIN-002` | `docs/requirements/data.md` |
| `DATA-MT-001` | `AC-METER-001` | `docs/requirements/data.md` |
| `DATA-RD-001` | `AC-API-006`、`AC-API-007`、`AC-RLS-001`、`AC-RLS-002`、`AC-TENANT-002`、`AC-TENANT-004` | `docs/requirements/data.md` |
| `DATA-WR-001` | `AC-AUDITCHAIN-001`、`AC-EVENT-001`、`AC-OUTBOX-001` | `docs/requirements/data.md` |
| `DB-REQ-005` | `AC-API-011`、`AC-DATA-002`、`AC-DATA-003`、`AC-DATA-004`、`AC-DATA-007`、`AC-DATA-008`、`AC-DATA-015`、`AC-MIGRATE-001`、`AC-MIGRATE-002` | `docs/requirements/data.md` |
| `DR-001` | `AC-DR-002` | `docs/requirements/non-functional.md` |
| `DR-002` | `AC-DR-001` | `docs/requirements/non-functional.md` |
| `DR-003` | `AC-COV-027` | `docs/requirements/non-functional.md` |
| `DR-004` | `AC-CRYPTO-001` | `docs/requirements/non-functional.md` |
| `DR-005` | `AC-DR-001` | `docs/requirements/non-functional.md` |
| `EXT-001` | `AC-EXT-001` | `docs/requirements/functional.md` |
| `EXT-002` | `AC-EXT-001` | `docs/requirements/functional.md` |
| `EXT-003` | `AC-EXT-002` | `docs/requirements/functional.md` |
| `EXT-004` | `AC-EXT-001` | `docs/requirements/functional.md` |
| `FE-001` | `AC-API-009`、`AC-API-010`、`AC-FE-018`、`AC-FEGOV-002`、`AC-FEGOV-003`、`AC-FEGOV-007`、`AC-FEGOV-008`、`AC-FEGOV-010`、`AC-FEGOV-011` | `docs/requirements/functional.md` |
| `FE-002` | `AC-FE-002` | `docs/requirements/functional.md` |
| `FE-003` | `AC-FE-003`、`AC-FEGOV-003`、`AC-FEGOV-004` | `docs/requirements/functional.md` |
| `FE-004` | `AC-FE-004`、`AC-FE-018` | `docs/requirements/functional.md` |
| `FE-005` | `AC-FE-005` | `docs/requirements/functional.md` |
| `FE-006` | `AC-FE-006`、`AC-FE-018` | `docs/requirements/functional.md` |
| `FE-007` | `AC-FE-007` | `docs/requirements/functional.md` |
| `FE-008` | `AC-FE-008` | `docs/requirements/functional.md` |
| `FE-009` | `AC-FE-009` | `docs/requirements/functional.md` |
| `FE-010` | `AC-FE-010`、`AC-FE-018` | `docs/requirements/functional.md` |
| `FE-011` | `AC-FE-011`、`AC-SEC-003` | `docs/requirements/functional.md` |
| `FE-012` | `AC-FE-012`、`AC-FEGOV-002` | `docs/requirements/functional.md` |
| `FE-013` | `AC-FE-013`、`AC-FEGOV-001` | `docs/requirements/functional.md` |
| `FE-014` | `AC-FE-001`、`AC-FE-014` | `docs/requirements/functional.md` |
| `FE-015` | `AC-FE-015` | `docs/requirements/functional.md` |
| `FE-016` | `AC-FE-016` | `docs/requirements/functional.md` |
| `FE-017` | `AC-FE-001`、`AC-FE-017` | `docs/requirements/functional.md` |
| `IGA-001` | `AC-COV-022` | `docs/requirements/functional.md` |
| `IGA-002` | `AC-IGA-002` | `docs/requirements/functional.md` |
| `IGA-003` | `AC-IGA-001` | `docs/requirements/functional.md` |
| `IGA-004` | `AC-IGA-001`、`AC-IGA-002` | `docs/requirements/functional.md` |
| `IGA-005` | `AC-COV-023` | `docs/requirements/functional.md` |
| `IGA-007` | `AC-SEC-005` | `docs/requirements/functional.md` |
| `IGA-008` | `AC-IGA-002` | `docs/requirements/functional.md` |
| `IGA-010` | `AC-IGA-002` | `docs/requirements/functional.md` |
| `INFRA-001` | `AC-SEC-003`、`AC-WEBHOOK-001`、`AC-WEBHOOK-002` | `docs/requirements/functional.md` |
| `INFRA-002` | `AC-OUTBOX-001` | `docs/requirements/functional.md` |
| `INFRA-003` | `AC-COMM-003`、`AC-WEBHOOK-002` | `docs/requirements/functional.md` |
| `INFRA-004` | `AC-WEBHOOK-001` | `docs/requirements/functional.md` |
| `INFRA-005` | `AC-WEBHOOK-001` | `docs/requirements/functional.md` |
| `INFRA-006` | `AC-WEBHOOK-001` | `docs/requirements/functional.md` |
| `INFRA-007` | `AC-COV-014` | `docs/requirements/functional.md` |
| `INFRA-008` | `AC-COV-014` | `docs/requirements/functional.md` |
| `INFRA-009` | `AC-COV-014` | `docs/requirements/functional.md` |
| `INFRA-010` | `AC-COV-014` | `docs/requirements/functional.md` |
| `INFRA-011` | `AC-COV-015` | `docs/requirements/functional.md` |
| `INFRA-012` | `AC-PROTO-003` | `docs/requirements/functional.md` |
| `INFRA-013` | `AC-COV-015`、`AC-PROTO-003` | `docs/requirements/functional.md` |
| `INFRA-014` | `AC-PROTO-003` | `docs/requirements/functional.md` |
| `INFRA-015` | `AC-COV-016` | `docs/requirements/functional.md` |
| `INFRA-016` | `AC-COV-016` | `docs/requirements/functional.md` |
| `INFRA-017` | `AC-COV-016` | `docs/requirements/functional.md` |
| `INFRA-018` | `AC-COV-016` | `docs/requirements/functional.md` |
| `INFRA-019` | `AC-SEC-005` | `docs/requirements/functional.md` |
| `INFRA-020` | `AC-COV-017` | `docs/requirements/functional.md` |
| `INFRA-021` | `AC-WEBHOOK-001` | `docs/requirements/functional.md` |
| `INFRA-022` | `AC-EVENT-001` | `docs/requirements/functional.md` |
| `METER-001` | `AC-METER-001`、`AC-METER-002`、`AC-OUTBOX-002` | `docs/requirements/functional.md` |
| `METER-002` | `AC-METER-001` | `docs/requirements/functional.md` |
| `METER-003` | `AC-METER-001` | `docs/requirements/functional.md` |
| `METER-004` | `AC-METER-002` | `docs/requirements/functional.md` |
| `METER-005` | `AC-METER-001` | `docs/requirements/functional.md` |
| `ORG-004` | `AC-PERM-005`、`AC-REBAC-002`、`AC-RLS-001`、`AC-RLS-002`、`AC-TENANT-001`、`AC-TENANT-002`、`AC-TENANT-003`、`AC-TENANT-004` | `docs/requirements/functional.md` |
| `ORG-008` | `AC-B2B-001` | `docs/requirements/functional.md` |
| `ORG-009` | `AC-B2B-001`、`AC-FE-005`、`AC-SESSION-001` | `docs/requirements/functional.md` |
| `ORG-016` | `AC-DR-002` | `docs/requirements/functional.md` |
| `ORG-019` | `AC-METER-002` | `docs/requirements/functional.md` |
| `ORG-020` | `AC-METER-002` | `docs/requirements/functional.md` |
| `PERM-001` | `AC-PERM-001` | `docs/requirements/functional.md` |
| `PERM-002` | `AC-PERM-002` | `docs/requirements/functional.md` |
| `PERM-003` | `AC-PERM-001` | `docs/requirements/functional.md` |
| `PERM-004` | `AC-PERM-002` | `docs/requirements/functional.md` |
| `PERM-005` | `AC-PERM-002` | `docs/requirements/functional.md` |
| `PERM-006` | `AC-PERM-002` | `docs/requirements/functional.md` |
| `PERM-007` | `AC-PERM-001` | `docs/requirements/functional.md` |
| `PERM-008` | `AC-PERM-002` | `docs/requirements/functional.md` |
| `PERM-009` | `AC-PERM-002` | `docs/requirements/functional.md` |
| `PERM-010` | `AC-PERM-001`、`AC-PERM-003`、`AC-PERM-005` | `docs/requirements/functional.md` |
| `PERM-011` | `AC-PERM-001` | `docs/requirements/functional.md` |
| `PERM-012` | `AC-PERM-004` | `docs/requirements/functional.md` |
| `PRIV-001` | `AC-PRIV-001`、`AC-PRIV-002` | `docs/requirements/non-functional.md` |
| `PRIV-009` | `AC-CRYPTO-001`、`AC-CRYPTO-002` | `docs/requirements/non-functional.md` |
| `PRIV-010` | `AC-DR-002` | `docs/requirements/non-functional.md` |
| `PROV-001` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `PROV-002` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `PROV-003` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `PROV-004` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `PROV-005` | `AC-COV-012` | `docs/requirements/functional.md` |
| `PROV-006` | `AC-PAY-001` | `docs/requirements/functional.md` |
| `PROV-007` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `PROV-008` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `PROV-009` | `AC-PAY-007` | `docs/requirements/functional.md` |
| `PROV-010` | `AC-COV-013` | `docs/requirements/functional.md` |
| `PROV-011` | `AC-COV-013` | `docs/requirements/functional.md` |
| `REBAC-001` | `AC-REBAC-001` | `docs/requirements/functional.md` |
| `REBAC-002` | `AC-REBAC-001`、`AC-REBAC-002` | `docs/requirements/functional.md` |
| `REBAC-003` | `AC-REBAC-001` | `docs/requirements/functional.md` |
| `REBAC-004` | `AC-REBAC-001` | `docs/requirements/functional.md` |
| `REBAC-005` | `AC-REBAC-002` | `docs/requirements/functional.md` |
| `REBAC-006` | `AC-COV-020` | `docs/requirements/functional.md` |
| `REBAC-007` | `AC-COV-020` | `docs/requirements/functional.md` |
| `REBAC-008` | `AC-PERM-001` | `docs/requirements/functional.md` |
| `REBAC-010` | `AC-COV-021` | `docs/requirements/functional.md` |
| `RISK-001` | `AC-SESSION-003` | `docs/requirements/functional.md` |
| `RISK-005` | `AC-RISK-001`、`AC-SESSION-003` | `docs/requirements/functional.md` |
| `RISK-006` | `AC-RISK-001` | `docs/requirements/functional.md` |
| `RISK-007` | `AC-RISK-002` | `docs/requirements/functional.md` |
| `RISK-008` | `AC-AUTH-009`、`AC-RISK-002` | `docs/requirements/functional.md` |
| `RISK-009` | `AC-RISK-002` | `docs/requirements/functional.md` |
| `RISK-010` | `AC-COV-024` | `docs/requirements/functional.md` |
| `RISK-012` | `AC-RISK-002` | `docs/requirements/functional.md` |
| `RISK-013` | `AC-AUDITCHAIN-001`、`AC-AUDITCHAIN-002`、`AC-CRYPTO-003`、`AC-RISK-003` | `docs/requirements/functional.md` |
| `RISK-014` | `AC-AUDITCHAIN-002` | `docs/requirements/functional.md` |
| `SEC-001` | `AC-SEC-004` | `docs/requirements/functional.md` |
| `SEC-002` | `AC-SEC-004` | `docs/requirements/functional.md` |
| `SEC-003` | `AC-RATE-001`、`AC-RATE-002`、`AC-RATELIMIT-001`、`AC-RATELIMIT-002`、`AC-SEC-001` | `docs/requirements/functional.md` |
| `SEC-004` | `AC-SEC-002` | `docs/requirements/functional.md` |
| `SEC-005` | `AC-COV-018` | `docs/requirements/functional.md` |
| `SEC-006` | `AC-COV-019` | `docs/requirements/functional.md` |
| `SEC-007` | `AC-COV-019` | `docs/requirements/functional.md` |
| `SEC-008` | `AC-CRYPTO-004`、`AC-JWKS-001`、`AC-JWKS-002`、`AC-KEY-001`、`AC-KEY-002`、`AC-KEY-003`、`AC-KEY-004`、`AC-PAY-007` | `docs/requirements/functional.md` |
| `SEC-009` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `SEC-010` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `SEC-011` | `AC-PROV-001` | `docs/requirements/functional.md` |
| `SEC-012` | `AC-AUTH-012`、`AC-COV-002`、`AC-RATE-002`、`AC-RATELIMIT-001`、`AC-RATELIMIT-002` | `docs/requirements/functional.md` |
| `USER-001` | `AC-USER-001` | `docs/requirements/functional.md` |
| `USER-002` | `AC-USER-001` | `docs/requirements/functional.md` |
| `USER-003` | `AC-COV-008` | `docs/requirements/functional.md` |
| `USER-004` | `AC-COV-008` | `docs/requirements/functional.md` |
| `USER-005` | `AC-COV-009` | `docs/requirements/functional.md` |
| `USER-006` | `AC-USER-002` | `docs/requirements/functional.md` |
| `USER-007` | `AC-USER-002` | `docs/requirements/functional.md` |
| `USER-008` | `AC-USER-002` | `docs/requirements/functional.md` |
| `USER-009` | `AC-USER-002` | `docs/requirements/functional.md` |
| `USER-010` | `AC-USER-002` | `docs/requirements/functional.md` |
| `USER-011` | `AC-USER-002` | `docs/requirements/functional.md` |
| `USER-012` | `AC-USER-003` | `docs/requirements/functional.md` |
| `USER-013` | `AC-USER-003` | `docs/requirements/functional.md` |
| `USER-014` | `AC-USER-003` | `docs/requirements/functional.md` |
| `USER-015` | `AC-USER-003` | `docs/requirements/functional.md` |
| `USER-016` | `AC-USER-003` | `docs/requirements/functional.md` |
| `USER-017` | `AC-USER-001` | `docs/requirements/functional.md` |
| `USER-018` | `AC-AUTH-009` | `docs/requirements/functional.md` |
| `USER-019` | `AC-USER-001` | `docs/requirements/functional.md` |
| `USER-020` | `AC-USER-001` | `docs/requirements/functional.md` |
| `USER-021` | `AC-USER-001` | `docs/requirements/functional.md` |
| `WLI-001` | `AC-WLI-001` | `docs/requirements/functional.md` |
| `WLI-002` | `AC-WLI-002` | `docs/requirements/functional.md` |
| `WLI-003` | `AC-WLI-002` | `docs/requirements/functional.md` |
| `WLI-004` | `AC-WLI-002` | `docs/requirements/functional.md` |
| `WLI-005` | `AC-WLI-002` | `docs/requirements/functional.md` |
| `WLI-006` | `AC-COV-026` | `docs/requirements/functional.md` |

---

> **本文件由 `scripts/gen_traceability.py` 自动生成，禁止手改。**
> 重新生成：`python3 scripts/gen_traceability.py`
> 零差异门禁：`python3 scripts/gen_traceability.py --check`
