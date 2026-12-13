---
doc_id: GL-IAM-ADR-033
title: Face ID Provider SPI 位置与形式
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/app/auth/faceid.go, internal/bootstrap/wire_auth_security.go, internal/transport/http/api/v1/faceidproviders/routes.go, contracts/registries/provider-kinds.yaml, internal/platform/ssrf]
classification: internal
---

# ADR-033：Face ID Provider SPI 位置与形式

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 保留 App 层函数注入及未注入 fail-closed 边界 | 待评审 |

**决策状态：Current**——App 层函数类型、setter 和默认 Unimplemented 存在；**Target**——真实厂商适配器、完整活体/比对 E2E 与凭据安全验证。

## 背景
Face ID 涉及活体检测、人脸比对、供应商密钥、个人敏感信息和外部网络。不同厂商协议差异大，且未配置适配器时若返回成功，会形成严重的认证绕过。SPI 位置必须避免 App 反向依赖具体厂商 SDK。

## 决策
- 在 `internal/app/auth/faceid.go` 定义活体和比对函数的明确类型及 `SetFaceIdAdapters` 注入入口；默认实现返回 Unimplemented，绝不返回通过。
- 组合根负责按配置注入 Infra/外部适配器；App 用例只传递租户、Provider 配置和必要图像/设备信息，不导入厂商 SDK。
- Provider 的创建、编辑、轮换、连接测试由专用 `/face-id-providers` 控制台负责；统一 `/providers` 对这些托管 kind 按 ADR-037 封口。
- 出站请求经 SSRF、超时和大小限制；密钥加密/脱敏，图像、模板、分数和会话 ID 不写日志或审计明文。
- 人脸认证仍受 MFA/策略、用户状态、组织和会话绑定约束，不能仅凭供应商匹配结果登录。

## 理由与替代方案
函数变量加 setter 适合当前少量回调，避免为两个方法提前建立复杂插件系统。把接口放 Infra 会造成 App 依赖具体实现；直接在 Handler 调厂商会绕过用例和审计；原生动态插件则增加供应链和隔离风险。未来 Provider 增多时可演化为带能力声明的完整端口。

## 后果
全局函数变量在测试中需隔离和恢复，生产只能在启动装配时写入，避免运行期数据竞争。函数签名包含较多 Provider 字段，后续应收敛为命令对象并明确错误分类。真实厂商的误识/拒识率、反注入和数据保留无法由仓库单测证明。

## 验证证据
- 代码事实：`internal/app/auth/faceid.go`、bootstrap 注入、专用 Provider 路由与 `provider-kinds.yaml`。
- 复验：`go test ./internal/app/auth ./internal/transport/http/api/v1/faceidproviders ./internal/app/providers -run 'Face|Provider|Unimplemented' -count=1`。
- 安全回归：未注入必须失败、错误供应商/网络失败不得放行、密钥回显脱敏、跨租户配置拒绝、出站私网阻断。
- 外部验收需真实或厂商沙箱验证活体、比对、过期图片/重放和审计；本轮未执行。

## 复审条件
引入多厂商统一接口、运行期热更新、插件化执行或将人脸作为独立认证因子时复审。替换为 struct 端口需处理测试注入和并发安全，不能改变默认拒绝语义。
