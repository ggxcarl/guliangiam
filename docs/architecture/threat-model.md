---
doc_id: GL-IAM-ARC-006
title: 威胁模型、STRIDE 分析与残余风险
version: 1.0.0
status: draft
owner: 安全负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-ARC-001
downstream:
- GL-IAM-DES-001
related:
- docs/architecture/security-architecture.md
- docs/architecture/data-flow-and-integration.md
- docs/acceptance-criteria.md
- contracts/registries/open-items.yaml
- contracts/registries/security-readiness.yaml
- internal/platform/ssrf/ssrf.go
- internal/platform/scopeauthorizer/allow_if_scoped.go
- docs/adr/ADR-016-rls-tenant-isolation.md
- docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md
classification: internal
---

# 威胁模型、STRIDE 分析与残余风险

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人、安全负责人 | 建立核心 DFD、十一类重点威胁与 AC/OPEN 映射 | 待评审 |

## 资产、对手与安全假设

| 资产 | 机密性/完整性/可用性重点 | 主要持有者 |
|---|---|---|
| 身份资料、组织树、成员关系 | 跨租户读取、组织策略绕过、批量导出与篡改 | IAM DB、缓存、搜索/导出文件 |
| 会话凭据、refresh token、授权码、DPoP/mTLS 材料 | 窃取、重放、固定、轮换竞态、跨实例撤销失效 | 浏览器、协议客户端、DB、Redis、日志 |
| 客户端 secret、Provider 配置、AI/支付密钥 | 回显、掩码绕过、跨租户读取、SSRF 与渠道冒用 | 管理 API、Provider 表、KMS/环境密钥 |
| 授权策略、ReBAC tuple、scope/operation ticket | 提权、旧权限残留、跨租户高风险操作、票据重放 | Casbin/ReBAC、ScopeAuthorizer、DB |
| 支付订单、退款、回调、对账与计量 | 金额篡改、重复扣款/退款、迟到状态覆盖、重复计量 | Commerce DB、渠道、Outbox、worker |
| AI API Key、配额、用量、提示词与模型响应 | 盗刷、跨租户用量泄露、上游密钥泄露、流式注入 | AI 数据面、Redis、用量表、上游 |
| 审计记录、哈希链、导出清单 | 删除/篡改、断链、伪造时间、拒绝路径无审计 | records、ChainWorker、WORM/导出目标 |
| 根密钥、KEK、签名 keyring、备份与快照 | 密钥泄露、离线解密、勒索篡改、恢复环境失控 | KMS/Vault、部署 Secret、备份存储 |
| 构建制品、依赖、IaC 与 CI 凭据 | 供应链投毒、恶意镜像、签名/SBOM 缺失、发布越权 | 源码、CI、Registry、发布系统 |

对手包括匿名互联网攻击者、已认证普通用户、被盗会话的持有者、恶意或被攻陷租户管理员、跨平台运维人员、外部 IdP/支付/模型供应商、能影响 DNS/网络的攻击者、内部运维与供应链攻击者。模型假设应用进程、数据库和 KMS 的最终控制权仍受组织信任；若三者同时被高权限攻陷，仅有 RLS 或应用审计不足以保证机密性。

## 数据流图与信任边界

```mermaid
flowchart LR
  U[浏览器/用户] -->|TLS/Cookie/CSRF| E1[入口与 HTTP PEP]
  CL[OAuth/SCIM/AI/Workload 客户端] -->|token/签名/API Key| E1
  E1 -->|可信 org + principal| APP[IAM/AI/Commerce 用例]
  APP -->|事务/租户 GUC/显式 org| DB[(PostgreSQL/MySQL)]
  APP -->|短状态/额度/nonce| Redis[(Redis)]
  APP -->|信封/签名/密钥| KMS[KMS/Vault/Keyring]
  DB -->|records + outbox| W[主进程/独立 Worker]
  W -->|签名事件/回调| EXT[Webhook/SCIM/SSF/IdP]
  APP -->|验签后的支付/模型/目录请求| OUT[外部渠道与上游]
  PAY[支付渠道回调] -->|签名/时间戳| E1
  IDP[外部 IdP/KDC/LDAP] -->|断言/票据/目录| E1
  APP -->|脱敏指标/日志/trace| OBS[监控与日志平台]
  DB -->|物理基备/WAL| BK[加密备份与对象存储]

  subgraph TB1[边界 B1：客户端到入口]
    U
    CL
    E1
  end
  subgraph TB2[边界 B2：入口到应用与数据]
    APP
    DB
    Redis
    KMS
  end
  subgraph TB3[边界 B3：异步与外部网络]
    W
    OUT
    EXT
    PAY
    IDP
  end
```

