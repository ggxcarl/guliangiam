# GuliangIAM

> 多租户统一身份与访问管理平台，覆盖认证、授权、协议网关、身份治理、商业与 AI 网关，并提供 React 管理控制台。

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.27%2B-00ADD8)](https://go.dev/doc/go1.27)
[![React](https://img.shields.io/badge/react-19-61dafb.svg)](https://react.dev/)
[![Ant Design](https://img.shields.io/badge/ant--design-6-1677ff.svg)](https://ant.design/)
[![PostgreSQL](https://img.shields.io/badge/postgresql-18-4169e1.svg)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/redis-8-ff69b4.svg)](https://redis.io/)

## 项目概览

GuliangIAM 采用 Go 模块化单体，按 domain、app、infra、transport 分层。管理面、认证面和协议面由同一后端提供，生产镜像同时包含构建后的前端资源。

主要能力包括：

- 身份与组织：组织、用户、组、角色、应用、Provider、邀请和管理范围。
- 认证与协议：口令、MFA、WebAuthn/Passkey、社交登录、OAuth 2.x/OIDC、SAML 2.0、CAS、SCIM 2.0、LDAP 等企业集成路径。具体协议和外部厂商仍需独立互操作验证。
- 授权与治理：RBAC、Casbin 执行、目标领域的关系型授权、JIT 访问、访问复核、B2B 联邦和工作负载身份。
- 平台控制：可信租户裁决、显式组织过滤、PostgreSQL RLS（在支持的路径上）、事务审计、Outbox 投递、幂等、限流、CSRF 防护和凭据脱敏。
- 商业与 AI：商品、订单、支付、订阅，以及 AI Provider 路由、配额、计量和请求审计。
- 控制台：React 19、TypeScript、Vite、Ant Design 6、TanStack Query、Zustand、i18n 和生成的 API/契约产物。

PostgreSQL 18 是产品与升级基线。MySQL 有独立基础设施实现，但仍有明确的能力缺口。GaussDB/openGauss 与 KingbaseES 复用部分 PostgreSQL 路径，只属于部分适配，真实实例兼容性尚未证实。见 [ADR-023](docs/adr/ADR-023-multi-dialect-abstraction.md) 与开放项注册表中的 `OPEN-API-105`、`OPEN-API-106`、`OPEN-API-112`。

## 技术栈

| 层 | 选型 |
|---|---|
| 语言 | Go，最低精确版本以 [`go.mod`](go.mod) 为准 |
| HTTP 与数据访问 | chi v5、pgx/v5、参数化 SQL，不使用 ORM |
| 前端 | React 19、TypeScript、Vite、Ant Design 6、pnpm |
| 主数据库 | PostgreSQL 18，声明式 Schema、版本化迁移与 RLS |
| 其他数据库 | MySQL 基础设施方言；MySQL、KingbaseES、GaussDB 的生成 DDL |
| 共享运行状态 | 按配置使用 Redis 8；进程内回落不保留多副本共享语义 |
| 部署 | Dockerfile、Docker Compose、[`k8s.yaml`](k8s.yaml) 中的 Kubernetes 清单 |
| 契约 | Schema YAML、路由声明、注册表 YAML，以及生成的迁移、OpenAPI、数据库字典、RTM 和前端类型 |

## 使用 Docker Compose 快速启动

默认 Compose 文件启动 PostgreSQL、Redis 和应用，开发导向的默认配置会执行迁移和播种。不要把这些默认值用于共享环境或生产环境。

前置条件：已安装带 Compose v2 的 Docker Engine，并允许本机发布 8000、5432、6379 端口。

```bash
git clone https://github.com/guliangiam/guliangiam.git
cd guliangiam
cp .env.docker.example .env
```

首次启动前编辑 `.env`：

1. 将 `POSTGRES_PASSWORD` 改为仅用于本地的口令。口令包含 URL 保留字符时，嵌入 `DB_DSN` 前必须进行 percent-encoding。
2. 执行 `openssl rand -base64 32` 生成 `ENCRYPTION_KEY_CURRENT`，替换示例值。
3. 本地快速启动保留 `ISSUER_URL=http://localhost:8000`。

构建并启动：

```bash
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:8000/healthz
```

访问 <http://localhost:8000>。首次启动需要构建镜像、等待数据库就绪、执行迁移和导入种子，可能需要数分钟。

如果使用种子默认管理员且未设置自定义 `BOOTSTRAP_ADMIN_PASSWORD`，登录信息为：

| 项 | 本地开发值 |
|---|---|
| 用户名 | `admin` |
| 密码 | `Guliang@Dev2026` |
| 必要操作 | 首次登录后修改密码 |

该开发哨兵禁止用于 staging 或 production。需要保留本地数据时使用 `docker compose down`；除非明确要删除 Compose 数据卷，否则不要加 `-v`。

启动失败时查看 `docker compose logs app db`，并按[部署指南](docs/operations/deployment.md)核对实际配置。不要同时以相同宿主端口运行 `app` 与 `app-dev`；上面的普通命令不会启用 `dev` profile。

## 本机开发前后端

只启动依赖：

```bash
docker compose up -d db redis
```

准备本地环境并安装 Python、前端工具：

```bash
cp .env.example .env.local
python3 -m pip install -r scripts/requirements.txt
pnpm --dir web install --frozen-lockfile
```

在 `.env.local` 中填写本地数据库 DSN 和加密配置。非生产进程会加载 `.env.local` 与 `.env`，已存在的进程环境优先。DSN 优先级为 `DB_DSN > POSTGRES_DSN > DATABASE_URL`，启动后应核对日志中的数据库名。

对空的本地数据库，首次显式执行迁移和播种：

```bash
go run . -migrate -seed
```

`-seed` 隐含 `-migrate`。初始化完成后，后续可直接运行 `go run .`。后端默认监听 `:8000`，`HTTP_ADDR` 优先于 `HTTP_PORT`。

另开终端启动 Vite：

```bash
pnpm --dir web dev
```

前端开发地址为 <http://localhost:7101>，端口被占用时直接失败。Vite 默认把 API 与协议请求代理到 `http://localhost:8000`，可通过 `VITE_API_TARGET` 修改目标。WebAuthn origin、独立 worker、代码生成和隔离测试库见[开发环境指南](docs/engineering/development-environment.md)。

生产镜像会构建 `web/dist` 并由 Go 后端提供访问，不需要单独的静态资源服务器。

## 配置与启动安全

变量名、优先级、默认值、必填条件和废弃状态以 [`contracts/registries/env.yaml`](contracts/registries/env.yaml) 和生成的[环境变量参考](docs/generated/env-registry.md)为准。生产重点包括：

- `APP_ENV=production`，并显式提供 `DB_DSN` 或受支持的 DSN 别名。
- `ENCRYPTION_KEY_CURRENT` 的长度和算法必须匹配，禁止明文回落。
- `ISSUER_URL` 使用公网 HTTPS issuer。
- `JWT_SIGNING_KEYS_FILE` 指向所有副本可读取的持久化密钥环。
- `PASSWORD_HISTORY_PEPPER`、`METRICS_SCRAPE_TOKEN` 等秘密通过部署 Secret 系统注入。
- `AUTO_MIGRATE=false`、`AUTO_SEED=false`；生产迁移由独立受控任务执行。
- `BOOTSTRAP_INTEGRITY_STRICT=true`，生产不能关闭启动完整性校验。

启用 KMS、外部存储、SM2 TLS、LDAP、支付、AI 或其他集成时，还需要对应条件性配置。不要把开发值复制到生产。完整发布顺序见[部署文档](docs/operations/deployment.md)；服务进程与 `cmd/migrate` 的 DSN 读取差异也在该文档说明。

服务进程不会仅因启动就默认迁移或播种，但仍检查 Schema 是否存在、迁移账本是否连续、核心种子数据和管理员凭据是否完整。Compose 的开发默认值与显式 `-migrate`/`-seed` 参数属于不同层级。

Redis 仅在对应组件存在进程内回落时可用于单副本开发。多副本的会话撤销、公平限流、配额协调、重放缓存等共享状态，需要正确配置的 Redis 或经过验证的等价方案。

## 文档导航

[七阶段 SDLC 文档中心](docs/README.md)将当前文档分为商业分析、需求、架构与数据库设计、开发配置、测试质量、部署运维、发布收尾七个阶段。

| 需要了解的内容 | 入口 |
|---|---|
| 产品范围与干系人 | [商业章程](docs/business/business-case.md) |
| 需求与验收 | [功能需求](docs/requirements/functional.md)、[验收条件](docs/acceptance-criteria.md)、[RTM](docs/traceability-matrix.md) |
| 架构与安全 | [系统总览](docs/architecture/system-overview.md)、[安全架构](docs/architecture/security-architecture.md)、[威胁模型](docs/architecture/threat-model.md) |
| 数据库设计 | [概念、逻辑、物理模型](docs/database/README.md)、[完整数据字典](docs/generated/database/) |
| 开发与审查 | [开发规范](docs/GuliangIAM-开发规范.md)、[开发环境](docs/engineering/development-environment.md)、[审查手册](docs/engineering/review-playbook.md) |
| 部署运维 | [部署](docs/operations/deployment.md)、[备份与灾备](docs/operations/backup-and-dr.md)、[回滚](docs/operations/rollback.md)、[应急预案](docs/operations/incident-response.md) |
| 发布证据 | [测试报告](docs/testing/test-report.md)、[验收报告](docs/release/acceptance-report.md)、[交付校验](docs/release/delivery-validation-report.md) |

生成文件禁止手改。旧版全文保存在 `docs-archive/pre-sdlc-20261213/`，仅作只读历史参考，不是当前需求或追溯事实源。

## 参与开发

提交遵循 Conventional Commits，保持变更聚焦并补充回归测试；同步修改声明源与生成物。不要提交密钥、真实个人数据、手工修改的生成物或无关工作区改动。

```bash
python3 -m pip install -r scripts/requirements.txt
go build ./...
go test ./...
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
pnpm --dir web typecheck
pnpm --dir web lint
pnpm --dir web test --run
bash scripts/check-generated-zero-diff.sh
python3 scripts/check_sdlc_docs.py --root docs
RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh
```

真实数据库集成测试和迁移重放必须使用全新隔离库。禁止把 reset、TRUNCATE 或重放脚本指向共享开发库或生产库。完整流程见 [CONTRIBUTING.md](CONTRIBUTING.md) 与[测试计划](docs/testing/test-plan.md)。

## 许可

Copyright 2026 北京谷梁科技有限公司

本产品基于 [Apache License 2.0](LICENSE) 开源协议。
