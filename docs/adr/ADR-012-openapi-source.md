---
doc_id: GL-IAM-ADR-012
title: OpenAPI 作为 API 契约源
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/transport/http/api/v1, scripts/gen_openapi.py, scripts/check-openapi-contract.sh, openapi/openapi.yaml, contracts/registries/permissions.yaml, web/src/shared/types/generated/schema-types.ts]
classification: internal
---

# ADR-012：OpenAPI 作为 API 契约源

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 收窄为路由声明与生成物事实，字段级契约仍按实际缺口推进 | 待评审 |

**决策状态：Current**——路由声明生成 OpenAPI 与路由/权限登记校验存在；**Target**——完整字段级 DTO、前端类型/zod 同源及暗参数清零不能由路径生成推断。

## 背景
管理面、认证面、OAuth/OIDC、SCIM 等协议共享服务，但响应模型和错误契约不同。手写 OpenAPI 会与 Chi 路由、权限和 DTO 漂移，也无法阻止文档宣告未注册的端点或参数。

## 决策
- `route.Definition` 或现行等价路由声明是端点、operationId、权限与 surface 的事实源；运行时注册与声明必须双向闭合。
- `openapi/openapi.yaml` 是生成物，禁止手改生成段；路由、权限、错误码和环境变量等注册表在同一变更中同步。
- 请求/响应字段级 Schema 应以类型化 DTO 或 IDL 为源，逐步生成前端类型与校验；结构表类型与 API DTO 类型不得混为一谈。
- 分页、排序、搜索、过滤、`Idempotency-Key`、ETag/If-Match 等实际读取的参数必须进入契约；协议端点保留标准安全和错误语义。
- 契约测试验证路径、方法、认证、错误和关键 DTO，不仅比较 operation 数量。

## 理由与替代方案
从真实路由生成避免“文档存在但服务没有”的假契约；类型化字段生成减少手写映射和前后端漂移。纯手写 OpenAPI 已被证明难以维护；先写规范再生成服务端路由则难以表达 Chi 中间件、协议特例和错误写入器。保留代码路由并补强类型源是较小风险路径。

## 后果
新增端点需同时处理声明、DTO、注册表、生成 diff 和测试；一次性全量字段化成本高，只能按域收敛。生成类型不能替代运行时校验，尤其 decimal、时间、枚举、可空字段和租户上下文。

## 验证证据
- 代码事实：`internal/transport/http/api/v1/**/routes.go`、`scripts/gen_openapi.py`、`openapi/openapi.yaml`。
- 契约复验：`bash scripts/check-openapi-contract.sh`；零差异使用 `bash scripts/check-generated-zero-diff.sh`。
- 路由回归：`go test ./internal/bootstrap -run 'Route|Permission|OpenAPI|Contract' -count=1`。
- 前端参数与类型检查：`pnpm --dir web typecheck`；它不证明所有后端暗参数已入 OpenAPI。

## 复审条件
引入 IDL/TypeSpec、统一 API 版本策略、字段级生成器或开放外部开发者门户时复审。删除/重命名公开端点、改变错误格式或权限语义仍需单独授权，不能作为普通生成器重构处理。
