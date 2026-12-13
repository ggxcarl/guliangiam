---
doc_id: GL-IAM-DES-008
title: 关系授权、IGA、JIT、B2B、工作负载、风险与隐私
version: 1.0.0
status: draft
owner: 身份治理技术负责人
approver: null
baseline: b90e114
upstream:
- GL-IAM-DES-001
downstream:
- GL-IAM-TST-001
related:
- docs/requirements/functional.md
- docs/requirements/non-functional.md
- docs/requirements/data.md
- docs/architecture/security-architecture.md
- docs/architecture/threat-model.md
- docs/generated/database/authz.md
- docs/generated/database/governance.md
- docs/generated/database/workload.md
- docs/generated/database/audit.md
- internal/app/rebac
- internal/app/iga
- internal/app/jml
- internal/app/b2b
- internal/app/workload
- internal/app/risk
- internal/app/sessions
- internal/app/privacy
- internal/app/actions
- internal/domain/rebac/evaluator.go
- contracts/schema/30_authz.yaml
- contracts/schema/80_governance.yaml
- contracts/schema/85_workload.yaml
- contracts/registries/state-machines.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/open-items.yaml
- docs/adr/ADR-024-rebac-relation-tuple-authz.md
- docs/adr/ADR-025-iga-jit-access-lifecycle.md
- docs/adr/ADR-026-workload-identity-federation.md
- docs/adr/ADR-027-adaptive-auth-continuous-eval.md
- docs/adr/ADR-028-multi-level-org-domain-federation.md
- docs/adr/ADR-030-scim-outbound-jml-provisioning.md
- docs/adr/ADR-029-identity-actions-sandbox.md
classification: internal
---

# 身份治理与企业身份

设计锚点：[DESIGN:governance/identity-governance]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 身份治理技术负责人 | 建立 ReBAC、IGA/JIT/PAM、JML、B2B、Workload、风险、隐私与 Actions 的域设计 | 待评审 |

## 1. 范围与需求映射

身份治理决定“谁在何种条件下可以获得、使用、证明和失去对对象与权限的访问”。它建立在 IAM 的用户、组、角色、组织和会话之上，不替代 Casbin API PEP、可信租户解析或数据库 RLS。治理写入可能来自控制台、访问申请、SCIM/LDAP、JML 编排、风险引擎或外部联邦，所有入口都必须经过同一授权范围、SoD、事务和审计规则。

| 需求组 | 覆盖模块 |
|---|---|
| REBAC-001～008、010 | 命名空间、关系元组、Check/Expand/Batch/ListObjects、Zookie、Why、Watch 与决策顺序 |
| IGA-001～005、007、008、010 | Campaign、访问申请与审批、JIT/JEA、到期回收、SoD、审计员证据、PAM 与会话录制 |
| JML/PROV-010/011 | Joiner/Mover/Leaver 编排、SCIM/LDAP 来源和下游供给 |
| B2B-001～006 | 组织树、策略继承、委派、企业域名、SSO 发现和 Vanity 登录域 |
| WLI-001～006 | 服务账号、身份池、OIDC 联邦信任、短期凭据、Token Exchange 与 SPIFFE 映射 |
| RISK-001、005～010、012～014 | 风险信号与决策、会话治理、持续评估、CAEP/SSF、吊销时延和审计链 |
| PRIV-001/009/010；DATA | DSAR、同意、导出/擦除、加密能力与区域边界 |
| EXT-001～004 | Identity Actions 触发点、资源限额、出站代理和失败策略 |
| AUTH-077～080 | NCI 仅保留规划需求；本设计不新增其实现入口 |

## 2. ReBAC 关系型对象授权

### 2.1 模型与接口边界

`internal/app/rebac/`、`internal/domain/rebac/` 管理命名空间、关系定义和 `(user, relation, object)` 元组，并提供 check、write、expand、batch-check、list-objects、zookie/why 等入口；OpenFGA 兼容路径以实际路由和协议测试为准。组嵌套复用既有 `groups` 表作为主体来源，元组侧保存 `subject_relation`，不复制第二份组成员真相。

