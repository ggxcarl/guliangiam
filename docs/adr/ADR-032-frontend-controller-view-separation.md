---
doc_id: GL-IAM-ADR-032
title: 前端页面 Controller / View 分离
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [web/src/pages/users/UsersPage.tsx, web/src/app/providers/AppProviders.tsx, web/src/shared/api/http.ts, scripts/check-frontend-coverage.py, web/package.json, .trae/documents/sdlc-evidence/frontend-delivery-history.md]
classification: internal
---

# ADR-032：前端页面 Controller / View 分离

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确样例存在但全页面同构迁移未证实 | 待评审 |

**决策状态：Current**——新/重构页面采用薄 Page + Controller hook + View 的模式；**Target**——存量大页面、嵌套 Tab 和重复数据获取的持续拆分，不能宣称全部页面已完成。

## 背景
管理页面同时包含路由参数、组织上下文、查询、mutation、表单、权限、分页和弹窗状态。单文件持续膨胀会使副作用难以测试，也容易出现租户切换后 query key 未失效、翻页不请求、部分失败被提示为全成功等问题。

## 决策
- 页面目录按 `XxxPage.tsx`（薄入口）、`useXxxController.ts(x)`（状态、查询、变更、事件与派生值）、`XxxPageView.tsx`（渲染）组织；小型页面可合理简化，但不得重新堆入隐式副作用。
- 服务端状态由 TanStack Query 管理，query key 必须包含可信组织/应用/资源及分页过滤；会话、主题和导航等客户端状态由 Zustand/context 分工。
- 统一 HTTP 层处理 Cookie、CSRF、401、强制改密、结构化错误、Retry-After 和 impersonation；页面不得各自硬编码 `fetch` 或绕过错误契约。
- 写操作必须使用真实资源 ID、revision/状态和幂等 key；成功后精确失效相关 query，部分失败不得汇总为全部成功，当前页合计不得冒充全量汇总。
- 路由、菜单和按钮权限只是体验层，后端仍执行授权；表单、帮助、i18n 和 placeholder 按共享规范维护。

## 理由与替代方案
Controller/View 让数据编排可独立测试、View 保持可组合，并减少重复请求和状态漂移。所有状态继续放单文件会恶化可维护性；引入另一套全局状态库会模糊服务端缓存与客户端状态；只做视觉组件拆分而不抽逻辑无法解决请求和并发缺陷。

## 后果
文件数量和类型定义增加，简单 CRUD 也需控制抽象成本。Controller 返回对象应稳定且按需 memo，避免无谓重渲染；Query 缓存策略需按详情/列表区分 no-store 与保留上次数据。静态路由闭合约 177 个 Page 的历史计数不代表每页完成迁移或真实 E2E。

## 验证证据
- 代码事实：`UsersPage.tsx` 调用 `useUsersPageController`；`AppProviders.tsx` 的 QueryClient；`shared/api/http.ts`。
- 复验：`pnpm --dir web typecheck && pnpm --dir web lint && pnpm --dir web test --run`，以及 `python3 scripts/check-frontend-coverage.py`。
- UI 门禁：`python3 scripts/check-ui-wiring.py && python3 scripts/check-form-detail-patterns.py --strict && python3 scripts/check-i18n-keys.py`。
- 关键写旅程需浏览器/真实后端验证成功、409/412、权限拒绝、部分失败、翻页和租户切换；本轮未运行浏览器。

## 复审条件
引入新的前端数据层/路由框架、页面复杂度下降或设计系统改变组件边界时复审。不得为满足行数而机械拆分，却保留重复请求和错误反馈缺陷。
