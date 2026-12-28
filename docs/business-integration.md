# 业务接入顺序

## 第一个接口

以列表为例。一个模块可以把多个方法放在同一个 Handler 中。请求、响应结构放在模块的 model 目录，存储接口由使用它的服务定义。

```go
type ListReq struct {
    router.Meta `method:"GET" path:"/list" operationId:"item.list" summary:"查询商品"`
    pagination.Input
    Keyword string `query:"keyword" input:"trim,empty=omit" v:"max=80"`
}

func routes(h *Handler, audit func(http.Handler) http.Handler) (router.Group, error) {
    root := endpoint.NewGroup("/api")
    items := root.Group("/items").Name("商品").Use(audit)
    if err := items.Bind(h.List); err != nil {
        return router.Group{}, err
    }
    return root.BuildNamed("items")
}
```

处理方法签名为 `List(context.Context, *ListReq) (ListVO, error)`。请求 `GET /api/items/v1/list?keyword=pen&current=1&size=20` 后，方法可通过 `in.Window()` 取已校验的窗口。把组加入 `router.DeclaredOptions.Groups`，需要认证时改用 `router.AuthenticatedOptions.Groups`，并提供验证器。操作 ID 是稳定标识，页面文案可以独立修改。

| 要解决的问题 | 使用位置 |
|---|---|
| 在解码前限制流量或检查请求头 | 路由组 Use / UseAt，参数是中间件函数 |
| 访问已校验的 DTO 或提前返回 | Intercept，返回值与方法签名一致，最多调用一次 next |
| 映射领域错误码 | 服务统一设置 Errors.MapError，公开文案交给应用 |
| 按接口记录操作或导出文档 | 声明 operationId，显式选择记录字段和公开操作 |

可运行的 [最小接口](../examples/basic/internal/greeting/http.go) 为保留原有 URL 显式关闭版本。新模块默认 v1。更多输入规则见 [请求解码](../http/request/README.md)。

### 一组接口的权限怎么放

同一模块的所有操作都需要管理员权限时，用 `g.RequireAuth().Use(requireAdmin)` 配置整组，再调用 `g.BindMethods(h.Create, h.Edit, h.Remove)`。需要提供普通用户可读、管理员可写的同前缀接口时，按权限分别注册。

```go
g := endpoint.NewGroup("/items").RequireAuth()
if err := g.BindMethods(h.List, h.Detail); err != nil {
    return router.Group{}, err
}
if err := g.Use(requireAdmin).BindMethods(h.Create, h.Edit, h.Remove); err != nil {
    return router.Group{}, err
}
return g.Build()
```

`Use` 影响后续绑定和之后派生的子组。若只有一个例外，使用 `g.With(requireAdmin).Bind(h.Remove)`，该策略只允许绑定一个方法。把组交给 `router.NewAuthenticated`。以同一份格式错误的请求验证处理顺序，未认证返回 401，已认证但无权限由权限中间件返回 403，通过权限检查后才由绑定层返回 400。示例中的 `requireAdmin` 是业务提供的 HTTP 中间件函数。

## 字段校验放在哪里

先用字段标签表达单字段约束。下面的详情接口只需要一个非空编号，绑定成功后直接传 `in.ID` 给 Service，无需再写 `Validate` 或 `DetailQuery`。

```go
type DetailReq struct {
    router.Meta `method:"GET" path:"/detail" operationId:"item.detail"`
    ID string `query:"id" input:"trim" v:"required" msg:"请填写商品编号"`
}
```

