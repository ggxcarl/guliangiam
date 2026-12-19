# 根密钥托管与生产软件 KEK 逃生开关

> 设计锚点：[DESIGN:infrastructure/encryption]

> 目标态规范「根密钥托管与生产软件 KEK 逃生开关」；写作约束见 [docs/README.md](../../README.md)。

---

## 1. 定位与边界

本文定义字段加密根密钥（KEK）的托管基线、生产环境使用软件 KEK 的**显式逃生开关**、开关启用后的可观测性口径，以及向 KMS/Vault 的平滑迁移路径。

决策上游与安全基线：

| 上游 | 约束 |
|------|------|
| [ADR-009](../../adr/ADR-009-kms-vault.md) | 生产根密钥由 KMS/Vault/等价 Secret Manager 托管；取钥与加解密能力定义为端口 |
| [ADR-015](../../adr/ADR-015-key-version-rotation.md) | 密文信封携带 key id/version，密钥版本状态机与轮换重叠窗口 |
| [ADR-021](../../adr/ADR-021-environment-variable-semantics.md) | 环境变量语义与布尔开关解析纪律 |
| [security-model.md](../../architecture/security-model.md) §2.7（S-03） | 缺失密钥 fail-close：所有环境拒绝启动，无明文降级 |

**契约登记**：逃生开关 `ALLOW_SOFTWARE_KEK_IN_PROD` 的环境变量语义以 `contracts/registries/env.yaml` 为唯一事实源，启动审计事件名以 `contracts/registries/events.yaml` 为唯一事实源；开放项 `OPEN-API-97`（`contracts/registries/open-items.yaml`）记录该能力的裁决口径与取证。开关的启动裁决、告警横幅与就绪面投影须与注册表登记、`.env.example` 生成（`python3 scripts/gen_env_vars.py`）及回归测试保持一致；管理面与就绪面只投影可解析的姿态字段，不暴露不可解析的字段。

**红线**：逃生开关只放宽「根密钥的托管主体」这一项，不放宽 S-03 缺失密钥 fail-close，不引入任何明文降级路径，不豁免租户隔离（RLS）、CSRF、日志脱敏或审计约束。软件 KEK 不满足等保三级对密钥托管的合规要求；开启开关是**显式风险接受**，不是合规等价物。

## 2. 根密钥托管基线

根密钥来源由 `KeyProvider` 端口抽象（`internal/platform/config/kms.go`），组合根在配置校验之前经 `InitKMSProvider` 选择一次（`internal/bootstrap/run.go`），此后只读。`KMS_PROVIDER` 的取值闭集、必填项与默认值以 `contracts/registries/env.yaml` 为唯一事实源（复现：`grep -n 'KMS_PROVIDER' contracts/registries/env.yaml`），本文不复写清单。

**软件 KEK 的判定**：凡 `KeyProvider` 解析为环境变量来源（`KMS_PROVIDER` 取空值或 env 族别名，含 `none`/`disabled` 开发兼容别名）即为软件 KEK；`vault` 来源为托管 KEK。判定必须覆盖**全部** env 族取值，而非仅 `none`——否则unset `KMS_PROVIDER` 即可绕过生产门禁。

生产基线（ADR-009）：根密钥经托管来源取钥；`ENCRYPTION_KEY_CURRENT` 缺失时所有环境拒绝启动（S-03，无明文降级）。逃生开关是对该基线的唯一显式例外，例外条件见 §3。

## 3. 逃生开关 `ALLOW_SOFTWARE_KEK_IN_PROD`

### 3.1 语义

| 条件 | 行为 |
|------|------|
| `APP_ENV=production` + 软件 KEK + 开关 `false`/缺失（默认） | **拒绝启动**（配置校验阶段非零退出），错误文案固定：`Production requires KMS/HSM, or explicitly set ALLOW_SOFTWARE_KEK_IN_PROD=true` |
| `APP_ENV=production` + 软件 KEK + 开关 `true` | 允许启动，降级使用 `ENCRYPTION_KEY_CURRENT` 软件密钥；触发 §4 告警与姿态投影 |
| `APP_ENV=production` + `KMS_PROVIDER=vault` | 开关无效：托管 KEK 不受此开关影响，仍按 ADR-009 取钥失败 fail-fast |
| 非 production | 开关无效：软件 KEK 本就允许，仍受 S-03 缺失密钥 fail-close 约束 |