命名空间和关系 JSON 必须版本化、校验合法类型、关系名、允许的主体类型和重写规则；变更走 Schema/迁移或批准的配置发布流程。元组写入校验租户、对象类型/ID、主体、关系和条件，禁止通过批量接口引用其他租户对象。Zookie 表示一致性快照/修订，不只是任意字符串；写后读必须按其语义等待或读取足够新的视图，不能在主从延迟下返回旧决策。

### 2.2 求值、深度与环

当前内存求值器在每次请求时读取全部相关元组并建立索引，执行受控 BFS、深度限制和环检测。对象树继承、组成员和 `subject_relation` 的展开必须避免无限循环；已访问节点按语义区分“同节点同关系路径”和不同授权路径，不能因简单全局 visited 漏掉合法 union 路径。

```mermaid
sequenceDiagram
  participant P as API PEP/业务服务
  participant C as Casbin Enforcer
  participant R as ReBAC Service
  participant T as Tuple/Group Repository
  participant Z as Zookie/快照
  participant A as 审计与 Why

  P->>C: sub/dom/obj/act API 权限评估
  alt Casbin 拒绝或错误
    C-->>P: 拒绝；错误 fail-close
  else Casbin allow
    P->>R: Check(user, relation, object, zookie?)
    R->>Z: 解析一致性版本/命名空间
    R->>T: 读取本租户元组与组关系
    R->>R: 展开、深度限制、环检测、deny 覆盖
    alt 命中显式 deny 或非法/过深/环异常
      R-->>P: deny 或 unavailable（不得降级 allow）
    else 允许/不覆盖
      R-->>P: allow 或无关系覆盖 + 决策溯源
    end
    P->>P: 再校验 scope、对象归属、业务状态和 revision
  end
```

固定顺序是 Casbin 先行、ReBAC 叠加，ReBAC deny 覆盖 allow；命名空间解析失败、存储错误、深度超限和引擎不可用按安全策略 fail-close，并返回明确的不可用错误。ReBAC allow 也不能替代 ScopeAuthorizer、组织子树、资源状态和字段级限制。`Why` 返回可解释的授权路径与命中关系，但只向有权限的调用方展示，避免枚举其他对象和用户。

`[代码事实]` 测试明确固定“wildcard matching not implemented yet — exact match only”，且每次求值 FetchAllTuples。因此当前不能宣称完整 OpenFGA/Zanzibar 兼容、通配符可用、Watch 具备跨副本实时性或大规模性能已验证。Watch 的进程内事件流不引入新中间件，多实例传播、断线续传和事件丢失需单独验证；ListObjects 的分页、过滤和规模同样不能由 Check 单测推断。

### 2.3 事务、缓存与生命周期

元组写入与审计/Outbox 在同一事务，命名空间发布和元组变更需使对应租户缓存及 Watch 版本失效。批量 write 返回逐项成功/失败，不能部分成功却整体返回成功；重复元组按自然键幂等，删除不存在元组的语义需与 OpenFGA 契约一致。Zookie 不能被客户端用来指定任意历史租户快照或绕过当前撤销。

测试覆盖直接关系、组嵌套、对象树、union/deny、环、超深、重复元组、跨租户主体/对象、zookie 写后读、批量混合结果和故障注入。性能测试必须记录元组总量、组深度、命中率和 P99；在大租户下应先解决全量读取和索引选择，再承诺 ListObjects 或 Watch 的 SLO。

## 3. IGA 访问治理、审批与 SoD

### 3.1 Campaign 与访问评审

访问评审 Campaign 定义范围模板、评审人、截止时间、逾期处置和目标资源。系统从用户、组、角色、应用、JIT 和外部授权生成评审项快照，避免评审过程中权限变化导致结果无法解释。评审人只能评审其授权范围内的项目，可批准保留、建议移除或标记例外；委托评审需明确期限和范围。

到期后按策略自动移除、创建整改任务或升级，不能只把 Campaign 标成 completed 而不执行处置。移除角色/组成员关系要复用 IAM 的授权同步、会话/令牌影响、审计和 Outbox；外部系统权限通过连接器供给并跟踪失败。评审项、决定、操作者、时间、理由和执行结果形成独立证据，审计员只读导出不能包含其他租户或不必要的敏感配置。

### 3.2 访问申请与多级审批