| 规则 | 放置位置 |
|---|---|
| 去空格、字符串转数字、空串策略 | DTO 的 `input`，多个接口行为一致时复用[组级输入规则](../http/request/README.md#为一组接口配置输入规则) |
| 非空、范围、枚举、数组元素 | [`v` 标签](../validation/tags/README.md)，如 `required,max=80`、`enum`、`dive,required`。必传且允许 0 或 false 时用 `present` |
| 起止日期顺序、至少修改一项 | DTO 的 `Validate(*validation.Context)`。跨字段比较前先用 `c.Valid` 检查参与字段，空补丁用 `c.AnyPresent` 判断 |
| 权限、状态迁移、与已存记录合并后的约束 | Service 在可信身份和当前数据下判断，必要时放进事务，覆盖非 HTTP 调用 |

`msg` 设置字段通用提示。若只想改必填文案，去掉字段上的 `msg`，在 `tags.Options.Messages` 中配置 `ID.required`，保留类型转换失败的提示。嵌套字段使用完整的 Go 字段路径。

迁移旧接口时，先比对缺失、null、空白、零值、非法类型以及多个字段同时失败的响应。字段规则先于自定义校验汇总，移动规则可能改变客户端看到的首条提示。字符串 `max` 按 Unicode 码点计数，若旧协议按 UTF-16 码元计数，应保留原长度规则。显式 `input` 会覆盖整个组级字段策略，需同时核对重复查询键和自定义转换。

## 列表与导出如何共用筛选条件

只有一个关键词时，列表方法可直接接收 `keyword` 和 `window`。筛选条件增多且需要导出时，把共同字段留在 `model/dto.go`，只给列表嵌入 `pagination.Input`。

```go
type ItemFilter struct {
    Keyword string `query:"keyword" input:"trim,empty=omit" v:"max=80"`
    Active  *bool  `query:"active"`
}

type PageReq struct {
    router.Meta `method:"GET" path:"/page" operationId:"item.page"`
    ItemFilter
    pagination.Input
}

type ExportReq struct {
    router.Meta `method:"GET" path:"/export" operationId:"item.export"`
    ItemFilter
}
```

- 列表在 Handler 调用 `w, err := in.Window()`，处理错误后将 `in.ItemFilter` 和 `w` 传给轻量模块的 Service。`Active == nil` 表示不限状态，传入 `false` 表示只查停用项。
- [分页策略](../pagination/README.md)在绑定时统一应用。Service 和仓储复用 `w`，避免取出 `Current`、`Size` 后又套用另一组默认值和上限。后台调用先处理缺省值，再通过同一 `Policy.Bind` 构造分页输入。
- 全量导出复用筛选条件和权限检查，按业务限制分批读取。导出不沿用页面的页码和每页条数。若业务要求只导出本页，则显式传入窗口。

独立领域模块可将共同字段转换为 `domain.Filter`。当两个结构的字段名、顺序、类型和可见范围完全一致，仅标签不同，可直接写 `domain.Filter(in.ItemFilter)`。需要解析业务值、裁剪字段或合并权限时逐项构造。更多取舍见[建模指南](modeling.md#什么时候需要-command-和-query)。

## 新增与编辑

同一资源的新增和编辑可以复用一组允许写入的字段。参考[请求 DTO](../examples/http/validation/dto.go) 和[请求测试](../examples/http/validation/write_test.go)，在路由组上用 `BindMethods(h.Create, h.Edit)` 选择方法。路径参数和 JSON 同时出现时，将正文字段放入 `Body`。

| 意图 | 声明和预期结果 |
|---|---|
| 新增要求显式传入开关 | 共享结构用 `optional.Field[bool]`，在新增 DTO 的嵌入处声明 `present:"Enabled"`。缺失返回 400，显式 `false` 有效。 |
| 编辑保留原值 | 只写入 `Present` 为真的字段。允许清空的字段标注 `nullable:"true"`，再用 `Null` 区分清空和赋值。用 `Context.AnyPresent` 拒绝空补丁。 |
| 新增默认优先级 | `int` 字段声明 `input:"trim,empty=omit,null=omit,accept=string" d:"10"`。省略、空白和 null 使用 10，数字 0 和字符串 "0" 都保留为 0。 |
| 指定错误提示 | `msg` 设置字段提示，`tags.Options.Messages` 按字段路径和规则细化。默认错误响应仅公开首条安全消息。 |

[日期测试](../examples/http/validation/validation_test.go)覆盖日期格式、日历有效性、默认日期和起止顺序。跨字段比较由 DTO 的 `Validate` 实现。配置组级转换前先核对[作用范围](../http/request/README.md#为一组接口配置输入规则)。

### 从请求值到写入命令

以商品为例，创建时省略启用状态可以默认启用。编辑只传备注时，即使原商品已停用也应保持停用。默认值放在创建 DTO 或创建命令构造处，避免共享字段上的 `d` 在编辑时补入值。

| 编辑请求 | 业务意图 | 写入方式 |
|---|---|---|
| `{}` | 所有字段保持原值 | 若不接受空补丁，在 DTO 校验时拒绝 |
| `{"active":false}` | 显式停用 | `Active.ValuePtr()` 保留 `false`，可传给 `SetNillableActive` |
| `{"note":null}` | 清空允许为空的备注 | 对 `nullable:"true"` 的字段检查 `Present && Null`，调用 `ClearNote()` |
| `{"note":""}` | 写入空串 | 前提是该字段允许空串且未设置 `empty=omit` |

[商品写入](../examples/database/ent/service.go)展示了 `ValuePtr()` 与显式清空的配合。缺失和 null 都会得到 nil 指针，不能仅靠指针决定是否清空。编辑起止时间等关联字段时，先在事务中读取当前记录，合并本次变化再校验。并发写入时用锁定读或版本条件保护判断依据。

旧客户端按名称筛选、新接口按数字更新时，可参考[同一状态类型的两种输入](../examples/http/validation/enum_test.go)。查询字段用 `input:"trim,empty=omit,text"` 解析名称，JSON 字段保留数字类型，两处都用 `v:"enum"`。原接口若允许整数前缀或按特定单位计算长度，应保留相应业务规则并回归错误文案。

## 装配顺序

入口持有配置、日志、连接池与后台服务，按需注入用例。简单模块可从 [`simple` 脚手架](../cmd/frame/README.md#业务模块)提供的 Service 接口开始。多个仓储需要共享一笔事务时，参考[事务消费示例](../examples/database/transactions/README.md)中的 `database.Executor`。

| 阶段 | 装配与验证 |
|---|---|
| 工程与配置 | 从 [独立模板](../templates/service/README.md) 创建业务 module；启动前运行配置检查，日志通过 app/startup 管理，环境和密钥归业务部署 |
| 数据与缓存 | 在 resource Hook 创建/探活 SQL、Redis，创建 Ent client 和审计 hook；缓存及锁借用 Redis，最后只由 pool 所有者关闭 |
| 身份与路由 | 参考 [认证示例](../examples/http/authentication/README.md)，公开接口精确声明，其余需认证；HTTP principal 转为领域 actor，操作日志 Sink 显式配置 |
| DTO 与用例 | Query/JSON/Path/Form 使用 binding；XML、Multipart 用专门入口。服务接收 context 和业务值，校验错误完整保留，HTTP 只返回首条安全消息 |
| Ent 与事务 | 参考 [Ent 示例](../examples/database/ent/README.md)，实体规则共享纯值检查；系统审计字段在 hook 中填写，写字段白名单在业务映射，跨实体写显式 WithTx |
| 回调与文件 | [协议示例](../examples/http/protocols/README.md) 和[上传示例](../examples/http/upload/README.md) 分别展示 XML 原文验签与暂存清理；公开平台回调仍必须验签，返回确认前完成必要持久化 |
| 定时任务与队列 | [background](../examples/infrastructure/background/README.md) 在启动时注册 Task/Group/schedule；处理函数归业务，锁可选，队列确认与死信由业务协议适配 |
| 停机 | 先停止新请求/调度/消息拉取，取消或等待在途业务，在预算内确认消息，随后关闭数据库、Redis 和日志；不得由借用方重复关闭连接 |

XML 使用标准 xml 标签映射和值校验；缺失/默认值规则与 JSON 不同，详见能力文档。上传文件在完整 DTO 校验前只暂存，认证和配额应先于读取。操作日志不要默认记录 XML 原文、上传字节、令牌或敏感字段。

后台任务没有 HTTP principal，应由业务显式选择系统 actor。调度器事件记录运行状态，不等同于业务审计历史。周期去重和消息幂等通常需要数据库唯一约束；租约锁不能替代持久化幂等设计。

验证业务接入时，按实际采用的能力保留少量认证与输入失败、事务提交/回滚、上传清理和后台停机的组合验收；再对实际部署的 MySQL/PG（二选一）、Redis、队列和平台回调做集成验收。仓库单元测试不会访问生产服务。业务测试不需要逐接口重复框架解码与响应机制的完整矩阵。

## 已有显式路由的接入方式

新模块优先使用上面的 DTO 路由组。已有显式路由可使用 `binding.Query`、`JSON`、`Path` 和 `JSONWithPath`，在注册时准备输入和字段规则。构造错误交给启动装配点处理。

下面是分类详情入口的完整声明示例。Category 是业务查询结果，categoryResponse 是 HTTP 表示；服务接口和主体转换函数由业务定义，框架不假定主体 ID 一定是整数。

```go
package categoryhttp

import (
    "context"
    "errors"
    "net/http"
    "strconv"
    "time"

    "github.com/maxtanforge/go-frame/http/binding"
    "github.com/maxtanforge/go-frame/http/httperror"
    "github.com/maxtanforge/go-frame/http/respond"
    "github.com/maxtanforge/go-frame/http/router"
    "github.com/maxtanforge/go-frame/validation"
    "github.com/go-chi/chi/v5"
)

type Category struct {
    ID        int64
    Name      string
    CreatedAt time.Time
}

type DetailService interface {
    Detail(context.Context, int64, int64) (Category, error)
}

var ErrCategoryNotFound = errors.New("category not found")

type ActorID func(context.Context) (int64, error)

type categoryPath struct {
    ID string `path:"categoryId" v:"required"`
}

type categoryResponse struct {
    ID        int64              `json:"id,string"`
    Name      string             `json:"name"`
    CreatedAt respond.MillisTime `json:"createdAt"`
}

func Routes(service DetailService, actorID ActorID) ([]router.Route, error) {
    if service == nil || actorID == nil {
        return nil, errors.New("category HTTP: service and actor resolver required")
    }
    return router.Collect("category", router.Route{
        Method: http.MethodGet, Path: "/api/v1/categories/{categoryId}",
    }.Bind(binding.Path(
        func(ctx context.Context, in *categoryPath) (*categoryResponse, error) {
            id, err := strconv.ParseInt(in.ID, 10, 64)
            if err != nil || id <= 0 || strconv.FormatInt(id, 10) != in.ID {
                return nil, &validation.FieldError{
                    Field: "categoryId", Rule: validation.RuleFormat,
                }
            }
            actor, err := actorID(ctx)
            if err != nil {
                return nil, err
            }
            result, err := service.Detail(ctx, actor, id)
            if err != nil {
                return nil, err // 未识别的原因保留内部诊断，不公开原文
            }
            return &categoryResponse{
                ID: result.ID, Name: result.Name,
                CreatedAt: respond.MillisTime(result.CreatedAt),
            }, nil
        },
        binding.Options{MapError: categoryError, PathParams: func(r *http.Request) map[string]string {
            return map[string]string{"categoryId": chi.URLParam(r, "categoryId")}
        }},
    )))
}

func categoryError(err error) error {
    if errors.Is(err, ErrCategoryNotFound) {
        return &httperror.Error{
            Status: http.StatusNotFound, Code: 3001,
            Message: "分类不存在", Err: err,
        }
    }
    return err
}
```

示例对“规范正整数 ID”有业务要求，因此路径先保留原始字符串，再拒绝 `01`、`+1` 等格式。若业务只要求正整数，可使用 int64 路径字段配合 v:"gt=0"。框架的整数解码不能代替业务的规范字符串协议。

需要让格式错误与其他字段诊断一起收集时，可以使用已有的 DTO 自定义校验，而不新增全局校验规则：

```go
func (p categoryPath) Validate(c *validation.Context) {
    if !c.Valid("ID") {
        return
    }
    id, err := strconv.ParseInt(p.ID, 10, 64)
    if err != nil || id <= 0 || strconv.FormatInt(id, 10) != p.ID {
        c.Add("ID", "format", "分类 ID 格式不正确")
    }
}
```

这个方法是前面路径格式分支的可选放置方式：采用后，回调只做字符串到业务 ID 的转换并处理转换错误，不再重复格式规则。Context 使用 Go 字段名 ID，框架将其映射为外部 categoryId。多个业务入口需要同一政策时，可共享业务纯值函数；是否需要新的框架标量转换能力，要另外证明收益。

Routes 返回的声明由组合根交给认证路由装配；actorID 从已验证 context 映射业务主体，转换失败返回错误。Service 仍负责分类存在性、账本权限与业务状态，不能把 v 标签当作授权。示例为独立编译把声明集中在一个包；实际工程的实体和领域错误定义在业务包，HTTP 适配引用它们，业务不反向导入 HTTP 包。示例没有数据库实现，也没有改变 ledger 的现有接口。

已有的显式路由可以继续使用 `Route.Bind` 和 `router.Collect`，参考[事务示例](../examples/database/transactions/README.md)。新模块使用 [DTO Meta 路由组](../examples/applications/api/internal/category/router.go)。两个入口都需要在启动时检查注册错误。

`Collect` 与 `NewAuthenticated` 会拒绝同方法下等价模式的覆盖，例如 `/categories/{id}` 与 `/categories/{name}`；模块分别构造后，合并声明仍须交给 `NewAuthenticated` 检查。不同方法、不同正则及静态路径重叠保留 chi 匹配规则；检查不判断任意正则的交集，也不替代业务权限审查。

JSON 创建入口采用相同模式：独立请求 DTO → 显式业务命令 → Service → 响应 DTO。PATCH 用 optional.Field 保留三态，规则与目录示例见[建模指南](modeling.md)。完整可运行的创建、查询、PATCH 和删除参考 [Ent HTTP 示例](../examples/database/ent/http.go)。

需要将业务类型与 HTTP 完全隔离时，参考[分类业务契约示例](../examples/applications/api/README.md)：领域 ID 解析、权限和状态规则在业务包，路径和 PATCH DTO 在适配包，已知领域错误在适配边界映射，未知存储原因保留内部诊断。PATCH 的省略、null、空字符串分别转换为保持、清空、设置，不能直接用 `*string` 丢失三态。错误映射使用 `errors.Is`，不按文本识别数据库错误；取消和超时保持原有 context 原因。

同一模块的类型化入口可复用 `binding.Options{MapError: httpError}`。回调直接返回业务错误，binding 只对这些错误调用 mapper；输入解码、字段校验和构造错误不经过它，取消与 deadline 错误保持原语义。mapper 返回 nil 不能吞掉失败；映射没有保留原始 cause 时，binding 会补足 cause。低层 Prepared / Adapter 流程仍在业务阶段显式调用本模块的映射函数。

### 专有协议保留明确的处理次序

| 场景 | 当前使用方式 |
|---|---|
| 单一路径、查询或 JSON 输入 | binding.Path / Query / JSON |
| 路径与 JSON，校验成功后再执行业务 | binding.JSONWithPath，字段错误可合并 |
| 路径解析后、正文失败前就要设置审计资源 | 显式 Prepared / Adapter 流程；JSONWithPath 的业务回调不会在正文失败时运行 |
| 路径与查询组合 | binding.PathWithQuery，路径和查询使用独立 DTO，按来源顺序合并字段错误 |
| 同步、识别、流式或平台回调 | 按协议组合低层工具，保留错误码、验签、限额与提交顺序 |

经过 HTTP 契约测试的分类创建参考见 [业务示例](../examples/applications/api/README.md)：注册时准备路径与正文规则，有效父路径先设置 book 资源，正文或业务失败保留它，创建成功才切换到 category。仅挂载审计元数据不能代替 recorder.Middleware；资源设置错误应明确处理。记录 HTTP 执行过程不代表数据库事务提交或审计持久化。

同一入口只设置一个字段校验所有者。binding 已组合解码和标签校验，不在回调中重复 Validate；低层 Decode 与业务规则的职责以对应 API 文档为准。自定义 DTO 校验、原始格式规则和跨字段约束迁移时需单独核对。

Prepared JSON 使用声明式字段绑定，不能假定会执行 DTO 的自定义 UnmarshalJSON。旧入口通过它检查业务协议或返回特定错误码时，应保留兼容流程，或明确迁移到 DTO 自定义校验 / Service 并验证失败顺序。DTO 默认忽略未声明字段。原接口要求拒绝多余字段时，在 `binding.Options.Limits` 设置 `request.Options{RejectUnknown: true}`。JSON 重复键、UTF-8、根 null 与资源限制也应逐项对照当前业务契约，不能仅凭“严格 JSON”名称判定两种入口完全等价。

## 数据访问与缓存接入

数据访问使用业务生成的 Ent 客户端或显式 SQL Executor，不把业务查询藏在资源门面中。下面的入口已经存在，按用例选择即可：

| 需求 | 可运行参考 | 业务需要明确的内容 |
|---|---|---|
| 查询与过滤 | [Ent Service.Find / List](../examples/database/ent/service.go) | 原生 predicate、权限与可见范围；HTTP 响应由适配层选择公开字段 |
| 分页与排序 | 同一示例的 NewSorter / QueryPage | 排序字段用白名单。按更新时间倒序时追加唯一 ID 作为次排序键。需要一致快照时明确事务隔离级别。 |
| 分页响应 | [单值转换](../pagination/README.md#转换记录) | `pagination.MapValues(page, model.NewItemVO)` 保留分页信息，调用方仍须处理返回的 error。转换可能失败时继续用 `pagination.Map`。 |
| 部分列查询 | [Ent 投影分页](../database/ent/README.md#查询组合与投影) | `QueryPageSelect` 只给记录查询增加投影，VO 只读取已选择的列。分页和导出复用同一份权限范围和筛选条件。 |
| PATCH | 同一示例的 Service.Patch | 省略保持、null 清空、零值写入；仅显式声明的字段参与更新 |
| 跨操作事务 | 同一示例的 Create / Patch / Delete 与 writeEvent | 所有写入使用 tx 或 tx.Client()，不能在回调中改用根客户端 |
| 错误分类 | 同一示例的 ErrorClassifier 与 mapNotFound | 业务决定公开代码；原始 cause 保留，未知存储错误不能伪装成输入错误 |
| 原始 SQL | [frame 双写示例](../examples/database/transactions/README.md)、[records 存储](../examples/database/sql/internal/sqlstore/store.go) | 参数化、显式 Executor、Rows 关闭与扫描错误；事务不通过 context 自动传播 |

事务成功后才能使关联缓存失效；缓存删除失败不意味着数据库事务可以回滚。需要可靠跨副本失效时，由业务选择持久化事件或其他一致性机制。SQL 事务不会覆盖 Redis 写入，也不自动提供跨存储原子性。

缓存接线与业务键、TTL 和故障政策见 [cache 业务用法](../cache/README.md#业务键与失败政策)。已有 [toolkit.Cached](../examples/infrastructure/toolkit/coordination.go) 展示显式读穿透，缓存后端错误和回填失败直接返回，不自动降级。需要回源优先的业务应自行声明并观察降级政策。

## 前端和 API 共用端口

用 [`site.New`](../http/site/README.md) 将 `/api` 及其子路径交给 API 处理器。保留未知 API 的 404 和错误方法的 405，避免把错误请求送到页面入口。若认证或来源检查包装了声明式路由器，显式传入 `Match: routes.MatchesPath`，让前缀外的探针也走 API。使用原生处理器时可传入自己的精确匹配函数。

[同仓示例](../examples/applications/portal/README.md)展示了静态资源与开发代理。上线前分别检查页面、缺失资源、`/readyz`、未知 API 和 WebSocket 握手。预压缩资源选择、缓存策略与页面回退由站点处理器负责。WebSocket 来源校验与连接排空由服务负责。

## 从真实业务边界选择组合

v0.2.2 新增的两个[业务示例](../examples/applications/api/README.md)不默认挂载到分类服务，
可以通过测试独立运行，并被 `scripts/consumer` 复制到仓库外重新验收：

| 场景 | 可执行参考 | 需要保留的业务契约 |
| --- | --- | --- |
| 档案更新 | [profile](../examples/applications/api/internal/profile/README.md) | 每次检查操作者与目标用户；授权依赖失败不能当成无权；嵌套 PATCH 保留字段存在性；档案与变更记录一起提交 |
| 强类型下游调用 | 同一示例的 upstream 适配 | 凭据按请求取得；区分传输、状态、协议与业务拒绝；完整调用结果覆盖正文读取、解码和业务信封校验 |
| 设备同步 | [devicesync](../examples/applications/api/internal/devicesync/README.md) | 先持久化再调度；已接收不等于完成；失败重放使用原事件 ID；接收端原子幂等由业务确认 |
| 后台准入与停机 | 同一示例的 worker 适配 | 有界提交，不为每次请求先建 goroutine；关闭准入后在预算内排空，超时取消；未完成工作从持久化状态恢复 |

出站阶段判断使用 `errors.As` 获取 `httpclient.OperationError`；响应超限使用
`errors.Is(err, httpclient.ErrResponseTooLarge)`。HTTP 状态仍使用 `StatusError`。
这些 API 从 v0.2.2 起提供，接入前确认业务所锁定版本；业务 code 和是否重试仍由客户端适配定义。
避免按错误文本判断，也不要将上游完整响应或解包后的敏感原因直接返回给用户。

设备示例没有自动补偿调度器。上线前由业务补齐重放退避、公平性、保留期限及告警，
并验证真实数据库和远端幂等协议。SQL mock 和进程内恢复测试不代表这些外部契约已经成立。

## 业务测试与框架信任边界

| 测试对象 | 所有者 |
|---|---|
| 通用解码、标签执行、响应封装、错误映射和认证路由机制 | frame；业务采用这些入口后不逐接口重演 |
| 金额、日期、权限、状态机、幂等、并发和跨存储事务 | 业务 Service / 值规则与必要的数据库集成测试 |
| 哪些 PATCH 字段能清空、必填零值、ID 协议、自定义 DTO 规则 | 业务输入契约；集中表驱动测试，不必全部启动 HTTP 服务 |
| 公开端点名单、操作 action/resource、身份映射与模块是否挂载 | 应用装配契约；少量集中检查与代表性 HTTP 冒烟 |

HTTP 或 route 测试文件名不代表测试多余。例如注销命令是否私有、状态能力端点是否公开，是业务的授权配置，框架无法知道正确名单。业务自己实现的输入兼容层也仍需验证，直到被框架能力替换并确认语义一致。


## 先跑完整接入链路

[Ent 综合示例](../examples/database/ent/README.md) 在同一组业务端点组合默认认证、DTO、Ent 事务、
身份审计、操作日志和路由指标。专项示例仍供按需选择组件。系统任务应显式提供系统 actor，
HTTP 身份不能作为后台默认身份；用例不必引入令牌或 HTTP 类型。

独立工程可通过 [`frame new`](../cmd/frame/README.md) 生成。手工复制模板时同步调整 module 和导入路径，并核对框架版本。
先检查代码和部署配置，再由业务工程解析依赖。
开发重启和配置检查见 [开发指南](development.md)，开发工具见 [CLI](../cmd/frame/README.md)。

使用 AI 编写业务时，按[AI coding 指南](ai-coding.md)选择对应版本的 API 与示例，
明确接口语义，再用业务测试验证。需要导出接口时，从已注册的路由中选择公开操作。