默认值 `false`。开关是**生产专用**的显式 opt-in，非 production 环境读取它不产生任何效果。

### 3.2 裁决模式（复用签名密钥逃生开关）

裁决复用 `ALLOW_EPHEMERAL_SIGNING_KEYS` 的既有模式（`internal/bootstrap/wire_jwks_keys.go` 消费 `platformjwks.ResolveEphemeralSigningPolicy`）：

- 纯函数决策助手，输入 `(isProduction, providerName, allowLiteral)`，输出 `{Allowed, Escaped}` 姿态；`Escaped=true` 当且仅当 production 且显式 opt-in 放行软件 KEK。
- 布尔字面量解析遵循 ADR-021 与 `config.parseBoolLiteral` 同族纪律；**非法字面量 fail-close**（拒绝启动），不得静默当作 `false` 放行或当作 `true` 降级。
- 裁决发生在 `InitKMSProvider` 之后、监听器创建之前；拒绝启动以非零退出码中止，不回退托管密钥、不静默明文。
- 决策助手不读取密钥材料，只读取 provider 类型与开关字面量，便于隔离进程单测。

## 4. 启动告警与就绪面投影

开关启用（`Escaped=true`）时，安全姿态必须对运维可见，不得只存在于环境变量里：

1. **启动日志横幅**：以 `ERROR` 或 `WARN` 级别打印醒目告警，固定文案：

   ```text
   [SECURITY WARNING] Running in PRODUCTION mode with SOFTWARE KEK! This violates 等保三级 compliance.
   ```

   日志只输出姿态与 provider 类型名（`KeyProvider.Describe()`），**绝不**输出密钥材料、`ENCRYPTION_KEY_*` 值或 Vault 响应体（日志脱敏见 security-model.md §2.9）。

2. **就绪面投影**：`/readyz`（实例级运维端点，受 `MetricsTokenMiddleware` 保护，挂载见 `internal/bootstrap/chi.go`）在软件 KEK 姿态下于成功与 degraded 响应体均投影 `softwareKekInProduction` 安全姿态字段，供 Kubernetes 就绪探针与运维告警消费；默认姿态保持既有响应体不变。

3. **诊断面投影**：`/api/v1/system/info`（`internal/transport/http/api/v1/system/`）暴露只读布尔姿态（如 `softwareKekInProduction`）与 provider 类型名，不含任何密钥或密文。

4. **启动审计**：开关启用属安全姿态变更，组合根启动审计须记录该姿态（审计链口径见 [audit.md](audit.md) 与 ADR-036）。该记录复用 `worker.system_scope` 同族的 best-effort 启动审计机制：写失败只留日志、不阻断启动（与 ADR-036 统一口径一致，不因逃生开关单独改为 fail-close）。因此 WARN 横幅与就绪面/诊断面投影是姿态的持续可观测兜底；运维须对审计写失败日志配置告警，并在逃逸启动时人工核对审计链是否落库。

投影字段须与开关裁决保持一致并附回归（§7）；字段命名遵循 `contracts/registries/naming.yaml` 裁决（JSON camelCase）。

## 5. 开启后的基础防线（不随开关降级）

逃生开关只改变 KEK 来源，下列防线在 production 仍按各自事实源强制执行，开关不得作为放宽它们的理由：

| 防线 | 事实源 |
|------|--------|
| Cookie `Secure`/`HttpOnly`/`SameSite` | `internal/platform/config/env_security.go`（`CookieSecure`）、`internal/transport/http/api/v1/auth/cookie.go`；取值见 `contracts/registries/env.yaml` `COOKIE_SECURE` |
| CORS 白名单 | `internal/bootstrap/chi.go`（`httpmw.CORS`）、`contracts/registries/env.yaml` CORS 段 |
| 全局 CSRF 防护 | `internal/bootstrap/chi.go`（`CSRFTokenMiddlewareWithExemption`）；豁免名单唯一事实源见 security-model.md |
| 日志脱敏 | `internal/platform/logging/sanitizer.go`（security-model.md §2.9） |
| RLS 行级隔离 | [ADR-016](../../adr/ADR-016-rls-tenant-isolation.md)、`scripts/check-rls.sh` |

