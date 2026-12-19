# Identity Actions 设计（租户可编程扩展点）

> 设计锚点：[DESIGN:actions/README]
> 决策：[ADR-029](../../adr/ADR-029-identity-actions-sandbox.md)；运行时与注册中心见 [agent.md](../infrastructure/agent.md)。

## 1. 定位

Identity Actions 是挂在登录/注册/令牌等管线触发点上的**租户可编程扩展**。执行必须在 WASM 沙箱内完成，具备资源限额、声明式密钥注入与出站白名单；扩展失败按失败策略处置，阻断型 fail-close，非阻断型只告警。生产组合根必须显式装配执行器与出站代理；未配置白名单时出站默认拒绝，不得回退为不受限网络访问。

## 2. 数据模型

| 表 | 作用 | 隔离 |
|---|---|---|
| `identity_actions` | 动作定义（触发点、启用态、失败策略） | 租户表（RLS） |
| `action_versions` | 动作版本与制品引用 | 租户表（RLS） |
| `execution_logs` | 执行记录（结果、耗时、资源用量） | 租户表（RLS） |

列与约束以 `contracts/schema/80_governance.yaml` 为唯一事实源（复现：`grep -n 'identity_actions\|action_versions\|execution_logs' contracts/schema/80_governance.yaml`）。制品本身存对象存储，表内只存引用与校验和。

## 3. 流程

1. **注册**：动作声明触发点与失败策略；同步触发点闭集为 `pre_login` / `pre_token` / `post_registration` / `consent` / `mfa`。
2. **版本**：每次发布生成不可变版本与校验和；回滚即切换活跃版本。
3. **执行**：沙箱加载 → 注入绑定到该动作的密钥引用 → 执行 → 记录结果与资源用量。管理面单独 Run 不属于同步触发契约；未提供执行能力时必须返回 `unimplemented`，不得伪造成功结果。
4. **限额**：CPU、内存与时长超限即终止，按失败策略处置；沙箱逃逸与资源耗尽必须被阻断。
5. **出站**：只允许管理员显式配置的白名单目标，并统一采用 Outbox 的 SSRF 边界；默认代理必须 fail-closed，禁止沙箱直接访问数据库、文件系统或任意网络地址。

落点：`internal/bootstrap/runtime.go`（生产装配）、`internal/app/actions/service.go`（管理面用例）、`internal/app/actions/dispatcher.go`（调度与执行日志）、`internal/app/actions/wasm_executor.go`（沙箱执行）、`internal/app/actions/proxy.go`（出站端口）。

## 4. API 与页面

- API 家族：`/api/v1/actions`、`/api/v1/actions/{id}`、`/api/v1/actions/{id}/status`（以 `routes.go` 与 `openapi/openapi.yaml` 为准）。
- 页面：`/actions` 列表工作台（菜单 `authz` 分组），路由见 `docs/design/frontend/registry.md`。
- 端点口径：需求旅程使用实际 OpenAPI 路径 `/api/v1/actions`（创建/版本/状态/执行）；HTTP 路由用例见 `internal/transport/http/api/v1/actions/chi_test.go`。

## 5. 审计

动作注册、版本发布/回滚等管理面写操作与 records 同事务。认证门禁的拒绝/失败审计由 auth 侧在独立事务中 best-effort 写入 records/Outbox；写入失败只告警，不改变拒绝裁决，该例外不得扩展到其他业务写操作。执行日志只写脱敏字段，其 running/finalise 状态更新同为 best-effort，不改变执行裁决。事件名唯一事实源为 `contracts/registries/events.yaml` 的 `actions` 命名空间，拒绝审计实现见 `internal/app/auth/actions_hooks.go`。

## 6. 验收锚点

- `AC-EXT-001`：触发点挂载、资源限额生效、超时/超内存按失败策略处理、逃逸与耗尽被阻断、版本可升级且升级有回归。
- `AC-EXT-002`：密钥注入最小化、出站白名单与 SSRF 防护、不得写入边界外路径。

## 7. 边界与未决

- 沙箱内不得直接访问数据库；需要数据时经声明式输入注入。
- 阻断型动作的失败必须 fail-close（拒绝登录），旁路型动作失败只告警。
