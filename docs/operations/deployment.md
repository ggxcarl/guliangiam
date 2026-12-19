---
doc_id: GL-IAM-OPS-002
title: 部署、数据库迁移与上线验证
version: 1.0.0
status: draft
owner: SRE负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-OPS-001
downstream:
- GL-IAM-REL-001
related:
- docs/operations/README.md
- docs/operations/backup-and-dr.md
- docs/operations/rollback.md
- contracts/registries/env.yaml
- contracts/schema/history/active
- db/postgresql
- db/rollback
- k8s.yaml
- docker-compose.yml
- docker-entrypoint.sh
- internal/bootstrap/startup_flags.go
- internal/bootstrap/integrity.go
- cmd/migrate/main.go
- scripts/dev/verify_startup_scenarios.sh
- scripts/dev/validate_schema_replay.sh
- docs/adr/ADR-022-declarative-schema-versioned-migration.md
- docs/adr/ADR-023-multi-dialect-abstraction.md
classification: internal
---

# 部署、数据库迁移与上线验证

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | SRE负责人 | 建立环境前置、Compose/Kubernetes 部署、显式迁移、上线验证和多方言边界 | 待评审 |

## 1. 范围与发布顺序

本文覆盖全新环境和既有 PostgreSQL 环境的应用部署、显式结构迁移、首次播种、上线验证。回退见 [OPS-006](rollback.md)，备份与恢复见 [OPS-003](backup-and-dr.md)，监控接入见 [OPS-004](monitoring-and-alerting.md)。

标准顺序：

```text
发布审批与目标核对
  → 备份并确认恢复点
  → 配置/Secret 核对
  → 隔离环境验证迁移与回滚路径
  → 生产显式迁移（仅需要时）
  → 迁移状态与数据安全检查
  → 滚动部署固定镜像
  → 健康、版本、关键旅程、审计/Outbox 验证
  → 观察与发布记录
```

向后兼容的扩展迁移通常先于应用；破坏性或双阶段变更必须按具体设计拆成 expand/migrate/contract，不得仅凭本文直接执行。应用启动不会自动补齐迁移来绕过发布顺序。

## 2. 前置条件

### 2.1 组织、环境与制品

| 检查项 | 前置要求 | 预期证据 | 不满足时 |
|---|---|---|---|
| 变更授权 | 发布单、迁移评审、回滚方案和批准角色齐全 | 审批记录；批准人由 [外部输入] 指定 | 停止发布；不得把口头同意当作生产写授权 |
| 目标环境 | 明确 `APP_ENV`、集群/上下文、命名空间、主机、数据库名和租户范围 | 脱敏后的目标清单 | 停止操作并重新核对 |
| 版本 | 固定镜像 tag 与 digest；迁移二进制和应用来自同一发布制品 | 构建记录、SBOM/校验结果、发布版本 | 不使用 `latest` 或开发工作树替代 |
| 配置 | 按 [`env.yaml`](../../contracts/registries/env.yaml) 核对必填项；生产密钥由 Secret/KMS 注入 | 配置版本与 Secret 引用清单，不记录值 | 补齐后再发布；禁止用开发默认值上线 |
| 网络与入口 | 明确 DNS、LB/Ingress、TLS、WAF、可信代理 CIDR、出站外部依赖 | [外部输入] 的域名、证书链和网络策略评审 | 未完成入口/TLS 时不得把服务暴露到不可信网络 |
| 数据库 | PostgreSQL 版本和参数经 DBA 批准；迁移账号、运行账号分离；低权且非 superuser/BYPASSRLS | 数据库版本、角色属性与连接测试 | 修正权限；禁止给运行账号临时超级用户来绕过检查 |
| Redis | 多副本生产具备共享 Redis 或等价高可用服务；明确故障语义 | 地址、TLS/认证、容量和故障演练记录 | 单副本可评估进程内回退；多副本缺少共享状态时不得宣称安全语义等价 |
| 备份 | 发布前物理/逻辑备份完成，备份完整性和恢复路径已确认 | 备份 ID、校验结果、目标恢复点 | 先备份；不得在无恢复点时迁移 |
| 可观测性 | 日志、指标、告警、值班和事件通道可用 | 抓取成功、测试告警和值班表 | 先恢复基础观测，或由 SRE负责人书面接受风险 |
| 存储 | 本地上传目录具备持久卷或共享对象存储方案；多副本不能依赖各自 `emptyDir` | 存储类、容量、挂载和备份策略 | 固定单副本或先完成共享存储设计；避免发布后文件丢失 |

