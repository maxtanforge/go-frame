# Explicit HTTP telemetry

This optional adapter uses official `otelhttp v0.72.0` with OpenTelemetry API/SDK
`v1.47.0`, resolved from the module registry. See the official
[Go instrumentation guide](https://opentelemetry.io/docs/languages/go/instrumentation/)
and [otelhttp API](https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/http/otelhttp).

An application supplies its own tracer provider. It can optionally supply a meter
provider and propagator. The default meter is no-op and the default propagator is
W3C TraceContext without baggage; no global providers or propagators are changed.

```go
adapter, err := telemetry.New(telemetry.Options{TracerProvider: provider})
if err != nil { return err }
lg := slog.New(telemetry.LogHandler(logs.Logger().Handler()))
routes := router.New(lg, router.Options{ // import server/router
    Middleware: []func(http.Handler) http.Handler{telemetry.Route},
})
// Register business routes before serving.
svc := server.New(":3000", adapter.Handler("orders-api", routes))
client, err := httpclient.New(httpclient.Options{WrapTransport: adapter.Transport})
if err != nil { return err }
```

Wrap the entire router, outside its access logger, so the server span context is
available to all middleware and handlers. Use a constant operation name rather
than a URL/path. Outbound calls must use the request context to join that trace.
Close or completely consume response bodies to complete client spans.

`Route` bridges chi's final route template to both the server span and otelhttp's
metric labeler. Install it once inside the router, with `Adapter.Handler` outside.
For example, `/orders/123` and `/orders/456` share `http.route=/orders/{id}`;
different templates retain separate metric series. Nested routes are joined after
execution. Unmatched root requests omit the attribute; partially matched mounts
may retain a bounded `/api/*` template. There is no raw-path fallback. The middleware
preserves streaming interfaces and panic propagation, including `ErrAbortHandler`.
It records the route on a span during unwinding, but upstream otelhttp does not
record its normal completion metrics when a panic escapes the wrapped handler.

`LogHandler` adds `otel_trace_id` and `otel_span_id` for valid span contexts without
replacing the existing `trace_id` correlation field. Configure it before deriving
loggers with WithGroup; fields follow the handler's current group. Standard slog
level filtering, attributes and groups remain available. These IDs are correlation
metadata, not trusted user identity.

The HTTP span and event attribute allowlist contains only `http.request.method`,
`http.response.status_code`, `http.route` and `url.scheme`. Raw paths, client and
server addresses, user-agent strings and query data are omitted. HTTP errors
use a fixed message and status descriptions are cleared. This applies to spans
created by this adapter. Review custom telemetry, event names and exporter
configuration separately.

SDK/exporter construction, resources, sampling, flushing and shutdown belong to
the application. To flush after other resources, register the SDK provider's
Shutdown hook first so reverse-order cleanup runs it last. Keep the logging
runtime alive until App finishes. Handle failures that occur before App owns the
hooks by closing any already-created SDK/client resources in the composition root.
The adapter does not install an exporter, Collector, dashboard or signal handler.

The runnable [observability example](../../examples/infrastructure/observability/README.md) owns
explicit stdout exporters, resource attributes, sampling and bounded shutdown.
Reserve cleanup time with `app.Options.CleanupReserve` so an exhausted HTTP drain
does not consume the SDK's entire shutdown deadline. This remains a cooperative
budget; a blocking exporter or writer must support the deployment's shutdown needs.

The client transport decorator retains the privately owned base transport's
connection/time limits and cleanup. `Adapter.Transport(nil)` follows official
otelhttp behavior and uses `http.DefaultTransport`; use WrapTransport for owned
framework clients. Decorators with additional owned resources must arrange their
own lifecycle cleanup.

`adapter.TraceDependency(ctx, "sql.orders.status", fn)` 或 `adapter.TraceDependency(ctx, "cache.orders.read", fn)` 在当前请求下记录客户端跨度。将回调收到的子 context 传给数据库或缓存。名称使用固定低基数标识，禁止拼接业务 ID、SQL、缓存键或凭证。适配器仅标记失败状态，不记录错误原文。panic 会继续传播。见[依赖调用示例](../../examples/infrastructure/observability/dependencies.go)。

## 依赖调用耗时

在启动时为每个操作构造一次 `Dependency`，并发请求可以共用。将业务传入的 ctx 交给 `Run`，底层操作使用回调收到的子 context。

```go
read, err := adapter.NewDependency("sql.orders.status")
if err != nil {
    return err
}
return read.Run(ctx, func(child context.Context) error {
    return db.QueryRowContext(child, "SELECT status FROM orders WHERE id = ?", id).Scan(&status)
})
```

`sql.`、`redis.`、`cache.` 使用客户端跨度。`http.` 产生内部跨度，可涵盖响应读取与解码。实际网络请求的客户端跨度和 W3C 传播由 `Adapter.Transport` 负责。操作名后缀以小写英文字母开头，限 96 个小写字母、数字、点、下划线或连字符。合法格式不能保证低基数，操作列表必须由启动配置固定。

传入 MeterProvider 后，`Dependency.Run` 对每次实际调用记录一次 `frame.dependency.duration` 直方图，单位为秒。只含三个属性。

| 属性 | 内容 |
|---|---|
| `frame.dependency.kind` | sql、redis、cache 或 http |
| `frame.dependency.operation` | 去掉前缀的静态操作名，如 orders.status |
| `frame.dependency.outcome` | success、timeout、canceled 或 error |

开始时已取消或到期的调用不执行、不计数。以回调结果分类，优先匹配 `context.DeadlineExceeded`，再匹配 `context.Canceled`。普通错误和异常退出均记为 error，保留原错误或 panic。缓存未命中且没有错误计为成功。框架不发起重试。仅需追踪时可沿用 `TraceDependency`，该入口不记录此直方图。
