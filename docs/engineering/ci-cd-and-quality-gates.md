---
doc_id: GL-IAM-ENG-006
title: CI/CD 流水线与质量门禁
version: 1.0.0
status: draft
owner: 研发负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ENG-001
downstream:
- GL-IAM-TST-001
related:
- .github/workflows/ci.yml
- .github/workflows/release.yml
- .github/workflows/nightly-db.yml
- .github/workflows/national-db-ci.yml
- scripts/check-generated-zero-diff.sh
- scripts/check-migrations.sh
- scripts/check-openapi-contract.sh
- scripts/check-frontend-coverage.py
- scripts/check-ac-traceability.py
- contracts/registries/known-red.yaml
- docs/testing/test-report.md
- docs/release/release-plan.md
classification: internal
---

# CI/CD 流水线与质量门禁

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 研发负责人、测试负责人、SRE负责人 | 按当前工作流重建作业、阻断条件、覆盖率口径、发布触发和未覆盖边界 | 待评审 |

## 1. 原则与证据口径

CI 的结论只对具体提交、工作树、依赖锁、服务版本和运行参数有效。工作流中存在某一步，不等于最近一次运行成功；历史徽章、历史测试报告和本地静态阅读都不能替代本次运行记录。失败是否属于 known-red，必须以 [known-red.yaml](../../contracts/registries/known-red.yaml) 的当前登记、期限和证据为准，不得静默提高基线。

`[代码事实]` 主工作流 [ci.yml](../../.github/workflows/ci.yml) 在 push/PR 到 `main`、`develop` 时触发，同一 ref 的新运行会取消旧运行；Go 版本从 `go.mod` 读取，CI 当前使用 Node 22、pnpm 12.18.0。下文描述作业设计，不声称本轮已触发或通过任何 GitHub Actions 运行。

## 2. 主 CI 作业

### 2.1 backend

环境启动 PostgreSQL 18 与 Redis 8，并显式设置 `REDIS_ADDR`、`SESSION_CACHE_DRIVER=redis`、`RATE_LIMIT_REDIS_ADDR`、`CAPTCHA_STORE_DRIVER=redis`。主要步骤：

1. 安装 Python 门禁依赖、pnpm/Node 和前端依赖，供 Schema 生成格式使用。
2. 执行 `gen_schema.py --dialect postgresql --all`，按版本应用 `db/postgresql` 的 V*.sql，再运行 `check-schema-vs-db.py --fail-fast`。
3. 对运行数据库执行 RLS policy 内容检查。
4. `go build ./...`、`go vet ./...`。
5. 执行：

```bash
go test -cover -coverprofile=coverage.out -race -count=1 \
  -timeout=600s ./internal/...
```

6. 用 `go tool cover -func=coverage.out` 的总覆盖率与 **38%** 比较，低于 38% 失败。

该 38% 是 `./internal/...`、本次 race/cover 运行的总语句覆盖率门槛，不是 `cmd/...` 或全仓所有 Go 包口径，也不是当前实测覆盖率。它不替代分域关键路径、跨租户、协议兼容或真实外部系统验收。

### 2.2 p1-seed-verify

该作业建立非 superuser 的迁移/运行角色和独立数据库，运行 `TestSeedAdminSeesOrganizationList_Integration`，并检查日志中没有 SKIP、无测试或“证据不足”。它防止种子管理员到组织列表的关键集成测试被静默跳过；单一 P1 用例通过不能外推为全部种子、权限和前端旅程通过。

### 2.3 frontend

执行顺序为：

```text
pnpm install --frozen-lockfile
pnpm audit --audit-level=high
pnpm run typecheck
pnpm run lint
pnpm run format:check
pnpm run test -- --run
pnpm run build
python3 scripts/check-bundle-budget.py
```