### 2.2 生产启动安全项

以下是重点而非全量清单，最终以环境注册表和启动校验为准：

- `APP_ENV=production`；`IS_PRODUCTION` 若保留必须与之一致。
- `DB_DSN`（或其兼容别名）、`ISSUER_URL`、`ENCRYPTION_KEY_CURRENT`、`METRICS_SCRAPE_TOKEN` 已注入；`PASSWORD_HISTORY_PEPPER`、`CURSOR_HMAC_KEY`、`ETAG_HMAC_KEY` 等按生产要求配置。
- JWT 使用持久化密钥环：`JWT_SIGNING_KEYS_FILE` 指向所有副本可读的 Secret 挂载。不得把 `ALLOW_EPHEMERAL_SIGNING_KEYS=true` 作为常规生产配置。
- 生产使用 KMS/HSM 保护 KEK；若显式使用软件 KEK，必须理解 `ALLOW_SOFTWARE_KEK_IN_PROD=true` 的告警、`/readyz` 姿态投影和审计后果，并取得安全批准。
- `AUTO_MIGRATE=false`、`AUTO_SEED=false`；`BOOTSTRAP_INTEGRITY_STRICT=true`，生产禁止关闭。
- `TRUSTED_PROXY_CIDRS` 只包含真实代理出口。只有入口代理完成证书校验并覆盖转发证书头时，才配置 `MTLS_PROXY_CLIENT_CERT_HEADER`。
- 密钥轮换必须保留必要的旧密钥/兼容密钥；轮换流程和重加密任务见对应版本运维手册，不能仅替换当前密钥后重启。

**预期结果**：配置检查无缺失、无开发哨兵、无不必要的逃生开关，Secret 只显示引用而不显示值。

**失败处理**：启动报配置错误时按错误项修正；不要通过设置新的未知变量、关闭校验或删除安全检查解决。

## 3. 启动、迁移与播种的真实语义

### 3.1 裸服务与容器入口

| 启动方式 | 结构迁移 | 种子导入 | 说明 |
|---|---|---|---|
| 裸服务 `server`，无参数且未设环境开关 | 默认否 | 默认否 | 仍检查 Schema、迁移账本连续性、核心种子和管理员凭据完整性；空库会 fail-fast |
| `server -migrate` | 是 | 否 | 命令行优先于环境 |
| `server -seed` | 是 | 是 | `-seed` 隐含 `-migrate` |
| `AUTO_MIGRATE=true` / `AUTO_SEED=true` | 按开关 | 按开关 | 接受 `true/1/yes/on`；命令行显式值优先 |
| `docker-entrypoint.sh`，`APP_ENV != production` | 仅开关为真时 | 仅开关为真时 | 入口先等待数据库 TCP 可达，不代表数据库可写或迁移权限正确 |
| `docker-entrypoint.sh`，`APP_ENV=production` | 入口自动迁移分支跳过 | 跳过 | 即使设置自动开关也不执行入口自动迁移/播种，必须显式运行 `migrate` 命令 |
| `docker compose --profile dev up -d` | Compose 默认 `AUTO_MIGRATE=true` | Compose 默认 `AUTO_SEED=true` | 仅开发/本地体验，可使用开发哨兵和临时签名密钥 |
| `go run ./cmd/migrate up` 或容器 `/app/migrate up` | 是 | 否 | 独立显式迁移入口；`up` 内部强制迁移意图，不依赖当前 shell 的自动开关 |
| `/app/migrate up --seed` | 是 | 是 | 仅首次初始化或明确的数据链修复场景；不是每次发布的默认动作 |

