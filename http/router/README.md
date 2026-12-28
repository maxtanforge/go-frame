# HTTP router

**新接口**　从 [DTO 路由组](../endpoint/README.md) 开始，调用 Bind 和 Build 后把组交给 NewDeclared 或 NewAuthenticated。前者用于公开服务，后者统一认证。已有原生处理器和特殊协议可继续通过 Route 或底层 chi 路由接入。每条请求链只挂载一次框架路由器。保留 `Route` 的完整声明，直接调用 `Route.Handler` 会跳过路由器装配的认证与中间件。

`Parameter.Required()` 判断省略字段是否会被拒绝。三态字段缺失时只执行 `present`，即使前面有 `omitempty` 也一样。普通字段按规则顺序判断，`dive` 之后的规则只约束元素。


For typed business handlers, use `Route{Method, Path, Public, Operation}.Bind(...)`
with the `(http.Handler, error)` returned by binding, then call
`Collect(module, declarations...)`. Collection checks declarations before
returning a route list; a failure returns no list and retains the original cause
with module/method/path context. Feed the list into `NewAuthenticated` at startup.
See the [business example](../../examples/database/transactions/README.md).
`Bind` rejects a route whose `Handler` is already set. `Collect` and
`NewAuthenticated` reject exact method/path duplicates and declarations that
overwrite an equivalent chi pattern, such as `GET /items/{id}` and
`GET /items/{name}`. The startup check also covers routes combined from multiple
modules. Different methods, distinct regular expressions and static/parameter
overlaps retain chi's matching rules; the check does not prove that arbitrary
regular expressions are disjoint. Built-in health-route conflicts are checked by
`NewAuthenticated`. Direct registration on `New` follows chi's own behavior.

`router.New(logger, router.Options{})` returns a chi router with trace IDs,
access logging, panic recovery, cooperative request deadlines, and `/healthz`
and `/readyz` endpoints. Register routes before starting the server and keep
the route tree immutable while serving.

追踪 ID 生成和错误回调都在请求超时与访问统计范围内。生成失败时按实际响应状态触发一次 `OnRequest`。初始化期间的 panic 使用路由日志器记录原因和堆栈；`http.ErrAbortHandler` 保留传输中止语义，完成事件标记为 aborted。

```go
import (
    "net/http"

    "github.com/maxtanforge/go-frame/http/server"
    "github.com/maxtanforge/go-frame/http/router"
)

r := router.New(nil, router.Options{})
r.Get("/example", func(w http.ResponseWriter, r *http.Request) {
    w.WriteHeader(http.StatusNoContent)
})
srv := server.New("127.0.0.1:8080", r)
```

`Timeout` defaults to 30 seconds; a negative value disables it for streaming.
Handlers must honor their request context. Supply `Health` for dependency
readiness checks; without a checker, both `/healthz` and `/readyz` fail closed
with 503 rather than reporting a fabricated healthy state. `DisableHealthMount`
skips both endpoints when external probing owns liveness; `NewAuthenticated`
then also omits them from its startup catalog. `OnRequest` observes
completion synchronously and must support
concurrent calls. `Middleware` appends application middleware, while
authentication should be attached to the appropriate chi route groups.

`Options.RedactPath` 可在路由分发前按请求选择路径保护，例如 `func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/reset/") }`。包含路径凭证的服务也可以统一返回 `true`，使所有访问记录使用路由模板。

The router does not trust forwarded IP headers. It renders framework error
envelopes for unmatched routes, unsupported methods and recoverable handler
panics. A 405 response includes allowed methods for the effective routing path,
including path normalization and mounted chi subrouters. Normalization middleware
must itself support its placement in the route tree; the router does not replay
middleware when computing allowed methods.
Methods are matched literally: a route declared with GET answers HEAD with 405
and `Allow: GET`, so declare GET and HEAD separately when both are needed, as the
built-in health endpoints do. `NewAuthenticated` rejects some matched requests
before routing, for lack of a credential; access logs and metrics still attribute
them to the matched route instead of `<unmatched>`.
After a response has been committed, a panic aborts the transport rather
than appending an error envelope to a partial stream.

This package owns HTTP composition; `http/server` owns the listener, TLS and shutdown.

