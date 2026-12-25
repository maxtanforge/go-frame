# 横切基础能力装配

本示例为无其他消费者的基础能力提供真实调用点,全部参与 `go build ./...` 编译验证;除
Redis 依赖项外均在测试中真实运行。

| 能力 | 入口 | 说明 |
|---|---|---|
| 进程内缓存 | `NewMemoryCache` / `Cached` | 有界 LRU + TTL,读穿透助手与来源无关(`cache.Store`) |
| JSON 缓存 | `GetCachedJSON` / `SetCachedJSON` | 值按 JSON 序列化;命中但无法解码时仍返回命中,序列化超限在写入前拒绝 |
| Redis 缓存 | `NewRedisCache` | 借用既有客户端,使用 toolkit 命名空间;构造期不连接 |
| Redis 租约锁 | `NewRedisLocker` / `WithLease` | 借用客户端;失锁取消业务 context,释放错误与业务错误一并返回 |
| 固定窗口计数 | `NewRateLimiter` / `Hit` | 借用连接池的客户端;错误代表结果未知,不要盲目重试 |
| 并发准入 | `NewLimiter` / `TryEnter` / `Occupancy` | 执行与等待数量分别不超过 capacity;`TryEnter` 不排队,占用数只用于观测 |
| 共享执行预算 | `NewBudget` / `RunBudgeted` / `StopBudget` / `AbortBudget` / `BudgetLoad` | 运行与等待都有上限,超出立即返回 ErrOverloaded;所有者在停机时关闭 |
| 有序批处理 | `MapOrdered` | 固定 worker,结果保持输入顺序,首个错误取消剩余工作 |
| 定时任务 | `NewPlanner` / `EventLogger` | 显式注册、显式观察;Run 阻塞到 Shutdown,不隐式启动 |
| 出站 HTTP | `NewFetcher` / `GetJSON` / `Fetch` / `CloseFetcher` | 自有客户端;JSON 调用映射非 2xx,Fetch 读取并关闭原始响应体 |
| 中间件直用 | `NewHTTP` | 裸 chi 上直接装配 trace 关联、访问日志与协作 deadline,不经 router.New |
| HTTP 准入 | `NewAdmission` | 处理期间占位,等待有上限,过载返回 503;探针挂在该中间件之外 |
| 响应适配 | `NewHTTP` 内 `respond.Adapter` | 直接消费 HTTP 响应能力包;`respond.WithMessage` 自定义成功文案 |

## 边界

- Redis 缓存、租约锁和固定窗口计数只构造不连接:真实交互由 `cache/redis`、`lock/redis`、`redis`
  的包测试与显式开启的集成测试覆盖;示例不内嵌 Redis。
- `Cached` 不做 singleflight:并发未命中会各自加载,击穿防护由业务决定(见路线图 E2)。
- 业务域键、TTL、回源与失效政策见 [cache 用法](../../../cache/README.md#业务键与失败政策)。Cached 在缓存读取、来源加载或回填失败时返回错误；成功更新权威来源后如何失效由业务决定。
- `WithLease` 的一次 Acquire 不等待(wait=false);需要排队等待时由调用方设置 context
  预算并传 wait=true。
- `NewBudget` 要求 workers 为正数。执行位和等待位各有 workers 个，全部占满后调用立即返回 ErrOverloaded。需要排队时由业务
  决定重试策略。`RunBudgeted` 在调用方 goroutine 执行,回调必须响应 context。
- `GetJSON` 与 `Fetch` 不做重试;http 仅可能透明重放其认为可重放的请求。`Fetch` 不跟随重定向,
  3xx 按非 2xx 报告。原始响应最多接受 1 MiB，超过限制返回 `httpclient.ErrResponseTooLarge`，调用方不会收到截断内容。

## 组合

```go
handler, err := toolkit.NewHTTP(logger, func(_ context.Context, e middleware.RequestEvent) {
    metrics.Observe(e.Route, e.MetricMethod, e.Status, e.Duration)
})
if err != nil { return err }
planner, err := toolkit.NewPlanner(jobs, toolkit.EventLogger(logger))
// scheduler 作为 app.Service 交给应用生命周期,见 background 示例
```
