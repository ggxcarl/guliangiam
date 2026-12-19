---
doc_id: GL-IAM-ENG-003
title: 开发环境、启动与代码生成
version: 1.0.0
status: draft
owner: 研发负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ENG-001
- GL-IAM-GOV-001
downstream:
- GL-IAM-TST-001
related:
- AGENTS.md
- go.mod
- web/package.json
- web/pnpm-lock.yaml
- .env.example
- contracts/registries/env.yaml
- docker-compose.yml
- web/vite.config.ts
- internal/bootstrap/run.go
- internal/bootstrap/startup_flags.go
- cmd/migrate/main.go
- scripts/gen_schema.py
- scripts/gen_openapi.py
- scripts/gen_env_vars.py
- scripts/sync-seed-mirror.sh
- scripts/dev/validate_schema_replay.sh
- scripts/dev/verify_startup_scenarios.sh
- docs/engineering/configuration-management.md
classification: internal
---

# 开发环境、启动与代码生成

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 研发负责人 | 按当前代码重建本地准备、端口、显式迁移播种、代码生成和最小验证流程 | 待评审 |

## 1. 适用范围与事实源

本文面向在本机开发 GuliangIAM 后端、控制台和契约生成器的工程师。工具版本以 [go.mod](../../go.mod)、[web/package.json](../../web/package.json)、[web/pnpm-lock.yaml](../../web/pnpm-lock.yaml) 和 CI 为共同依据；环境变量名称、必填条件、默认值及风险说明只以 [env.yaml](../../contracts/registries/env.yaml) 为准，本文不复制全量变量。

`[代码事实]` 基线为 `b90e114` 加当时工作树。本文记录可复现的入口和命令，不表示这些命令已在本轮全部执行。首次运行或排查启动失败时，先核对实际代码、注册表和启动日志，不以旧 `web/README.md` 或历史报告中的端口、版本作为依据。

## 2. 开发准备

### 2.1 基础工具

| 工具 | 准备要求 | 核验方式 |
|---|---|---|
| Go | 使用 `go.mod` 声明的版本；CI 通过 `go-version-file: go.mod` 选择 | `go version` |
| Node.js | CI 当前使用 22；本地使用受支持的 LTS 版本 | `node --version` |
| pnpm | 以 `web/package.json` 的 `packageManager` 为准；CI 固定值可能不同，差异见 ENG-006 | `pnpm --version` |
| Python | CI 使用 3.12；安装 `scripts/requirements.txt` 中的门禁依赖 | `python3 --version` |
| PostgreSQL | 产品与迁移基线为 PostgreSQL 18；本地可用 Compose 的 PostgreSQL 18 | `SELECT version();` |
| Redis | CI 使用 Redis 8；不是所有本地启动的硬依赖，但共享会话、限流、额度等需用真实 Redis 验证 | `redis-cli ping` |
| Docker（可选） | 用于 Compose 依赖、镜像构建和隔离数据库；不是纯 Go 单元测试的必要条件 | `docker version` |

安装 Python 与前端依赖：

```bash
python3 -m pip install -r scripts/requirements.txt
pnpm --dir web install --frozen-lockfile
```

Go 依赖由 Go module 自动下载；不要用未经确认的 `go mod tidy` 处理无关变更。数据库客户端 `psql` 只在执行 SQL 重放、角色或恢复脚本时需要。

### 2.2 启动依赖

```bash
docker compose up -d db redis
```

服务端口与数据卷以 [docker-compose.yml](../../docker-compose.yml) 为准。Compose 为开发便利可能设置 `AUTO_MIGRATE=true`、`AUTO_SEED=true`，这与裸服务默认关闭是两个层级：直接运行 `go run .` 不会因为 Compose 文件中的默认值而自动迁移或播种。

本地应使用独立数据库和低权限应用角色，不连接共享开发库执行重置、重放或清表。测试套件可能重放 V1 并截断业务表，必须遵守 TST-002 的隔离要求。

### 2.3 本地配置

```bash
cp .env.example .env.local
```

填写本地数据库 DSN、`ENCRYPTION_KEY_CURRENT`、`ISSUER_URL` 等必要值。AES-256-GCM 的本地密钥可用 `openssl rand -base64 32` 生成后仅保存在未跟踪的本地环境文件中。不得把真实密钥、生产 DSN、个人数据或可用的第三方凭据写入仓库。

