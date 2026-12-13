# SCIM 2.0 完整设计

> 设计锚点：[DESIGN:protocol/scim]
>
> 本文定义 SCIM 2.0 的强制协议契约；写作约束见 [docs/README.md](../../README.md)。实现、发现文档与协议回归必须逐项满足本文，不得以静默忽略、静默丢弃或能力误宣告替代契约。

外部规范：[RFC 7643](https://www.rfc-editor.org/rfc/rfc7643)（Schema 与属性路径）、[RFC 7644](https://www.rfc-editor.org/rfc/rfc7644)（协议）、[RFC 7232](https://www.rfc-editor.org/rfc/rfc7232)（ETag 与条件请求）。

## 端点、鉴权与媒体类型

- 路由与权限声明事实源为 `internal/transport/http/api/v1/scim/routes.go` 的 `route.Definition`；复核命令：`go test ./internal/transport/http/api/v1/scim/...`。文档不复制路由生成清单。
- SCIM 面强制 `Authorization: Bearer <token>`，拒绝 Basic；token 必须绑定组织应用及其 client secret。
- 组织上下文必须由已验证 token 的租户绑定裁决。query、body、header 中的 `organizationId` / `X-Organization-Id` 不得覆盖 token 绑定；冲突必须拒绝，跨租户资源统一返回 404。
- SCIM 面不产生用户会话，不进入管理面 authz 中间件链；路由声明中的权限字段不替代 bearer 校验。
- 请求与响应媒体类型为 `application/scim+json`；错误响应同样使用该类型。不支持的请求媒体类型返回 415。
- Discovery 必须覆盖 `/scim/v2/ServiceProviderConfig`、`/scim/v2/ResourceTypes`、`/scim/v2/Schemas`，且与可执行能力一致。

## RFC 7643 Schema 映射

### User 资源映射

| SCIM 属性 | 映射目标 | 强制契约 |
|----------|---------|---------|
| `id` | `users.id` | 服务端生成；只读，PUT/PATCH 不得修改 |
| `externalId` | `users.external_id` | 可写；同一组织内冲突必须返回 409 `uniqueness` |
| `userName` | `users.username` | 必填；同一组织内唯一；创建与替换均执行唯一性校验 |
| `name.givenName` / `name.familyName` | `user_profiles.first_name` / `last_name` | 可写；未提供的子属性按 PUT/PATCH 语义清空 |
| `displayName` | `user_profiles.display_name` | 可写 |
| `emails[]` | `user_profiles.email` + SCIM 多值文档 | 保存完整有序数组，标量列仅镜像主值；规则见下节 |
| `phoneNumbers[]` | `user_profiles.phone` + SCIM 多值文档 | 保存完整有序数组，标量列仅镜像主值；规则见下节 |
| `active` | `!users.is_forbidden` | 可写；缺省为 `true`，响应不得混淆禁用与删除 |
| `groups`（只读） | `user_group_memberships` | 必须投影同组织成员关系，不得由请求写入 |
| `meta.resourceType` | 固定 `User` | 只读 |
| `meta.created` | `users.created_at` | 只读；PUT 不得重置 |
| `meta.lastModified` | 资源聚合提交时间 | 与 `users.updated_at` 同源；投影源变化时同步更新 |
| `meta.version` | `users.revision` | 强 ETag 格式 `"<revision>"`；与响应 `ETag` 完全相同 |
| `meta.location` | 规范资源路径 | 由服务端公共基址生成 `/scim/v2/Users/{id}`；不得采信请求 Host |

`name.middleName`、`name.honorificPrefix`、`name.honorificSuffix`、`name.formatted`，以及 `nickName`、`profileUrl`、`title`、`userType`、`preferredLanguage`、`locale`、`timezone`、`addresses`、`ims`、`photos`、`roles`、`entitlements`、`x509Certificates`、`password` 均没有 SCIM writable 映射。请求携带这些属性时必须显式拒绝，不得解码后丢弃；查询这些路径时必须按 filter/sortBy 白名单规则拒绝。

### emails / phoneNumbers 多值契约

- `emails` 与 `phoneNumbers` 的每个元素必须保留 `value`、`type`、`primary` 和可选的 `display` 及原始数组顺序；不支持的元素子属性必须显式拒绝。实现不得只保存首项或只回显固定 `type=work`。
- 主值选择规则依次为：
  1. 校验全部元素，任一 `value` 为空或格式非法即拒绝整个请求；
  2. 至多一个元素可标记 `primary=true`；多个主值返回 400 `invalidValue`；
  3. 若恰有一个主值，选该元素；
  4. 若没有主值，选数组中第一个有效元素，并在规范化响应中将其 `primary` 设为 `true`，其余元素设为 `false`；
  5. 空数组表示清空，`user_profiles.email` / `phone` 与多值文档同时清空。
- `user_profiles.email` / `phone` 必须等于所选主值的 `value`。管理面仅修改标量而没有多值文档时，必须投影为单元素数组并标记 `primary=true`，不得伪造数组历史。
- 完整多值文档必须存入 `user_profiles` 的结构化 JSON 扩展存储，并与扩展 URN 数据隔离；PostgreSQL JSONB 与 MySQL JSON 必须具有等价编码、解码、事务和查询语义。结构事实只能在 `contracts/schema/*.yaml` 声明并由生成器产出。
- GET、列表、POST、PUT、PATCH 与 Bulk 响应必须走同一规范化投影。数组顺序、非主值及子属性必须往返保持；`attributes` 裁剪只影响响应，不得回写存储。
- `email_verified` / `phone_verified` 不得由 SCIM 客户端置为 `true`；对应值变化时验证状态必须失效，值不变时不得修改验证状态。
- 多值路径过滤与排序使用规范化主值；非主值不得成为隐式排序键。

### Group 资源映射

| SCIM 属性 | 映射目标 | 强制契约 |
|----------|---------|---------|
| `id` | `groups.id` | 服务端生成；只读 |
| `displayName` | `groups.display_name` | 必填；同一组织内唯一 |
| `members[].value` | `user_group_memberships.user_id` | 仅接受同组织用户；成员集合写操作必须在同一事务完成 |
| `members[].display` | `users` / `user_profiles` 的显示名投影 | 服务端派生，不信任请求值 |
| `members[].$ref` | `/scim/v2/Users/{user_id}` | 服务端派生的规范路径 |
| `members[].type` | 固定 `Group` | 服务端派生 |
| `meta` | `groups` 的创建时间、修改时间、revision 与规范路径 | `resourceType=Group`；`version="<revision>"`；`location=/scim/v2/Groups/{id}` |

Group 的 `externalId` 及未建模属性必须显式拒绝。`members` 的顺序必须按 `value` 升序规范化；成员不存在或跨租户时拒绝整个写请求，不得留下部分成员变更。

### groups 投影与资源 revision 不变量

- User 的 `groups` 必须从 `user_group_memberships` JOIN `groups` 投影，按组 `id` 升序；每项包含 `value=group_id`、`display=display_name`、`$ref` 与 `type=Group`。User 的 PATCH/PUT 不得通过 `groups` 修改成员关系。
- User 与 Group 的读取必须使用一致的租户谓词和同一读取快照；不得投影其他组织的成员关系或显示名。
- 任何改变 SCIM 投影的写操作，包括 profile、多值文档、扩展属性或成员关系变化，必须在同一事务中递增所属资源的 `users.revision` / `groups.revision` 恰好一次；无实际变化的写操作不得递增。
- 新增、删除成员关系时，Group revision 与受影响 User revision 必须同步递增；组显示名变化反映在 User `groups[].display` 时，受影响 User revision 也必须递增。
- `user_profiles.revision` 不是 SCIM 资源版本来源，不得与 `users.revision` 混用。`meta.created`、`id`、组织归属与 `meta.location` 的路径身份不可重置。

## 扩展 Schema 与未建模属性

扩展命名空间为 `urn:ietf:params:scim:schemas:extension:guliangiam:2.0:User`。该 URN 只有在以下条件全部满足后才可宣告支持：

1. `scim_schemas.attributes` 中存在租户级白名单，声明属性路径、类型、基数、mutability、默认值、caseExact 与索引策略；白名单解析有拒绝路径测试。
2. 完整限定扩展路径通过 filter 与 sortBy 校验，未被白名单放行的路径返回协议错误，不得退化为忽略条件。
3. 应用层完成入站校验、规范化、JSON 投影、响应裁剪及 PATCH/PUT 缺省值语义。
4. PostgreSQL 与 MySQL 对同一扩展文档具有等价的结构化存储和事务行为；被宣告可过滤或排序的属性具有双方言等价查询与索引策略。
5. 隔离数据库协议回归覆盖创建、读取、列表、过滤、排序、PATCH、PUT、并发 revision、租户隔离及 PostgreSQL/MySQL 等价性。

存储必须位于 `user_profiles` 的结构化 JSON 扩展文档，并按完整 Schema URN 分域；不得把客户端 JSON 原样写入或与管理面属性混放。扩展 Schema 只有在上述门槛满足后才可出现在 Discovery `/Schemas`，带值的 User 响应才可在 `schemas` 中声明该 URN。

未建模核心属性、白名单外扩展属性、未知 Schema URN 与未知子属性必须显式拒绝：POST/PUT 返回 400 `invalidValue` 或 `mutability`，PATCH 返回 400 `invalidPath` / `invalidValue`，filter 返回 400 `invalidFilter`，sortBy/attributes 返回 400 `invalidValue`。拒绝必须发生在任何持久化之前。

管理面已有的非 SCIM 属性必须隔离在独立命名空间，不得作为扩展 URN 泄露。白名单撤回后，已存扩展值必须继续隔离且不可通过 SCIM 读写；PUT 不得删除非 SCIM 管理属性。不得以静默丢弃未知入站属性或静默隐藏已存未知属性的方式维持“支持”宣告。

## attributes / excludedAttributes 属性路径裁剪

- 参数使用逗号分隔的 SCIM 属性路径，属性名与子属性名大小写不敏感；核心路径可使用完整 Schema URN 限定。重复路径按同一规范路径去重。
- `attributes` 与 `excludedAttributes` 互斥；同时提供、空路径、未知路径或未放行扩展路径返回 400 `invalidValue`。
- 父复杂属性包含整个子树；`name.givenName` 等子路径只保留指定子属性。对多值复杂属性，必须逐项裁剪，不得因某一项缺少子属性而丢弃其他项的有效值。
- 扩展父路径包含该 URN 下已放行的全部属性；扩展子路径只保留对应子属性。扩展路径必须经过与 filter/sortBy 相同的白名单解析。
- `attributes` 表示仅返回指定属性及技术不变量 `schemas`、`id`；`excludedAttributes` 从完整规范投影中移除指定路径，`schemas`、`id` 不可排除。`meta` 遵循 Schema 的 `returned=default` 并可被显式选择或排除；一旦返回，其 `resourceType/created/lastModified/version/location` 必须与资源身份和 revision 一致。
- 未提供任一参数时按 Schema 的 `returned=default` 投影。裁剪后不得出现空对象或仅含空子属性的多值项；空多值数组按 Schema 的 returned 规则省略或返回 `[]`，不得伪造主值。
- 裁剪在完整资源规范化之后、序列化之前执行，列表的每个 `Resources` 元素与单资源写响应使用同一算法。裁剪不得改变存储、revision 或后续请求结果。
- 回归必须覆盖大小写混合、限定与非限定核心路径、父子路径冲突、多值子属性裁剪、扩展父子路径、未知路径、互斥参数及“可排序但未返回”的属性。

## filter

| 边界 | 强制语义 |
|------|---------|
| 不可识别字符、未闭合引号、非法布尔分组 | 不得跳过或截断；返回 400 `scimType=invalidFilter` |
| 白名单外属性路径或未放行扩展路径 | 返回 400 `invalidFilter`，不得整体忽略 filter |
| Groups filter | 仅允许已映射的 `displayName` / `members.value` 等 SCIM 路径，并翻译为同租户谓词 |
| 输入长度 | 按 UTF-8 字节计，含首尾空白；超过 8192 字节返回 400 `invalidFilter`，恰好 8192 字节仍须完整解析并校验路径 |
| 嵌套深度 | 括号或连续 `not` 超过 32 层返回 400 `invalidFilter`；32 层必须可解析 |
| 值比较 | 属性路径大小写不敏感；字符串值比较遵循 Schema `caseExact`，不得自行改变大小写语义 |

解析器必须完整消费输入，仓储只能接收解析后的白名单谓词；不得拼接客户端属性名或表达式。PostgreSQL 与 MySQL 必须保持相同过滤结果、空值语义和租户隔离。

## sortBy / sortOrder / count

- `sortBy` 与属性路径均大小写不敏感；缺省为 `id`。`sortOrder` 仅接受 `ascending` / `descending`，大小写不敏感，缺省 `ascending`。非法值返回 400 `scimType=invalidValue`。
- User 可排序路径限于已映射 SCIM 属性：`id`、`userName`、`externalId`、`name.givenName`、`name.familyName`、`displayName`、`emails.value`、`phoneNumbers.value`、`active`、`meta.created`、`meta.lastModified`。多值邮箱与电话按主值排序。Group 可排序路径为 `id`、`displayName`、`meta.created`、`meta.lastModified`。扩展路径须满足扩展支持门槛。
- 内部字段名不是 SCIM 属性别名；`username`、`isForbidden`、`createdAt` 等非规范路径必须拒绝，不得静默映射。`meta.created` / `meta.lastModified` 分别映射创建与修改时间。
- 排序必须生成仓储层白名单 ORDER BY，主排序值相同时追加 `id` 同方向 tiebreaker；双方言空值排序与字符串比较规则必须一致，空值统一排在各方向末尾。
- `startIndex` 从 1 开始；小于 1 的值归一为 1，非整数或溢出返回 400 `invalidValue`。
- `count` 缺省、小于 1 或非正数归一为 100；大于 100 返回 400 `scimType=tooMany`，不得静默改写为 100。非整数或溢出返回 400 `invalidValue`。
- `totalResults` 为同一 filter 下的匹配总数；`itemsPerPage` 必须等于本页实际资源数；`Resources` 即使为空也必须返回数组。
- `sort.supported=true` 与 `filter.maxResults=100` 必须保持；排序与 count 回归以 `OPEN-API-87` 的关闭条件为基线，不得回退到忽略 sortBy、忽略 sortOrder 或钳制超限 count 的行为。

## 分页与深分页游标

- `startIndex` / `count` 保持 RFC 7644 的浅分页兼容语义；列表同时必须提供不依赖 OFFSET 的游标续页机制。
- 服务端签发不透明、带签名、绑定资源类型与组织、具有有效期的游标。游标载荷必须包含规范化 filter、sortBy、sortOrder、count、最后排序键值与 `id` tiebreaker；客户端篡改、过期、跨资源类型或跨查询复用必须返回 400 `invalidValue`。
- 游标续页使用 keyset 谓词：升序取最后键值之后，降序取之前，并以 `id` 同方向打破平局。不得解码出 OFFSET，不得在数据库查询中使用 `LIMIT/OFFSET` 代替 keyset。
- 任一页起点超过 10000 时必须使用已签发游标；只提供大 `startIndex` 而没有有效游标的请求必须拒绝，不得回退到 OFFSET。`cursor` 与 `startIndex` 互斥。
- 下一页通过 HTTP `Link: <...>; rel="next"` 返回；没有更多结果时不返回 next。响应 `startIndex` 表示该游标签发时的逻辑起始位置，`totalResults` 与 `itemsPerPage` 按同一 filter 重新计算。
- 稳定数据集内游标分页不得重复或遗漏；并发新增、删除或排序键变化时，后续页按 keyset 的再次查询位置处理，调用方不得假定跨请求快照隔离。
- PostgreSQL 与 MySQL 必须具备等价 keyset 查询和计划证据。只有在真实大偏移回归、游标协议回归及 `contracts/registries/open-items.yaml` 中 `OPEN-API-89` 关闭之后，才可宣称无 OFFSET 深翻页；发现文档、客户端说明与运营指标均不得提前作此宣告。

## CRUD、PUT 完整替换与 PATCH

### PUT 完整替换

PUT 必须按 RFC 7644 §3.5.3.3 替换整个资源，而不是合并请求字段：

- `schemas` 与 `userName` 必填；路径中的 `id` 是资源身份，请求体不得通过 `id` 改写身份。
- 省略的可写核心属性必须重置：`externalId`、`name` 及其子属性、`displayName`、`emails`、`phoneNumbers` 清空；`active` 省略时重置为 `true`。
- 已放行扩展属性省略时按 Schema 声明的默认值重置；无默认值则删除该扩展属性。未放行扩展仍须拒绝，不能被当作删除指令。
- `id`、`schemas`、`meta`、`groups`、组织归属、创建时间、revision、凭据、审计字段及会话/令牌状态不可由 PUT 重置。服务端控制属性省略时保留；请求携带 readOnly 属性时必须按 RFC 7644 忽略其值，不得写入存储或改变资源身份。immutable 属性已有值而请求值不同则返回 400 `mutability`；未建模可写属性仍按未知属性规则拒绝。
- 邮箱或电话变化必须同时替换完整多值文档并使旧验证状态失效；不得保留旧数组或旧主值。
- 完整替换必须先完成全部属性、唯一性、成员关系和扩展白名单校验，再在同一事务写入；任一校验失败不得产生部分替换。
- Group PUT 必须完整替换 `displayName` 与 `members`；省略 `members` 表示清空成员。成员 `value` 在单个成员项内不可改，但整个成员集合可替换；`display` / `$ref` / `type` 均由服务端派生。

### 资源不变量

- 同一组织内 `userName` 与 Group `displayName` 唯一；外部标识冲突返回 409 `uniqueness`。
- `id`、组织归属、创建时间和规范资源路径在资源生命周期内不变；跨租户访问统一返回 404。
- User 的 `groups` 与 Group 的成员投影同源；任一写入口都不得破坏双方言外键、成员集合原子性或 revision 同步规则。
- 凭据与验证状态不由 SCIM 客户端控制；`active=false` 与 DELETE 均表示停用，不表示物理删除。
- 任何成功的投影变化都递增 revision 恰好一次；条件请求失败、校验失败与回滚不得递增 revision。

### PATCH 与 DELETE

- PATCH 支持 `add` / `replace` / `remove`，op 与 path 均使用白名单；非法 path 返回 400 `scimType=invalidPath`，目标不存在返回 400 `scimType=noTarget`，值非法返回 400 `invalidValue`。
- PATCH 必须区分字段缺失与显式 `null`；多值属性路径必须定位到规范化元素，禁止通过模糊首项匹配修改非主值。一次请求中的操作按顺序应用，任一操作失败时整份 PATCH 回滚。
- User PATCH 不得修改 `id`、`meta`、`groups`、组织归属、凭据或验证状态；Group PATCH 只能改变已映射属性与成员集合。
- DELETE 是停用：在同一事务内置 `users.is_forbidden=true`、递增 revision、写审计与 Outbox，并吊销该用户会话与令牌。DELETE 不得物理删除 User 或级联清除成员关系；Group DELETE 按 Group 生命周期契约处理组及其成员关系，并同步受影响 User revision。
- POST、PUT、PATCH、DELETE 的成功响应必须返回完整规范资源及更新后的 revision / ETag；跨租户与不存在资源不得泄漏差异。

## ETag、If-Match 与 revision 并发

- 单资源 GET 与所有写响应必须返回 `ETag: "<revision>"`，与 `meta.version` 相同；使用强 ETag，不使用 `W/` 弱标签。`revision` 是组织内资源级单调递增整数，每次可见投影变化递增一次。
- 条件写必须在同一事务内完成“锁定读取 → 比较 expected revision → 写入并递增 revision”。比较与写入之间不得存在无锁窗口。
- 当 `etag.supported=true` 时，PUT、PATCH、DELETE 及 Bulk 中对应子操作必须携带 `If-Match`；缺省返回 428 Precondition Required。`If-Match: *` 要求资源存在，其他值必须与强 ETag 精确匹配。
- 多个 `If-Match` 标签中任一强标签匹配即通过；弱标签、格式错误或 revision 不匹配分别返回 400 `invalidValue` 或 412 Precondition Failed。412 响应可携带最新 `ETag`，但不得执行任何写入、revision 递增、审计成功事件或 Outbox 副作用。
- Bulk 子操作独立执行相同条件语义；前序子操作已提交的结果不得因后序 412 回滚。
- 在 `etag.supported=false` 时，HTTP 条件头不构成能力承诺，但服务端仍必须使用 revision 乐观并发保护，禁止丢失更新。只有发现文档、响应头、412/428 回归及 Bulk 条件语义全部通过协议测试后，才可把 `etag.supported` 设为 `true`。

## Bulk

`POST /scim/v2/Bulk` 的能力门槛完成后必须满足：

- Discovery 宣告 `bulk.supported=true`、`maxOperations=100`、`maxPayloadSize=1048576`（1 MiB，按请求体 UTF-8 字节计，含空白）。门槛完成前必须保持 `supported=false`、两个上限为 `0`，不得宣告部分支持。
- `Operations` 中每个操作必须包含唯一 `bulkId`、`method`、`path` 与可选 `data` / `version`；仅允许 User/Group 集合或单资源路径上的 POST、PUT、PATCH、DELETE，不允许嵌套 Bulk 或 GET。
- 操作按数组顺序串行执行，每个操作独立原子提交并写自己的审计/Outbox。`bulkId` 可引用本请求中此前已创建资源的 `location`；重复 `bulkId`、未知引用、非法 method/path 必须产生对应子操作错误。
- `failOnErrors` 为可选正整数，范围 1..100；省略表示继续处理全部操作。失败数达到阈值时停止发起后续操作，不撤销已提交操作。非法值返回整个请求 400 `invalidValue`。
- 超过操作数上限返回 400 `scimType=tooMany`；超过 payload 上限在 JSON 解析前返回 413；结构非法返回 400。单个资源错误不得伪装成整个 Bulk 成功。
- Bulk 响应使用 `application/scim+json`，逐项返回 `bulkId`、HTTP `status`、`location` / ETag 或 SCIM error；被 `failOnErrors` 跳过的操作不得标记为成功。已完成处理的 Bulk 即使包含子操作错误或达到失败阈值，也返回 HTTP 200 与逐项结果；请求结构、大小或操作数门槛失败才返回整个请求错误。412 子操作遵循相同的 revision 零写入语义。
- 门槛包括路由与解析、两种数据库方言的逐操作事务、失败阈值、bulkId 解析、条件写、租户隔离、审计/Outbox、413/400 边界及完整协议回归。只有这些证据全部通过后才可宣告 `true`。

## 错误体与 scimType

| HTTP / scimType | 强制语义 |
|----------------|---------|
| 400 `invalidFilter` | filter 语法、长度、深度或属性路径非法 |
| 400 `tooMany` | count 或 Bulk 操作数超过上限 |
| 400 `invalidValue` | 属性值、sortBy/sortOrder、裁剪路径、failOnErrors 或条件头格式非法 |
| 400 `mutability` | 尝试修改不可写、只读或不可重置属性 |
| 400 `invalidPath` | PATCH path 非法或未放行 |
| 400 `noTarget` | PATCH path 目标不存在 |
| 404 | User/Group 不存在或跨租户 |
| 409 `uniqueness` | 唯一约束冲突 |
| 412 | If-Match 强校验失败；SCIM error 的 `status=412`，不伪造额外 scimType |
| 413 | Bulk payload 超过上限 |
| 415 | 不支持的请求媒体类型 |
| 428 | 条件写缺少 If-Match；SCIM error 的 `status=428` |
| 5xx | `detail="An internal error occurred"`，并返回 correlation id，不得泄露 SQL 或内部堆栈 |

4xx 可返回可操作的业务 detail；所有响应必须包含 SCIM `schemas` 与 `status`。PATCH 等批量操作的错误必须指出失败路径，但不得回显凭据、token 或跨租户标识。

## ServiceProviderConfig 与 Discovery 宣告约束

发现文档的每个能力位必须与协议执行和回归证据一致：

| 能力 | 宣告契约 |
|------|---------|
| `patch` | `supported=true`；必须支持本文定义的原子 PATCH 与错误语义 |
| `filter` | `supported=true`、`maxResults=100`；不得宣告未放行路径 |
| `sort` | `supported=true`；sortBy/sortOrder、tiebreaker 与双方言 ORDER BY 必须生效 |
| `changePassword` | 固定 `false`；密码管理只走管理面 API |
| `bulk` | 仅在 Bulk 门槛全部完成后为 `true`，并同时宣告 100 / 1048576；否则为 `false` 且两个上限为 0 |
| `etag` | 仅在 meta.version、ETag、If-Match、412/428 与 Bulk 条件语义全部生效后为 `true`；否则为 `false` |
| `authenticationSchemes` | 仅宣告 Bearer，不得宣告 Basic 或其他未执行认证方式 |
| 扩展 Schema | 仅在扩展五道门槛全部完成后宣告，且 `/Schemas` 的 mutability/returned/多值声明必须与应用投影一致 |
| 深分页 | 仅在 `OPEN-API-89` 关闭且 keyset 证据齐全后宣告无 OFFSET 深翻页 |

发现文档与能力执行的偏差必须登记 `contracts/registries/open-items.yaml` 后按关闭条件消除；不得通过删除回归、放宽错误语义或只修改宣告位掩盖偏差。

## 入站同步作业

外部 IdP/HR 系统向 GuliangIAM 推送全量/增量同步：

1. 每次同步按计划 → 执行 → 报告建模；增量游标持久化，窗口允许重叠，依赖幂等 upsert。
2. `userName` / `externalId` 双键冲突时 `externalId` 优先；冲突必须可审计，不得覆盖其他组织身份。
3. 上游拉取遇到 429/503 时指数退避，并遵守重试上限与游标提交边界。
4. 报告包含 created/updated/deactivated/skipped/failed 计数并入审计；同步写路径必须满足 PUT 完整替换、多值往返与 revision 契约。
5. 深分页拉取必须使用游标，不得依赖大 OFFSET；失败重放不得产生重复主值或破坏成员关系。

## 出站 SCIM Client

GuliangIAM 作为 SCIM Client 向下游推送身份与组变更：

- 连接器配置 CRUD 与事件订阅必须复用组织级凭据边界，不在配置响应或日志中回显 secret。
- 投递复用《design/infrastructure/outbox.md》的 Outbox/Worker，不新建投递栈。
- 定期或手动拉取下游 User/Group 与本地 expected-state 对比，产出漂移报告；分页拉取优先使用下游游标。
- `cmd/scim-reconcile` 读取 expected-state JSON，执行 `ReconcileUsers` / `ReconcileGroups`、`ListRemoteUsers` / `ListRemoteGroups` 与 `FetchAndReconcile`，写入 `scim_reconciliation_reports`；漂移退出码为 1，失败退出码为 2。
- 管理面 `GET /api/v1/reconciliation/scim-reports` 按会话组织分页读取报告；审计事件、修复动作与定时调度遵循 [ADR-030](../../adr/ADR-030-scim-outbound-jml-provisioning.md)。
- 下游 409 进入死信并记录映射冲突；下游 404 按策略重建或跳过。下游支持 ETag 时必须传递版本并处理 412，不得盲目重试覆盖。
- JML 生命周期为 joiner（入站创建即推送）、mover（部门或成员关系变更）、leaver（停用并向下游发送 `active=false`）；下游多值邮箱/电话与扩展属性必须按对端 Discovery 与 Schema 能力投放，未放行属性不得静默丢弃。

## 覆盖矩阵

| # | 维度 | 契约锚点 |
|---|------|---------|
| 1 | User/Group Schema、多值往返与 revision | §RFC 7643 Schema 映射 |
| 2 | 扩展支持门槛与未知属性拒绝 | §扩展 Schema 与未建模属性 |
| 3 | attributes / excludedAttributes 路径裁剪 | §attributes / excludedAttributes 属性路径裁剪 |
| 4 | filter 语法与白名单 | §filter |
| 5 | sort/count 与深分页游标 | §sortBy / sortOrder / count、§分页与深分页游标 |
| 6 | PUT 完整替换、不变量、PATCH/DELETE | §CRUD、PUT 完整替换与 PATCH |
| 7 | ETag / If-Match / 412 / revision | §ETag、If-Match 与 revision 并发 |
| 8 | Bulk 门槛与 failOnErrors | §Bulk |
| 9 | 错误体与 scimType | §错误体与 scimType |
| 10 | Discovery 能力一致性 | §ServiceProviderConfig 与 Discovery 宣告约束 |
| 11 | 入站同步与出站 SCIM Client | §入站同步作业、§出站 SCIM Client |
