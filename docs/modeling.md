# Schema、入参校验与数据库映射

先按用例选择输入和输出类型，再决定是否引入独立的 `domain` 包。以下分工也适用于直接使用 SQL 的项目。选择 Ent 时，Schema、生成客户端和数据迁移由业务工程维护。

## 什么时候需要 Command 和 Query

普通 CRUD 从 `router.go`、`handler.go`、`service.go` 和 `model/` 开始。请求 DTO 放 `model/dto.go`，响应 VO 放 `model/vo.go`。需要持久化时再引入仓储实现。`Command` 和 `Query` 都是 Go 参数类型，无须为每个接口单独建类型或文件。

| 场景 | 建议传给 Service 的输入 | 何时拆分 |
|---|---|---|
| 详情、删除、改名 | `id` 或 `id, name` | ID 需要业务校验时可使用具名类型 |
| 仅由 HTTP 调用的简单写入 | 少量参数，或 DTO 中可直接复用的一组可写字段 | 新增有默认值、编辑要保留原值或清空字段时，分别表达创建与修改意图 |
| 普通列表 | 筛选值和已绑定的 `pagination.Window` | 列表与导出共享筛选条件时提取 `Filter`，分页窗口只传给列表 |
| 审批、跨模块写入 | 表达业务动作的 `Command` | 同一操作由 HTTP、任务或消息触发时，各入口构造同一命令 |
| 多条件报表、异步导出 | 经过解析的日期、金额等组成的 `Query` | 任务需要保存或重放查询条件时，独立维护可持久化的业务字段 |