非生产启动会尝试加载 `.env.local` 和 `.env`，已存在的进程环境优先；生产跳过 dotenv。DSN 优先级为 `DB_DSN > POSTGRES_DSN > DATABASE_URL`，连接前必须核对日志中的数据库名和 `env_key`，日志只显示来源键名而不显示 DSN。完整配置规则见 [ENG-004](configuration-management.md)。

## 3. 启动与首次初始化

### 3.1 后端

```bash
go run .
```

- 默认监听 `:8000`；`HTTP_ADDR` 优先于 `HTTP_PORT`，两者均可在 env.yaml 查得当前语义。
- 健康入口包括 `/healthz`；就绪与指标端点的认证要求按运行路由和运维文档执行。
- 裸启动不重放迁移、不导入种子，但会校验 schema、迁移账本连续性、核心种子和管理员凭据。空库会 fail-fast，并提示未启用 `AUTO_MIGRATE`。
- 首次初始化或明确需要重放时，使用隔离库执行：

```bash
go run . -migrate -seed
```

`-seed` 隐含 `-migrate`。也可分别使用 `-migrate`，或显式设置 `AUTO_MIGRATE=true`、`AUTO_SEED=true`；命令行优先于环境变量。`-migrate=false` 可覆盖环境中的开启值。除一次性本地/测试环境外，不建议长期保留自动播种。

开发种子管理员为 `admin`，口令规则和强制改密要求以根 [AGENTS.md](../../AGENTS.md) §3 为准；自定义本地口令通过 `BOOTSTRAP_ADMIN_PASSWORD` 注入。不得将开发哨兵用于 staging 或 production，也不得写入日志、API 响应或前端产物。

### 3.2 前端

另开终端：

```bash
pnpm --dir web dev
```

`[代码事实]` Vite 开发端口为 **7101**，且 `strictPort: true`；端口占用时直接失败，不会漂移到其他端口。默认代理到 `http://localhost:8000`，可用 `VITE_API_TARGET` 指向其他后端：

```bash
VITE_API_TARGET=http://localhost:8000 pnpm --dir web dev
```

代理覆盖 `/api`、`/openapi`、`/files`、`/.well-known`、`/oauth2`、`/cas`、`/scim` 等路径。WebAuthn、Cookie 和 CORS 还依赖正确的 origin；不要为绕过本地错误而长期关闭安全校验。

### 3.3 独立进程与命令

| 入口 | 使用场景 | 注意事项 |
|---|---|---|
| `go run ./cmd/migrate status` | 查询迁移状态 | DSN 必须指向已核对的目标库 |
| `go run ./cmd/migrate up` | 显式应用结构/数据迁移 | 生产由运维流程控制，先备份并阅读 OPS 文档 |
| `go run ./cmd/migrate up --seed` | 迁移并显式导入种子 | 仅全新或已确认可播种的环境 |
| `go run ./cmd/outbox-worker` | 独立 Outbox 投递进程 | handler 集合不是主进程的完全等价副本 |
| `go run ./cmd/reencrypt-worker` | KEK/字段重加密 | 按运维批准的批次、checkpoint 和窗口执行 |

其他审计、SCIM 对账和 SLO 命令见 `cmd/` 对应入口及架构运行时文档，不在本地首次启动时全部运行。

## 4. 代码生成与契约同步

### 4.1 变更顺序

1. 结构变更先修改 `contracts/schema/*.yaml`，不得直接编辑 `db/postgresql/*.sql`、`internal/bootstrap/schema_sql/*.sql` 或前端生成类型。
2. 路由、权限、错误、事件、环境变量、枚举或表变更，先更新 `contracts/registries/` 或路由声明等对应权威源。
3. 运行相应生成器，并把声明、生成物、迁移、回滚和必要测试放在同一变更中。
4. 运行零差异检查，确认没有遗漏生成文件，也没有无关的大面积漂移。

### 4.2 常用生成入口

