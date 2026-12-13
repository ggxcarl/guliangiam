# LDAP 接入与同步规格

> 设计锚点：[DESIGN:protocol/ldap]

> 目标态规范「LDAP 接入与同步规格」；写作约束见 [docs/README.md](../../README.md)。

---

## 1. 定位

LDAP 连接器允许 GuliangIAM **仅作为 LDAP 客户端**对接企业 OpenLDAP 或 Active Directory，实现用户导入、认证代理与组同步。GuliangIAM 不实现嵌入式 LDAP Server。

| 能力 | 说明 |
|------|------|
| 连接测试 | 以 bindDN + bindPassword 建立 LDAP 连接并验证凭据 |
| 用户预览 | 搜索 LDAP 目录，返回用户清单并标记本地已存在的身份 |
| 全量/增量同步 | 将 LDAP 用户/组映射到 GuliangIAM 领域模型（users/groups + UserIdentity） |
| 认证代理 | 委托 LDAP bind 完成用户密码验证（首次登录自动创建本地用户） |

---

## 2. 分层架构

GuliangIAM 的 LDAP 连接器必须遵循 Clean Architecture 端口与适配器模式（ADR-005）。领域层定义三个端口接口，基础设施层使用 `go-ldap/ldap/v3` 适配。

```mermaid
flowchart TB
    subgraph "Transport（HTTP API）"
        Handler["Handler<br/>internal/transport/http/api/v1/ldaps/handler.go"]
        Routes["routes.go<br/>REST 端点"]
    end

    subgraph "Application（应用层）"
        Service["Service<br/>internal/app/ldaps/service.go"]
        Ops["operations.go<br/>TestConnection / PreviewUsers / SyncLdap"]
    end

    subgraph "Domain（领域层 — 端口接口）"
        direction LR
        Repo["Repository<br/>CRUD for Ldap configs"]
        TestClient["LDAPTestClient<br/>TestConnection()"]
        SyncerPort["LDAPSyncer<br/>PreviewUsersDomain / GetMappedUsersDomain / GetMappedGroupsDomain"]
        Scheduler["SyncScheduler"]
    end

    subgraph "Infrastructure（基础设施层 — go-ldap/ldap/v3）"
        direction LR
        PgRepo["Postgres Repository"]
        Client["Client<br/>internal/infra/ldap/client.go<br/>Connect / SearchUsers / SearchGroups"]
        SyncerImpl["Syncer<br/>internal/infra/ldap/syncer.go<br/>三方法实现 LDAPSyncer"]
    end

    subgraph "外部 LDAP 目录"
        direction LR
        OpenLDAP["OpenLDAP"]
        AD["Active Directory"]
    end

    Routes --> Handler
    Handler --> Service
    Service --> Ops

    Ops -- "调用" --> Repo
    Ops -- "调用" --> TestClient
    Ops -- "调用" --> SyncerPort
    Ops -- "调用" --> Scheduler

    Repo -- "实现" --> PgRepo
    TestClient -- "实现" --> Client
    SyncerPort -- "实现" --> SyncerImpl

    Client -- "Dial / Bind / Search" --> OpenLDAP
    Client -- "Dial / Bind / Search" --> AD
    SyncerImpl -- "委托" --> Client

    classDef transport fill:#e1f5fe,stroke:#0288d1,stroke-width:2px
    classDef app fill:#e8f5e9,stroke:#388e3c,stroke-width:2px
    classDef domain fill:#fce4ec,stroke:#c2185b,stroke-width:2px
    classDef infra fill:#f3e5f5,stroke:#7b1fa2,stroke-width:2px
    classDef external fill:#fff9c4,stroke:#f9a825,stroke-width:2px

    class Handler,Routes transport
    class Service,Ops app
    class Repo,TestClient,SyncerPort,Scheduler domain
    class PgRepo,Client,SyncerImpl infra
    class OpenLDAP,AD external
```

端点清单以 `openapi/openapi.yaml` 为准（复现：`grep -n '/api/v1/ldaps' openapi/openapi.yaml`）；HTTP 路由声明见 `internal/transport/http/api/v1/ldaps/routes.go`。