Choose one framework router per request path: `NewAuthenticated` already includes
`New`'s trace, access log, recovery, deadline and health boundary. Supply all shared
settings through `AuthenticatedOptions.Router`, including Timeout, Health, Trace
and OnRequest. Mounting it inside another `router.New` repeats these wrappers:
the shorter deadline wins, two access events are emitted and trace IDs may differ.
Use a plain `chi.NewRouter()` parent only when a mount prefix is needed. When auth
depends on started resources, build the complete authenticated router in an app
composition Hook and register its HTTP service with `Group.Add` before Run.

`NewAuthenticated` can be mounted under a chi parent. Declare policies relative
to this router; authentication and operation metadata use its actual matched
route, while handlers retain the original URL. Unmatched routes and newly added
routes remain protected. Encoded or noncanonical URLs never receive a public
exemption. Application middleware must not rewrite the target after authentication.
`NewAuthenticated` protects built-in health routes by default and warns at startup
when any GET/HEAD probe remains protected. For unauthenticated infrastructure
probes, explicitly list all required method/path pairs in `PublicEndpoints`;
otherwise supply credentials or use `DisableHealthMount` with external probing.
GET and HEAD are separate policy entries.
Applications using another router can depend on `http/server` directly without
importing chi or framework response middleware.

Trace generator typed-nil values are treated as absent and use the default Snowflake generator.
默认情况下，trace ID 生成失败会记录原始错误，并向仍可响应的请求返回通用 JSON 500。使用 `trace.WithErrorWriter` 可自行处理原始错误。
The outer recovery boundary covers trace generator/error-observer panics before
business handling and returns a generic 500; no internal panic text is exposed.
追踪初始化失败时，完成事件允许没有关联 ID。
Inner recovery remains inside the deadline middleware so handler timeouts and
already-committed response aborts retain their existing behavior. Standalone
`trace.Middleware` consumers must provide their own recovery boundary.

v0.1.3支持 `AuthenticatedOptions.Middleware`、`Groups[].Middleware`
和 `Route.Middleware` 三层声明。`Group{Name, Routes}` 的路径显式填写；分组不会增加前缀。
每条有效链按应用、分组、路由的声明顺序执行，同阶段可用 `Before/After` 引用名称调整顺序。
重名、缺失引用、跨阶段引用、循环依赖、nil wrapper/返回值在启动时失败。
wrapper 构造时发生 panic 也会阻止启动，错误标明中间件名称；error 类型的 panic 保留原始原因，
可用 errors.Is/As 检查，其他 panic 值不写入错误文本。声明路由的构造错误同时保留方法和路径。
chi 在首次挂载路由或调用 With/Group 等触发链构造的操作时构造中间件链。
若关闭内置健康路由且初始声明为空，构造会延后到这些操作；
这时失败通过携带构造错误的 panic 终止当前操作，调用方应中止启动，不应继续使用该路由器。

认证服务可由 feature 返回 endpoint 路由组或 Route.Bind/Collect 声明，bootstrap 汇总后通过
NewAuthenticated 的 Routes/Groups 一次编译，在开始服务前完成注册。这样公开策略、
操作元数据、命名阶段和启动目录共享同一份声明。直接补注册与原生 With/Group/Mount
保留给需要自行组合的入口；后补路由不进入启动目录，完整阶段能力以声明路由为准。

执行顺序为 `Response → Matched → 认证与 Check → AuthenticatedPhase → BeforeHandler → handler`，
返回顺序相反。公开接口也执行认证后阶段，但可能没有 Principal；业务应明确身份要求。
`router.Policy(ctx)` 返回匹配策略的独立副本。声明路由的 `BeforeHandler` 可以读取 chi params，
并包围 DTO 绑定、校验和响应输出。内置健康及后续直接注册路由仅应用全局阶段，
其 BeforeHandler 位于 chi 分发前；需要完整阶段能力的业务路由应通过 Routes/Groups 声明。
未匹配请求不执行这些命名阶段；需要观察所有请求时使用原有 `Router.Middleware`。

`Response` 包围匹配路由的认证失败、业务失败及可恢复 panic，可设置响应头并在 next 返回后收尾。
它不自动缓存或改写响应正文，文件下载、SSE、流式响应保留原有协议。自定义 ResponseWriter
包装器应提供 `Unwrap() http.ResponseWriter`，或正确保留需要的可选接口。
修改 DTO 返回值使用 [binding.Intercept](../binding/README.md)，在序列化前执行。
外层中间件不能通过 context 反向取得内层新增 Principal；框架完成日志通过请求观测状态保留身份。