B1 的关键是不可信输入、会话与协议身份；B2 的关键是主体到可信租户、PEP 到 SQL、应用到密钥；B3 的关键是 DNS/重定向/私网出口、渠道签名、重放和至少一次投递；备份与可观测平台还跨越 B2 到运维信任域。每条新路由、新 provider、新 worker 或新导出目标都应在图中增加节点并复评，而不是只做代码级检查。

## STRIDE 威胁与控制映射

下表的“残余风险”是架构评审初稿，不是已签署的正式风险接受。高优先级表示可能直接造成跨租户、资金、认证或审计完整性影响，需在上线前由安全负责人确认处置或正式接受。

| 威胁类别与场景 | 现有控制的事实基础 | 残余风险、验证缺口与映射 |
|---|---|---|
| **Spoofing：伪造租户、用户、客户端或 IdP 断言** | 可信 session/tenant scope；`TrustedOrganizationID`；OIDC/SAML/CAS/LDAP 各自校验；PG GUC；跨租户 ScopeAuthorizer | 请求 org 字段仍可能被错误用于解析；特殊登录入口、外部 issuer、Kerberos 未 ready 分支和 MySQL 矩阵需专项验证。AC-TENANT-001/002/003、AC-RLS-001/002；OPEN-API-102/105/107 |
| **Spoofing：会话/令牌被盗、固定或重放** | 随机 Cookie 凭据、DB 哈希、会话状态、refresh family、DPoP/mTLS、jti/nonce 共享存储 | 被盗会话在有效期内仍可执行未要求 AAL2 的敏感操作；remember-me 无设备绑定/recovered 降级；特殊协议 E2E 未齐。AC-AUTH-005、AC-AUTH-010、AC-AUTH-015；OPEN-API-90/102/108 |
| **Tampering：修改对象、组织树、策略或并发覆盖** | 资源级授权、租户谓词、revision/状态 CAS、组织树锁、祖先 lock、审计 | 部分通用 CRUD 无完整原子 CAS；组织移动/并发死锁矩阵未齐；Casbin 绑定提交后同步失败可残留旧权限。AC-DATA-001、AC-API-003、AC-TENANT-004；OPEN-API-103/107/110 |
| **Tampering：OAuth/SAML/CAS/SCIM 协议消息与回调** | PKCE S256、state/nonce、redirect 精确匹配、签名/时效/重放缓存、SCIM 权限与写路径 | 官方协议套件与真实厂商互操作未全部执行；`__Host-ars` 未实现；CAS 代理链语义不完整；DCR 不承载 mTLS 证书材料，控制台登记与协议客户端部署必须衔接。AC-OAUTH-001、AC-TOKEN-014/015、AC-API-009；OPEN-API-79/81/82 |
| **Repudiation：否认敏感操作或删除审计** | 业务事务内 records、request/trace/surface、拒绝与旁路审计、哈希链、导出清单 | 并非所有路径都证明嵌入审计；ChainWorker 不补写；审计外发/WORM 与跨区域保全需演练；MySQL 链需独立验证。AC-SEC-005、AC-CRYPTO-003；OPEN-API-105、ADR-031 Target |
| **Information Disclosure：跨租户窄读、导出、日志或错误响应泄露** | RLS FORCE、显式 org、跨租户通常 404、响应脱敏、日志 sanitizer、缓存 key 租户化 | 原生 detailId、批量查询、缓存/指标标签、错误元数据与导出文件是高风险面；邮件大小写歧义可造成账号混淆。AC-TENANT-001/002、AC-SEC-005；OPEN-API-105/109 |
| **Information Disclosure：Provider JWKS/Webhook/回调引发 SSRF 与云元数据访问** | `platform/ssrf` 阻断私网/元数据、检查每个解析地址与重定向、拨 numeric IP 防 rebinding；AC-SEC-003 | 公共包存在不代表所有出站适配器使用；allowlist 过宽、DNS 与代理环境、IPv6/转换地址、CAS/SCIM/JWKS 新路径需逐项攻击测试。AC-SEC-003；OPEN-API-75 |
| **Denial of Service：登录、协议、AI、导出与大请求耗尽资源** | WAF/限流、请求体限制、server timeout、连接池、AI 配额、分页上限 | Redis 故障时多实例限流/验证码语义变化；昂贵 Argon2、深分页、AI 流式长连接、Outbox 毒消息和 worker 争用仍需容量/故障证据。AC-SEC-001、AC-AIGW-004；OPEN-API-76/89/106 |
| **Elevation of Privilege：Casbin/ReBAC/scope 配置错误或故障绕过** | nil/Enforce 错误 fail-close、ReBAC 覆盖 allow、Scope 校验、critical ticket、RLS 兜底 | Casbin 投影非事务一致；ReBAC 非完整 OpenFGA 且全量 tuple 求值；高风险 ticket 无产品内闭环；组织祖先策略可能被移动影响。AC-PERM-001/002、AC-TENANT-003；OPEN-API-94/107/110 |
| **金融篡改与重复副作用：支付回调、退款、Charge、对账** | 渠道验签、金额/订单校验、from-state CAS、幂等与审计、双人对账、渠道幂等键 | 真实渠道沙箱/错误路径未齐；双 worker、断连和未知提交结果未注入；at-least-once 可重复外部退款/通知。AC-PAY-001..010、AC-DATA-004；OPEN-API-71/103/105/106 |
| **AI 盗用与跨租户滥用：Key 泄露、路由绕过、额度竞态、上游注入** | AI Key 校验、租户/模型/路由/配额、用量记录、provider 密钥脱敏、独立数据面中间件 | 真实上游流式计量、Redis 故障、多实例额度、MCP/工具权限和提示词数据边界未完全验证；独立 AI 拓扑不存在。AC-AIGW-001..010，尤其 007/008/009/010；OPEN-API-70 |
| **Outbox/事件：伪造、重放、乱序、毒消息、租约接管** | 同事务事件、签名 webhook、租约、SKIP LOCKED、owner+revision fencing、死信 | 不保证恰好一次；handler 非幂等会重复副作用；独立 worker 注册不全；MySQL 断连/死锁/双实例 E2E 未完成。AC-OUTBOX-001/002/003；OPEN-API-106 |
| **密钥与备份：KMS 失效、密钥表误当运行真源、备份被解密/篡改** | 生产软件 KEK 闸门、AAD/版本、缺钥失败关闭、备份 AES-GCM 与 SHA-256、角色非超级检查 | BYOK/HYOK、轮换调度和真实 KMS 演练未完成；keys 表不参与签发；备份脚本不自动 PITR，恢复未复跑；备份与密钥若同域失陷会放大。AC-KEY-001..004、AC-DR-001；OPEN-API-39/96 |
| **供应链与运维：依赖/镜像/IaC 投毒、未授权发布或日志泄露** | CI 依赖审计、gosec/govulncheck、Trivy、SBOM、非 root 镜像、Ops token、注册表/契约门禁 | 历史 release digest、签名验证与生产准入未核验；pnpm 版本存在不一致；可观测平台与 CI 备份的权限需独立审计。AC-SEC-006；部署侧发布 digest、签名和 CI/监控权限需另行验收 |