[代码事实] 见 [`startup_flags.go`](../../internal/bootstrap/startup_flags.go)、[`docker-entrypoint.sh`](../../docker-entrypoint.sh) 和 [`cmd/migrate/main.go`](../../cmd/migrate/main.go)。Compose 文件头部“生产先 `up -d`”的示例不能替代本文顺序：生产应先完成备份、配置和独立迁移，再滚动应用。

### 3.2 迁移账本和完整性

- PostgreSQL 结构与数据迁移记录在 `guliangiam.schema_migrations`，主键为 `(kind, version)`；迁移和账本行在同一事务中。
- 已应用版本的 checksum、顺序、重复版本、未知新版本和数据库比制品更新都会被检查。生产禁止通过 `ALLOW_CHECKSUM_DRIFT` 修复漂移。
- 数据链 V1 不会因反复执行 `--seed` 而重复产生全部初始数据；但“脚本幂等”不等于可在任意既有业务库无评审重放。
- `migrate up` 在迁移成功后还会执行内置管理员凭据确保逻辑；`--seed` 才额外导入完整数据链，因此“未播种”不能简单理解为该命令完全没有任何管理员初始化写入。
- 启动完整性检查只报告和拒绝，不负责重建缺失账本、种子或管理员凭据。
- 已有库若缺少有效的 built-in 管理员 all-tenant scope，生产可能 fail-fast；按错误提示和对应发布说明执行一次性、幂等回填，禁止自行扩大管理员权限。

## 4. 部署步骤

### 4.1 步骤 A：固定目标并完成发布前检查

**前置条件**：第 2 节全部适用项已完成；已有数据库已确认当前版本。

**操作**：

```bash
# 由发布环境提供并先核对值；不要把秘密写入命令历史。
export GULIANGIAM_CONTEXT='[外部输入：kube-context]'
export GULIANGIAM_NAMESPACE='[外部输入：namespace]'
export GULIANGIAM_DEPLOYMENT='[外部输入：deployment 名称，清单默认 guliangiam]'

kubectl config current-context
kubectl --context "$GULIANGIAM_CONTEXT" --namespace "$GULIANGIAM_NAMESPACE" get deploy,statefulset,pod,svc
```

**预期结果**：当前上下文与工单一致；现有版本、Pod 状态、数据库和依赖符合发布前基线。

**失败处理**：上下文不符立即停止；无权读取时向 SRE负责人申请只读权限，不切换到未知上下文。

### 4.2 步骤 B：备份并确认恢复点

**前置条件**：DBA 已确认目标库；备份账号、加密口令/KMS 和隔离恢复环境可用。

**操作**：按 [OPS-003](backup-and-dr.md) 完成发布前备份，记录备份 ID、WAL 连续性和目标恢复点；逻辑备份不能替代 PITR 所需的物理基备与连续 WAL。

**预期结果**：备份成功、校验和通过、备份位置与恢复点已登记。

**失败处理**：备份失败或只有“文件存在”而无完整性证据时停止迁移。禁止以“迁移很小”为由跳过备份。

### 4.3 步骤 C：检查迁移状态并评审差异

**前置条件**：使用与发布制品一致的 `/app/migrate`；目标连接由 Secret 注入。当前 `migrate` CLI 的 `up/status/rollback` 未传 `-dsn` 时读取 `DATABASE_URL` 或 `POSTGRES_DSN`，不要只注入服务使用的 `DB_DSN`；迁移角色具备所需权限。

**操作**：

```bash
# Kubernetes：在部署仓库提供独立 Job 清单后执行；当前根 k8s.yaml 不含该 Job。
# Job 的容器命令为 ["/app/migrate","status"]，环境从 Secret/ConfigMap 引用。
# Docker Compose（直接覆盖 entrypoint；迁移 DSN 必须由受控 env_file 提供）：
docker compose run --rm --no-deps --entrypoint /app/migrate app status
```