匹配后的中间件不得修改 Method、URL.Path、URL.RawPath 或 chi RoutePath 再调用 next；
框架在分发及声明 handler 前检查，违规则终止执行并返回错误。
301/302 等重定向照常通过 `http.Redirect(w, r, location, status)` 返回，不再调用 next，
无需改写请求路径。确需路径规范化时，在挂载父路由、进入认证路由前完成。

## DTO 路由与目录

新模块可用 [endpoint](../endpoint/README.md) 批量绑定显式标记的方法。`NewDeclared` 和 `NewAuthenticated` 复用同一套声明编译，前者不提供认证。`Policies` 返回独立快照，Execution 按进入顺序列出中间件名称、作用域、阶段。`Policy(ctx)` 取得当前声明，`Label(ctx, key)` 读取业务静态标签，标签不会授予权限。`MatchesPath` 只匹配路径。

`Group` 及 `Route` 可直接传 Middleware 函数声明，同阶段用 Before 和 After 指定已有名称。不存在的依赖、跨阶段引用和环均拒绝启动。`RequireAuth` 不能和公开豁免或独立资源策略并用。

### 公开接口说明

`Declared.Describe` 和 `Authenticated.Describe` 按给定的 operationId 顺序返回独立的 `[]Description`。空列表不选择任何接口。未知、空字符串或重复 ID 整体报错。标识最长 128 字节，可含 ASCII 字母、数字、点、下划线和短横线。摘要上限 512 字节。

```go
descriptions, err := api.Describe("item.list", "item.detail")
if err != nil {
    return err
}
```

描述包含方法、路径模板、版本、摘要、标签、访问模式、参数名和来源、可空及默认值标记、分页策略与响应状态等。只选择允许公开的接口，并审查其静态标题和标签。不会输出默认值原文、校验参数、反射类型、业务标签、中间件或审计配置。访问模式为 `public`、`authenticated` 或 `resource`。该方法不挂载 HTTP 路由。生成 OpenAPI JSON 请用 [openapi.Generate](../openapi/README.md)。`Contract.BodySource` 描述请求体来源，`Contract.IgnoreUnknown` 描述查询、JSON 或表单文本的未知字段策略。路径始终精确匹配，`Parameter.WireType` 和 `Parameter.StringEncoded` 仅在进程内提供，后者标记 JSON 的 `,string` 编码。

`Parameter.Required()` 表示内置规则会否拒绝省略字段。路径总是必填，present 要求传入非 null。可选字段的 required 只约束有效输入。dive 后的规则属于元素。手工编写的多字段业务校验仍由服务端执行。

## 健康探针日志

内置 `/healthz` 与 `/readyz` 的 GET、HEAD 成功完成时默认省略访问日志和操作记录。挂在前缀下仍生效，`OnRequest` 和指标照常执行。达到慢请求阈值的探针仍保留访问日志。未认证、服务不可用、取消、超时或中止的请求保留原有记录。认证策略独立配置，公开探针时同时声明 GET 和 HEAD。

排查探针时设置 `router.Options{LogHealth: true}` 并关闭两处 `QuietHealth`。保留旧开关用于独立中间件和自定义挂载，显式静默优先。关闭内置挂载后，同名业务路径默认照常记录。

上传契约的 `BodySource` 为 `multipart`。普通表单参数来源为 `form`，文件参数来源为 `file`。`Parameter.Multiple` 和 `ParameterDescription.Multiple` 表示文件字段允许重复，目录不携带临时路径。

`Options.AccessLog` 接受 [middleware.AccessPolicy](../middleware/README.md#成功请求的访问日志策略)。按模板过滤与采样只影响成功访问日志，达到慢请求阈值时仍保留。操作审计独立处理。`Parameter.MinFiles` 与 `MaxFiles` 记录上传键声明的上下限，0 表示没有为该键另设限制。

`router.RouteLog` 由 `endpoint.Group.AccessLog` 写入路由契约，匹配请求时传递给访问日志。`QuietSuccess` 静默该组的快速成功请求，正的 `SlowThreshold` 替换路由器阈值。该配置不出现在公开的 OpenAPI 文档中。