### 代码锚点（Code Anchors）

行号会随代码演进漂移，符号名为准（复现：`grep -n '<符号>' <文件>`）。

| 层 | 符号 | 文件:行 | 说明 |
|----|------|---------|------|
| Domain | `LDAPTestClient` | `internal/domain/ldaps/repository.go:29` | 端口接口，`TestConnection(host, port, bindDN, bindPassword, useTLS) error` |
| Domain | `LDAPSyncer` | `internal/domain/ldaps/repository.go:77` | 端口接口，三个同步方法 |
| Domain | `Repository` | `internal/domain/ldaps/repository.go:13` | 配置 CRUD 端口接口 |
| App | `Service` struct | `internal/app/ldaps/service.go:14` | 应用层，持有 `LDAPClient` / `LDAPSyncer` 字段 |
| App | `TestConnection()` | `internal/app/ldaps/operations.go:34` | 连接测试 |
| App | `PreviewUsers()` | `internal/app/ldaps/operations.go:60` | 用户预览 |
| App | `SyncLdap()` | `internal/app/ldaps/operations.go:103` | 同步入口 |
| Infra | `Client` struct | `internal/infra/ldap/client.go:33` | 无状态客户端，底层 `go-ldap/ldap/v3` |
| Infra | `Client.Connect()` | `internal/infra/ldap/client.go:84` | `safeLDAPDial` 经 `ssrf.SafeDialContext` 完成 TCP 拨号；LDAP 使用 `ldap.NewConn(raw, false)`，LDAPS 在 TLS 1.2+ 握手后使用 `ldap.NewConn(tlsConn, true)`；随后 `SetTimeout` + Bind |
| Infra | `Client.SearchUsers()` | `internal/infra/ldap/client.go:150` | ScopeWholeSubtree，sizeLimit 上限，默认属性集 |
| Infra | `Syncer` struct | `internal/infra/ldap/syncer.go:11` | 持有内部 `*Client`，实现 `LDAPSyncer` |
| Infra | `Syncer.PreviewUsersDomain()` | `internal/infra/ldap/syncer.go:22` | Connect → SearchUsers → 映射 |
| Infra | `Syncer.GetMappedUsersDomain()` | `internal/infra/ldap/syncer.go:54` | 支持 UUID 白名单过滤 |
| Infra | `Syncer.GetMappedGroupsDomain()` | `internal/infra/ldap/syncer.go:101` | Connect → SearchGroups → 映射 |
| Bootstrap | 依赖注入 | `internal/bootstrap/wire_domains.go:171-172` | `ldapService.LDAPClient = infraldap.NewClient()` + `LDAPSyncer = infraldap.NewSyncer()` |
| HTTP | `Handler` | `internal/transport/http/api/v1/ldaps/handler.go:10` | 持有 `appldaps.Service` |
| HTTP | 路由表 | `internal/transport/http/api/v1/ldaps/routes.go` | 端点清单以路由声明为准（复现：`grep -c OperationID internal/transport/http/api/v1/ldaps/routes.go`），全部归属 Management 面 |

### 设计说明

**双 Client 实例**：`Syncer` 内部通过 `NewSyncer()` 创建了自己的 `*Client`，同时 bootstrap 又向 `Service.LDAPClient` 注入了另一个 `*Client`。这是**有意设计**——`Client` 是无状态的轻量对象，每个实例独立 Dial/Bind/Close，互不干扰。如果未来 `Client` 增加连接池或共享连接，再考虑合并。

#### 出站安全目标契约

连接测试、用户预览、用户/组同步与认证代理必须经过同一条出站安全边界，不得提供绕过该边界的网络入口：

