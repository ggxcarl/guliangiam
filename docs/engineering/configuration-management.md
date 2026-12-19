---
doc_id: GL-IAM-ENG-004
title: 配置优先级、秘密管理与环境差异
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
- contracts/registries/env.yaml
- .env.example
- scripts/gen_env_vars.py
- internal/bootstrap/run.go
- internal/bootstrap/startup_flags.go
- internal/platform/config/env_database.go
- internal/platform/config/validate.go
- docker-compose.yml
- k8s.yaml
- docs/operations/deployment.md
- docs/engineering/development-environment.md
classification: internal
---

# 配置优先级、秘密管理与环境差异

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 研发负责人、SRE负责人 | 建立配置来源、裁决顺序、Secret 边界、环境差异和变更审计规则 | 待评审 |

## 1. 配置事实源与分类

`contracts/registries/env.yaml` 是后端环境变量的唯一机器可读事实源，包含变量分组、必填条件、默认值、允许值、兼容别名和安全说明；`.env.example` 由 `scripts/gen_env_vars.py` 生成，禁止手工维护第二份变量清单。新增、改名、废弃变量时，必须同步读取点、注册表、生成示例和必要测试，并运行 `check-registry-sync.py` 与生成物零差异门禁。

配置按用途管理：

| 类别 | 示例 | 管理要求 |
|---|---|---|
| 非敏感运行参数 | HTTP 地址、连接池、超时、清理周期 | 可写入 ConfigMap、Compose 或环境清单；默认值以注册表为准 |
| 敏感连接信息 | `DB_DSN`、Redis 密码、第三方 token | 由 Secret 或受控本地文件注入；日志和异常只显示键名或脱敏值 |
| 密钥材料 | 字段加密密钥、KEK、JWT 私钥环、TLS 私钥 | 使用批准的 KMS/HSM/Secret 机制；独立轮换、保留解密旧密文的重叠窗口 |
| 安全策略 | Cookie Secure、严格完整性、租户驻留、加密档位 | 变更视为安全评审，不得以兼容为由静默放宽 |
| 前端公开配置 | `VITE_API_TARGET`、Sentry/Web Vitals 相关公开项 | 构建时进入浏览器产物，禁止放入任何后端秘密 |

## 2. 配置优先级与加载顺序

### 2.1 本地 dotenv 与进程环境

`[代码事实]` 非生产启动依次尝试加载 `.env.local`、`.env`。`godotenv.Load` 不覆盖进程中已经存在的变量，也不覆盖先加载文件已设置的键，因此实际优先级为：

```text
编排层/Shell 已注入的进程环境
  > 工作目录 .env.local
  > 工作目录 .env
  > 代码默认值
```

生产跳过 dotenv，所有配置应由容器环境、Kubernetes Secret、systemd EnvironmentFile 或密钥注入器提供。若 `APP_ENV=production` 本身来自 dotenv，代码会留下警告；部署检查仍应把这种情况视为配置边界不合规，而不是可接受的生产加载方式。

本地排查时必须同时检查 Shell、Compose、IDE 运行配置和两个 dotenv 文件。只修改 `.env` 而无效，通常是因为更高优先级的值已经存在。

### 2.2 数据库 DSN

数据库连接串的选择顺序固定为：

```text
DB_DSN > POSTGRES_DSN > DATABASE_URL
```

只有高优先级键未设置或为空白时才使用下一项。多个来源同时存在时，启动代码记录冲突和生效键名，不输出 DSN 内容。隔离启动应显式清空未使用的高优先级变量，并通过 `SELECT current_database()` 与启动日志双重核对目标库；不能只看 `DATABASE_URL` 就推断实际连接。

MySQL 由 `DB_DRIVER=mysql` 和对应 `MYSQL_DSN`/`MYSQL_URL` 等配置进入独立实现，不能把 PostgreSQL 的 DSN、RLS 或迁移结论直接套用。

### 2.3 启动开关与命令行

`-migrate`、`-seed` 的优先级为：

```text
显式命令行布尔值 > AUTO_MIGRATE / AUTO_SEED > 默认关闭
```

`true`、`1`、`yes`、`on` 视为开启；`-seed` 隐含 `-migrate`。`-migrate=false` 可覆盖环境中的开启值。服务进程不执行回滚，回滚由 `cmd/migrate` 的受控命令和额外生产确认完成。

Compose 的开发 profile 可以在编排层显式设置自动迁移或播种，这不是修改上述默认值。部署时必须区分“镜像内服务默认”“Compose 示例值”和“目标环境实际值”。

### 2.4 解析、校验与失败关闭

启动阶段校验数据库连接配置、必需密钥、生产安全策略、加密算法与能力位、Issuer、指标令牌等。未知数据库驱动、非法枚举、长度不符的密钥、不可解析的严格布尔值和不满足的生产约束会拒绝启动；不得通过捕获错误后使用弱默认值绕过。

Redis 等可选依赖的降级必须按具体子系统理解：进程内回退可能允许单实例继续运行，但不提供跨副本共享会话吊销、限流、验证码、AI 配额或 SAML replay 语义。`/healthz` 的存活状态不能替代 `/readyz` 对关键能力的判断，也不能证明所有共享功能已使用真实 Redis 验证。

## 3. 秘密全生命周期

### 3.1 存储与注入

- 仓库只保存不含真实值的 `.env.example`、测试假值和公开配置；本地 `.env*` 必须处于忽略规则覆盖范围。
- CI 中的测试密钥只能用于一次性容器，不得复用于 staging、production 或真实第三方账户。
- 生产优先使用 KMS/HSM、Vault 或平台 Secret 管理器。`KMS_PROVIDER=vault` 的取钥失败必须 fail-close；软件 KEK 的生产逃生开关不是常规部署方案。
- JWT 签名私钥、TLS 私钥和 Provider client secret 不进入镜像层、Git、工单正文、聊天记录或前端环境变量。