同一轻量模块内，只有一个 HTTP 入口且输入含义完全一致时，Service 可以直接接收已校验的 DTO。参数很少时直接传值更简单。[默认脚手架](../cmd/frame/README.md#业务模块)的新增只收名称，删除只收 ID，列表只收窗口。若 `ToCommand` 或 `ToQuery` 只复制字段，先检查两边可见范围和默认值是否一致，再决定能否省去转换。

已有独立 `domain` 包时，由 Handler 或 DTO 方法把输入转换成业务值，保持 `domain` 不导入 HTTP 模型。命令和查询可以与使用它的用例同放在 `service.go`，增多后再拆文件。操作者、租户和最终可见范围由服务端确定。即使字段名相同，也不要从请求直接填入这些值。

具体写法见[字段校验](business-integration.md#字段校验放在哪里)和[列表与导出](business-integration.md#列表与导出如何共用筛选条件)。

## 职责划分

| 结构 | 维护内容 |
|---|---|
| 业务 ent/schema | 字段、列类型、索引、关系、字段值校验和公共 Mixin |
| Ent 生成代码 | 实体、类型安全谓词、Create/Update/Query、事务客户端 |
| 创建/PATCH DTO | 客户端可写字段、必填与缺省/null 语义 |
| 响应 DTO | 公开字段白名单、字符串 ID、毫秒时间 |
| 业务 migrations | 经审查的版本化 SQL，部署时显式执行 |

集中维护存储模型，不意味着所有接口共用一个实体。数据库 NOT NULL 不等于 PATCH 必填；JSON 名称也不决定数据库写权限。字段值规则可抽成业务小包，由 Schema Validate 和 DTO Validate 共用，完整例子见 [productvalue](../examples/database/ent/internal/productvalue/rules.go)。请求由 binding 的 d/v/label 声明和 Validate(*validation.Context) 校验；DTO 用 validation.Check 绑定纯值规则的相对 Issue，Ent 直接 .Validate 同一函数。[Ent 模块生成](../cmd/frame/README.md#从-ent-生成模块)只针对指定读写字段生成 DTO 与 Set/Clear 代码。公开文档仍由已注册的路由生成。

## 业务 Entity、VO 与 DTO

同一个模块按业务语义组织类型，文件位置可随模块规模调整。

| 类型 | 用途 | 建议位置 |
|---|---|---|
| Ent 实体 | 数据库字段、关联和查询对象 | 业务工程的 `internal/ent`，保持生成器布局 |
| 业务实体 | 有身份和生命周期的 Category、Book、Transaction 等模型 | 轻量模块用 `model/entity.go`，领域模块用 `domain/entity.go` |
| VO（Value Object） | 金额、记账日等无独立身份的业务值及规则 | 单域的 `value.go`；跨域确实复用时建立业务值包 |
| 命令、查询条件 | 按需定义的业务输入 | 先与用例同文件，需要时拆出 `command.go` / `query.go` |
| 查询投影 | 详情、统计等用例需要的字段组合 | `query_result.go`，简单模块可留在 model.go |
| 请求、响应 DTO | HTTP 字段、输入状态和公开输出表示 | 所属功能的 `model/dto.go` / `model/vo.go` |

本表的 Value Object 指业务值对象。示例中的 `XxxVO` 指响应视图，放在功能内的 `model/vo.go`。请求 DTO 与响应 VO 只携带协议需要的字段。

下面是[分类模块](../examples/applications/api/internal/category/handler.go)的例子。它需要复用业务规则、校验资源归属并在事务中更新记录，因此使用独立的 `domain` 包。

```text
internal/category/
  router.go         # 绑定方法、访问策略和操作审计
  handler.go        # 可信主体、业务命令与输出映射
  errors.go         # 公开错误映射
  audit.go          # 创建前记录已校验的父资源
  model/
    dto.go          # router.Meta、来源与输入校验
    vo.go           # 允许公开的响应字段
  domain/
    id.go           # 规范正整数 ID
    entity.go       # 模块的主实体 Entity
    command.go      # 编辑命令 PatchCommand 与字段变更
    service.go      # 详情与编辑
    catalog.go      # 新增、列表与删除
    repository.go   # 用例依赖的存储接口
  store/            # Ent 持久化与事务
```

仓储接口跟随使用它的用例，具体实现放入 `store`。轻量模块使用 `model.Entity`，领域模块使用 `domain.Entity`。选择其中一处维护业务实体即可。分类模块的 [domain.Entity](../examples/applications/api/internal/category/domain/entity.go) 保留所有者和系统标记，供用例检查权限与状态。Handler 通过 `model.CategoryVO` 明确选择公开字段。

业务不变量应保护非 HTTP 调用。比如交易金额的精度和范围，除了请求格式检查，Service 从同步、AI 或后台任务接收值时也必须得到相同保护。可复用纯值规则或值对象，但不能只依赖 HTTP 的 v 标签；构造函数也需要明确 Go 零值的有效性。交易正金额、余额、统计汇总和预算阈值未必共享同一个范围，不宜合并为万能 Money。

PATCH 从 DTO 转成业务命令时必须保留语义。普通 *T 只有两种状态，不能同时表示省略、null 和具体值；只有业务明确将 null 与某个零值视为相同操作时才能合并。否则保留 optional.Field 或明确 Set/Clear。响应白名单采用显式转换，避免把 PasswordHash、内部凭据或未来新增的 Ent 字段暴露出去。

[分类编辑](../examples/applications/api/internal/category/handler.go)将 `optional.Field` 映射为带 Set 和 Clear 的命令。业务用例校验名称、状态与所有权。[仓储契约](../examples/applications/api/internal/category/domain/repository.go)要求载入、授权和写入在同一原子操作中完成。


## 模型复用与转换

遇到重复字段时，先看数据含义和可见范围，再看 Go 类型。创建与完整替换可以共用相同的输入组，局部更新要区分缺省、null 和具体值。列表和详情可共享公开摘要，将邮箱、证件等受限信息留在各自的构造函数里。

| 情况 | 建议 |
|---|---|
| 单一入口，接口和用例需要完全相同的数据 | 直接传值，避免仅为逐字段复制增加一层类型 |
| 多个输入共享可写字段，或多个 VO 共享公开字段 | 提取小结构，组合时只复用字段和标签。带路径的请求可以将输入组放在 `Body` |
| 类型独立，字段名称、顺序、类型和嵌入方式相同 | 直接使用 `Change(input)`，由 Go 编译器检查布局，结构体标签可以不同 |
| 只需要来源的一部分字段，类型完全相同 | 以独立的目标结构调用 [convert.To 或 Slice](../convert/README.md)，异名字段用目标标签 `convert:"TeamName"` 选取。数据库列名仍归 SQL 或 Ent 所有 |
| 枚举、可空状态、时间、脱敏、关联查询和授权 | 显式处理。可以先转换公共部分，再组装受限字段。值快照需要自行复制引用数据 |

[会员目录](../examples/applications/modelreuse/model.go)展示了输入组合与公开字段选择。[Ent 商品接口](../examples/database/ent/http.go)注册路由时用 `convert.Prepare` 检查类型，复用同一个函数转换单条与分页记录。映射从已查询的对象读取，不能推断 Ent 是否实际查询了某一列，仓储仍要核对 SELECT 清单。

## Entity、模型与 DTO 的转换配方

固定字段在所属模块显式映射。新增数据库列时，接口不会自动公开该列，写入范围也由业务明确选择。[分类编辑](../examples/applications/api/internal/category/handler.go)和 [Ent 商品更新](../examples/database/ent/service.go)各提供一种写法。

| 跳点 | 所在文件 | 命名 | 固定规则 |
|---|---|---|---|
| Ent 实体 → 业务模型 | `store` 私有函数 | `snapshot` | 返回独立值快照，不共享实体指针；nullable 列转值 + 布尔（`*string` → `Note` + `HasNote`）；数字 ID 经值对象构造函数 |
| 请求 DTO → 业务输入 | Handler 或请求 DTO 方法 | 直接传值，复杂写入可用 `ToCreate`、`ToPatch` | 绑定层解析一次。创建时补默认值，编辑时保留字段存在性 |
| 业务模型 → 响应 DTO | Handler 私有函数或 `model/vo.go` | `public`、`NewDetailVO` | 只选择公开字段。单值函数用 `pagination.MapValues(page, model.NewDetailVO)`，返回错误的函数或 `convert.Prepare` 的结果用 `pagination.Map` |

### 带状态的局部更新

用 [`frame module --style domain --patch`](../cmd/frame/README.md#局部更新) 生成可运行测试的模块。`domain.Status` 定义固定状态，DTO 用 `v:"enum"` 复用 `Status.EnumValues`，业务用例校验非 HTTP 调用。VO 选择公开状态名称，只有显示需要的字典映射留在输出端。多种业务共享同一个数字时，按各自的流程含义选择名称。

创建时可以使用 `r.Status.ValueOr(domain.Enabled)`。编辑时使用 `r.Body.Status.ValuePtr()`，省略状态就不改它。可空备注另用 `ClearNote` 表示显式 null，空串仍是有效值。已声明的可写字段交给 Ent 的 Set、SetNillable 或 Clear 方法。字段名和列名的对应关系由业务 Schema 定义。

若要验证合并后的区间，锁定当前记录、读取未修改一端、校验并写入必须在同一事务内进行，也可以用带版本条件的更新检测冲突。`entdb.WithTx` 负责事务收尾，行锁由业务查询显式选择。参考[分类更新](../examples/applications/api/internal/category/store/store.go)和[事务入口](../database/ent/README.md)。

## 开发流程

业务项目中安装锁定版本的官方生成工具：

```sh
go get -tool entgo.io/ent/cmd/ent@v0.14.6
go tool ent new Product
```

ent/generate.go：

```go
package ent

//go:generate go tool ent generate --feature sql/lock ./schema
```

修改 Schema 后运行 `go generate ./ent`，提交生成代码。工具与运行时共享 go.mod 的同一 Ent 版本，不需要全局安装。Frame 不把业务的 Schema 或生成客户端放进框架包。

```go
func (Product) Mixin() []ent.Mixin {
    return []ent.Mixin{entdb.IDMixin{}, entdb.AuditMixin{}}
}
```

推荐 PostgreSQL。在入口创建连接池，使用 `entdb.New(pool.SQLDB(), entdb.Options{Dialect: "postgres"})` 构造 driver，交给业务生成包的 `ent.NewClient(ent.Driver(driver))`。随后为使用完整 Mixin 的实体安装 `NewMutationHook`，注入雪花 ID、Actor resolver 和可选时钟。完整代码见 [main.go](../examples/database/ent/main.go)；无反射 DI 或全局单例。

## PATCH、事务与分页

`optional.Field[T]` 保留缺省、null 和值三态。在服务中使用 Ent 的 `SetPrice(0)`、`SetActive(false)`、`ClearNote()`，不会遗漏零值。请求 DTO 不声明系统字段，客户端多传这些字段时默认忽略，ID 和审计信息由服务端决定。非 HTTP 调用通过 tags.Prepared.Validate 校验显式构造的 DTO（无法恢复请求缺失信息），数据库唯一约束和业务状态仍需单独处理。

业务使用 `entdb.WithTx(ctx, client.Tx, func(tx *ent.Tx) error { ... })` 收敛事务收尾逻辑，仍然使用原生 Ent Tx。事务中只使用 tx 客户端；不能假定根客户端或 Frame SQL WithTx 会自动加入。回调/取消错误与回滚错误合并，提交失败不自动重试。示例将商品写入和事件写入放在同一事务，证明事件失败时不会残留商品变更。

分页使用 `pagination.NewWindow` 和 `entdb.QueryPage`，从同一尚未分页的过滤查询克隆 Count 和列表，返回强类型 Page，无记录输出 []，五字段契约保持不变。不计总数使用 QuerySlice。通过 `entdb.NewSorter` 将公开别名映射到具体 Ent 排序 option，并追加唯一 tie-breaker。COUNT 与列表默认不保证同一快照；确有一致性需求时业务选择隔离级别。具体边界见 [CRUD 配套工具](../database/ent/README.md#crud-配套工具)。

ForUpdate/ForShare 或自定义 SQL modifier 查询必须直接执行原生 builder，再组装 Page/Slice；当前 Ent Clone 不保留这些设置，不能传给分页辅助函数。示例 PATCH 保留事务内的直接行锁查询。

`entdb.ErrorClassifier` 接收业务生成包的错误判定函数，区分不存在、校验、约束及明确识别的唯一冲突。框架不解析错误文本、不绑定 HTTP 响应；取消/超时优先。Service/HTTP 显式处理业务错误并保留底层原因，未知数据库错误不自动公开。

## 审计、输出和迁移

Product 使用 IDMixin + AuditMixin；ProductEvent 使用 IDMixin + CreatedMixin，仅存创建元数据。NewAuditHook 在根客户端一次注册，通过生成 mutation 接口识别标准 Mixin，默认从 Principal context 自动填充操作者 ID、名称和 UTC 毫秒时间，无需配置表名。NewIDHook 是独立 ID 策略；不同策略可按实体装配。显式 AuditFull/AuditCreateOnly 与 NewMutationHook 适用于已知字段结构。CreatedMixin 不禁止整行更新/删除，事件不可变策略由业务落实。

Hook 写入 UTC 毫秒时间与完整 actor kind/ID。身份由业务显式传入，认证服务可用 `database/audit/principal.FromContext`；系统任务显式提供 system actor。行上的审计字段不等于操作日志或审计历史，历史事件由业务决定和写入。Hook 最后注册于 runtime hooks，后续 schema hook 不覆盖系统字段。原生 SQL 和 upsert 冲突更新不承诺自动审计。CreateBulk 按 mutation 填充；事务客户端继承启动时装配的 hooks，数据与元数据一起提交/回滚。

响应显式转换为 `respond.MillisTime`，ID 为十进制字符串；不要直接序列化生成实体并依赖未来字段永远不变。

Schema 变更和数据库迁移是两个步骤。初始版本化 SQL 在 [migrations](../examples/database/ent/migrations)，由业务迁移工具记录和应用；后续可采用 Atlas 生成增量迁移，审查后在部署阶段执行。服务启动不自动调用 Schema.Create。MySQL/PostgreSQL 虽共享 Schema，具体列类型、约束和迁移仍需要各自验证。

[Ent 适配能力与限制](../database/ent/README.md) · [完整商品示例](../examples/database/ent/README.md)
