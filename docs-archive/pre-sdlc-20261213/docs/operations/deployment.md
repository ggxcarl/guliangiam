# 部署指南

> 目标态规范「部署指南」；写作约束见 [docs/README.md](../README.md)。

---

## 1. Docker 部署

### 1.1 系统要求与前置条件

| 组件 | 最低版本 | 说明 |
|------|---------|------|
| Docker Engine | 24.0+ | 2024 年 LTS 版本，Compose v2 内建 |
| Docker Compose | v2.20+ | `docker compose` 子命令（不是旧版 `docker-compose`） |
| CPU | 2 核 | 首次构建需要编译 Go + React，2 核可接受 |
| 内存 | 4 GB | 应用 768MB + PostgreSQL 512MB + Redis 256MB，加上构建时开销 |
| 磁盘 | 10 GB | PostgreSQL 数据卷 + Redis 数据卷 + 镜像 + 构建缓存 |
| 网络 | 可访问 Docker Hub | 拉取 postgres:18-alpine、redis:8-alpine、node:24-alpine、golang:1.27-alpine |

验证环境：

```bash
docker --version          # Docker version 24.0.x 或更高
docker compose version    # Docker Compose version v2.20.x 或更高
docker run hello-world    # 确认 Docker 正常工作
```

### 1.2 一键部署（开发/本地环境）

一条命令启动 PostgreSQL + Redis + 应用，自动迁移 + 自动播种：

```bash
# 1. 克隆代码
git clone https://github.com/guliangiam/guliangiam.git
cd guliangiam

# 2. 准备环境变量（复制模板）
cp .env.docker.example .env

# 3. （可选）至少修改以下两项，否则会用 demo 值
#    POSTGRES_PASSWORD: 数据库口令
#    ENCRYPTION_KEY_CURRENT: openssl rand -base64 32

# 4. 一键启动
docker compose --profile dev up -d --build
```

首次构建需要约 2-3 分钟（编译 Go 二进制 + React 打包 + 拉取镜像）。后续启动只需几秒。

服务就绪后访问 **http://localhost:8000**，默认管理员：

| 项 | 值 |
|----|----|
| 用户名 | `admin` |
| 密码 | `Guliang@Dev2026`（开发哨兵，**首登必须改密**） |
| 接口 | 管理控制台 + `/healthz` + `/metrics` |

**一键部署的背后流程**：

```
docker compose --profile dev up -d
  │
  ├─ docker-compose 拉起 postgres:18-alpine 和 redis:8-alpine
  │     └─ db 通过 healthcheck，app 通过 depends_on condition: service_healthy 等待
  │
  ├─ app entrypoint 启动（/app/entrypoint.sh）
  │     ├─ wait_for_db() —— 探测 db:5432 端口（默认 60s 超时）
  │     ├─ APP_ENV!=production 且 AUTO_MIGRATE=true
  │     │     └─ /app/migrate up --seed（结构链 + 数据链）
  │     └─ exec /app/server
  │
  └─ server 就绪，healthz OK，服务可用
```

### 1.3 环境变量详解

#### 一键部署模板（.env.docker.example）

```dotenv
# 基础
APP_ENV=development
HTTP_PORT=8000

# PostgreSQL（compose 直接读取）
POSTGRES_USER=guliangiam
POSTGRES_PASSWORD=change-me-this-is-only-for-local-dev
POSTGRES_DB=guliangiam
DB_DSN=postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@db:5432/${POSTGRES_DB}?sslmode=disable

# Redis
REDIS_PASSWORD=change-me-redis-password

# 加密密钥（所有环境必填！）
# 生成：openssl rand -base64 32
ENCRYPTION_KEY_CURRENT=change-me-generate-with-openssl-rand-base64-32-charlength

# JWT
ISSUER_URL=http://localhost:8000
ALLOW_EPHEMERAL_SIGNING_KEYS=true
JWT_KEYS_HOST_PATH=./secrets/jwt_keys.pem

# 迁移控制（开发环境自动开启）
AUTO_MIGRATE=true
AUTO_SEED=true
BOOTSTRAP_ADMIN_PASSWORD=

# 可观测性
METRICS_SCRAPE_TOKEN=dev-scrape-token-change-me
```

#### 所有可配置参数

**compose 直接消费（变量插值层）**：

| 变量 | 作用 | 默认值 | 说明 |
|------|------|--------|------|
| `POSTGRES_USER` | 数据库用户名 | `guliangiam` | postgres 镜像首次启动时创建 |
| `POSTGRES_PASSWORD` | 数据库口令 | （必填） | compose 用 `:?` 语法强制要求，缺失立即报错 |
| `POSTGRES_DB` | 数据库名 | `guliangiam` | 同上 |
| `DB_PORT` | 主机映射端口 | `5432` | 开发暴露用 |
| `REDIS_PASSWORD` | Redis 口令 | `guliangiam` | redis requirepass |
| `REDIS_PORT` | 主机映射端口 | `6379` | 开发暴露用 |
| `HTTP_PORT` | 应用主机端口 | `8000` | 访问端口 |
| `JWT_KEYS_HOST_PATH` | JWT 密钥环宿主机路径 | `./secrets/jwt_keys.pem` | 挂载到容器 `/app/secrets/jwt_keys.pem` |