## 纵深防御测试与残余风险处置

每个高风险场景至少覆盖：匿名、普通租户、第二租户、平台 all-scope、targeted scope、worker/system 六种主体中的适用路径；验证 401/403/404、零副作用、审计与事务回滚；再注入缓存陈旧、数据库零行/断连、Redis 不可用、外部超时、重复回调和并发竞争。仅有 fake 仓储或 200 响应不能关闭跨租户、资金或 Outbox 风险。

残余风险按三类处理：可代码修复的进入对应 OPEN 并保留 close condition；需部署/采购/外部账号的标为外部输入并由责任人提供证据；需产品或安全裁决的形成 ADR 或正式风险接受。不得为关闭条目而放宽 RLS、CSRF、PEP、验签、金额校验或审计同事务要求。

## 复评触发条件

出现以下任一变化必须复评本模型：新增外部 provider 或出站 URL、新协议/登录方式、新 AI 工具执行或 Actions 沙箱、支付/退款状态机变化、新增 worker 或事件消费者、Casbin/ReBAC/Scope 顺序变化、组织树跨根移动、密钥/KMS/备份拓扑变化、多区域控制面或数据复制落地、公网暴露与代理头信任变化、重大依赖或镜像供应链事件。至少在每次正式安全评审、上线前和重大版本时复核；复评记录应写明日期、基线、新增数据流、测试证据、风险接受人和下次触发条件。