**Cookie 语义的准确口径**：`Secure` 默认跟随 production（`COOKIE_SECURE` 未设置时 `IsProduction()` 为真即启用），但可被显式 `COOKIE_SECURE=false` 覆盖；`SameSite` 跟随 `Secure`（`Secure=true` → `Strict`，否则 `Lax`，见 `cookie.go` `defaultCookieAttrs`）。生产部署基线要求保持 `Secure=true` 从而 `SameSite=Strict`；逃生开关**不**改变这一跟随关系，也不强制覆盖显式 `COOKIE_SECURE` 取值。

## 6. 向 KMS/Vault 平滑迁移（三阶段）

业务代码零改动：`KeyProvider` 端口抽象 + 信封代次（ADR-015）使迁移只涉及配置与一次（可选的）密钥重加密。

### Phase 1 — 软件 KEK 运行

`APP_ENV=production` + `ALLOW_SOFTWARE_KEK_IN_PROD=true`，业务数据以 `ENCRYPTION_KEY_CURRENT` 软件密钥正常加密；§4 告警与姿态投影持续可见。

### Phase 2 — 接入托管来源

1. 部署 Vault（或云 KMS），配置 `KMS_PROVIDER=vault` 与 `VAULT_ADDR`/`VAULT_TOKEN`/`VAULT_KEYS_PATH`（必填项以 `contracts/registries/env.yaml` 为准）。
2. 密钥材料二选一：
   - **同密钥导入**：把原软件 KEK 原值导入 Vault KV v2。密钥材料不变 → 既有密文无需重加密，Phase 3 跳过。
   - **更换密钥**：Vault 持有新 KEK，原软件 KEK 配置为 `ENCRYPTION_KEY_PREVIOUS`（或 legacy）仅作解密回退，进入 Phase 3。
3. 关闭逃生开关 `ALLOW_SOFTWARE_KEK_IN_PROD=false`；取钥失败按 ADR-009 fail-fast。

### Phase 3 — 密钥重加密（仅更换密钥材料时）

按 [runbook.md](../../operations/runbook.md) §9 的加密列回填与密钥轮换口径执行，本文不复写命令清单：

- 预检 → 执行 → 校验三段：`go run ./cmd/migrate reencrypt`（`-dry-run` 只读分类、`-verify` 必须 exit 0）；轮换覆盖列以 `internal/platform/crypto/reencrypt_job.go` 的 `DefaultEncryptedColumns` 为唯一事实源，一致性由 `scripts/check-encrypted-columns.py` 校验。
- 断点续跑：默认 checkpoint `./reencrypt.checkpoint`，失败行进入主键队列，修复后重跑重试该行。
- **在线重加密须原密文 CAS**：UPDATE 以原密文为条件，防止覆盖并发业务写入（无 CAS 的覆盖属严重缺陷）。
- 后台 worker 形态（`cmd/reencrypt-worker`）须在 system RLS 上下文运行（启动校验 `guliangiam.is_super_admin()`，非 super_admin 拒绝启动）。
- 重加密完成且 `-verify` exit 0 后，从环境变量彻底删除软件 KEK；解密回退密钥按 ADR-015 退役窗口处置。

全程不需要停服，也不需要重构业务代码。

## 7. 验收口径

开关与投影同批交付时，须附下列证据（隔离进程/隔离库实测，不以 fake 断言代替运行期证据）：

1. **默认拒绝**：production + 软件 KEK + 开关缺失/`false` → 非零退出，stderr 含 §3.1 固定文案；覆盖 `KMS_PROVIDER` 空值与全部 env 族别名（含 `none`）。
2. **显式放行**：开关 `true` → 启动成功 + §4 告警横幅 + 就绪面/诊断面姿态投影可读取。
3. **非法字面量 fail-close**：开关取非法布尔值 → 拒绝启动，不静默放行。
4. **托管不受影响**：`KMS_PROVIDER=vault` 时开关任意取值不改变取钥路径；取钥失败仍 fail-fast。
5. **非 production 无约束**：开发/测试环境开关任意取值不阻断启动，S-03 仍生效。
6. **注册表同批**：`contracts/registries/env.yaml` 登记 + `python3 scripts/gen_env_vars.py` 生成 `.env.example` + `scripts/check-registry-sync.py --strict` 零缺口。
7. **迁移演练**：同密钥导入后密文可读且无需重加密；更换密钥后 `reencrypt -verify` exit 0，并发写入不被覆盖（CAS 回归）。