**应用运行时消费（environment 层）**：

| 变量 | 作用域 | 默认值 | 必填？ | 说明 |
|------|--------|--------|--------|------|
| `APP_ENV` | 所有 | `development` | — | `production` 触发严格校验（ADR-021） |
| `DB_DSN` | 所有 | compose 自动拼接 | ✅ | 统一连接串；优先级 DB_DSN > POSTGRES_DSN > DATABASE_URL |
| `ENCRYPTION_KEY_CURRENT` | 所有 | — | ✅（所有环境） | AES-256-GCM 需 32B base64；SM4-GCM 需 16B base64 |
| `AUTO_MIGRATE` | 所有 | `true`（dev）/ `false`（prod） | — | 应用启动前自动执行结构迁移 |
| `AUTO_SEED` | 所有 | `true`（dev）/ `false`（prod） | — | 应用启动前导入种子（隐含 AUTO_MIGRATE） |
| `BOOTSTRAP_ADMIN_PASSWORD` | 播种时 | — | 生产播种必填 | 12-128 字符；优先于数据链哨兵 |
| `ISSUER_URL` | 生产 | — | ✅（生产） | JWT issuer 公网 HTTPS URL |
| `METRICS_SCRAPE_TOKEN` | 生产 | — | ✅（生产） | `/metrics` Bearer token |
| `PASSWORD_HISTORY_PEPPER` | 生产 | — | ✅（生产） | 密码历史校验 pepper |
| `JWT_SIGNING_KEYS_FILE` | 生产 | — | ✅（生产） | PEM 密钥环文件路径 |
| `ALLOW_EPHEMERAL_SIGNING_KEYS` | 开发 | `true` | — | 允许进程内临时 JWT 密钥（重启换 kid） |
| `REDIS_ADDR` | 可选 | `redis:6379` | — | Redis 连接地址 |
| `REDIS_PASSWORD` | 可选 | 同 compose | — | Redis 口令 |
| `SESSION_CACHE_DRIVER` | 可选 | `redis` | — | `redis` 或 `memory` |
| `TRUSTED_PROXY_CIDRS` | 生产 | — | 配代理时必填 | 反向代理可信 CIDR；配错=客户端 IP 退化为代理 IP |

> 完整环境变量清单与注册表见 [../generated/env-registry.md](../generated/env-registry.md)（唯一事实源 `contracts/registries/env.yaml`）。

#### 加密密钥生成

```bash
# AES-256-GCM（默认，32 字节 → base64）
openssl rand -base64 32

# SM4-GCM（国密档，16 字节 → base64）
openssl rand -base64 16
```

#### JWT 密钥环生成（生产必须）

```bash
mkdir -p ./secrets

# 生成 RSA 2048 私钥
openssl genrsa -out ./secrets/jwt_private.pem 2048

# 生成公钥
openssl rsa -in ./secrets/jwt_private.pem -pubout -out ./secrets/jwt_public.pem

# 生成密钥环 JSON （kid 建议用 hash 或时间戳区分版本）
cat > ./secrets/jwt_keys.pem << 'KEYSJSON'
{
  "keys": [
    {
      "kid": "rsa_v1",
      "algorithm": "RS256",
      "private_key_pem": "-----BEGIN RSA PRIVATE KEY-----\n...\n-----END RSA PRIVATE KEY-----",
      "created_at": "2026-12-08T00:00:00Z",
      "retired_at": null
    }
  ]
}
KEYSJSON

# 把生成的 PEM 内容填入 private_key_pem（保留换行符 \n）
```

### 1.4 停止、重启与清理

```bash
# 停止（保留数据卷）
docker compose down

# 停止并清理所有数据卷（⚠️ 会删除 PostgreSQL + Redis 数据！）
docker compose down -v

# 重启应用（保留 DB）
docker compose restart app

# 重新构建并启动（代码改了之后）
docker compose --profile dev up -d --build

# 查看日志
docker compose logs -f app          # 只看应用
docker compose logs -f db           # 只看 PostgreSQL
docker compose logs -f              # 全部服务

# 进入容器调试
docker compose exec app /bin/bash
docker compose exec db psql -U guliangiam -d guliangiam
```

### 1.5 服务验证

部署完成后验证各端点：