访问申请包含目标主体、角色/权限/资源、理由、时间窗、票据和申请来源。提交时校验申请人权限、目标租户、目录状态、时间窗、SoD 和审批矩阵；多级审批按金额/风险/权限类型等已配置规则生成，不能信任客户端提交的审批人或跳级状态。

```mermaid
sequenceDiagram
  participant U as 申请人
  participant I as IGA Service
  participant S as SoD/Approval Matrix
  participant A as 审批人/通知
  participant W as Lifecycle Worker
  participant P as IAM/PAM/外部连接器
  participant O as Audit/Outbox

  U->>I: 申请角色/资源 + 理由 + 起止时间
  I->>S: 校验范围、自审禁止、时间窗与 SoD
  alt 冲突或非法
    S-->>U: 拒绝并说明冲突规则（不泄露敏感策略）
  else 可申请
    I->>O: 保存 pending 申请、审批任务与审计
    O->>A: 按级别通知
    A->>I: 批准/驳回（本人授权范围内，防重复决定）
    I->>I: 状态机推进并校验当前审批级别
    alt 全部批准
      I->>P: 创建有起止时间的 grant/PAM 产物
      I->>O: 同事务记录 active lifecycle、审计与事件
    end
  end
  W->>P: 到期/撤销时幂等回收绑定、票据或会话
  W->>O: expired/revoked、失败重试与告警
```

申请人不能审批自己的高风险申请，审批人必须在相应授权范围且不能通过伪造 org/approver 字段越权。重复批准、驳回后再批准、越级、撤回已授权申请和审批期间策略变化都需要状态与版本检查。批准不等于权限已生效；只有实际绑定/外部供给成功且生命周期为 active，才能向申请人展示“已开通”。部分成功必须逐项可见并可重试。

### 3.3 JIT/JEA 与到期回收

JIT/JEA 创建有明确 `starts_at`、`expires_at`、主体、角色/资源、申请/审批 ID 和状态的 `access_lifecycle`。临时权限在令牌、会话或授权投影中可区分常态与临时来源，不能把到期时间只写在展示字段而 Casbin/ReBAC 不读取。高风险操作还需 step-up、scope ticket 或 PAM 会话，不能因 JIT 已批准就免除。

生命周期状态为 active、expired、revoked；Worker 每分钟、每批约 100 并使用行锁是当前实现节奏。回收只接受 active，终态跳过以实现幂等；同一事务撤销适用的特权会话并写审计/事件，外部角色、密钥或账号的回收通过连接器执行。Worker 失败要重试、告警并保留 active/回收中状态，不能提前标记 expired/revoked。多实例通过锁和条件更新避免重复回收，外部重复删除按幂等或 404 成功语义处理。

### 3.4 SoD、JML 与供给闭环

SoD 规则定义互斥角色、权限或资源集合，在申请、审批、角色变更、SCIM/同步器写入和 JML 移动时执行。规则需版本化并标明静态/动态、严重级别、例外审批和适用组织；已有违规存量与新申请阻断要区分，不能因“只在申请时检查”让 SCIM 直接扩权。例外必须有期限、审批和审计，不能永久静默绕过。

`internal/app/jml/` 编排 Joiner、Mover、Leaver：入职按组织/属性创建账号和初始授权，移动触发部门/组/角色调整与 SoD 复核，离职禁用主体、撤销会话/令牌、回收授权并触发下游 deprovision。每个步骤记录来源、外部 ID、幂等键、状态和错误；部分失败可从检查点重试，不能重复创建或在一次目录分页失败后批量离职。真实连接器的供给闭环按 ADR-030 和 OPEN 条目逐厂商验证。

## 4. PAM、特权会话与审计员视角

PAM 凭据保险柜、审批式提权、特权会话隔离/录制和 Impersonate 是不同能力：

- 凭据保险柜保存可签出的特权凭据，要求申请/审批、时限、加密、访问审计和归还/轮换；不得在列表或日志返回明文。
- 审批式提权产生限时授权，与 JIT 生命周期和回收联动。
- 特权会话隔离/录制保存会话元数据和经批准的转录/画面证据，查看本身需独立权限、脱敏和导出审计。
- Impersonate 是管理员获得目标用户上下文的受限模拟，必须有独立入口、时限、标识和退出，不等同于 PAM 凭据或会话录制。

