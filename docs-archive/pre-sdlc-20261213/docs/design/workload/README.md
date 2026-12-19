# Workload Identity 设计（工作负载身份）

> 设计锚点：[DESIGN:workload/README]
> 决策：[ADR-026](../../adr/ADR-026-workload-identity-federation.md)；主体模型与联邦信任见 [security-model §4](../../architecture/security-model.md)。

## 1. 定位

Service Account 是**一等主体**：可参与认证与授权、可被绑定角色/组，但与人类用户在审计身份上可区分。身份池、联邦信任与 SA 生命周期必须支撑外部 OIDC 联邦和 SA 客户端凭据两条认证路径；两条路径只有在令牌主体、组织/应用绑定、scope 与资源认证全部闭合后才能签发并调用 API，不得以静态长期密钥替代该闭环。

## 2. 数据模型

| 表 | 作用 | 隔离 |
|---|---|---|
| `identity_pools` | 身份池（信任边界与提供方） | 租户表（RLS） |
| `federation_trusts` | OIDC 联邦信任（issuer/audience/claim 条件） | 租户表（RLS） |
| `service_accounts` | Service Account 主体与生命周期状态 | 租户表（RLS） |

列与约束以 `contracts/schema/85_workload.yaml` 为唯一事实源（复现：`grep -n 'identity_pools\|federation_trusts\|service_accounts' contracts/schema/85_workload.yaml`）。SA 的凭据不落明文：短期令牌由签发路径生成，长期密钥只存哈希或引用。

## 3. 流程

1. **建池**：创建身份池并绑定信任提供方；信任条件（issuer/audience/subject claim）为必填。
2. **认证**：联邦路径必须校验签名、issuer、audience 与 subject 条件；SA 客户端凭据路径必须校验 `gl_cid_` / `gl_cs_`、主体状态、请求 scope 与 TTL 策略。认证成功不等于授权或签发成功。
3. **主体映射**：外部 OIDC subject 必须经身份池内的显式映射解析为 SA 主体，禁止把任意 subject 直接当作用户 UUID 或 synthetic Token 的 `UserID`。资源认证入口必须按令牌类型分派 JWT 与不透明令牌，并验证各自的签名/状态、受众、范围、过期与吊销语义。
4. **签发与使用**：令牌主体模型必须独立持久化 SA 及其组织/应用归属；`client_credentials` 与 Token Exchange 只签发短期 Access Token，不签发 Refresh Token 或 ID Token。SA 调用交互式登录端点一律 403 `forbidden`，换取短期凭据后方可调用获授权的 API。
5. **生命周期**：创建/轮换/禁用/删除均带预检；删除前预检关联凭据与授权绑定，存在关联时拒绝并给出原因。

落点：`internal/domain/workload/subject.go`（主体与信任端口）、`internal/app/workload/service.go`（生命周期与审计）、`internal/app/auth/rfc8693_federation.go`（联邦主体映射）、`internal/app/auth/rfc8693_token_exchange.go`（subject token 解析与交换）、`internal/app/auth/client_credentials.go`（客户端认证与 grant 编排）。

## 4. API 与页面

- API 家族：`/api/v1/identity-pools`、`/api/v1/identity-pools/{id}` 等（以 `routes.go` 与 `openapi/openapi.yaml` 为准）；SA 生命周期端点以同一 OpenAPI 声明为准。
- 页面：工作负载工作台（路由见 `docs/design/frontend/registry.md`；页面范围见 [workbenches.md](../frontend/workbenches.md)）。
- 端点口径：需求旅程使用实际 OpenAPI 路径 `POST /api/v1/identity-pools` 创建身份池、`POST /api/v1/identity-pools/{poolId}/service-accounts` 创建 Service Account；HTTP 路由用例见 `internal/transport/http/api/v1/identitypools/chi_test.go`。

## 5. 审计

池/信任/SA 的创建、轮换、禁用、删除与联邦签发失败均写 `records`（同事务），事件命名空间 `service_account.*` / `wli.*`；事件名唯一事实源为 `contracts/registries/events.yaml` 的 `service_account` / `wli` 命名空间。

## 6. 验收锚点

- `AC-WLI-001`：SA 一等主体、生命周期预检与审计、与人类用户可区分、不可登录 UI。
- `AC-WLI-002`：OIDC 联邦信任与短期凭据、错误 issuer/audience/claim 的拒绝路径；验收必须覆盖外部 subject 到 SA 的显式映射、令牌持久化、资源认证、scope 限制与吊销联动。

## 7. 边界与未决

- 不引入第二套密钥管理：长期密钥的托管以 ADR-009 的 KMS/Vault 端口为前置。
- 联邦信任条件解析必须 fail-close：任一条件无法判定即拒绝。