```bash
# Health check（应用就绪）
curl -fsSL http://localhost:8000/healthz

# Ready check（包含依赖状态、密钥完整性等）
curl -fsSL http://localhost:8000/readyz

# Metrics（需要 METRICS_SCRAPE_TOKEN：curl -H 'Authorization: Bearer <token>'）
curl -fsSL http://localhost:8000/metrics

# PostgreSQL 连接
docker compose exec db psql -U guliangiam -d guliangiam -c '\dt guliangiam.*'

# Redis 连接
docker compose exec redis redis-cli -a guliangiam ping
```

健康日志关键字：

```text
# 迁移成功
migrate up: structure content hash: <hash>
applied structure V28 ...
database bootstrap finished applied_now=28 elapsed_ms=1234

# 应用启动
startup database switches resolved AUTO_MIGRATE=true source=env AUTO_SEED=true source=env
listening on :8000

# PostgreSQL 正常
PostgreSQL 18.x on x86_64-alpine-linux

# Redis 正常
1) "PONG"
```

### 1.6 常见问题排查

| 问题 | 原因 | 排查步骤 |
|------|------|---------|
| `Error: POSTGRES_PASSWORD must be set` | compose 变量插值强制要求 | `.env` 文件里设置 `POSTGRES_PASSWORD`；或直接在命令前 `POSTGRES_PASSWORD=xxx docker compose ...` |
| 应用一直重启，日志 `waiting for PostgreSQL` | DB 还没 ready | `docker compose logs db` 看 PostgreSQL 启动日志；默认 60s 超时，大库可能需要更久 |
| `ENCRYPTION_KEY_CURRENT is required` | 加密密钥未设置 | `openssl rand -base64 32` 生成，填入 `.env` 后 `docker compose restart app` |
| `JWT issuer_url is required` (production) | 生产必填 `ISSUER_URL` | `.env.production` 设置为公网 HTTPS URL；开发用 `ALLOW_EPHEMERAL_SIGNING_KEYS=true` 临时绕过 |
| DB 数据全没了 | 执行了 `docker compose down -v` | 数据卷被清理，无法恢复。习惯 `docker compose stop` 替代 `down -v` |
| 端口被占用（5432/6379/8000） | 本地已有服务占用 | 改 `.env` 里的 `DB_PORT`/`REDIS_PORT`/`HTTP_PORT`；或停掉本地已有服务 |
| `no migrations applied` | 空库没跑种子 | `docker compose run --rm app migrate up --seed` |
| `admin` 登录后不是 `Guliang@Dev2026` | 之前用 `BOOTSTRAP_ADMIN_PASSWORD` 播种过 | 数据链 V1 幂等，自定义的哈希不会被覆盖；需要重置：`docker compose exec db psql ... -c "UPDATE ..."` |
| `permission denied` 挂载 JWT 密钥文件 | 宿主机文件权限问题 | `chmod 644 ./secrets/jwt_keys.pem` 或检查 SELinux/AppArmor |
| 构建慢 / OOM | 资源不足 | 分配更多 CPU/内存给 Docker Desktop；或分拆前端/后端单独构建 |
| 容器启动后秒退 | 配置校验失败 | `docker compose logs app` 看 panic 栈；常见是必填变量缺失或值不合法 |

### 1.7 生产部署最佳实践

#### 1.7.1 生产 Compose 配置

生产部署**不要**用 `--profile dev`，遵循以下基线：

```bash
# 1. 复制生产模板并逐项填充
cp .env.production.example .env.production

# 2. 启动依赖 + 应用（不自动迁移）
docker compose up -d

# 3. 显式执行迁移 Job（生产必须独立执行）
docker compose run --rm --no-deps app migrate up --seed \
  BOOTSTRAP_ADMIN_PASSWORD='<从 Secret Manager 取>'
```

生产 Compose 关键参数：

| 参数 | 生产值 | 说明 |
|------|--------|------|
| `APP_ENV` | `production` | 触发严格校验 |
| `AUTO_MIGRATE` | `false` | 结构变更走独立 Job |
| `AUTO_SEED` | `false` | 同上 |
| `DB_DSN` | `sslmode=require` | 禁止 `sslmode=disable` |
| `read_only` | `true` | 根文件系统只读 |
| `tmpfs` | `/tmp:size=64m` | 唯一可写路径 |
| `mem_limit` / `cpus` | 已设置 | 避免单容器 OOM |
| `restart` | `unless-stopped` | 进程 panic 自动恢复 |
| `db` ports | **不暴露** | 走 internal 网络 |
| `redis` ports | **不暴露** | 同上 |
| `JWT_SIGNING_KEYS_FILE` | 文件路径 | 禁止 `ALLOW_EPHEMERAL_SIGNING_KEYS=true` |

#### 1.7.2 生产环境变量必填项

`APP_ENV=production` 时以下变量缺失 → 启动 fail-close：