基线 `docker-entrypoint.sh` 的 `migrate` 分支会执行 `/app/migrate "$@"`；若再传入 `migrate up`，实际会多传一个命令字。因此本文使用 `--entrypoint /app/migrate`，不要照旧示例写成 `app migrate up`，除非已核对目标镜像修正了该参数转发。

**预期结果**：输出的结构/数据版本连续，且与发布说明一致；没有未知新版本或 checksum 错误。

**失败处理**：

- 连接失败：核对 Secret 中的生效 DSN、网络、TLS 和数据库白名单；不要打印 DSN 口令。
- 账本校验失败、数据库比制品新或 checksum 不匹配：停止发布，保留完整错误并交 DBA/架构负责人；禁止改账本来强行前进。
- 权限不足：为迁移角色授予评审过的最小权限后重试；不要改用应用超级用户或关闭 RLS。

### 4.4 步骤 D：在隔离环境预演

**前置条件**：使用与生产同大版本、兼容参数和相近数据量的隔离库；禁止使用共享开发库。

**操作**：从生产备份恢复隔离库，执行 `migrate status`、前向迁移、再次 `status`、应用启动和关键旅程。存在新增量时，按发布评审验证“升级 → 回滚 → 再升级”；V1  frozen 基线不能通过回滚命令降级，应以备份恢复验证替代。

**预期结果**：迁移退出码为 0，账本连续，应用完整性检查通过，关键数据、租户隔离、审计和 Outbox 无异常。

**失败处理**：保留迁移日志和失败现场，停止生产发布；修复制品或迁移声明后重新构建并完整预演，不在生产反复试错。

### 4.5 步骤 E：执行生产显式迁移

**前置条件**：A–D 完成；变更窗口和审批有效；迁移 Job 设置不自动重试（建议 `backoffLimit: 0`）和合理超时；没有其他迁移并行运行；`DATABASE_URL`/`POSTGRES_DSN` 或显式 `-dsn` 已按 CLI 要求提供。

**操作**：

```bash
# 独立 Kubernetes Job：命令 ["/app/migrate","up"]，不添加 --seed。
# 或显式 Compose 执行（前提同步骤 C）：
docker compose run --rm --no-deps --entrypoint /app/migrate app up

# 首次初始化或经批准的数据链修复才使用：
# 先通过一次性 Job/Compose 服务的 Secret 环境引用注入 BOOTSTRAP_ADMIN_PASSWORD，
# 再执行同一命令并追加 --seed；不要把真实口令放在命令行或 shell 历史中。
# docker compose run --rm --no-deps --entrypoint /app/migrate app up --seed
```

`BOOTSTRAP_ADMIN_PASSWORD` 的注入必须通过受控环境或 Secret 引用；完成后删除一次性 Job 和不再需要的变量。

**预期结果**：退出码 0；输出结构内容哈希和迁移后状态；本次应用版本与数据库版本匹配。

**失败处理**：

1. 停止后续应用滚动和自动重试，保留 Job 日志、失败版本和数据库状态。
2. 若迁移事务回滚且账本未前进，由 DBA 核对后修复根因；不得简单重复执行部分成功的非幂等外部副作用步骤。
3. 若无法确认数据库状态或出现部分数据变更，保持旧应用服务，启动 [OPS-006](rollback.md) 的数据库决策；必要时隔离恢复。
4. 禁止手工删除账本行、跳过失败版本或关闭 checksum 校验。

### 4.6 步骤 F：部署固定版本

**前置条件**：迁移成功；新镜像已验签/扫描并可从集群拉取；Secret/ConfigMap 变更已评审；旧版本和上一配置可恢复。

**Kubernetes 操作**：