构建产物 `web/dist` 作为 `frontend-dist` artifact 上传，保留 7 天。当前 Vitest 未配置统一覆盖率百分比门槛，因此不得把 `check-frontend-coverage.py` 的“页面/路由/菜单闭合”解释为前端代码行覆盖率；后者只检查路由、懒加载、孤儿页面、菜单可达性和生成菜单表等结构关系。

### 2.4 gates

`gates` 同时准备 PostgreSQL、Redis、Python、Go、goimports、Node/pnpm 和前端依赖，是契约与静态门禁的主要集合：

| 类别 | 当前检查示例 |
|---|---|
| 脚本自检 | 逐个执行 `scripts/test_*.py` |
| 分层与模块 | `check-layers.sh`、`check-module-boundaries.sh --strict`、`check-data-flow.sh` |
| 数据库 | DB convention、Schema parity、SQL portability、SQL column drift、SQL runtime、rollback independence |
| API 与错误 | API params、error writer、OpenAPI 生成确定性、OpenAPI contract、路由与 surface 契约测试 |
| 代码风格 | `gofmt`、`goimports`、`check-naming.sh` |
| 注册表与生成物 | `check-registry-sync.py`、`check-generated-zero-diff.sh`、权限 key、i18n key |
| 前端接线 | coverage closure、UI wiring、form/detail pattern `--strict` |
| 配置与 URL | 生产裸 `os.Getenv` 单点约束、`paths.ts` 单点约束 |
| 追溯与文档 | `check-ac-traceability.py`、`RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh` |

SQL runtime 使用独立的 `_sqlcheck` 数据库；rollback independence 会按脚本重置其目标库。本地复现必须使用隔离库，不能把 CI 中的数据库名和账号照搬到共享环境。

### 2.5 linter

`linter` 使用完整 Git 历史安装并运行 `golangci-lint v2.15.0`，先执行 `config verify`，再以 `REQUIRE_GOLANGCI_LINT=1` 和 BASE_REF 运行 `scripts/check-lint.sh --strict`。完整历史用于增量比较；本地浅克隆可能使 `--new-from-rev` 退化为更大范围检查，这不等于可以忽略新增问题。

### 2.6 docker

`docker` 依赖 `backend`、`frontend`、`gates`：

1. 用测试占位变量执行 `docker compose config`。
2. BuildKit 构建 `production` 目标但不推送。
3. Syft 生成 SPDX JSON SBOM。
4. Trivy 对 CRITICAL/HIGH、`ignore-unfixed: true` 的镜像漏洞按 `exit-code: 1` 阻断。
5. 启动真实 PostgreSQL、Redis 和应用容器，轮询 `/healthz`，输出失败日志并清理。

CI 中的占位密钥和域名只用于一次性容器，不是可复用的部署配置。健康检查通过不证明迁移、登录、权限、支付、AI 或生产 TLS/Ingress 已验收。

### 2.7 security、perf 与 slo_gate

- `security` 执行 gosec high+、`govulncheck ./...`，PR 还执行 dependency review。前端 high 及以上依赖审计在 `frontend` 作业。
- `perf` 依赖 backend，启动带测试配置、PostgreSQL 和 Redis 的服务，调用 `tests/perf/vegeta.sh`（当前参数为 15s、50）；若脚本不存在会输出跳过信息。该短时回归不能证明容量、显著性、生产 SLO 或长期稳定性。
- `slo_gate` 仅在仓库变量 `SLO_PROMETHEUS_URL` 非空时运行，使用 `cmd/slo-budget` 和 `contracts/registries/slo.yaml`，最低剩余预算为 10。未配置时该作业不构成已检查的 SLO 证据。

## 3. 方言与专项工作流