| 变量 | 生成方式 | 最小长度 |
|------|---------|---------|
| `ENCRYPTION_KEY_CURRENT` | `openssl rand -base64 32` | 32B base64 |
| `ISSUER_URL` | 公网 HTTPS URL | — |
| `METRICS_SCRAPE_TOKEN` | 随机生成 | — |
| `PASSWORD_HISTORY_PEPPER` | 随机字符串 | 32+ |
| `CURSOR_HMAC_KEY` | `openssl rand -base64 32` | 32B base64 |
| `ETAG_HMAC_KEY` | `openssl rand -base64 32` | 32B base64 |
| `JWT_SIGNING_KEYS_FILE` | PEM 密钥环文件 | — |

#### 1.7.3 数据安全

- **备份**：定期 `pg_dump -Fc`；或用 PostgreSQL WalArchiver + Barman；不依赖 Docker 数据卷快照
- **密钥**：所有敏感值来自 Secret Manager（Vault / AWS SSM / K8s Secret + External Secrets Operator）
- **挂载**：JWT 密钥、TLS 证书、GM 材料等敏感文件用 `bind mount` + `:ro`
- **日志**：容器开启 `json-file` + `max-size: 20m` + `max-file: 3`，避免日志写爆磁盘

#### 1.7.4 迁移流水线（生产必走）

依据 ADR-022，生产结构变更流程：

```bash
# 发布前：逻辑备份
pg_dump -Fc "$DB_DSN" -f backup_before_migrate.dump

# 执行迁移 Job（backoffLimit=0，失败不自动重试）
docker compose run --rm --no-deps app migrate up

# 生产首次播种时
docker compose run --rm --no-deps app migrate up --seed \
  BOOTSTRAP_ADMIN_PASSWORD='<strong-12-128-char-secret>'

# 迁移后验证结构版本
docker compose run --rm --no-deps app migrate status

# 全部通过后再滚动发布应用
```

### 1.8 Docker Image 构建

```bash
# 直接构建（生产镜像）
docker build -t guliangiam/guliangiam:latest .

# 带版本号和 git commit 构建
docker build \
  --build-arg VERSION=$(git describe --tags --abbrev=0 2>/dev/null || echo dev) \
  --build-arg COMMIT=$(git rev-parse --short HEAD) \
  --build-arg BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ) \
  -t guliangiam/guliangiam:$(git rev-parse --short HEAD) \
  -t guliangiam/guliangiam:latest .

# Debug 镜像（包含 lsof / psql / redis-cli 等）
docker build --target debug -t guliangiam/guliangiam:debug .

# 验证镜像（生产镜像只有 tini + ca-certificates + 必要二进制）
docker run --rm --entrypoint /bin/sh guliangiam/guliangiam:latest \
  -c 'ls -la /app/ && /app/migrate status -dsn "$DB_DSN"'

# 推送 Registry
docker tag guliangiam/guliangiam:latest registry.yourdomain.com/guliangiam:v1.0.0
docker push registry.yourdomain.com/guliangiam:v1.0.0
```

镜像层结构（生产目标）：

```
Layer  Size  Content
─────  ────  ───────
alpine  ~7MB  基础系统 + tini + ca-certificates + curl + bash
server  ~15MB Go 编译的静态二进制 + migrate 二进制
```

总镜像约 **30-40 MB**（比 Debian 基础镜像小 100MB+）。

---

## 2. Kubernetes 部署

### 2.1 Prerequisites

- Kubernetes 1.28+
- PostgreSQL 18（CI 验证）；生产版本需经支持矩阵批准
- Ingress controller（nginx, traefik 等）
- cert-manager for TLS

### 2.2 生产基线模板（Deployment + Service + Ingress）

> 以下为关键配置摘要；仓库内部署产物为 `deploy/`（告警规则与发布校验），K8s 清单按本摘要在部署仓库维护。

**Deployment 关键参数**：

| 参数 | 目标值 | 说明 |
|------|--------|------|
| replicas | 3 | 认证面不可用敏感：先补后缩 |
| minReadySeconds | 30 | 每个新副本先通过 readiness 观察 |
| rollingUpdate.maxSurge | 1 | 先补后缩 |
| rollingUpdate.maxUnavailable | 0 | 任意时刻保持满容量 |
| terminationGracePeriodSeconds | ≥ 40 | ≥ preStop 10s + 在途请求 + 余量 |
| topologySpreadConstraints | zone 打散（maxSkew=1, ScheduleAnyway） | 跨 AZ 尽力打散 |
| podAntiAffinity | hostname 反亲和（preferred） | 同主机不落两副本 |
| securityContext | runAsNonRoot + runAsUser 10001 + readOnlyRootFilesystem + drop ALL + RuntimeDefault seccomp | 不可变 |
| image | 固定版本 tag + digest Pin；禁用 `:latest` | cosign 验签 |
| preStop | sleep 10s | 先摘 Endpoint 再睡 10s |