审计员视角默认只读，跨租户范围由显式授权决定。证据包包含申请、审批、SoD、授权、回收、会话和审计链验证清单；导出带租户、时间范围、生成者、校验和及过期下载控制。证据包不能包含明文秘密、无关个人数据或其他租户内容。

## 5. B2B 组织树、委派、域名与托管登录

### 5.1 组织树与委派

B2B 组织树复用 `organizations.parent_id`，要求深度受控、无环、无孤儿、父节点在授权范围。并发移动需要树锁和旧/新祖先复核，跨根移动、删除内置节点和跨租户 parent 必须拒绝。策略继承的 inherit/override/locked 在 IAM 组织设计中定义；父级锁定项不能由子级或委派管理员覆盖。

委派管理员的权限按子树 scope 过滤：不仅要检查角色名，还要检查目标组织是否在授权子树、membership 是否有效以及操作是否允许跨子树。授予和收回委派均审计，缓存和 Enforcer 投影需及时失效。ScopeAuthorizer 对 critical 操作始终要求批准 ticket，high-risk 按策略检查；OPEN-API-94 记录产品内票据申请审批通路缺口，不能以放宽 Gate-8 代替。

### 5.2 企业域名认领与 SSO 发现

```mermaid
stateDiagram-v2
  [*] --> pending: 创建域名与一次性 TXT 值
  pending --> verifying: 发起 DNS 校验
  verifying --> verified: TXT 匹配且全局归属检查通过
  verifying --> failed: DNS 缺失/不匹配/超时
  failed --> verifying: 重试
  verified --> verified: 周期续验成功
  verified --> suspended: 续验失败/人工停用
  suspended --> verifying: 重新验证
  pending --> expired: 超过认领期限
```

域名全局唯一，TXT 值一次性、短期、随机并绑定组织和域名；验证通过后才能用于邮箱域自动归属或 SSO 路由。续验失败不能立刻删除既有用户或阻断所有登录，应按宽限、告警和明确的降级策略处理；未验证域名不得用于自动路由。DNS 查询受超时、解析器和响应大小限制，防止通过自定义域名制造内部 DNS 攻击。

SSO 发现只根据已验证域名及其活动 IdP 配置返回必要的登录方式，响应统一、限流，不泄露组织是否存在或 IdP 内部错误。Vanity 主机必须先完成域名认领和主机绑定，再处理 ACME 证书、SNI/Host 校验和 issuer 映射；错误 Host 不得落到其他租户登录页或签发错误令牌。证书签发、续期、私钥保护和实际 HTTPS 生效分别验证。

## 6. Workload 身份与联邦

### 6.1 Service Account 与身份池

Service Account 是非人主体，独立于普通用户目录，具有属主、组织、角色/组、scope、密钥、状态、过期和审计类型。它不能使用用户密码登录，也不应出现在普通用户列表或被分配个人 MFA；Access Secret/私钥只展示一次并保存哈希或批准的不可逆材料。禁用、删除和轮换必须联动令牌、refresh family、缓存和角色绑定。

身份池将外部联邦身份映射到平台角色/权限集，映射规则按 issuer、audience、subject、声明和受信属性确定。规则变更采用版本化配置、双审和完整审计；不能把外部 token 中任意可修改的 claim 直接当成平台权限。身份池本身不绕过租户边界，映射出的角色仍受组织、scope 和对象授权约束。

### 6.2 OIDC 联邦与短期凭据

```mermaid
sequenceDiagram
  participant W as 工作负载
  participant F as Federation/Token Exchange
  participant J as Issuer JWKS
  participant T as Trust/IdentityPool
  participant P as Platform Token

  W->>F: 外部 OIDC 断言 + audience + 目标 scope
  F->>J: 获取/缓存并验证签名、kid 与密钥状态
  F->>F: 校验 iss/aud/exp/nbf、jti 重放和算法
  F->>T: 匹配 active trust、subject 白名单与声明规则
  alt 不信任/禁用/映射失败
    F-->>W: 拒绝并审计，不签发平台令牌
  else 通过
    T->>P: 映射服务账号/身份池，收敛 scope 与 actor/act
    P-->>W: 默认 ≤1 小时的短期令牌
    F->>F: 记录委派链、主体、trust 版本与 request ID
  end
```