| 工作流 | 触发/用途 | 不能替代的证据 |
|---|---|---|
| `nightly-db.yml` | MySQL 等方言的夜间数据库检查 | 单次成功不能关闭全部跨租户、调度器、断连和双实例开放项 |
| `national-db-ci.yml` | openGauss 定时/社区镜像检查，KingbaseES 手动步骤；主要覆盖 DDL、parity、catalog、方言单测和 build/vet | 不自动证明真实服务启动、RLS、迁移账本、仓储全量行为或商业 GaussDB/KingbaseES 兼容 |
| 外部 E2E/安全专项 | 按各自 workflow 和批准环境执行 | 未出现在主 CI 的 Playwright/Cypress、真实支付/IdP/KMS/AI、备份恢复和生产部署不能记为常规阻断通过 |

PostgreSQL 是 PR 主阻断的运行期基线；MySQL、openGauss、GaussDB、KingbaseES 的结论必须按精确版本、兼容模式、拓扑和作业结果分别记录，不能互相外推。

## 4. 本地复现、覆盖率口径与最小门禁集

安装依赖后，按改动类型复现，而不是盲目执行全部脚本：

```bash
# 通用后端
go build ./... && go vet ./...
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
bash scripts/check-errors.py
bash scripts/check-registry-sync.py

# 前端
pnpm --dir web typecheck
pnpm --dir web lint
pnpm --dir web format:check
pnpm --dir web test --run
pnpm --dir web build
python3 scripts/check-frontend-coverage.py

# Schema / OpenAPI / 生成物
python3 scripts/gen_schema.py --dialect postgresql --check
python3 scripts/check-schema-parity.py
python3 scripts/gen_openapi.py --check
bash scripts/check-openapi-contract.sh
bash scripts/check-generated-zero-diff.sh
```

完整 `go test -race`、真实 PostgreSQL、SQL runtime、迁移回滚和浏览器 E2E 按 TST-002 准备。任何脚本的环境变量、DSN 和是否写数据库都应先读脚本；`--check` 与生成命令不可混为一谈。

## 5. 发布流水线

`[代码事实]` [release.yml](../../.github/workflows/release.yml) 在 `main` 的 CI 成功后由 `workflow_run` 触发，也支持 `workflow_dispatch`。主要作业：

1. `release`：semantic-release、tag 和 CHANGELOG。
2. `goreleaser`：仅在 `workflow_run` 事件执行；优先下载上游 `frontend-dist`，失败时回退本地构建，校验 `web/dist/index.html`，生成 SBOM 并运行 GoReleaser。
3. `docker`：读取最新 tag；没有新 tag 时跳过镜像发布；有 tag 时构建并推送 GHCR `linux/amd64`、`linux/arm64` 的 production/debug 镜像，附带 SBOM 和 provenance。

发布流水线成功不等于目标环境已部署、迁移已执行、验收已签署或生产观察通过。当前 release 作业仍固定 pnpm 10，而 `web/package.json` 声明 12.29.0、主 CI 固定 12.18.0；这是可复现性风险，发布经理应核对实际 lockfile 兼容性和运行日志，不能假设三者一致。

## 6. 失败处理、豁免与变更

- 先保存运行 URL、提交、作业、步骤、退出码、依赖版本和相关日志；敏感信息必须脱敏。
- 区分代码回归、环境/服务容器失败、依赖下载、测试超时、存量 known-red 和门禁自身缺陷，不能一律重跑掩盖 flaky。
- 同一失败重试后通过，应记录 flaky 证据和复现条件；涉及租户、幂等、支付、审计或迁移的 flaky 必须追踪根因。
- 新增门禁先在本地和 CI 验证误报、执行时间和修复指引，再设为阻断；不得通过删除覆盖、跳过集成测试或提高/降低数字来制造绿色。
- 质量基线调整必须附证据并按仓库治理写 `CHANGELOG.md`；开放项关闭必须满足 `close_condition`。
- 新增 workflow、Action 版本、密钥权限或发布触发器属于交付链变更，需评审最小权限、供应链风险和回退方式。

测试执行后的真实结果填入 [TST-004](../testing/test-report.md)；发布候选、制品和 go/no-go 条件见 [REL-001](../release/release-plan.md)。