```bash
kubectl --context "$GULIANGIAM_CONTEXT" --namespace "$GULIANGIAM_NAMESPACE" \
  set image deployment/"$GULIANGIAM_DEPLOYMENT" \
  guliangiam='[外部输入：registry/image@sha256:digest]'

kubectl --context "$GULIANGIAM_CONTEXT" --namespace "$GULIANGIAM_NAMESPACE" \
  rollout status deployment/"$GULIANGIAM_DEPLOYMENT" --timeout=300s
```

**预期结果**：新 ReplicaSet 完成滚动，Pod Ready，无持续重启；`maxUnavailable: 0` 等实际策略由集群清单确认。

**失败处理**：

- `ImagePullBackOff`：核对镜像 digest、仓库权限和网络；不要改用未验证的 `latest`。
- `CrashLoopBackOff`：查看脱敏日志中的配置/数据库/加密错误；若新版本无法启动，按 [OPS-006](rollback.md) 回退。
- readiness 失败：检查 `/readyz` 的 DB 状态和 Token、连接池、启动完整性；不要只调大探针阈值掩盖故障。
- 滚动卡住或请求错误率升高：暂停发布，保留新版本 Pod 证据；达到回滚触发条件时立即回退。

**Compose 操作**：

```bash
# 先确认 .env.production 中 APP_ENV=production、AUTO_MIGRATE=false、AUTO_SEED=false。
docker compose up -d --no-deps app
docker compose ps app
docker compose logs --tail=200 app
```

**预期结果**：只重建应用，不意外重建数据库/Redis；日志出现启动开关均为 false、HTTP 监听和无致命配置错误。

**失败处理**：若 Compose 配置意外触发依赖重建或端口冲突，停止命令并核对 override；不得执行 `down -v`。需要回退时使用上一镜像 digest 和配置版本。

### 4.7 步骤 G：上线验证

**前置条件**：Pod/容器已 Ready，DNS/Ingress 指向新版本；测试账号和测试租户来自 [外部输入]，不得使用真实客户个人数据。

**操作与判据**：

| 验证项 | 操作 | 预期结果 | 失败处理 |
|---|---|---|---|
| 进程存活 | 从集群/容器网络请求 `/healthz`、`/livez` | 200；`/healthz` 的加密能力位无导致 503 的缺失 | 检查启动日志和 CRYPTO_PROFILE；不要把 `/livez` 当作数据库就绪 |
| 数据库就绪 | 携带 `X-Metrics-Token` 请求 `/readyz`，或通过受控探针 | 200 且 `status=ok`；生产软件 KEK 姿态若出现须与批准一致 | 检查 DB、连接池、角色属性；持续失败则停止接流/回退 |
| 版本与配置 | 查看启动日志、镜像 digest 和受控系统信息 | 与发布单一致，无未知配置降级 | 回退错误配置；保留证据 |
| 管理面 | 测试管理员登录、权限列表、一次只读查询和一次隔离测试资源写操作 | 登录、鉴权、可信租户、幂等写和审计均正常 | 停止该租户/面的变更，检查授权和数据库；必要时回滚 |
| 认证面 | 测试 OIDC 发现、授权/token 或企业实际使用的最小登录旅程 | 协议响应、Cookie/CSRF、会话和签发密钥正常 | 检查 Issuer、密钥环、Redis 和时间同步；认证异常按高等级处理 |
| 租户隔离 | 使用两个隔离测试租户验证跨租户读/写被拒绝 | 拒绝且不泄露资源是否存在等额外信息；审计记录拒绝事件 | 立即停止相关版本并启动 [OPS-007](incident-response.md)，不得仅回滚页面 |
| 审计/Outbox | 检查测试写操作的审计记录、Outbox 待处理/死信和 worker 日志 | 同事务记录可见，投递推进，无异常死信增长 | 按 [OPS-005](runbook.md) 处置；不要手工改状态 |
| 前端资产 | 加载控制台、刷新深链、检查核心页面和静态资源缓存 | 无旧 HTML 引用失效、无大面积 chunk 404；API 同源/Cookie/CSRF 正常 | 保留或恢复上一版前端资产与缓存策略，见 [OPS-006](rollback.md) |
| 扩展域 | 按本次影响执行支付回调/退款查询、AI 上游请求与计量、LDAP/SCIM 等冒烟 | 只验证已配置且获批的外部依赖；沙箱优先 | 外部渠道失败时区分代码与供应商；禁止用真实支付做无批准测试 |
| 观测 | 检查指标抓取、日志检索、错误率、延迟和告警 | 指标连续、日志可按 request/trace ID 检索、无异常告警 | 修复采集；无观测不得宣布全量验收 |