1. **角色与协议边界**：GuliangIAM 仅作为 LDAP client，不提供嵌入式 LDAP Server；LDAPS 证书链与主机名校验不得关闭，最低 TLS 版本必须为 TLS 1.2。
2. **公网默认拒绝内网**：必须解析目标主机的全部 IP，并拒绝非公网地址，包括 RFC1918、回环、链路本地、ULA、组播与保留地址；任一解析结果不满足策略即拒绝整个连接。TCP 拨号必须使用已校验的 numeric IP，不得重新解析主机名。
3. **内网 allowlist 安全前置条件**：内网目标默认不得放行。启用 allowlist 前必须取得显式安全审批，并按连接器、组织或部署范围授权最小 IP/CIDR 集合；审批必须绑定责任人、用途、有效期和撤销条件，配置变更与连接拒绝必须可审计。缺失、过期或撤销的授权一律拒绝，禁止全局关闭 SSRF 校验，禁止以环境变量或请求参数直接注入例外。
4. **凭据隔离**：内网授权不得放宽 LDAPS 证书/CA 校验；跨租户误配置、目标不在授权范围或策略校验失败时，必须在拨号与 bind 前拒绝，且不得记录 bind 凭据。
5. **referral 独立策略**：LDAP referral 是协议续引，不是 HTTP 重定向。连接器不得自动跟随 referral；每个 referral 目标必须独立执行目标校验、授权范围检查、跳数与循环限制，是否跟随必须由独立策略显式裁决。默认策略必须拒绝续引，禁止向未授权目标转发 bind 凭据。

#### 安全验证锚点

| 验收面 | 断言 | 可复现锚点 |
|--------|------|------------|
| 非公网目标 | 私网、回环、链路本地与 IPv6 回环在 LDAP/LDAPS 拨号前被拒绝 | `go test ./internal/infra/ldap -run '^TestConnectBlocksPrivateAndMetadataTargetsBeforeDial$'`；符号见 `internal/infra/ldap/client_test.go` 的 `TestConnectBlocksPrivateAndMetadataTargetsBeforeDial` |
| 混合 DNS 结果 | 公网与私网混合解析必须失败即拒绝 | `go test ./internal/platform/ssrf -run '^TestSafeDialContextMixedResolutionBlockedWhenAnyIPUnsafe$'` |
| DNS rebinding | 校验后直接拨号 numeric IP，不发生第二次主机名解析 | `go test ./internal/platform/ssrf -run '^TestSafeDialContextDialsValidatedNumericIPWithoutReresolve$'` |
| LDAPS | 仅接受 TLS 1.2+，并保留证书链与主机名校验 | 代码锚点：`grep -n 'tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}' internal/infra/ldap/client.go`；端口裁定回归：`go test ./internal/infra/ldap -run '^TestShouldUseTLS$'` |
| 内网 allowlist | 无审批不放行；仅最小授权范围生效；撤销后拒绝；不得关闭全局 SSRF 校验 | 验收输入为独立连接器授权记录与最小 CIDR；目标校验复用 `internal/platform/ssrf/ssrf.go` 的 `SafeDialContext`。授权记录、有效期与撤销流程必须作为安全前置条件验收，通用 allowlist 参数不能替代审批证据 |
| referral | 默认拒绝；独立策略仅允许已授权目标；每跳重新校验；禁止循环与未授权凭据转发 | 验收输入为指向公网、私网、越权组织和循环目标的 referral 向量；目标校验复用 `SafeDialContext`，不得套用 HTTP 重定向规则 |

**超时与资源上限**（`internal/infra/ldap/client.go`，常量定义见文件头部）：

| 参数 | 值 | 机制 |
|------|-----|------|
| 读写操作超时 | 30s（`ldapOperationTimeout`） | `Connect` 成功后 `conn.SetTimeout(ldapOperationTimeout)`，覆盖 Bind/Search 等全部后续读写；不可达但不响应的目录以错误返回而非挂起 |
| 拨号超时 | 10s（`ldapDialTimeout`） | SSRF 安全拨号执行器约束 TCP 拨号；LDAPS 另以同一 deadline 约束 TLS 握手（`conn.SetTimeout` 只作用于建连之后） |
| 单次搜索条数上限 | 10000（`ldapSearchSizeLimit`） | Search 请求 `SizeLimit`，防错误 filter 拉爆内存 |
| TLS 最低版本 | TLS 1.2 | LDAPS 连接 `tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}` |

---

## 3. API 表面