**ConfigMap 与 Secret**：

`ConfigMap` 只存放非敏感配置，`Secret` 只存放敏感值；生产必填项与敏感标记以 [../generated/env-registry.md](../generated/env-registry.md) 为准。生产 Secret 由 External Secrets Operator 或 Secrets Store CSI 从 KMS/Secret Manager 同步，集群内不落明文 stringData；缺失任一生产必填项时 Pod 在配置校验阶段拒绝启动。

> 进程内 TLS/mTLS（可选）：同时设置 `TLS_CERT_FILE`/`TLS_KEY_FILE` 时应用自行终止 TLS；再设置 `TLS_CLIENT_CA_FILE` 时，TLS 配置使用 `tls.RequestClientCert` 请求客户端证书，未知证书不会在 TLS 握手层被拒绝，`tls_client_auth` 的证书链与注册绑定由应用层验证（RFC 8705 令牌绑定是另一层语义）。仅设置 CA 而未设置证书/私钥（且未启用代理模式）会启动失败；集群由 Ingress 终止 TLS 时保持三者皆空。代码边界见 `internal/bootstrap/server.go`。

> 反向代理终止 TLS 且需要 mTLS（可选）：设置 `MTLS_PROXY_CLIENT_CERT_HEADER`（例如 `X-Forwarded-Client-Cert`），并把 Ingress/网关配置为「校验客户端证书 + 用校验后的证书链覆盖该头」。该模式默认关闭（空值=忽略所有转发证书头），且必须同时设置 `TRUSTED_PROXY_CIDRS` 为代理的真实出口 CIDR，否则启动失败。应用只读取直连 peer 命中该列表的请求；XFCC 取最后一个 `Cert` 元素，畸形或超限值一律拒绝。使用 `tls_client_auth` 时还需设置 `TLS_CLIENT_CA_FILE` 供应用层复验证书链（此场景无需 `TLS_CERT_FILE`/`TLS_KEY_FILE`）。

> `TRUSTED_PROXY_CIDRS` 必须配置为 Ingress/LB 的真实出口 CIDR；留空表示不信任任何转发头（安全默认）。配错会让客户端 IP 退化为代理 IP，影响限流、IP 白名单与会话 IP 绑定。

### 2.3 K8s 生产清单 8 项上线门槛

| # | 项 | 目标要求 |
|---|---|---|
| 1 | NetworkPolicy | 每命名空间默认 deny-all；放行边界见 README.md §2 |
| 2 | ServiceMonitor | Prometheus Operator 抓取 metrics；保留 28d 滚动窗口 |
| 3 | 反亲和/topologySpread | zone 打散 + hostname 反亲和 |
| 4 | SecurityContext | runAsNonRoot + readOnlyRootFilesystem + drop ALL + RuntimeDefault seccomp |
| 5 | ExternalSecret/CSI 注入 | 集群内不落明文 stringData |
| 6 | 独立迁移 Job | `guliangiam-migrate`，`AUTO_MIGRATE=false` |
| 7 | 镜像不可变 | 固定 tag + digest Pin，禁用 `:latest` |
| 8 | 三探针 + preStop | 见 runbook.md §1 |

---

## 3. 数据库设置

### 3.1 数据库基线与验证范围

| 角色 | 数据库 | 版本基线 |
|--------|--------|---------|
| 运行期基线（必测） | PostgreSQL | 18.6（`postgres:18-alpine`） |
| MySQL 运行期（能力边界受注册表约束）+ DDL/仓储兼容性验证 | MySQL / MariaDB | 8.4 LTS+ / 12.3+（ADR-023、`OPEN-API-35/36/37`） |
| 兼容 PostgreSQL 的国产库 | KingbaseES、GaussDB | 厂商 LTS |
| 兼容 MySQL 的国产/云原生库 | OceanBase、TiDB、PolarDB | 厂商 LTS |
| 独立方言 | 达梦 DM8 | DM8 |

