---
doc_id: GL-IAM-ADR-015
title: 密钥版本与轮换状态机
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [contracts/schema/00_platform.yaml, internal/platform/crypto/envelope.go, internal/platform/crypto/aad.go, internal/platform/crypto/reencrypt_job.go, internal/infra/postgres/shared/encrypted_field.go, cmd/reencrypt-worker/main.go]
classification: internal
---

# ADR-015：密钥版本、AAD 信封与轮换状态机

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留 v0/v1/v2 兼容事实并收窄调度与主权密钥状态 | 待评审 |

**决策状态：Current**——版本化信封、v2 AAD、列 mapper、重加密命令和状态枚举存在；**Target**——自动轮换调度、完整密钥登记写入与演练；**Open**——BYOK/HYOK 见 `OPEN-API-39`。

## 背景
直接轮换环境密钥会使旧密文无法解密；无 AAD 的信封即使认证密文未被篡改，也无法阻止攻击者把密文列搬到另一行。高增长表停机重加密不可接受，因此需要可识别版本、双读、后台批处理和断点。

## 决策
- 每个逻辑密钥以 `key_id`、`key_version`、用途和状态标识；状态闭集以 Schema/状态机注册表为准，解密按信封版本选钥，不逐个盲试。
- v0 为历史无版本直连；v1 为 `v{KEK}[-{alg}]:...` 无 AAD 信封；v2 以 `v{KEK}-{alg}-aad:` 判别，AAD 固定绑定 `v2|{table}|{column}|{primary_key_value}`。
- AAD 不含租户、`updated_at` 或行外字段；主键变更必须重加密。AES-GCM 与 SM4-GCM 共用 v2 结构，算法由头部选择。
- 新写入使用当前算法/版本；读路径保留受控旧格式兼容，重加密 worker 分批、限速、记录 checkpoint，不随主服务隐式启动。
- `encryption_keys` 的状态机不等于已接入生产 KEK 调度；表和只读仓储不能证明在线轮换、BYOK/HYOK 已完成。

## 理由与替代方案
自描述信封支持灰度轮换和旧密文双读，AAD 将密文与行列身份绑定。停机全量重加密缺少窗口和回滚点；无版本信封在泄露或轮换时无法确定影响范围；把租户或可变更新时间放入 AAD 会造成合法迁移/更新后不可解。

## 后果
所有加密列 mapper 必须提供准确表、列和主键上下文；跨表复用或复制行需重新加密。v1 在完成迁移前仍无 AAD 保护，旧密钥必须保留到确认零引用。重加密会增加数据库 I/O，并需要审计、指标和失败暂停。

## 验证证据
- 代码事实：`envelope.go`、`aad.go`、`field_encryption.go`、`reencrypt_job.go`、`encrypted_field.go`、`cmd/reencrypt-worker/main.go`。
- 复验：`go test ./internal/platform/crypto ./internal/infra/postgres/shared -run 'Envelope|AAD|Reencrypt|Rotate|Legacy|Key' -count=1`。
- 回归必须覆盖 v0/v1/v2 解析顺序、错误 AAD、跨行搬移、算法切换、checkpoint 和旧钥缺失；禁止用真实生产密文做测试。
- 隔离库演练命令以 `go run ./cmd/migrate reencrypt --help` 与 `go run ./cmd/reencrypt-worker --help` 的当前参数为准；本轮未执行真实重加密。

## 复审条件
更改 AAD 构成、引入 v3、自动销毁旧密钥、启用租户自持密钥或改变主键策略时复审。完成轮换调度和 BYOK/HYOK 必须分别提供真实故障/兼容证据，不能只修改状态字段。