所有 LDAP 端点归属**管理面（Management Surface）**，前缀 `/api/v1/ldaps`。

| Method | Pattern | OperationID | 权限 | 代码锚点 |
|--------|---------|-------------|------|----------|
| GET | `/api/v1/ldaps` | ListLdaps | `ldaps:read` | `routes.go:7-14` |
| POST | `/api/v1/ldaps` | CreateLdap | `ldaps:write` | `routes.go:15-22` |
| GET | `/api/v1/ldaps/{id}` | GetLdap | `ldaps:read` | `routes.go:23-30` |
| PATCH | `/api/v1/ldaps/{id}` | PatchLdap | `ldaps:write` | `routes.go:31-38` |
| DELETE | `/api/v1/ldaps/{id}` | DeleteLdap | `ldaps:write` | `routes.go:39-46` |
| POST | `/api/v1/ldaps/{id}/sync` | SyncLdapUsers | `ldaps:write` | `routes.go:47-54` |
| GET | `/api/v1/ldaps/{id}/preview-users` | PreviewLdapUsers | `ldaps:read` | `routes.go:55-62` |
| POST | `/api/v1/ldaps/{id}/test-connection` | TestLdapConnection | `ldaps:write` | `routes.go:63-70` |

---

## 4. 核心流程时序

### 4.1 连接测试（TestConnection）

管理员配置 LDAP 连接器后，先执行连接测试验证凭据与网络可达性。

```mermaid
sequenceDiagram
    participant Caller as 调用方 (Admin Console)
    participant Handler as Handler.TestConnection
    participant Service as app.Service.TestConnection
    participant Repo as Repository.GetByID
    participant InfraClient as infra.Client.TestConnection
    participant SSRF as ssrf.SafeDialContext
    participant TLS as crypto/tls
    participant GoLDAP as go-ldap/ldap/v3
    participant LDAP as 外部 LDAP Server

    Caller->>Handler: POST /api/v1/ldaps/{id}/test-connection
    Handler->>Service: TestConnection(ctx, id)
    Service->>Repo: GetByID(ctx, id)
    Repo-->>Service: *domain.Ldap 配置
    Service->>InfraClient: TestConnection(host, port, bindDN, bindPassword, useTLS)
    InfraClient->>SSRF: SafeDialContext(tcp, host:port, 10s, SSRF 策略)
    SSRF->>SSRF: 解析全部地址并拒绝非公网目标
    SSRF->>LDAP: 对已校验 numeric IP 直接 TCP 拨号
    LDAP-->>SSRF: TCP OK
    alt useTLS
        InfraClient->>TLS: tls.Client + HandshakeContext（TLS 1.2+）
        TLS->>LDAP: TLS 握手
        LDAP-->>TLS: TLS OK
    end
    InfraClient->>GoLDAP: ldap.NewConn + SetTimeout(30s) + Bind(bindDN, bindPassword)
    GoLDAP->>LDAP: LDAP bind
    LDAP-->>GoLDAP: bind success
    InfraClient->>GoLDAP: conn.Close()
    InfraClient-->>Service: nil
    Service-->>Handler: nil
    Handler-->>Caller: 200 OK

    Note over Service: 若 s.LDAPClient == nil → Unimplemented<br/>若 Bind 失败 → Unavailable
```

### 4.2 用户预览（PreviewUsers）

同步前展示 LDAP 目录中存在哪些用户、哪些已在 GuliangIAM 中有对应身份。

