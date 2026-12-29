# 用请求 DTO 声明路由

编译 JSON 参数时，路由清单和 OpenAPI 共用 `null` 判定。`null=omit` 按字段缺失处理，可触发默认值。默认值本身不代表字段能直接接收 `null`。可在[服务模板](../../templates/service/README.md#离线检查接口)中用 `api routes check` 检查装配结果。

`endpoint` 在启动时检查显式传入的控制器指针或方法。一个模块通常保留 router.go、handler.go 和 model 下的 dto.go、vo.go。存储接口留给业务用例，具体实现放 store。可运行接线见 [portal](../../examples/applications/portal/internal/report/router.go)。

```go
type PageReq struct {
    router.Meta `method:"GET" path:"/page" operationId:"user.page" summary:"用户列表" tags:"用户"`
    pagination.Input
}

func register(h *Handler, permission func(http.Handler) http.Handler) (router.Group, error) {
    root := endpoint.NewGroup("/system")
    users := root.Group("/user").Name("用户").RequireAuth().Use(permission)
    if err := users.Bind(h); err != nil {
        return router.Group{}, err
    }
    return root.Build()
}
```

Handler 的导出方法形如 `Page(context.Context, *PageReq) (PageVO, error)`。上述路径为 `GET /system/user/v1/page`。将构建结果放进 `router.AuthenticatedOptions.Groups`。匿名服务选择 `router.NewDeclared`，它拒绝带认证要求的路由。

| 作用范围 | 写法 | 生效时机 |
|---|---|---|
| 当前组 | `g.RequireAuth()`、`g.Binding(...)`、`g.Use(...)` | 影响该组后续绑定和之后创建的子组 |
| 子组 | `child := g.Group("/items")` | 创建时复制配置，之后独立修改 |
| 单个方法 | `g.With().RejectUnknown()`、`g.Public()`、`g.WithAccess(...)` | 只绑定一次，其他方法沿用原组设置 |

认证组中的公开例外应从未要求认证的父组派生。同一声明同时设置公开和强制认证会导致启动失败。

- 子组在创建时复制父配置，先配父组再建子组。`Version("v2")` 或 `WithoutVersion()` 修改默认版本。单个 DTO 可声明 `version:"v2"` 或 `version:"-"`。接入旧接口先核对 URL。
- `Use(permission, audit)` 按进入顺序执行标准 HTTP 函数。`UseAt(router.Matched, fn)` 在认证之前执行，此时没有可信用户。`With(fn).Bind(h.Export)` 只影响指定方法，避免再对整个控制器重复 Bind。`Public()` 只给单个固定路径使用。`WithAccess(check)` 独立验证指定资源。
- `Intercept` 在绑定与校验成功后运行。首个拦截器在最外层。可以提前返回，也可以同步调用一次 next，传递原 context 或其子 context。返回值须符合方法声明。重复执行方法会失败。
- 直接在字段声明 query、form 或 json。路径参数写 `ID string `path:"id"`` 并在路由使用 `/{id}`。同时有 JSON 时把其他字段放在未标注的值结构体 `Body` 下，请求体仍直接发送该对象。不要在路径和请求体重复声明 ID。多段上传使用 `WithMultipart`。XML 和已有复杂自定义绑定走显式适配器。
- `Binding` 按项覆盖当前组的输入和校验设置。零值继承已有配置，校验消息按键覆盖，显式空 map 清除继承的消息。`WithInput` 整体替换选择函数，`WithInput(nil)` 只清除继承的选择函数。路径来自 chi，错误映射统一配置在 router.Options.Errors。设置 PathParams 或 MapError 将导致启动失败。
- 仅返回 error 默认成功包络，可声明 `status:"204"`。若提交前已到请求截止时间，返回 504。下载返回 `(respond.File, error)` 或 `(respond.GeneratedFile, error)`。`Policies()` 的 Contract 包含接口标识、分组、版本、参数来源、类型、校验、缺省值、转换和响应说明。元数据不含请求值，默认值和摘要应可公开。用 [openapi.Generate](../openapi/README.md) 从已编译的目录生成 JSON。

`With().Operation(operationhttp.Metadata{Action:"legacy.create"}).Bind(h.Create)` 可单独保留旧审计动作。未显式给出的 Action 和 Description 分别继承 operationId 和 summary。Contract.Envelope 表示是否使用响应信封，RequestType 与 ResponseType 提供进程内类型供文档适配，序列化目录时跳过这两个反射类型。

## 分组分页

```go
type ListReq struct {
    router.Meta `method:"GET" path:"/list" operationId:"item.list" summary:"商品列表"`
    pagination.Input
}

items := root.Group("/items").Pagination(pagination.Policy{
    DefaultSize: 50,
    Limits: pagination.Limits{MaxSize: 2000, MaxOffset: 100_000},
})
if err := items.Bind(handler.List); err != nil {
    return err
}
```

处理方法通过 `req.Window()` 取已校验的窗口。子组继承创建时的策略，兄弟组互不影响。`Binding` 中显式提供的非零分页策略会覆盖已有值。无效配置在启动阶段返回错误。`Contract.Pagination` 和参数说明反映实际限制。

`api.Describe("item.list")` 按显式选择生成[对外描述](../router/README.md)。完整 `Policies()` 留在进程内。

## 分页用例适配

当查询函数的签名为 `func(context.Context, F, pagination.Window) (pagination.Page[A], error)` 时，处理方法可以直接返回以下调用的结果。

```go
return endpoint.PageValues(ctx, q.Input, q.filter(), search, choice)
```

`PageValues` 接收单值函数 `func(A) B`，`Page` 接收可能失败的 `func(A) (B, error)`，例如 [convert.Prepare](../../convert/README.md) 的结果。两者返回 `(*pagination.Page[B], error)`，保留分页统计和顺序。输入必须已经绑定，窗口被修改、回调缺失或请求取消时不执行查询。`q.filter()` 作为 Go 实参会提前求值，适合纯字段转换。把权限检查、数据库访问等操作留在查询函数中。

查询后、逐条转换前调用 `page.Validate(window)`。错页、页大小不符、记录超限、总数为负或页数错误返回 `pagination.ErrInvalid`。查询错误、转换错误和取消都不返回部分记录。

按实际查询设置 `Group.Pagination` 的最大偏移量，尤其要保留旧 Handler 中额外的限制。查询函数仍负责授权、排序、事务与计数。已有整页结果时继续使用 [pagination.Map](../../pagination/README.md#转换记录)。见[会员列表和下拉选项](../../examples/applications/modelreuse/directory.go)。

## 共用前缀的多个模块

推荐模块接收同一个根组，分别注册子组，启动处调用一次 `Build()`。各模块独立创建 `NewGroup("/api")` 时，可分别调用 `BuildNamed("students")`、`BuildNamed("orders")`，将结果放入同一个 Groups 列表。标识限 1 到 128 个 ASCII 字母、数字、点、下划线或短横线。它不改变 URL 或 Name 展示名。方法路径和操作 ID 仍需唯一。

匿名字段组的来源参与启动检查，path 字段直接放在请求结构体上。已有流返回 `respond.File`，按需生成返回 `respond.GeneratedFile`。两种都按值返回。内部类型错误与文件写出错误不会交给业务 MapError。

## 输入来源和拦截器返回值

| 请求 | 字段声明 | 运行行为 |
|---|---|---|
| GET 或 HEAD | `query:"status"` | 默认从查询串取值，嵌入结构的 json 名称也可作为查询名称 |
| 普通 JSON | `json:"status"` | 默认忽略未声明的键，已声明字段按标签转换和校验 |
| 路径加正文 | 顶层 `ID string` 标 path，另有未标注的 Body 值结构 | Body 直接对应 JSON 对象。内部字段只写 query 或 form 会导致注册失败 |
| 可省略且有默认值 | `Name *string` 配合 `d:"ok" v:"required"` | 省略取默认值，显式 null 返回 400 |
| 日期默认值 | `Since time.Time` 配合 `input:"time=date" d:"2026-01-01"` | 按声明格式检查并在缺失时填入，详见[报表历史示例](../../examples/http/validation/validation_test.go) |

查询、JSON 和表单文本都[默认忽略多传字段](../request/README.md#多传字段)。要防止客户端拼错报表筛选条件，可[只对该接口启用严格模式](../../examples/http/validation/validation_test.go)。

```go
if err := g.With().RejectUnknown().Bind(h.History); err != nil {
    return err
}
```

`g.RejectUnknown()` 作用于随后注册的接口及此后创建的子组。`With()` 让设置仅作用于一个方法。两种写法都保留组级转换、请求大小限制、自定义消息和校验预算。要为严格组中的个别接口恢复宽松模式，使用 `g.With().Binding(binding.Options{Limits: request.Options{IgnoreUnknown: true}})`。

路径与查询、表单或 JSON 同时存在字段问题时，路径优先。HTTP 只展示首条安全消息，错误观察器可读取完整问题列表。解析失败、媒体类型不支持、大小超限或取消会终止处理，保留对应错误。

拦截器提前返回时，值类型必须符合方法签名。返回 int、bool 或值结构体的方法收到无类型 nil 会产生 contract 错误。需要可空响应时请在返回类型中明确表达。

## 复用组级输入策略

将 [request.Options.WithInput](../request/README.md#为一组接口配置输入规则) 的返回值放入 `binding.Options.Limits`，在父组设置 `Binding` 后创建子组。公开性和中间件一致的一组方法可直接 `g.Bind(&controller{})`，只发现带 `router.Meta` 的方法。单独配置的方法不要再由同一控制器重复注册。示例见 [portal](../../examples/applications/portal/internal/report/router.go)。

## 文件上传

```go
type Attach struct {
    router.Meta `method:"POST" path:"/{id}/attach" operationId:"document.attach"`
    ID int64 `path:"id"`
    Title string `form:"title" input:"trim" v:"required"`
}

upload := g.WithMultipart(privateDir, request.MultipartOptions{
    FileFields: []string{"file"}, MaxFiles: 1, MaxFileBytes: 4 << 20,
})
if err := upload.Bind(h.Attach); err != nil {
    return err
}
```

方法签名为 `Attach(context.Context, *Attach, []binding.StagedFile) (VO, error)`，也可以只返回 error。`WithMultipart` 只作用于选中的方法。支持路径参数和普通 form 字段，不合并 URL 查询。只收文件时 DTO 可仅嵌入 Meta。普通字段与文件字段重名会在启动时失败。

框架按请求限额流式暂存文件，完整解码并校验路径、表单后再执行拦截器和方法。`FileFields` 限定允许的文件键，`MaxFiles` 限制整个请求的文件总数。`FileLimits` 可按字段限制数量，实际内容检查与持久化由方法负责。使用应用提供的私有目录，临时文件随同步调用结束清理。不要把临时路径交给异步任务。完整接线见 [AttachmentRoutes](../../examples/http/upload/upload.go)。

## 新增和编辑共用字段

```go
type ReportFields struct {
    Name    optional.Field[string] `json:"name" label:"报表名称" input:"trim" v:"required,max=80"`
    Enabled optional.Field[bool]   `json:"enabled" label:"启用状态"`
    Rank    optional.Field[int]    `json:"rank" input:"accept=string" v:"gte=0"`
    Note    optional.Field[string] `json:"note" nullable:"true"`
}

type CreateReport struct {
    router.Meta  `method:"POST" path:"/create" operationId:"reports.create"`
    ReportFields `present:"Name,Enabled"`
    Priority int `json:"priority" label:"优先级" input:"trim,empty=omit,null=omit,accept=string" d:"10" v:"gte=0,lte=100"`
}

type EditReport struct {
    router.Meta `method:"PATCH" path:"/{id}" operationId:"reports.edit"`
    ID   int `path:"id" v:"gt=0"`
    Body ReportFields
}
```

新增要求提交名称和启用状态，允许 `false`。全量编辑可在嵌入字段上复用同一份 `present` 声明。局部编辑只检查实际提交的字段，路径 ID 由单独的 `path` 字段提供。空对象是否可用由 DTO 的 `Validate` 决定。业务代码根据 `Present` 和 `Null` 选择要写的列。

`Priority` 缺失、传空白或 null 时取 10，传 `"0"` 时取 0。共享的 `Rank` 可以在新增时通过 `in.Rank.ValueOr(10)` 读取缺省值，编辑时不要对未传的字段写入默认值。`ValueOr` 的后备值由业务提供，不参加 DTO 的规则校验。

在路由组上用 `g.BindMethods(h.Create, h.Edit)` 只注册列出的方法。任一方法无效会使整棵树构建失败。需要自动收集控制器中的全部 Meta 方法时用 `g.Bind(h)`。`Public`、`With`、`WithAccess` 与 `WithMultipart` 只接受单方法注册。

参见[新增和编辑测试](../../examples/http/validation/write_test.go)，包含 HTTP 400 的 message、自定义字段提示、默认参数、空更新和 OpenAPI 必填项。

上例中 `ReportFields` 只复用字段与标签，跨字段校验由外层 DTO 负责。若共享类型实现了 `Validate(*validation.Context)`，请改用具名字段。匿名嵌入会在注册时被拒绝，JSON 标签不会改变 Go 的方法提升规则。

## 日期和时间范围

```go
type ReportPeriod struct {
    router.Meta `method:"POST" path:"/period" operationId:"report.period"`
    Start time.Time `json:"start" input:"time=date" v:"present" label:"开始日期"`
    End   time.Time `json:"end" input:"time=date" v:"present" label:"结束日期"`
}

func (q *ReportPeriod) Validate(c *validation.Context) {
    if c.Valid("Start") && c.Valid("End") && q.End.Before(q.Start) {
        c.Add("End", "validation", "结束日期不能早于开始日期")
    }
}
```

`present` 要求传入非 null 的日期。`time=date` 解析年月日，拒绝不存在的日期。日期相同允许通过。若允许省略并填默认日期，把该字段的 `v:"present"` 换为 `d:"2026-01-01"`。见[日期范围和错误提示](../../examples/http/validation/validation_test.go)。

字段上声明 `msg:"请指定启用状态"` 可覆盖该字段的默认提示。要区分未传和格式错误，用 `tags.Options.Messages` 分别指定 `Start.present` 和 `Start.type`。批量请求支持 `Rows[].Name.required`。编辑时可用 `c.AnyPresent("Body.Name", "Body.Note")` 判断是否至少提交了一个可写字段。

## 路由组配置边界

`Public()`、`With(...)`、`WithAccess(...)`、`WithMultipart(...)` 生成单方法配置，同一配置及其派生副本只能绑定一次。重复绑定会使根组构建失败。多个方法共享策略时使用 `Group` 与 `Use`。

```go
poll := root.Group("/poll").AccessLog(router.RouteLog{
    QuietSuccess: true,
    SlowThreshold: time.Second,
})
```

这组接口只省略快速成功的访问日志。组设置按创建时复制，新的 `AccessLog` 调用替换之前的组设置。阈值为零继承路由器的慢请求阈值，负值会使注册失败。操作审计和指标保持独立。
