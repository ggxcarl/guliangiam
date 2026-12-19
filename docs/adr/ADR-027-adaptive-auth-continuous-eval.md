---
doc_id: GL-IAM-ADR-027
title: 自适应认证与持续访问评估
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/auth/step_up.go, internal/app/risk, internal/outbound/ssf/handler.go, internal/app/auth/password_change.go, contracts/registries/open-items.yaml, docs/architecture/security-architecture.md]
classification: internal
---

# ADR-027：自适应认证与持续访问评估

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确风险引擎与 SSF 存在，但敏感操作未消费 AAL2/scope | 待评审 |

**决策状态：Current**——规则化风险决策、存储/API、step-up challenge 和 CAEP/SSF 下推代码存在；**Target**——持续重估、上游 RISC、阈值定标和全触发点联动；**Open**——`OPEN-API-108` 禁止宣称敏感操作已强制 step-up。

## 背景
仅在登录时评估密码、IP 和设备，无法覆盖会话存续期间的权限变化、设备异常和高风险操作。纯 ML 评分缺少标注数据和可解释性，外部风控 SaaS 又可能引入数据出境和第二风险真值源。

## 决策
- 首期使用版本化、确定性的规则与阈值，风险决策保存 score、level、命中信号摘要、action 和 rule version；不交付训练/推理平台。
- 风险作为认证和授权的环境输入，不替代 Casbin/ReBAC/租户隔离；信号缺失或内部读取故障按既定保守策略处理，不得静默变成低风险。
- 登录、敏感操作和高危管理 API 是预期决策点；step-up 成功可提升 session assurance 并绑定 operation scope，但只有业务执行点实际校验后才形成保护。
- 持续评估由权限变更、设备/风险事件和周期任务触发，可要求 MFA、降级或吊销会话/令牌；CAEP/SSF 事件经 Outbox 投递并消费上游事件。
- 锁定、验证码、限流和 IP 规则继续叠加，不因风险评分低而关闭。

## 理由与替代方案
规则引擎可解释、可审计、可回滚，适合冷启动；持续重估缩短被盗会话的有效窗口。纯 ML 起步难以说明拒绝原因；只做登录一次性评估无法应对后续风险；第三方 SaaS 带来驻留与供应商依赖。先保留可插拔评分接口，不引入未经验证的模型。

## 后果
误报会增加 MFA 与登录摩擦，阈值需按真实数据和组织策略校准。风险信号可能含个人信息，必须最小化和脱敏。若只签发 AAL2 而执行点不检查，step-up 仅是前端体验；这正是当前开放缺口。

## 验证证据
- 代码事实：`internal/app/auth/step_up.go`、风险域/应用、SSF receiver 与 Outbox handler。
- 复验：`go test ./internal/app/auth ./internal/app/risk ./internal/outbound/ssf ./internal/transport/http/api/v1/auth -run 'Risk|StepUp|SSF|CAEP|AAL|Scope' -count=1`。
- `OPEN-API-108` 保持 open：改密、MFA 删除/替换、WebAuthn 恢复等执行点缺少统一 AAL2/最近认证/精确 scope 守卫，安全默认值收紧尚待批准。
- 出口用例必须覆盖缺失、过期、他人会话、错误 scope、重放和成功后的真实写入，而不仅是 Finish 返回 AAL2。

## 复审条件
启用 ML 评分、外部风控数据、上游 RISC、自动封禁或把 AAL2/scope 强制扩展到敏感操作时复审。改变阈值默认值和错误契约须产品/安全共同批准。