```mermaid
sequenceDiagram
    participant Caller as 调用方
    participant Handler as Handler.PreviewUsers
    participant Service as app.Service.PreviewUsers
    participant Syncer as infra.Syncer.PreviewUsersDomain
    participant InfraClient as infra.Client (内部)
    participant LDAP as 外部 LDAP Server

    Caller->>Handler: GET /api/v1/ldaps/{id}/preview-users
    Handler->>Service: PreviewUsers(ctx, id)
    Service->>Service: Repository.GetByID → *domain.Ldap
    Service->>Service: buildSyncerConfig() → SyncerConfig
    Service->>Syncer: PreviewUsersDomain(ctx, cfg)
    Syncer->>InfraClient: Connect(host, port, bindDN, bindPassword, useTLS)
    InfraClient->>LDAP: Dial + Bind
    LDAP-->>InfraClient: OK
    Syncer->>InfraClient: SearchUsers(baseDN, filter)
    InfraClient->>LDAP: LDAP Search (ScopeWholeSubtree)
    LDAP-->>InfraClient: SearchResult (N entries)
    InfraClient-->>Syncer: []*LDAPUser
    Syncer-->>Service: []*LDAPPreviewUser
    Service->>Service: findExistingUUIDs() → 查询本地 UserIdentity
    Service-->>Handler: LDAPPreviewUserResult{Users, TotalCount, ExistCount}
    Handler-->>Caller: 200 OK + JSON
```

### 4.3 同步（SyncLdap）

将 LDAP 用户全量导入或增量更新到本地 `users` / `groups` / `user_identities`。

```mermaid
sequenceDiagram
    participant Caller as 调用方 / 定时器
    participant Handler as Handler.Sync
    participant Service as app.Service.SyncLdap
    participant Syncer as infra.Syncer
    participant InfraClient as infra.Client (内部)
    participant UserRepo as UnitOfWork.Users()
    participant GroupRepo as UnitOfWork.Groups()
    participant LDAP as 外部 LDAP Server

    Caller->>Handler: POST /api/v1/ldaps/{id}/sync {uuids: [...]}
    Handler->>Service: SyncLdap(ctx, id, uuids)
    Service->>Service: Repository.GetByID → *domain.Ldap
    Service->>Service: buildSyncerConfig() → SyncerConfig

    rect rgb(230, 245, 230)
        Note right of Service: 用户同步阶段
        Service->>Syncer: GetMappedUsersDomain(ctx, cfg, uuids)
        Syncer->>InfraClient: Connect + SearchUsers
        InfraClient->>LDAP: Dial + Bind + Search
        LDAP-->>InfraClient: []LDAPUser
        Syncer-->>Service: []*LDAPMappedUser
        loop 每个 mapped user
            Service->>Service: findUserByLDAPIdentity() → 本地已有？
            alt 已存在
                Service->>UserRepo: UpdateProfile + Update (事务内)
            else 新建
                Service->>UserRepo: Create (含 UserIdentity{IdentityType:"ldap", Subject:uid})
                Note over Service: 用户名冲突时追加后缀 username-ldap-xxxx
            end
            Service->>Service: embedAuditEvent() → Outbox
        end
    end

    rect rgb(252, 228, 236)
        Note right of Service: 组同步阶段
        Service->>Syncer: GetMappedGroupsDomain(ctx, cfg)
        Syncer->>InfraClient: Connect + SearchGroups
        LDAP-->>InfraClient: []LDAPGroup
        Syncer-->>Service: []*LDAPMappedGroup
        loop 每个 mapped group
            Service->>Service: 查询本地 Group (按 name)
            alt 已存在
                Service->>GroupRepo: Update
            else 新建
                Service->>GroupRepo: Create (Type:"ldap")
            end
        end
    end

    rect rgb(243, 229, 245)
        Note right of Service: 收尾
        Service->>UserRepo: Update ldap.LastSyncAt (事务内)
        Service-->>Handler: LDAPSyncResult{TotalUsers, Added, Updated, Failed, TotalGroups, AddedGroups, FailedGroups, Errors}
    end

    Handler-->>Caller: 200 OK + JSON
```

---

## 5. 连接器配置

