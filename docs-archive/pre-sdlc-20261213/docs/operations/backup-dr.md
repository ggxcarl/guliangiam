# 备份、恢复与灾备

> 目标态规范「备份、恢复与灾备」；写作约束见 [docs/README.md](../README.md)。

---

## 1. 备份体系总览

| 组件 | 机制 | 频率 | RPO 贡献 |
|------|------|------|---------|
| PostgreSQL 数据 | pg_basebackup 物理基备 + WAL 连续归档（PITR） | 基备每周 / WAL 连续 | 分钟级 |
| PostgreSQL 数据（逻辑补充） | `pg_dump -Fc` | 每日 | = 导出间隔 |
| 应用配置 / 结构与迁移 | Git 仓库（声明式 Schema + 版本化迁移） | 每次变更 | 0 |
| Secret/密钥 | KMS/Secret Manager 托管（不在备份文件中） | — | 0（按引用恢复） |

**概念澄清**：`pg_dump` 产出的是逻辑备份，不含 WAL 段、没有可连续回放的时间轴，只能整库恢复到导出那一刻。`recovery.signal` 只对物理基备 + WAL 归档的组合生效。「`pg_dump` 基备 + `recovery.signal` = PITR」是错误指引，不得照做。

---

## 2. 物理基备：pg_basebackup

> 建议流程：pg_basebackup 物理全量备份（每周一次，systemd timer / cron 触发）；运维脚本化与演练记录的出口条件见《开发规范》I.2。

关键参数（不复写完整代码）：

| 参数 | 值 | 说明 |
|------|-----|------|
| 备份账号 | 需 REPLICATION 权限 | 非超级用户 |
| 基备格式 | `-Fp`（纯文件）+ `-X stream`（同步流式拉 WAL） | 物理恢复必需 |
| 加密 | AES-256-GCM（AEAD）+ PBKDF2-HMAC-SHA256（600000 迭代，每备份随机 salt、每分块随机 96-bit nonce） | 密文是唯一长期留存形态；分块认证并绑定记录顺序与结束标记 |
| 异地存储 | S3 + SSE-KMS | 跨区复制见 §5 |
| 本地保留 | 4 代（≥28 天） | 覆盖 L3 RPO 目标（`contracts/registries/dr.yaml`）与月度演练窗口 |

脚本约束：`set -euo pipefail`，任一步骤失败即退出，禁止产出残缺“成功备份”。备份口令来自 Secret/KMS，禁止回显到日志或命令行。

安全边界：

- 脚本同时设置 `PGSSLMODE=require` 并传入显式 `--dbname='sslmode=require'`，避免 `PGSERVICE` 或其他 libpq 配置降低传输加密要求。
- plain 基备中的表空间以符号链接表示。当前脚本在打包前拒绝任何符号链接；含表空间的库必须先行补齐并演练重映射流程，不得把链接原样归档或恢复。
- 备份与恢复均在同父目录的临时阶段目录中完成，最终以平台原子 `NOREPLACE`（Linux）或 `EXCL`（macOS）目录重命名发布；目标已存在时整体失败，不覆盖、不嵌套，也不发布半成品。其他平台 fail-closed。
- 恢复在解包前流式校验 gzip/tar：只允许普通目录和普通文件，拒绝绝对路径、`..` 穿越、符号链接、硬链接、FIFO 与设备节点；解包后再次拒绝符号链接并校验 `backup_label`。

运维入口（`BACKUP_PASSPHRASE` 由 Secret/KMS 注入环境，不写入命令参数；`BACKUP_CRYPTO_BIN` 可指向预先构建的 `backup_crypto`，未设置时脚本用仓库 Go 工具链构建）：

```bash
scripts/operations/backup.sh /secure/backups/guliangiam_YYYYMMDD_HHMMSS
scripts/operations/restore.sh /secure/backups/guliangiam_YYYYMMDD_HHMMSS /restore/pgdata
```

新备份产出 `base.tar.gz.gcm` 与 `SHA256SUMS`。密文格式与仅支持 CBC 的旧恢复器不兼容，升级时备份端与恢复端必须同步部署；历史 `base.tar.gz.enc`（AES-256-CBC + PBKDF2）只允许显式 legacy 读取：

```bash
scripts/operations/restore.sh --legacy /trusted/legacy-backup /restore/pgdata
```

legacy 路径会告警且不自动回退；CBC 无可验证的完整性保护，只能用于来源可信且经可信通道取得的旧备份，不得作为新备份格式。恢复后应重新生成 AEAD 备份。

---

## 3. WAL 连续归档

> 源章节：《[GuliangIAM-开发规范](../GuliangIAM-开发规范.md)》§13.6（备份与恢复）。

主库 `postgresql.conf` 关键参数：

```ini
wal_level = replica
archive_mode = on
archive_timeout = 60        # 无写入也强制切换，约束 RPO 上界
archive_command = 'aws s3 cp %p s3://your-wal-bucket/guliangiam/wal/%f'
```

