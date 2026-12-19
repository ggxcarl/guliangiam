---
doc_id: GL-IAM-ADR-021
title: 环境标识、启动开关与密钥变量语义
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/platform/config/env_core.go, internal/bootstrap/startup_flags.go, internal/bootstrap/migrate.go, internal/bootstrap/integrity.go, contracts/registries/env.yaml, scripts/gen_env_vars.py, .trae/documents/sdlc-evidence/backend.md]
classification: internal
---

# ADR-021：环境标识、启动开关与密钥变量语义

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 增加显式迁移/播种优先级、完整性严格模式和变量登记 | 待评审 |

**决策状态：Current**——`APP_ENV` 统一环境语义、集中配置和启动开关已实现；容器 Compose 的显式默认值不等于服务进程默认开启迁移。

## 背景
历史上 `APP_ENV`、`IS_PRODUCTION` 与拼写错误的环境名分别控制严格校验和密钥保护，导致“校验通过但实际未启用保护”。迁移和种子若由不同层隐式开启，也可能在生产启动时重放结构或覆盖引导数据。

## 决策
- `APP_ENV` 是环境名事实源；`IS_PRODUCTION` 若保留只作一致性校验的派生/同义输入，冲突即 fail-fast。禁止自造近义环境变量。
- 核心配置经 `internal/platform/config` getter；可选第三方集成可由 bootstrap 的受控入口读取，环境变量名称、默认值、必填性和退役状态以 `contracts/registries/env.yaml` 为准。
- 服务进程默认不迁移、不播种；命令行 `-migrate`/`-seed` 优先于 `AUTO_MIGRATE`/`AUTO_SEED`，再优先于默认 false，`-seed` 隐含 `-migrate`。
- 裸启动仍校验 schema 非空、迁移账本连续、核心种子和管理员凭据；`BOOTSTRAP_INTEGRITY_STRICT` 默认严格，生产不得关闭。
- 密钥缺失不得通过明文写入或告警后继续绕过；生产迁移/播种检测到开发哨兵口令必须失败。

## 理由与替代方案
单一环境判据和集中校验避免安全开关漂移；显式迁移/播种把数据库变更从每次启动的隐式行为变为可审计操作。保留多套环境名或让各包裸读变量会再次产生不一致；让服务默认自动迁移则会扩大滚动发布和权限过大的风险。

## 后果
部署必须显式提供正确 DSN、Issuer、密钥和环境，升级时需区分命令行、环境变量和 Compose 配置。非生产可关闭完整性校验仅限明确排障，且会削弱启动保护。`.env` 的 DSN 优先级可能让隔离验证误连开发库，执行前必须核对数据库名。

## 验证证据
- 代码事实：`startup_flags.go`、`migrate.go`、`integrity.go`、`env_core.go`。
- 单元复验：`go test ./internal/bootstrap -run 'Startup|Flag|Integrity|Migrate|Production' -count=1`。
- 契约复验：`python3 scripts/gen_env_vars.py --check && python3 scripts/check-registry-sync.py --strict`。
- 四场景真实 PG 回归需按 AGENTS.md 提供隔离维护/APP/MIGRATION DSN 与角色后运行 `scripts/dev/verify_startup_scenarios.sh`；本轮未运行。

## 复审条件
新增环境判据、改变迁移/播种默认值、允许生产跳过完整性或调整 DSN 优先级时复审。此类变更会影响生产安全和数据库归属，须单独批准并补启动场景证据。
