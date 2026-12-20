# 用请求 DTO 声明路由

`endpoint` 在启动时检查显式传入的控制器指针或方法。一个模块通常保留 router.go、handler.go 和 model 下的 dto.go、vo.go。存储接口留给业务用例，具体实现放 store。可运行接线见 [portal](../../examples/portal/main.go)。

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

- 子组在创建时复制父配置，先配父组再建子组。`Version("v2")` 或 `WithoutVersion()` 修改默认版本。单个 DTO 可声明 `version:"v2"` 或 `version:"-"`。接入旧接口先核对 URL。
- `Use(permission, audit)` 按进入顺序执行标准 HTTP 函数。`UseAt(router.Matched, fn)` 在认证之前执行，此时没有可信用户。`With(fn).Bind(h.Export)` 只影响指定方法，避免再对整个控制器重复 Bind。`Public()` 只给单个固定路径使用。`WithAccess(check)` 独立验证指定资源。
- `Intercept` 在绑定与校验成功后运行。首个拦截器在最外层。可以提前返回，也可以同步调用一次 next，传递原 context 或其子 context。返回值须符合方法声明。重复执行方法会失败。
- 直接在字段声明 query、form 或 json。路径参数写 `ID string `path:"id"`` 并在路由使用 `/{id}`。同时有 JSON 时把其他字段放在未标注的值结构体 `Body` 下，请求体仍直接发送该对象。不要在路径和请求体重复声明 ID。多段上传、XML 和已有复杂自定义绑定走显式适配器。
- `Binding` 使用 binding.Options 中的 Limits 和 Validation。路径来自 chi，错误映射统一配置在 router.Options.Errors。设置 PathParams 或 MapError 将导致启动失败。
- 仅返回 error 默认成功包络，可声明 `status:"204"`。下载返回 `(respond.File, error)`。`Policies()` 的 Contract 包含接口标识、分组、版本、参数来源、类型、校验、缺省值、转换和响应说明。元数据不含请求值，默认值和摘要应可公开。用 [openapi.Generate](../openapi/README.md) 从已编译的目录生成 JSON。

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