| 字段 | 类型 | 说明 |
|------|------|------|
| Name | string | 连接器名称（租户内唯一） |
| Host | string | LDAP 服务器地址（如 `ldap.example.com`） |
| Port | int | 389（LDAP 明文）/ 636（LDAPS）/ 3268（AD Global Catalog 明文）/ 3269（AD GC LDAPS）；TLS 判定 = `EnableSsl || ShouldUseTLS(port)`，`ShouldUseTLS` 仅命中 636/3269（`internal/infra/ldap/client.go`） |
| BindDN | string | 绑定 DN（如 `cn=admin,dc=example,dc=com`） |
| BindPassword | string | 绑定凭据（信封加密存储） |
| BaseDN | string | 搜索根（如 `ou=users,dc=example,dc=com`） |
| Type | string | LDAP 服务器类型：`OpenLDAP` / `ActiveDirectory` / `Generic` |
| Filter | string | 自定义用户过滤器，空时按 Type 取默认值 |
| EnableSsl | bool | 强制 LDAPS（隐式 TLS，最低 TLS 1.2）；389/3268 明文端口上的 STARTTLS 为目标态形态（裁定见 `contracts/registries/open-items.yaml` `OPEN-API-75`） |
| EnableGroups | bool | 是否同步组 |
| SyncInterval | int | 自动同步间隔（分钟），0 表示不自动同步 |
| IsEnabled | bool | 是否启用 |

默认过滤器：

| 服务器类型 | 用户 filter | 组 filter |
|------------|------------|----------|
| OpenLDAP / Generic | `(objectClass=person)` | `(objectClass=groupOfNames)` |
| Active Directory | `(objectClass=user)` | `(objectClass=group)` |

> 代码锚点：`internal/infra/ldap/client.go`（`DefaultUserFilter` / `DefaultGroupFilter`，复现：`grep -n 'func Default' internal/infra/ldap/client.go`）

---

## 6. 字段映射模板

| LDAP 属性 | GuliangIAM 字段 |
|----------|----------------|
| `uid` / `sAMAccountName` | `users.username` |
| `mail` | `user_profiles.email` |
| `cn` / `displayName` | `user_profiles.display_name` |
| `givenName` | `user_profiles.first_name` |
| `sn` | `user_profiles.last_name` |
| `telephoneNumber` | `user_profiles.phone` |
| `title` | `user_profiles.properties["title"]` |
| `departmentNumber` | `user_profiles.properties["department"]` |
| `employeeNumber` | `user_profiles.properties["employeeNumber"]` |
| DN | `user_profiles.properties["ldapDN"]` |
| `userAccountControl` | AD 专属 — bit 2 置位 → `users.status = "suspended"` |

> 同步时若本地已存在相同 `identity_type=ldap` + `subject=uid` 的 UserIdentity，则执行 Update；否则 Create 新 User + UserIdentity（`internal/app/ldaps/operations.go` `upsertLDAPUser`，复现：`grep -n 'upsertLDAPUser' internal/app/ldaps/operations.go`）。

---

## 7. 同步调度

`app/ldaps/service.go` 提供三个调度方法：

| 方法 | 说明 |
|------|------|
| `StartAutoSync(id)` | 为单个启用的连接器注册定时任务 |
| `StopAutoSync(id)` | 移除任务 |
| `ScheduleAllEnabledAutoSyncs(ctx)` | 启动时扫描所有启用连接器，批量注册 |

底层使用 `SyncScheduler` 端口接口，具体实现由 `ldapSyncService`（`app/syncers`）提供。

---

## 8. 冲突解决

| 场景 | 策略 |
|------|------|
| LDAP 有、本地无 | 创建用户（`register_type = "ldap"`, `register_source = "ldap"`） |
| LDAP 有、本地有（`UserIdentity.Subject == uid` 匹配） | 更新 Profile + 状态 |
| LDAP 有、本地有（用户名匹配但 identity 不同） | 新用户用户名追加后缀 `username-ldap-xxxx` |
| LDAP userAccountControl bit 2 置位 | 用户状态 → `suspended` |
| 用户 upsert 失败 | 记录错误，继续下一条，汇总返回 |

---

## 9. 凭据安全

`bind_password` 使用 AES-256-GCM envelope encryption 存储，数据密钥与主密钥的托管、轮换及启动约束见 [encryption.md](../infrastructure/encryption.md) 与 [ADR-009](../../adr/ADR-009-kms-vault.md)，不落明文。

---

## 10. 互链

- 外部系统接口适配 → [integration.md](../infrastructure/integration.md)
- LDAP domain events → [outbox.md](../infrastructure/outbox.md)
- Clean Architecture 分层规范 → [layers.md](../../architecture/layers.md)