RFC 8693 subject_token 类型白名单、actor/act 链、audience/resource 和 scope 只收敛规则按 ADR-026。外部 issuer 的 JWKS URI 受 SSRF、超时、大小和轮换缓存限制；时钟偏移、重放、错误 audience 和 trust 禁用均拒绝。静态 key 只在审批保留时存在并强制轮换，不能与短期联邦凭据混为一谈。

SPIFFE 命名可映射为 `spiffe://...` 形式的稳定标识，但当前命名预留不等于完成 SVID 签发、验证或工作负载证明。真实外部 issuer、不同主体类型、双方言和跨租户 token exchange 需要互操作与安全测试；ADR-038 的 Principal 目标未完全落地前，不得宣称 service account 与用户具有相同的 OAuth 会话和 claim 行为。

## 7. 风险决策、会话控制与 SSF

### 7.1 信号和决策

风险信号包括设备指纹、IP 信誉、地理速度、撞库/失败频率、异常时段和会话行为。每个信号保留来源、时间、版本、置信度和脱敏摘要；不可用的外部情报标记为缺失，不能伪造低分或默认信任。规则按 low/medium/high/critical 映射放行、step-up/MFA 加固、限制或拒绝，并可触发通知。

规则必须版本化、可灰度、可回滚，变更全程审计；决策记录包含命中规则/版本、输入摘要、动作和原因，以便解释和申诉。风险评估在登录和持续访问中的超时、依赖失败和错误按操作敏感度处理：高风险操作不得因风险服务不可用而默认放行，普通只读访问可按批准策略降级并记录。

### 7.2 会话治理和持续评估

会话并发策略在登录时原子执行，超限按拒绝新会话、撤销最旧会话或要求 step-up 的声明策略处理。管理员强制下线、风险降级、密码修改和禁用用户需要覆盖数据库会话、适用 access/refresh token、refresh family、remember-me、信任设备及缓存，并测量跨副本传播。`RISK-012` 的吊销时延从管理/风险决定到实际请求被拒绝计算，不能只记录数据库更新时间。

持续访问评估在敏感请求或周期性检查中重放用户状态、设备、IP、地理和风险决定；发现异常可要求重新认证、降低 scope 或吊销会话。已有 JIT/PAM 权限被撤销时，相关特权会话同步失效。CAEP/SSF 事件通过 Outbox 向已注册接收方发送，校验接收方、签名、超时、重试和重放；接收成功不等于所有下游会话已注销，需按事件确认和对账区分。

RISK-013/014 的哈希链、锚定、WORM 归档、验证和受控重链由 [平台基础设施](../infrastructure/platform.md) §4 完整定义。治理证据包只消费链验证结果并保存必要清单，不另建一套审计链，也不能通过删除申请、评审或会话记录破坏既有链段。

## 8. 隐私、同意、DSAR 与数据权利

`internal/app/privacy/` 提供访问/更正、冻结、擦除、可携、撤回同意等 DSAR 工作台及同意记录。请求创建时核验主体、租户、合法处理依据、请求范围和身份；代理人请求还需授权证明。状态机记录 submitted、验证、处理中、等待外部依赖、部分完成、完成、拒绝/例外等实际状态，具体枚举以代码和注册表为准，不能把“已提交”当成权利已履行。

```mermaid
sequenceDiagram
  participant U as 数据主体/授权代理人
  participant D as DSAR Service
  participant A as 审批与法律保全
  participant W as 擦除/导出 Worker
  participant I as 身份/会话/派生系统
  participant R as 审计与证据包

  U->>D: 访问/更正/冻结/擦除/可携/撤回同意
  D->>D: 校验身份、租户、范围、同意与请求状态
  D->>A: 检查法律保全、财务保留和例外审批
  alt 拒绝/需补充/存在例外
    A-->>U: 记录原因、补充材料或部分例外
  else 可执行
    D->>W: 创建可恢复/分批任务与检查点
    W->>I: 吊销会话/令牌，匿名化或删除资料，处理索引/缓存/文件
    W->>R: 保留必要审计骨架、任务结果和校验和
    W->>D: 逐项成功/跳过/失败，部分失败不关闭请求
    D-->>U: 导出或完成报告（按授权渠道）
  end
```