归档健康巡检：

```bash
psql "$DSN" -c "SELECT archived_count, failed_count, last_archived_time, last_failed_time FROM pg_stat_archiver;"
# failed_count 持续增长 = 归档断裂：pg_wal 目录将持续膨胀
```

**红线**：禁止 `test ! -f` 形态的 archive_command（目标已存在时返回 1 会被当成失败）。归档断裂时**严禁直接删 pg_wal 段**，必须先修复归档出口。WAL 归档必须从每个仍声明可恢复的基备元数据所要求的起始 WAL/redo 位置起连续覆盖，直到预期恢复目标；最老的可恢复基备决定最老必需归档段，不得先于对应基备删除 WAL。

---

## 4. PITR 恢复（物理基备 + WAL 归档）

> 建议流程：基于基础备份 + WAL 归档做 PITR 恢复到目标时间点（在备用主机执行）；脚本化与恢复演练的出口条件见《开发规范》I.2。

关键步骤摘要：

1. 校验 `SHA256SUMS`，用正确口令解密并验证 AEAD；对解出的 tar.gz 先校验成员路径与类型，再还原物理基备（保留 `backup_label`）。读取 `backup_label` 的起始 WAL/redo 元数据，确认归档从该位置连续覆盖到预期恢复目标；认证、归档校验或完整性校验失败时不得进入恢复流程
2. 写恢复参数：`restore_command` 从 WAL 归档拉段、`recovery_target_time` 设目标点、`recovery_target_action = promote`
3. 放置 `recovery.signal`
4. 启动并跟踪日志直到 archive recovery complete 且 promoted

恢复后校验：

```bash
# 已退出恢复模式
psql -c "SELECT pg_is_in_recovery();"   # 必须为 f

# 关键表抽查（与故障前基线对比）
psql -c "SELECT count(*) FROM guliangiam.users;"

# 应用切回
kubectl -n guliangiam rollout restart deployment/guliangiam
```

**WAL 覆盖与恢复点约束**：最老仍可恢复的物理基备要求从其 `backup_label` 所示起始 WAL/redo 位置起连续保留 WAL，并覆盖预期恢复目标。基备完成时刻不是恢复起点，也不能单独等同于最早可恢复业务时间；实际可恢复范围由基备元数据、WAL 归档连续性与恢复目标共同决定。

**脚本边界**：`scripts/operations/backup.sh` 的 `--wal-method=stream` 覆盖基备执行期间的流式 WAL，不替代后续 `archive_command` 连续归档；`scripts/operations/restore.sh` 校验 `backup_label` 存在并还原基备，但不解析起始 WAL、不拉取归档，也不自动完成 PITR。恢复前必须由运维流程提供上述 WAL 与恢复参数。

---

## 5. pg_dump 逻辑补充

> 建议流程：pg_dump 逻辑备份（每日）；脚本化与定期恢复校验的出口条件见《开发规范》I.2。

逻辑备份用途：发布前快照、表级抽取、跨版本迁移演练、与物理恢复结果快速核对。**不可 PITR**。

逻辑恢复（整库重建）：

```bash
pg_restore -h "$PGHOST" -U "$PGUSER" -d guliangiam --clean --if-exists guliangiam_YYYYMMDD_HHMMSS.dump
```

### 5.1 FORCE RLS 下的备份通道

本库对业务表启用 `FORCE ROW LEVEL SECURITY`（策略见 ADR-016）。FORCE 的语义是「表 owner 也受策略约束」，因此**应用账号不能用于 `pg_dump`**：

- 应用账号即使持有表 owner 身份，在没有 `app.current_role='super_admin'` 会话上下文时，`pg_dump` 只能导出当前租户策略放行的行；缺少 schema/表权限时会直接报 `permission denied for schema guliangiam`（SQLSTATE 42501）。
- 结论：每日逻辑备份、发布前快照与回滚快照一律走高权通道；应用账号不是备份账号。

| 通道 | 用途 | 约束 |
|------|------|------|
| superuser socket / 专用 `BYPASSRLS` 备份角色 | 每日逻辑备份、发布前/回滚快照 | 凭据来自 KMS/Secret；禁止写入仓库、日志或命令行；`sslmode=require` 及以上 |
| `pg_basebackup`（REPLICATION 权限） | 物理基备 | 由复制协议直读数据文件，不经过 RLS，与逻辑备份互补 |

禁止为了完成备份而临时提升应用账号权限或关闭 RLS：这会把生产库暴露在租户策略之外。恢复校验（表数、策略数、关键表计数）同样走高权通道。

---

## 6. 备份加密、异地副本与保留

