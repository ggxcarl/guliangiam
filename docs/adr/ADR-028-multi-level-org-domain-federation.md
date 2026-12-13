---
doc_id: GL-IAM-ADR-028
title: 多级组织、组织树移动与企业域名联邦
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: b90e114
upstream: []
downstream: []
related: [internal/domain/organizations/tree.go, internal/app/organizations/policy_inheritance.go, internal/app/organizations/parent_move.go, web/src/shared/ui/OrganizationSelect.tsx, contracts/registries/open-items.yaml]
classification: internal
---

# ADR-028：多级组织与企业域名联邦

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 补充 lock、同根移动、仅平台创建和 OPEN-API-107 | 待评审 |

**决策状态：Current**——`parent_id`、环/深度校验、策略继承/预览和父级移动约束存在；**Target**——委派管理、DNS 域名认领、SSO 发现和 Vanity；**Open**——`OPEN-API-107` 的全 HTTP/浏览器/锁故障矩阵未关闭。

## 背景
企业需要按子公司、部门和继承策略管理组织，但组织树不能改变“每行属于单一可信 organization”的数据面隔离。父级移动还可能使节点脱离祖先锁定策略，或把跨根、跨租户资源暴露给错误管理员。

## 决策
- 组织树是管理面结构；成员、应用、会话和业务数据仍按自身 `organization_id` 过滤，不以祖先树替代 RLS 或跨租户授权。
- 创建/移动/删除/清空 parent 必须校验存在、同根、环、深度、旧链 lock、候选父级 AdminScope 和资源影响；事务内锁定相关组织并在锁后重读。
- 普通租户创建子组织当前统一为仅平台开通；all/system 保留受控运维能力，targeted/none/unknown 必须有匹配 scope。该裁决不等于允许恢复租户自助创建。
- 策略支持 inherit/override/lock 和生效链预览；祖先窄读取使用受控 system 作用域，不向调用方泄露无权查看的拓扑。
- 委派管理、域名 DNS TXT 状态机、邮箱域 SSO 发现与 Vanity 域名仍按 Target；发现接口必须防组织枚举，Vanity 须先验证域名所有权和证书/主机头。

## 理由与替代方案
单租户列加管理树避免重写全部 RLS 和授权语义；同根与 lock 校验防止通过“换 parent”绕过安全策略。扁平化无法表达企业结构，树 ID 直接参与数据面路由会扩大泄露面，纯手工域名开通无法自助扩展。

## 后果
组织移动需要锁、并发重试和完整审计，可能与其他组织写冲突。继承读取需跨越 RLS 祖先链，缓存失效和循环/断链必须 fail-closed。域名认领还需要 DNS、续验、冲突和证书生命周期运维。

## 验证证据
- 代码事实：`parent_move.go`、`tree_validation.go`、`policy_inheritance.go`、PG/MySQL 父链读取与 `OrganizationSelect.tsx`。
- 复验：`go test ./internal/app/organizations ./internal/domain/organizations ./internal/transport/http/api/v1/organizations -count=1`。
- 真实库需分别覆盖同根改挂、清空根、跨根/不存在、祖先 lock、targeted 脱敏、并发 A→B/B→A 和创建 403；PG 必须用非超级应用角色。
- `OPEN-API-107` 保持 open：双方言完整 HTTP 组合、浏览器 E2E、锁等待/死锁和新根并发创建仍有剩余项。

## 复审条件
允许租户自助创建、跨根移动、把树用于数据面授权，或启动 DNS/SSO/Vanity 建设时复审。任何解除祖先 lock 或放宽同根限制须单独安全裁决。