### 3.2 轮换与重叠

轮换前先确认数据解密和令牌验证的旧密钥保留要求：

1. 生成新密钥或新 kid，记录版本、责任人、生效时间和回退窗口，不记录秘密明文。
2. 按注册表配置当前密钥、前一密钥或跨算法兼容密钥；JWT 密钥环保留受控的退役重叠期。
3. 在非生产验证加解密、旧密文读取、旧令牌验签、新签发、多副本一致性和审计。
4. 分批滚动重启并观察认证、Provider 调用、解密错误和健康状态。
5. 超过批准的保留或宽限窗口后撤销旧密钥；需要重加密的字段或凭证使用独立 worker、检查点和批次限制。

数据库密码、第三方渠道 token 和 Webhook secret 的轮换还应考虑双写/双验、连接重建和对端回调中断。具体操作属于变更 runbook，本文不提供通用零停机承诺。

### 3.3 泄露响应与脱敏

发现真实秘密进入仓库、日志、镜像或前端产物时，立即按安全事件吊销和轮换，而不是只删除当前文件；Git 历史清理另行获得明确授权并评估协作分支影响。

读接口、日志、审计 diff、异常、Outbox 事件和测试快照必须遵守凭据脱敏要求。可逆配置通常以 `XxxSet`、`XxxMasked` 表达是否已配置及掩码，不回传原值。禁止把 DSN、Authorization、Cookie、client secret、私钥和完整支付/身份载荷写入调试日志。

## 4. 环境差异与准入

| 维度 | development | test / CI | staging | production |
|---|---|---|---|---|
| 数据 | 本地合成数据或隔离库 | 每次任务独立库、合成身份和支付假数据 | 经批准的脱敏/合成数据；禁止未授权复制生产个人信息 | 真实业务数据，按区域、保留和最小权限控制 |
| dotenv | 可加载本地文件 | 通常由 CI 显式注入 | 由部署平台注入，不依赖镜像内文件 | 跳过 dotenv，只接受编排层和 Secret 注入 |
| 迁移/播种 | 可在隔离本地库显式开启 | 测试初始化或显式脚本；禁止共享库并行重置 | 由发布流程显式执行，不长期开启自动播种 | `AUTO_SEED` 禁止；迁移由受控 Job/命令先行，`AUTO_MIGRATE` 按发布策略保持关闭 |
| 引导口令 | 仅使用开发哨兵或本地强口令 | 一次性测试口令 | 部署策略禁止开发哨兵，使用受控一次性口令 | 禁止开发哨兵；生产迁移/播种代码会拦截 |
| 签名与加密 | 可用临时签名密钥并出现告警 | 测试专用密钥 | 使用持久、多副本共享的受控密钥 | 必须满足 JWT、KEK、pepper 等严格策略；逃生开关需正式风险批准并审计 |
| Cookie/TLS/Issuer | 可用本地 HTTP 与显式 origin | 与测试拓扑一致 | 对齐生产域名、TLS、代理和 CORS | 安全默认开启；只信任明确配置的代理，HTTPS/Issuer/回调地址必须一致 |
| 外部依赖 | 模拟器、沙箱或明确禁用 | 容器、mock 和经批准的沙箱 | 真实版本的预生产对端，独立凭据 | 正式商户/IdP/KMS/AI 账户；变更和限额受监控 |
| 可观测性 | 本地日志 | 测试 run ID、请求 ID 和结果归档 | 接入集中日志、指标、追踪和告警 | 完整告警、SLO、审计保留、备份和应急升级 |

`staging` 的策略约束即使没有全部由代码拦截，也必须由发布检查单落实。MySQL、KingbaseES、GaussDB/openGauss 的配置能力与 PostgreSQL 不完全等价，不能仅通过修改 `DB_DRIVER` 就宣称获得相同隔离、RLS 或升级能力；当前边界以开放项和数据库文档为准。

## 5. 配置变更流程

1. 在变更单中说明目标环境、变量、默认值、安全影响、是否需要重启或迁移、回退方式。
2. 修改变量注册表和读取点，重新生成 `.env.example`；检查废弃别名是否仍有运行时消费方。
3. 在隔离环境验证缺失、非法、空白、高优先级覆盖和生产 fail-close 五类情况。
4. 对 Secret 只记录名称、版本和注入位置，不记录值；部署后验证服务实际生效的非敏感版本或指纹。
5. 更新发布记录中的配置差异和回退步骤，保留审批与执行证据。

紧急配置变更也必须在事后补记实际值来源、变更人、时间、影响和恢复动作；不得把“先在线上改了再说”作为常规路径。

## 6. 发布前核对

- 生效 DSN 指向目标数据库，且不存在旧 `.env` 或高优先级变量覆盖。
- `APP_ENV`、Issuer、前端 origin、CORS、Cookie Secure、TLS/代理头与实际访问拓扑一致。
- 当前和旧密钥均按轮换计划可用，所有副本共享必要签名和加密能力。
- Redis 驱动、地址及各子系统开关与预期多实例语义一致。
- 迁移和播种开关处于发布方案规定状态，完整性校验未被关闭。
- 日志和管理接口未暴露秘密，备份与回滚所需的密钥保留策略已确认。

发布中的具体顺序、迁移和健康验证见 [OPS-002](../operations/deployment.md) 与 [REL-001](../release/release-plan.md)。
