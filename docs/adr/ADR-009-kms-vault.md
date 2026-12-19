---
doc_id: GL-IAM-ADR-009
title: KMS/Vault 根密钥托管
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/crypto/field_encryption.go, internal/platform/crypto/suite.go, internal/domain/crypto/key_sovereignty.go, internal/infra/postgres/crypto/repository.go, contracts/registries/env.yaml, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-009：KMS/Vault 根密钥托管

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 区分启动密钥 Provider、外部 KMS 验收和 BYOK/HYOK | 待评审 |

**决策状态：Current**——启动期密钥配置、能力档位和生产软件 KEK 策略存在；**Target**——真实 Vault/云 KMS、轮换与故障演练；**Open**——`OPEN-API-39` 的 BYOK/HYOK 未接入运行链。

## 背景
字段信封、JWT、Webhook 和租户凭据依赖长期根密钥。将生产密钥写入镜像、Git、ConfigMap 或日志会扩大泄露面；只靠环境变量又难以表达版本、吊销、轮换和租户主权。

## 决策
- 生产根密钥应由 KMS、Vault KV v2 或等价 Secret Manager 托管，应用以受控身份读取或完成信封解包。
- 启动时校验 Provider、密钥长度、算法档位与生产软件 KEK 逃生策略；未知 Provider、取钥失败或能力不匹配 fail-fast。
- 密文信封携带 KEK 版本和算法标识，具体格式、AAD 与重加密遵守 ADR-015；根密钥不得出现在 API、日志、审计或前端。
- `encryption_keys` 的 BYOK/HYOK 目标需要写入方、管理面、租户/区域绑定和解密兼容；现有只读仓储不代表能力可用。

## 理由与替代方案
成熟 KMS 提供身份审计、版本和吊销，比应用自管主密码更可靠。长期环境变量只允许过渡；把主密码再加密到应用内只是下移问题；普遍客户端 E2EE 与服务端检索和策略判断冲突。租户自持密钥可作为后续主权模式，但不能绕过启动与兼容设计。

## 后果
KMS/Vault 成为启动和解密依赖，需要超时、缓存、故障预案与双人恢复。密钥轮换期间必须保留旧版本解密能力，吊销可能导致数据不可读。外部 Secret Manager 的真实权限、审计和轮换不能由 httptest 或单测证明。

## 验证证据
- 代码事实：`internal/bootstrap/run.go` 的 KMS/KEK 启动检查；`internal/platform/crypto/field_encryption.go`、`suite.go`；`internal/domain/crypto/key_sovereignty.go`。
- 复验：`go test ./internal/platform/crypto ./internal/bootstrap -run 'KMS|Key|Crypto|Startup|Production' -count=1`。
- 配置事实：以 `contracts/registries/env.yaml` 和 `python3 scripts/gen_env_vars.py --check` 为准，不复制变量清单。
- `OPEN-API-39` 保持 open：`encryption_keys` 无生产写入方/管理面，运行期字段加密仍由部署密钥配置承载。

## 复审条件
接入云 KMS、改变密钥信任边界、启用 BYOK/HYOK、生产轮换或灾难恢复目标变化时复审。关闭 OPEN-API-39 必须满足其 KMS 适配器、写入/吊销和双读兼容全部条件。
