# 原生 SQL 执行日志

`sqllog.New` 装饰 `database.Executor`，可以传入 `*sql.DB` 或当前事务的 `*sql.Tx`。包装器借用执行器，不持有连接池，也不自动开启、提交或回滚事务。

```go
exec, err := sqllog.New(tx, sqllog.Options{Logger: lg, SlowThreshold: 300 * time.Millisecond})
if err != nil {
    return err
}
_, err = exec.ExecContext(ctx, "UPDATE orders SET status = ? WHERE id = ?", state, id)
return err
```

默认慢阈值为 200 毫秒。上下文日志优先。慢操作记 WARN，失败记 ERROR，单独取消记 DEBUG。仅输出操作种类、耗时、失败和取消标志，驱动错误原样返回给调用方。不会输出 SQL、参数或错误原文。

查询计时到取得 Rows 或 Row 为止，QueryRowContext 只检查立即可用的 Row.Err。调用方仍须处理 Scan、Rows.Err 和关闭错误。直接调用原始执行器不会经过此包装器。事务内请传入 tx，见 [事务示例](../../examples/database/transactions/sql_repository.go)。