| 维度 | 要求 |
|------|------|
| 传输加密 | DSN `sslmode=require` 及以上；脚本以环境值和显式 conninfo 双重强制 `pg_basebackup` TLS |
| 静态加密 | 双层：客户端 AES-256-GCM（AEAD，口令来自 KMS 下发的数据密钥）+ 对象存储 SSE-KMS |
| 异地副本 | 桶开启跨区域复制（CRR）或双区域双写；异地桶与主区域凭据隔离 |
| 防误删 | 桶开启版本化；删除保护（对象锁/合规保留）按合规配置 |
| 保留代次 | 物理基备 4 代（周备，≥28 天）；WAL 归档连续保留，至少覆盖最老可恢复基备所需的起始 WAL 至预期恢复目标，不得按独立短周期先删；`pg_dump` 30 天；年度归档密文 1 份 |
| 恶意篡改检测 | AEAD 验证密文、格式头、分块顺序与结束标记；错误口令、损坏、截断、重排或追加均拒绝；恢复归档解包前拒绝危险路径、链接和特殊文件，且不发布半成品恢复目录 |
| 传输/意外损坏检测 | 每次上传后核对 `SHA256SUMS`；月度演练时至少抽 1 代基备做解密 + AEAD 验证 + 校验和核对 |

**完整性威胁模型**：AEAD 在备份密钥保密的前提下提供机密性与防恶意篡改；`SHA256SUMS` 是无密钥校验和，只用于传输错误或意外损坏检测，不能替代签名、可信通道或 AEAD，攻击者可同时改写密文与校验和。AEAD 不证明备份来源身份，也不阻止删除或用较旧的合法备份回滚；来源鉴别、版本防回滚依赖可信备份清单/签名、对象锁与隔离的运维授权。密钥泄露会使上述密码学保护失效。legacy CBC 备份不属于该保护范围。

---

## 7. RTO/RPO 三档与恢复演练

> RTO/RPO 数值与演练频率的唯一事实源：[`contracts/registries/dr.yaml`](../../contracts/registries/dr.yaml) 的 `tiers[].rto` / `tiers[].rpo` / `tiers[].drill_frequency`（本文不复制数值）。

| 档 | 场景 | 依赖机制 |
|----|------|---------|
| L1 | Pod / 单实例应用故障 | K8s 自愈（探针）+ 滚动重建 |
| L2 | 数据库主库故障 | Patroni 自动 failover + 同步副本 |
| L3 | 数据库损坏 | PITR（物理基备 + WAL 连续归档）或逻辑恢复兜底 |

演练硬性要求：记录检测时间、恢复时间、实测 RTO/RPO 与目标值差距、数据一致性核验、告警证据与整改负责人。实测未达标即登记差距项并追踪。

---

## 8. 应用层恢复速查

| 场景 | 恢复动作 |
|------|---------|
| Pod crash | Kubernetes auto-restarts (livenessProbe) |
| Deployment rollback | `kubectl rollout undo deployment/guliangiam` |
| Config misconfiguration | Revert ConfigMap/Secret, rolling restart |
| Database failover | Patroni 自动切换经读写 VIP 漂移；无 VIP 时更新 Secret 中 `POSTGRES_DSN` 后滚动重启 |
| Full cluster failure | Restore from backup on new cluster（PITR / 逻辑恢复），update DNS |

---

## 9. 备份验证清单

- [ ] Backup completes without errors（检查 cron/systemd 日志）
- [ ] Backup file size > 0 字节
- [ ] Offsite copy uploaded successfully（SHA256SUMS 核对）
- [ ] 脚本回归通过：`bash scripts/operations/test_backup_restore.sh` 与 `go test ./scripts/operations`（覆盖恢复 roundtrip、错误口令、损坏/截断密文、重算校验和、篡改校验清单、显式 legacy、TLS、表空间链接、归档危险路径/特殊文件及原子发布竞态）
- [ ] 每月单实例恢复演练通过（L1 档）
- [ ] 每季度数据库备份恢复演练通过（L2 档）
- [ ] 每季度 PITR 抽演通过（L3 档）
- [ ] WAL archiving lag < 5 分钟（`pg_stat_archiver` 无 failed 增长）
- [ ] 最老保留基备的 `backup_label` 起始 WAL/redo 位置至预期恢复目标之间无归档缺口，WAL 删除未早于对应基备失效
- [ ] 备份加密口令/KMS 引用可独立恢复（备份系统自身不是单点）

## 10. 验证边界

`test_backup_restore.sh` 使用 `pg_basebackup` 测试替身验证脚本编排、加密恢复、TLS 参数、危险归档拒绝和发布竞态；`go test ./scripts/operations` 验证密码学与归档校验原语。二者都不等同于真实数据库恢复证据。

生产验收必须在隔离的 PostgreSQL 实例上至少完成一次真实 `pg_basebackup`、WAL 归档、PITR 到目标时间点、应用启动与关键数据一致性核验，并记录实测 RTO/RPO。真实 PITR、表空间重映射、KMS 注入、对象存储跨区复制和灾备切换未完成演练前，不得宣称相应能力已通过运行验收。
