---
doc_id: GL-IAM-ADR-029
title: Identity Actions 登录管线沙箱
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/actions/dispatcher.go, internal/app/actions/wasm_executor.go, internal/app/actions/proxy.go, internal/transport/http/api/v1/actions/routes.go, contracts/schema/80_governance.yaml]
classification: internal
---

# ADR-029：Identity Actions 登录管线沙箱

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留 WASM 优先与五触发点未全量验收边界 | 待评审 |

**决策状态：Current**——Action CRUD/版本、同步调度、wazero 执行器、资源限制和出站代理存在；**Target**——五类真实认证流程、逃逸/耗尽测试、灰度回滚和 SLO 影响证据。

## 背景
租户需要在登录、令牌签发、注册、consent 和 MFA 前后执行风控、属性增强或外部审批联动。同步代码位于认证关键路径，若允许原生插件、任意网络或无限制 CPU/内存，将直接危及所有租户和宿主进程。

## 决策
- 支持 pre-login、pre-token、post-registration、consent、MFA 五类触发点；返回 continue/deny/modify，具体接入点和失败策略以代码与协议契约为准。
- 安全相关触发点默认 fail-close；post-registration 等非安全点若允许 fail-open，必须显式配置、审计失败并告警。
- 首选 WASM 沙箱，限制 CPU/指令、内存、执行时长和宿主能力；禁止原生动态库、任意文件系统和进程访问。
- 所有外部 HTTP 调用经 `platform/ssrf` 与 Action 出站代理，默认拒绝目标，校验 scheme、IP、重定向、DNS rebinding、超时和大小。
- 代码/配置版本、灰度比例、超时与失败策略持久化；执行记录只保存输入摘要、输出指令、耗时和错误，不记录令牌、密码或秘密。
- Actions 只做流程定制，不替代 Casbin/ReBAC、租户隔离或 AAL2 scope 执行点。

## 理由与替代方案
WASM 在多租户密度、内存安全和资源限额之间取得平衡；原生插件与宿主同地址空间，逃逸即全局事故。独立短进程/容器隔离更强但冷启动和密度成本高；同步外部 webhook 会把认证可用性交给第三方。受限 JS 仅可作为后续独立评审的备选。

## 后果
Action 超时会直接挤压认证延迟，灰度和回滚必须可操作。WASM 运行时漏洞、宿主函数暴露和出站代理绕过需要持续安全测试。Action 修改认证属性必须经过 schema 和权限校验，不能把任意输出当作可信身份声明。

## 验证证据
- 代码事实：`internal/app/actions`、WASM 执行器、代理与 actions 路由；`identity_actions`/`action_versions`/`execution_logs` 以 Schema 为准。
- 复验：`go test ./internal/app/actions ./internal/transport/http/api/v1/actions ./internal/infra/postgres/actions ./internal/infra/mysql/actions -count=1`。
- 出口场景：五触发点真实命中、超时/内存/死循环、越界网络、重放、灰度与回滚、敏感字段不落日志。
- 本轮未执行沙箱逃逸或认证全链路测试，不能宣称多租户不可逃逸或 SLO 无影响。

## 复审条件
启用受限 JS、独立进程/容器、新增宿主能力或允许新的触发点时复审。放宽出站白名单、默认 fail-open 或提高资源配额须安全评审并同步威胁模型。