PostgreSQL 是运行期基线（必测）；`DB_DRIVER=mysql` 由组合根选择 MySQL 运行时（`internal/bootstrap/runtime_factory.go` 的 `newRuntimeMySQLWithDialect`），可启动并处理请求，能力边界受 `OPEN-API-35/36`（审计哈希链不提供、dashboard/LDAP Sync 503 降级）与 `OPEN-API-37` 条目约束（请求级 E2E 边界见 `OPEN-API-73/74`），与 §3.4 的 MySQL 镜像验证口径一致。驱动选择、方言能力矩阵与受限 SQL 子集见 [architecture/data-model.md §3.3](../architecture/data-model.md#33-能力基线postgresql-18rls-强制) 与 [ADR-023](../adr/ADR-023-multi-dialect-abstraction.md)。

### 3.2 结构链与数据链

结构链与数据链是两条独立的版本链，账本主键为 `(kind, version)`：

- **结构链**：`db/postgresql/V{N}__*.sql`，配套 `db/rollback/V{N}__*.down.sql`，由 `AUTO_MIGRATE` 控制
- **数据链**：`db/seeds/V1__guliangiam_seed_init.sql` 单文件（禁止新增种子版本，AGENTS.md §2.6），由 `AUTO_SEED` 控制，为人工编写的幂等脚本；种子建内置组织/应用、管理员与基础目录数据，管理员凭据优先级为「`BOOTSTRAP_ADMIN_PASSWORD` > 数据链 V1 的开发哨兵哈希」，两种来源都强制首登改密；用户自定义的非空哈希不会被覆盖，数据链哨兵会在提供环境口令时被替换。`APP_ENV=production` 且检测到开发哨兵时执行器拒绝迁移。

### 3.3 PostgreSQL 初始化

本地开发：对空库按结构链版本号升序应用生成器产出的迁移。结构链为声明式生成的迁移序列（ADR-022）：V1 全量基线 + 按版本号升序追加的增量迁移，已应用版本不可就地改写；版本清单以 `db/postgresql/` 为准（复现：`bash scripts/check-migrations.sh`）。生产必须走受控迁移流水线（§3.4）；应用启动在所有环境默认不重放数据库，需要时显式开启。

```bash
# 空库：结构链 + 数据链 + 内置管理员一次性凭据初始化。
# 从本地安全输入或 Secret Manager 注入，禁止提交真实口令。
export BOOTSTRAP_ADMIN_PASSWORD='<one-time-strong-secret>'
go run ./cmd/migrate up --seed -dsn "$POSTGRES_DSN"
```

服务启动默认不重放迁移、不导入种子（`AUTO_MIGRATE`/`AUTO_SEED` 默认 `false`）；需要时用启动参数显式开启，命令行优先于环境变量：

```bash
go run .                 # 只启动：校验结构存在，不重放、不导入
go run . -migrate        # 启动前应用待执行的结构迁移（幂等）
go run . -migrate -seed  # 启动前应用结构迁移并导入种子（-seed 隐含 -migrate）
```

启动日志 `startup database switches resolved` 会打印两个开关及其来源（`flag`/`env`/`default`），`database bootstrap skipped|start|finished` 会打印是否执行以及实际应用条数，可直接确认本次启动是否重放或导入。

本地/测试环境可不设置 `BOOTSTRAP_ADMIN_PASSWORD`：先导入种子（服务启动参数 `-seed`，或 `go run ./cmd/migrate up --seed`），再用 `admin` / `Guliang@Dev2026` 首次登录，登录后必须立即改密。该哨兵不得用于 staging/production；生产迁移 Job 必须注入 Secret 口令。

### 3.4 受控迁移流水线

依据 ADR-022：生产 `AUTO_MIGRATE=false`，结构变更一律走独立 K8s Job（`guliangiam-migrate`），与应用发布解耦。首次初始化或旧默认凭据撤销后的迁移 Job 必须通过 Secret 注入 `BOOTSTRAP_ADMIN_PASSWORD`；该口令会替换数据链中的开发哨兵，但不会覆盖用户自定义的非空哈希，初始化完成后应从应用运行配置移除该变量。

迁移 Job 关键配置：`backoffLimit: 0`（失败不自动重试）、`activeDeadlineSeconds: 600`。迁移账本记录当前结构版本，是灰度期判断多实例结构版本一致性的依据。

**发布顺序**：变更评审（CI 结构门禁，ADR-022 决策 4）→ 回滚演练（存在 V{N}+ 增量时执行升级 → 回滚 → 再升级；V1 全量基线以备份恢复验证替代）→ 发布前逻辑备份（`pg_dump -Fc`）→ 执行迁移 Job → **已有库升级前置：平台管理员 scope 回填（见下）** → 迁移成功后再发布应用。

**MySQL 镜像验证与运行期边界（ADR-023）**：先在隔离 MySQL 8.4+ 上重放生成 DDL。`scripts/dev/replay_mysql_schema.sh` 要求 `MYSQL_DATABASE`（名称须含 `_test`）、`MYSQL_USER` 与 `ALLOW_MYSQL_SCHEMA_RESET=1`，可用 `MYSQL_SOCKET` 或 `MYSQL_HOST`/`MYSQL_PORT` 连接；脚本会删除并重建目标测试库。

```bash
ALLOW_MYSQL_SCHEMA_RESET=1 \
MYSQL_DATABASE='guliangiam_mysql_test' \
MYSQL_USER='<test-user>' \
MYSQL_SOCKET='/path/to/mysql.sock' \
bash scripts/dev/replay_mysql_schema.sh

MYSQL_DSN='<go-sql-driver DSN>' bash scripts/dev/verify_mysql_runtime.sh
```

重放文件为 `db/mysql/V1__guliangiam_schema_init.sql`，脚本校验实际表数与该 DDL 一致；`verify_mysql_runtime.sh` 要求 `MYSQL_DSN`，用于复核身份/组织/Casbin 策略存储等仓储与 DDL 同构。上述仅为命令约定，实际重放与运行时结论以隔离库执行证据为准。`DB_DRIVER=mysql` 可从组合根启动并处理请求，但不构成 PostgreSQL 能力等价承诺；运行期证据与能力差异以 ADR-023、ADR-031 和 `contracts/registries/open-items.yaml` 为准。MySQL 的 `authorization_audit` 链不属于 `records` 合规审计哈希链；分区探测仅在 PostgreSQL 池存在时启用。

**已有库升级前置（平台管理员 scope bootstrap）**：已有库的数据链 V1 已记入迁移账本，`migrate -seed` 不会重放种子，`platform_admin_scopes` 的种子行可能仍是 `is_bootstrap=false`。发布应用前执行一次性幂等回填（仅命中 built-in 组织 `admin` 的 all-scope 一行）：

```bash
psql "$POSTGRES_DSN" -v ON_ERROR_STOP=1 \
  -c "SELECT set_config('app.current_role','super_admin',false)" \
  -f scripts/dev/backfill-platform-admin-scope-bootstrap.sql
```

判据：执行后按业务键复核，恰好 1 行且 `is_bootstrap=true`：

```sql
SELECT s.id, s.is_bootstrap
FROM guliangiam.platform_admin_scopes s
JOIN guliangiam.platform_admins pa ON pa.id = s.platform_admin_id
JOIN guliangiam.users u ON u.id = pa.user_id
JOIN guliangiam.organizations o ON o.id = u.organization_id
WHERE u.username = 'admin' AND o.slug = 'built-in'
  AND u.deleted_at IS NULL AND o.deleted_at IS NULL
  AND s.scope_type = 'all';
```

未执行回填时，应用在 `APP_ENV=production` 下启动即 fail-fast 并拒绝起服，错误信息包含修复脚本路径：

```text
{"level":"ERROR","msg":"create server","env":"production","caller":"internal.bootstrap","error":"built-in bootstrap admin has no valid all-tenant scope (requires expires_at > now() AND (is_bootstrap OR approved_by IS NOT NULL)); re-run seeding with -seed, or apply scripts/dev/backfill-platform-admin-scope-bootstrap.sql, then restart"}
```

判定依据：缺少有效 all-scope 时平台管理员无法解析任何租户，控制台组织列表为空、平台跨租户可见性静默消失；继续起服会把授权缺失伪装成业务空数据，因此生产 fail-fast 而不是 WARN。开发/测试环境该检查仅 WARN，因为本地库可能处于部分播种状态，不阻塞本地启动。

**迁移相关脚本**：
- `scripts/gen_schema.py --dialect postgresql --check`：声明式 Schema → DDL 零差异
- `scripts/check-migrations.sh`：迁移链完整性（结构链连续性/回滚配对/种子链纯净/双副本 SHA-256）
- `scripts/dev/validate_schema_replay.sh`：空库重放验证
- `scripts/check-db-conventions.sh`（9 项）+ `scripts/check-sql-portability.sh`

### 3.5 PostgreSQL 高可用（Patroni）

| 组件 | 要求 |
|------|------|
| 集群管理 | Patroni（1 主 2 副本，跨 ≥3 AZ）；DCS 用 etcd 3 节点 |
| 持久化 | StatefulSet + 独立 PVC；主/备不共盘 |
| 一致性 | `synchronous_commit = on` + 1 个同步副本；保障 L2 RPO 目标（数值唯一事实源 `contracts/registries/dr.yaml` 的 `tiers[L2].rpo`） |
| 访问入口 | 应用 `POSTGRES_DSN` 指向 Patroni 读写 VIP（主库） |
| 读写分离 | 只读流量（报表/审计查询）走副本；未配置只读 DSN 前所有读写都走主库 |
| 切换 | 计划内 `patronictl switchover`；故障自动 failover |

### 3.6 Redis 部署拓扑与 HA

Redis 承载分布式限流计数、缓存、SAML 重放去重、DPoP nonce 共享与短期认证状态。DPoP jti 去重以 `dpop_replay`（PostgreSQL/MySQL）为事实源，不经 Redis。Session/Refresh Token/用户与授权状态的唯一事实源始终是 PostgreSQL，Redis 不得成为唯一事实源（架构总则）。

- 版本：Redis 8+
- HA 形态：Sentinel（3 哨兵 + 1 主 2 从）或云托管高可用实例，跨 ≥2 AZ
- 故障语义：Redis 不可用时对高风险操作保守拒绝、低风险只读回源（ADR-019）；Redis 故障不触发数据恢复流程，只触发降级告警与容量核查（runbook.md #9）
- SAML 重放去重：Response/Assertion 一次性消费依赖 Redis SET NX（跨副本共享，Redis 错误 fail-close）；未配置 Redis 时回退进程内存储（启动日志 Warn `SAML replay protection uses process-local state`），**多副本部署下跨副本重放检测不可用**——多副本生产必须配置 Redis（`internal/bootstrap/wire_saml_replay.go`）
- DPoP nonce 共享：nonce 经 session-cache Redis 连接跨副本共享（SET NX 签发 / GETDEL 原子一次性消费，TTL 5 分钟，Redis 错误 fail-close；`internal/platform/dpop/redis_nonce.go`）；未配置 Redis 时回退进程内存储（启动日志 Warn `DPoP nonce store uses process-local state`），**多副本部署下跨副本 nonce 识别不可用**——多副本生产必须配置 Redis 会话缓存（`internal/bootstrap/wire_auth_security.go` newDPoPNonceStore，OPEN-API-86 已关闭）；jti 重放去重不受影响（经数据库共享）
- 泄露口令 range 缓存（可选能力）：`PASSWORD_BREACH_CHECK_ENABLED=true` 时注册/改密/重置走 HIBP k-匿名 range 查询（仅 SHA-1 前 5 位出域，需出网访问 `api.pwnedpasswords.com` 或经 `PASSWORD_BREACH_CHECK_BASE_URL` 指向自建镜像）；range 响应缓存 24h 经 session-cache Redis 跨副本共享（键前缀 `guliangiam:breach:range:v1:`），未配置 Redis 回退进程内（启动 Warn，容量 4096）；查询/缓存故障 fail-open（审计标记 `breachCheck=unverified`），不阻断口令操作（`internal/infra/hibp/`，OPEN-API-85 已关闭）

### 3.7 PostgreSQL 运行参数参考

| 参数 | 参考值 |
|------|--------|
| `shared_buffers` | 256MB |
| `work_mem` | 4MB |
| 主键 | UUIDv7（应用层生成，ADR-007） |
| 金额列 | `DECIMAL(19,4)` |
| 币种列 | `VARCHAR(3)` |
| TimeZone | UTC（匹配 `TIMESTAMPTZ` 语义） |
| 必需扩展 | `pgcrypto` |

### 3.8 多方言 DDL 兼容性验证

验证步骤：用生成 DDL 在 MySQL 空库初始化 → 结构等价核对（表/约束逐项一致）→ 能力探测日志核对；关键路径与 API 契约回归只在 PostgreSQL 运行期基线执行。该步骤不构成方言切换或运行期支持。

CI 分层：PR 阻断只执行 PostgreSQL 运行期门禁（`scripts/check-schema-vs-db.py --dialect postgresql`、`scripts/check-rls-policy-content.py`、`scripts/check-sql-runtime.py`）与 PG 回滚独立性；MySQL 作业见 `.github/workflows/nightly-db.yml`，openGauss 与 Tier3 国产库见 `.github/workflows/national-db-ci.yml`，均按夜间或手动模式执行。

数据库相关门禁的连接串：`scripts/check-schema-vs-db.py` 与 `scripts/check-rls-policy-content.py` 读取 `POSTGRES_DSN` 或 `--dsn`；`scripts/check-sql-runtime.py` 读取 `SQL_CHECK_DSN`，并需 `REQUIRE_SQL_RUNTIME_CHECK=1` 才会在缺失连接串时失败而不是跳过。未提供连接串时按脚本定义跳过并输出告警，不等同于通过。

**红线**：若某方言在「活跃唯一性数据库强制」「租户隔离强度」「事件不丢失（Outbox）」任一项上无法等价实现，必须拒绝该方言进入运行期支持范围。

---

## 4. TLS 与边界安全

> 入口 TLS 配置见 [security-ops.md §3.4](security-ops.md#34-tls-配置)；进程内 HTTPS 与客户端证书边界见 §2.2 和 [security-model.md §2.3](../architecture/security-model.md#23-tls-终止边界与进程内协商基线)，二者不得混用。

cert-manager 自动签发续期（ACME `letsencrypt-prod`，续期提前 15 天）。Ingress 注解加固：
- `ssl-protocols: TLSv1.2 TLSv1.3`
- `ssl-ciphers` 限定 ECDHE-ECDSA/RSA AES-GCM 套件
- `ssl-prefer-server-ciphers: true`
- HSTS：`max-age=31536000; includeSubDomains; preload`

应用的 SecurityHeaders 只在直接 TLS 或可信代理 `X-Forwarded-Proto=https` 时下发 HSTS，不实现 HTTP→HTTPS 301；入口重定向、证书终止与进程内 HTTPS 是不同配置边界。