| 变更 | 命令或入口 | 校验 |
|---|---|---|
| Schema 与四方言产物 | `python3 scripts/gen_schema.py --dialect postgresql --all`；其他方言按脚本 `--dialect` 执行 | `python3 scripts/gen_schema.py --dialect postgresql --check`、`python3 scripts/check-schema-parity.py` |
| OpenAPI | 修改路由声明后运行 `python3 scripts/gen_openapi.py` | `python3 scripts/gen_openapi.py --check`、`bash scripts/check-openapi-contract.sh` |
| 环境变量示例 | 修改 `contracts/registries/env.yaml` 后运行 `python3 scripts/gen_env_vars.py` | `python3 scripts/check-registry-sync.py` |
| 种子镜像 | 修改唯一允许的 `db/seeds/V1__guliangiam_seed_init.sql` 后运行 `bash scripts/sync-seed-mirror.sh` | 迁移、镜像与启动完整性回归 |
| 前端注册表/帮助 | 按对应注册表和帮助权威源修改，运行 `scripts/gen_frontend_registry.py`、`scripts/gen-help-locales.py` 的当前入口 | 对应 `--check`、i18n key 与零差异门禁 |
| 全量生成物 | 不手写任何标记为 generated 的文件 | `bash scripts/check-generated-zero-diff.sh` |

生成器参数可能演进，执行前用 `python3 <script> --help` 或阅读脚本参数确认。`--all` 会改写生成物，不属于只读检查；只想验证时使用 `--check`。

## 5. 日常验证

按变更范围选择最小集合，避免每次无关地运行全部外部集成：

```bash
# Go 编译与静态检查
go build ./...
go vet ./...
gofmt -l .
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict

# 前端
pnpm --dir web typecheck
pnpm --dir web lint
pnpm --dir web format:check
pnpm --dir web test --run
pnpm --dir web build

# 契约与文档
python3 scripts/check-registry-sync.py
python3 scripts/check-i18n-keys.py
python3 scripts/check_sdlc_docs.py --root docs
```

数据库相关改动还需 `bash scripts/check-migrations.sh` 和隔离库重放；管理 API 写旅程需验证正常、异常、跨租户、幂等、并发、审计与 Outbox。真实 PostgreSQL 测试的 `POSTGRES_TEST_DSN` 必须指向新建隔离库，多包共享时使用 `go test -p=1`，具体见 TST-002。

## 6. 隔离库与故障处理

### 6.1 隔离库规则

- 每个迁移重放、清表或全量集成任务使用独立数据库；先执行 `SELECT current_database();` 核对。
- 多个 Go 包共享同一外部 DSN 时串行执行，禁止并行重放或 truncate 同一库。
- 启动脚本还要求维护、应用、迁移 DSN 及角色变量；`APP_DATABASE_URL`、`MIGRATION_DATABASE_URL`、`MIGRATION_DATABASE_ROLE` 按脚本必填要求准备。
- 不指向开发库执行 `ALLOW_SCHEMA_RESET=1`、`validate_schema_replay.sh`、`verify_startup_scenarios.sh` 或回滚独立性脚本。

### 6.2 常见故障入口

| 现象 | 优先核查 |
|---|---|
| 空库拒绝监听 | 是否刻意未开启迁移；在隔离库显式 `-migrate`，不要绕过完整性校验 |
| 连接到错误数据库 | 多个 DSN 是否同时存在、`.env.local`/`.env` 是否补入旧值、日志中的 `env_key` 与数据库名 |
| 端口 7101 启动失败 | 释放端口或显式调整完整 origin 配置；Vite 不会自动改用 7102 |
| WebAuthn origin 不匹配 | 前端是否仍为 7101、`ISSUER_URL`/origin 是否与访问地址一致、代理是否保留正确 Host/协议 |
| 加密或签名密钥启动失败 | `ENCRYPTION_KEY_CURRENT` 长度与算法、生产 KEK/JWT 密钥策略；不得删除校验来“修复” |
| 迁移 checksum/账本失败 | 是否修改了已应用迁移或 data-enrich V2；生产禁止漂移修复，按迁移运维流程处理 |
| Redis 行为与 CI 不同 | 是否实际配置 Redis 驱动和地址；进程内回退不能证明多实例共享语义 |

## 7. 提交前完成定义

代码能够构建只是最低条件。变更还应满足：声明与生成物同步、错误与租户路径符合规范、必要测试已执行并记录真实命令和结果、前端写操作有反馈且刷新后状态一致、文档引用的是权威事实源、未验证的外部依赖被明确列出。编码与评审细则见 [ENG-005](coding-and-review.md)，流水线作业见 [ENG-006](ci-cd-and-quality-gates.md)。