**预期结果**：上述适用项均有操作证据，核心安全与业务旅程通过，新版本在观察窗口内无持续 5xx、重启、数据或异步链路异常。

**失败处理**：任一安全、跨租户、数据损坏、认证大面积失败或支付重复扣款信号出现时，立即停止发布并按事件等级响应；一般功能失败按影响决定修复、暂停或回滚。未验证的扩展域必须在发布记录中保留缺口，不能标记为通过。

### 4.8 步骤 H：收尾

**前置条件**：观察窗口结束，错误预算和业务指标稳定。

**操作**：记录版本 digest、迁移/数据版本、配置版本、验证证据、遗留问题和操作时间；删除一次性迁移 Job、临时口令环境变量和本地导出文件（保留必要的加密审计证据）。

**预期结果**：发布记录可追溯，无遗留高权限一次性 Secret 或临时账号。

**失败处理**：发现遗留 Secret 时按泄露流程轮换；发现未关闭风险时登记开放项/事件并指定负责人和复验时间。

## 5. Docker Compose 的开发与生产差异

[代码事实] 当前根 Compose 提供 PostgreSQL 18、Redis 8、app、持久卷和健康检查；默认与 `dev` profile 均映射数据库/Redis 宿主端口，`dev` 还会关闭应用只读根文件系统并暴露 Delve 端口。文件注释所述“生产不暴露端口”并未由当前 `ports` 配置自动实现。

因此：

- `docker compose --profile dev up -d` 只用于隔离的本地开发；不得把该端口、默认 Redis 口令、开发加密密钥、临时 JWT 密钥或管理员哨兵带入生产。
- 默认 `AUTO_MIGRATE=true`、`AUTO_SEED=true` 是 Compose 层默认值，不是裸服务默认值。非生产使用前仍应确认 `.env` 覆盖关系。
- 生产应使用经过评审的独立 override/部署仓库：不暴露 DB/Redis、固定镜像 digest、`APP_ENV=production`、两个自动开关为 false、Secret 注入、只读根文件系统、资源限制、备份和日志轮转。
- `docker compose down` 不删除命名卷，但 `down -v`、清理卷和重置脚本会删除数据；未经单独批准和备份禁止执行。

## 6. Kubernetes 清单的真实缺口

根 [`k8s.yaml`](../../k8s.yaml) 包含 Deployment（2 副本和滚动参数）、Service、PDB、HPA、HTTP 探针及部分资源/Secret 引用。它**不包含**：

- Ingress、HTTP→HTTPS 重定向、TLS 证书或 cert-manager；
- PostgreSQL/Redis 高可用集群、备份 CronJob；
- 独立迁移 Job；
- NetworkPolicy、完整 Secret/ConfigMap 清单；
- ServiceMonitor/Prometheus 规则、日志采集；
- 完整安全上下文、拓扑分布、反亲和和优雅 preStop；
- 多副本共享上传存储；`uploads` 当前为 `emptyDir`。

清单中的 `${METRICS_SCRAPE_TOKEN}` 字符串不会仅靠 Kubernetes 自动展开，Secret 键 `guliangiam-secrets/metrics-scrape-token` 必须真实存在；镜像默认仍是 `latest`，上线前必须固定 digest。`readyz` 需要 Token，探针配置必须与实际 Secret 注入方式一致。