访问/可携导出包含清单、数据字典、格式、校验和和短期加密下载；生成、下载和重复下载均审计。更正不得改写审计历史，应以新值和更正记录处理。擦除先使认证材料失效，再匿名化邮箱/手机/姓名/地址/外部 subject 和自由文本标识，处理唯一登录键、搜索、缓存、对象存储、通知和导出副本。订单、支付、计量和审计依法保留时只保留必要事实、匿名主体引用和完整链，不能物理删行导致断链。

`internal/app/idv/` 的证件识别和实名核验是独立于登录的处理流程。它按 verify flow、Provider 结果、动作和 subject_ref 保存必要状态，证件图像、OCR 原文、地址和人脸材料不进入普通用户资料、审计 diff 或应用日志；访问、下载、保留和删除需单独授权并随 DSAR/同意撤回联动。实名通过不自动建立会话、不自动授予角色，也不等同于 NCI 网络身份核验。

当前 30 天是需求/生命周期处置目标，不是所有法域的法定期限。`[外部输入]` 法务/隐私负责人须确认适用法域、未成年人、跨境、同意和保留例外。PRIV-009 的国密能力缺失拒绝启用，PRIV-010 的区域驻留仍受 region guard 默认 observe、控制面和真实拓扑缺口限制；不能仅凭 DSAR 页面或 region 字段宣称合规。

## 9. Identity Actions 扩展治理

Actions 支持 pre-login、pre-token、post-registration、consent 和 MFA 等同步触发点，可返回 continue/deny/modify。触发器、版本、输入 schema、超时、资源限额和失败策略需显式配置；修改响应只能作用于允许字段，不能注入额外 scope、角色、租户或绕过 MFA 的 AAL。

WASM/代理执行限制 CPU、内存、时长、迭代和出站目标，密钥只在运行时注入且不进入日志或事件。安全类触发点默认 fail-close，非安全类可按批准配置 fail-open，但必须审计和告警。Action 不应在主数据库事务内执行不可控网络调用；其失败、重试和重复执行不得破坏业务事务或产生重复外部副作用。真实恶意代码逃逸、资源耗尽和出站绕过需要沙箱专项测试，不能由普通 CRUD 单测推断。

## 10. 数据生命周期、测试与运维

治理数据按三类处理：授权/评审/申请记录作为审计证据按治理与审计保留；JIT、PAM、访问生命周期和联邦配置随租户及状态保留，到期不立即删除必要证据；风险原文、设备指纹和隐私材料按 `lifecycle.yaml` 短保留或匿名化。DSAR 擦除、法律保全、未闭环审计链、未处置 dead letter 和财务冻结优先于普通清理。域名 TXT、邀请、挑战、SSF nonce 和短期联邦断言按短期状态 TTL 与重放窗口清理。

每个治理写入口都要验证可信租户、对象归属、审批/scope、状态、revision、幂等、事务审计和 Outbox。SCIM/LDAP/JML 等自动路径还要覆盖外部 ID、重复事件、分页中断、SoD、部分失败和补偿；Worker 验证多实例锁、崩溃、租约、重试和外部重复删除。ReBAC 测试关注关系语义和深度，IGA 关注职责分离与回收，B2B 关注并发树和 DNS，Workload 关注断言重放与 scope 收敛，Risk/SSF 关注吊销传播，Privacy 关注派生数据和部分失败。

运维看板应显示待审批、逾期评审、JIT 回收失败、PAM 签出、SoD 冲突、域名续验、联邦 trust 异常、风险拒绝、会话吊销时延、SSF 投递、DSAR 逾期和 ReBAC 求值错误。紧急提权、跨租户委派、trust 变更、规则发布、人工回收和 DSAR 例外必须走独立审批和审计，不得通过直接修改数据库绕过。

本轮未执行真实 KDC/Issuer、DNS、SCIM/LDAP 连接器、PAM 录制、CAEP 接收方、隐私擦除或多实例 Worker 验收。OPEN-API-94/107/108/110 等按各自关闭条件跟踪；区域、BYOK/HYOK、WORM 和真实合规结论不得由本设计稿推定。
