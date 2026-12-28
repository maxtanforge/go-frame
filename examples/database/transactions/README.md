# 业务事务、订单结算与重放

本目录有两条可独立阅读的路径。商品示例展示 HTTP 到 SQL 的调用链。订单示例展示跨模块共享事务、提交后通知和重放。

| 想验证的行为 | 从框架根目录运行 |
|---|---|
| 商品创建、路由、事务提交与回滚、投递去重 | `go test ./examples/database/transactions -count=1` |
| SQLite 文件库并发、订单重放、游标分批读取和 Ent 事务边界 | `go -C examples/database/transactions/sqlitetest test ./... -count=1` |

第二条命令针对独立 Go 模块。两组测试都不需要连接外部数据库。上线前仍需验证所选数据库方言、并发写入和故障恢复。

## 商品创建与列表

[业务服务](service.go)只依赖 `Transactions` 和 `ProductStore`。入口持有连接池，向服务注入 [SQL 适配器](sql_repository.go)。创建商品前校验业务命令，写入商品与事件共用一个事务。适配器用 `sqllog.New` 包装当前事务，仓储只在回调期间借用 `database.Executor`。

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
// 将 httpRouter 传给由启动入口持有的 HTTP 服务。
```

上面的 `db`、`listProducts`、`log` 和 `verifier` 由业务入口提供。[路由声明](routes.go)中的两条路由默认都需要认证。

| 接口 | [HTTP 适配](http.go) |
|---|---|
| `POST /products` | `CreateHandler` 将请求映射为 `CreateCommand`。`binding.Options.MapError` 映射回调错误，保留原始原因。输入校验错误和请求取消不经过业务映射 |
| `GET /categories/{category}/products` | `ListHandler` 使用 `binding.PathWithQuery` 合并分类路径与查询字段，将 `ListQuery` 传给业务函数 |

[MetaRoutes](meta_test.go) 仅在测试中演示启动期扫描工厂字段，与 [Routes](routes.go) 的显式声明对照。新模块使用公开的 [endpoint.Group 与 router.Meta](../../../http/endpoint/README.md)。

## 跨模块共享事务

[Checkout](checkout.go) 在一个 SQL 事务中调用 [orders.End](internal/orders/orders.go) 和 [delivery.Enqueue](internal/delivery/outbox.go)。两者只接受 `*sql.Tx`。订单状态更新必须命中一行，任一接收目标写入失败都会回滚。

| 场景 | 应用如何处理 |
|---|---|
| 已有外层事务 | 调用 `CheckoutInTx`，把错误返回事务所有者，由它决定提交或回滚 |
| 提交后通知 | `CheckoutAndSignal` 在提交成功后才唤醒工作线程。唤醒失败且事件 ID 非空表示事务已提交，只重试通知 |
| 接收者重试 | 为 `(event_id, target)` 建组合唯一键，提交后扫描未完成的目标并调用 `Deliver`。接收端按同一个键去重，覆盖发送成功但确认失败的情况 |
| 同一请求重放 | [CheckoutOnce](replay.go) 在同一事务内记录调用人、请求号、订单变更与投递目标。内容相同返回原事件 ID，内容不同返回冲突。示例比较接收者顺序，调用前仍需校验身份、权限和内容 |
| 批量导出 | [ExportActive](export.go) 按唯一 ID 做游标分批查询 |

[SQL mock 测试](checkout_test.go)核对冲突、回滚和已完成目标的跳过逻辑。[SQLite 测试](sqlitetest/checkout_test.go)用独立读取连接核对写入结果。[Ent 测试](sqlitetest/ent_test.go)展示误用根客户端时写入会独立提交，仓储应接收当前事务的客户端。

## 恢复未完成的投递

[DeliverPending](internal/delivery/pending.go) 的单工作线程示例按 `event_id, target` 读取 1 到 200 个未完成目标。先关闭查询游标，再调用发送函数和确认更新。单个目标出错后仍尝试本批其他目标，返回确认数和合并错误。取消后不再开始下一个目标。下次调用重新读取未确认目标，接收者仍需按复合键去重。

[单连接 SQLite 测试](sqlitetest/recovery_test.go) 验证批次上限、部分失败和重放。示例不协调多个工作线程，持续失败的前排目标可能挤占批次。生产系统按业务需要增加领取租约、重试时间与失败隔离。

## 数据库和缓存边界

商品示例使用 MySQL 占位符，重放示例使用 SQLite 唯一约束。生产表结构、迁移、隔离级别和方言适配由业务负责。重启恢复与排空另见[设备事件示例](../../applications/api/internal/devicesync/README.md)。

SQL 事务无法回滚 Redis 操作。应用决定何时更新缓存。固定窗口计数器借用启动入口持有的单节点客户端，使用独立命名空间并禁用自动重试。

```go
counter, err := redis.NewWindowCounter(cachePool.Client, redis.CounterOptions{
    Namespace: "ledger.write-quota.v1",
})
if err != nil { return err }
count, err := counter.Increment(ctx, actorKey, time.Minute)
if err != nil { return err }
if count.Count > limit {
    return ErrQuotaExceeded
}
```

`redis` 指[框架 Redis 包](../../../redis/README.md)。递增后若响应丢失，结果未知，不应自动重复递增。计数阈值和依赖异常时的处理策略由业务决定。

## Ent 事务提交与刷新

[deleteAndRefresh](sqlitetest/ent_test.go) 在 `entdb.WithTxResult` 内统一使用 `tx.Client()`。回调只返回需要刷新的 ID 快照。提交成功后，刷新函数借用独立副本。SQLite 测试固定另一条连接验证可见性，覆盖第二次写入失败时全部回滚，以及刷新失败时删除已经提交两种情况。

收到提交结果后，只重试允许重放的刷新。需要跨进程恢复时，把待投递记录和业务数据写在同一事务中，复用上面的订单投递流程。提交本身返回错误时先核对业务状态，不能根据错误自动重放写入。