**预期结果**：部署前由外部部署仓库补齐上述适用资源并通过集群策略检查。

**失败处理**：不得把根清单直接 `kubectl apply` 后视为生产就绪；缺少 Ingress/TLS 时仅在受控集群网络内验证，缺少 NetworkPolicy/Secret 同步/迁移 Job 时不得宣称完成生产安全验收。

## 7. 数据库与信创边界

| 数据库/模式 | 当前可确认的定位 | 部署前置与限制 |
|---|---|---|
| PostgreSQL | 唯一运行期、RLS、迁移账本和升级基线 | 使用受支持的精确版本；运行角色不得为 superuser/BYPASSRLS；必须验证 RLS、账本、备份恢复和关键旅程 |
| MySQL | 可由 `DB_DRIVER=mysql` 启动的镜像方言；无同等 RLS，依赖显式 `organization_id` 谓词 | 既有库只能使用经评审的 MySQL 变更/升级路径；当前 V1 全量 DDL 不是增量升级。OPEN-API-105/106 的跨租户、后台任务、断连和双实例证据仍以注册表为准，不得宣称全能力等价 |
| KingbaseES | PG 复用部分适配，真实应用兼容性未核实 | 不得把能力表中的 RLS=false 当作已实现安全降级；需验证精确兼容模式、迁移账本、GUC、RLS/显式过滤、Cast、备份和应用启动 |
| GaussDB/openGauss | PG 复用部分适配，商业 GaussDB、社区 openGauss 和分布式形态分别验收 | 当前态 V1 DDL 两次执行或 CI DDL 成功不等于 GuliangIAM 运行、迁移账本或备份恢复通过 |
| 其他 `DB_DRIVER` 取值 | 以运行时工厂、ADR-023 和注册表的实际支持为准 | 未知值必须 fail-fast；不得因枚举中存在名称就宣称可用 |

MySQL、KingbaseES、GaussDB/openGauss 的当前态 V1 全量 DDL **不能直接作为既有库的增量升级包**。

**非 PostgreSQL 全新库的额外门槛**：先明确“当前态基线如何登记”和“以后增量如何升级”。手工导入 V1 后若缺少结构 1..N、数据 1..2 的账本记录，严格完整性检查可能拒绝启动；直接重放 PostgreSQL 全部 V1→V28 也不是已验证的信创基线方案。

**失败处理**：目标方言未通过隔离库最小 IAM 闭环、双租户隔离、事务/审计/Outbox、迁移重启和备份恢复验证时，停止生产部署并保留“未验证/部分适配”结论。

## 8. 升级后的特殊后台任务

主进程包含会话清理、Outbox、审计链、AI 健康探测以及部分 Commerce/LDAP 调度器；独立 `cmd/outbox-worker`、`cmd/reencrypt-worker`、`cmd/scim-reconcile` 等需要单独部署和监控，不能假设主进程覆盖所有独立命令职责。

- 支付查询/对账、provider 一致性和 LDAP scheduler 的某些分支仅在 PostgreSQL 启动；MySQL 下可能显式跳过并告警。
- 多副本会同时运行进程内调度器；是否依赖数据库锁、租约或 advisory lock 必须按具体任务确认，不能把“有定时任务”解释为全局单例。
- 独立 worker 的发布版本、数据库迁移兼容性和重试策略必须与主服务一起评审。

## 9. 上线记录模板

```text
发布单/审批：[外部输入]
环境与目标库：[脱敏目标]
应用版本/digest：
旧版本/digest：
结构迁移起止版本与内容哈希：
数据迁移/种子动作：未执行 / 具体审批编号
配置版本与 Secret 引用：
隔离预演证据：
备份 ID 与恢复点：
健康检查、关键旅程、租户隔离、审计/Outbox：
观察窗口与指标：
遗留项及负责人：
回滚触发条件是否仍然存在：是/否
```

本文命令未在本次编写中执行；所有生产步骤的结果均待目标环境实测。
