# Explicit business transactions

This package demonstrates a business service depending on its own narrow `Transactions` and `ProductStore` interfaces. Startup supplies a `SQLTransactions` adapter around its owned SQL pool; repositories borrow `database.Executor`. The product insert and event insert share one SQL transaction. The HTTP adapter maps tagged DTOs to plain business commands and maps business errors at the transport boundary.

The example separates responsibilities by file:

- `service.go`: business commands, capability interfaces and service rules.
- `http.go`: transport DTOs, typed handlers and explicit response mapping.
- `routes.go`: explicit route declarations with authentication and operation policy.
- `meta.go`: an HTTP startup scanning prototype for comparison, not a framework API.
- `sql_repository.go`: SQL data access through the borrowed executor.
- `service_test.go`: transaction and HTTP integration checks without remote resources.

```go
service := transactionexample.Service{
    Transactions: transactionexample.SQLTransactions{DB: db},
    Store: transactionexample.SQLRepository{},
}
routes, err := transactionexample.Routes(service, listProducts)
if err != nil { return err }
httpRouter, err := router.NewAuthenticated(log, router.AuthenticatedOptions{
    Routes: routes,
    Verifier: verifier,
})
if err != nil { return err }
// Supply httpRouter to the startup-owned HTTP server.
```

`db` is an existing startup-owned resource. The example does not connect to remote resources, migrate schemas or create tables. SQL uses MySQL placeholders; adapt queries to the application's dialect. Product and event tables are application schema, not framework models.

For listing, `ListHandler` accepts a business function and a router path extractor. It uses `binding.PathWithQuery` to map a category path and pagination query to `ListQuery`. `Routes` supplies chi extraction and collects construction errors once. Both endpoints remain protected by default; configure `verifier` using the application's authentication implementation. Binding validates DTOs once; `Service.Create` independently protects its business invariants for non-HTTP callers.

The declaration keeps business policy visible:

```go
return router.Collect("products",
    router.Route{
        Method: "POST", Path: "/products",
        Operation: operationhttp.Metadata{Action: "product.create"},
    }.Bind(CreateHandler(service)),
)
```

`CreateHandler` returns `(http.Handler, error)`, so its result feeds directly into `Bind`. A bad schema stops startup and retains its cause alongside the module, method and path. The business application tests its rules, DTO mappings and selected authorization policies; generic decoding and route mechanism tests belong to Frame.

`CreateHandler` supplies its `productError` function through `binding.Options.MapError`.
Its callback returns the business error directly; binding applies the module mapper
only to callback failures and keeps the original cause. Input validation errors and
context cancellation do not pass through the mapper.

Keep these files within a business feature such as `internal/product/`; avoid global `dto`, `vo` and `entity` directories. `createDTO` and `productResponse` describe HTTP contracts. `CreateCommand`, `ListQuery` and `Product` describe business inputs and outputs without transport or persistence tags. When a domain requires money, a canonical identifier or a state transition, add a value type with a constructor and business invariants in that feature. Do not create an empty VO layer solely to rename DTOs. Persistence records or generated Ent entities stay with the store and are mapped at its boundary. Larger features can split commands and models into separate files without changing package dependencies.

`MetaRoutes` declares the same two endpoints using factory fields with tags. It scans only during startup and builds the same typed handlers; no reflection runs while handling requests. Tests compare policy declarations and execute both paths. The prototype requires factory closures, tag parsing and signature checks, so it does not presently reduce complexity enough to replace `Routes`. It does not scan arbitrary methods, expose unannotated dependencies, or define a gRPC entry point. Keep the explicit declaration as the primary example until more business cases justify a broader Meta contract.

Existing code can continue passing `db.SQLDB()` to query repositories or Ent's SQL driver. Existing Ent clients keep their native `client.Tx(ctx)` / `tx.Commit()` / `tx.Rollback()` APIs; an Ent transaction must explicitly pass its transaction client to Ent repositories. The SQL executor callback is intended for standard SQL repositories, not as an adapter for Ent transactions.

Native Redis integration stays explicit:

```go
// cachePool is explicitly injected by startup.
cacheClient := cachePool.Client
value, err := cacheClient.Get(ctx, cacheKey).Result()
```

A SQL transaction does not make Redis updates atomic. The application decides when and how to refresh cache data.

For fixed-window counting, startup can inject a prepared counter into the business capability that needs it:

```go
counter, err := redis.NewWindowCounter(cachePool.Client, redis.CounterOptions{
    Namespace: "ledger.write-quota.v1",
})
if err != nil { return err }
count, err := counter.Increment(ctx, actorKey, time.Minute)
if err != nil { return err } // The business decides its dependency-failure policy.
if count.Count > limit {
    return ErrQuotaExceeded // Application-defined error; no framework quota decision.
}
```

Here `redis` is `redis`, and `cachePool` is an existing startup-owned pool created with retries disabled. The counter borrows its native single-node client. Use a dedicated namespace and never write unrelated values into it. New keys receive expiration atomically; subsequent increments preserve the original window, and valid old counters missing TTL receive an expiration. A lost response has an unknown outcome: do not automatically repeat an increment. An SQL transaction cannot roll it back. Cluster/Sentinel failover and cross-resource transactions are outside this helper's contract.

Run `go test ./examples/transactions`. Tests check that successful commands commit both writes, a failed event insert rolls back, invalid business commands begin no transaction, and typed HTTP adapters map DTOs and responses correctly. Startup closes all borrowed resources; frame has no Close method.

## 跨模块共享事务

[Checkout](checkout.go) 在同一 SQL 事务中调用 orders.End 和 delivery.Enqueue。两个模块只接受 *sql.Tx，根连接池不能传入。状态更新必须命中一行，任意目标写入失败都会回滚。业务表按事件和接收者建组合唯一键，提交后再扫描未完成的目标并调用 Deliver。接收端仍要按同一键去重。

[回归](checkout_test.go) 使用 SQL mock 检查冲突、回滚、提交及跳过已成功的目标。另见 [设备事件](../business/internal/devicesync/README.md) 的重启重放与排空。真实数据库并发和崩溃恢复需在业务库验证。

[独立 SQLite 测试](sqlitetest/checkout_test.go) 在文件库上固定另一条读取连接，核对写入冲突时的整体回滚、成功提交和并发竞争。运行方式见[验证说明](../../docs/verification.md)。

`CheckoutInTx` 借用外层事务，`CheckoutAndSignal` 在提交成功后才唤醒工作线程。唤醒失败时非空事件 ID 表示已提交，应单独处理通知。

[CheckoutOnce](replay.go) 使用 SQLite 唯一约束，在一个事务内保存按调用人和请求号区分的处理记录、订单状态变更及待投递目标。同一内容重放返回原事件 ID，不同内容返回冲突。接入前必须完成身份、权限和内容校验。示例按接收者顺序比较请求，其他数据库需调整语法、隔离级别和并发处理。

[ExportActive](export.go) 以唯一 ID 进行游标分批查询。`go -C examples/transactions/sqlitetest test ./... -count=10` 可运行以上提交、重放和遍历验证。

[SQL 适配器](sql_repository.go) 使用 sqllog.New 包装回调中的 tx。[Ent 边界测试](sqlitetest/ent_test.go) 在独立连接上复查回滚结果，验证误用根客户端的写入会独立提交。
