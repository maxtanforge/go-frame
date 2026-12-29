# 可空指针

`github.com/maxtanforge/go-frame/ptr` 仅依赖标准库，处理业务模型里的普通指针。需要区分请求缺失、null 和值时用 [optional.Field](../optional/README.md)。

```go
team := ptr.Value(q.Team)
active := ptr.ValueOr(q.Active, true)
joined := ptr.Map(row.JoinedAt, func(t time.Time) respond.MillisTime {
    return respond.MillisTime(t)
})
```

- `Value` 在 nil 时返回类型零值。`ValueOr` 在 nil 时使用指定的缺省值，保留显式的 false、0、空字符串。
- `Map` 仅在指针和函数都非 nil 时调用一次函数，返回新值的地址。任一为 nil 时返回 nil。需要报告错误的转换应显式处理。
- 传递和返回值遵循 Go 浅复制语义。引用指向的内容仍可能共享。构造普通指针可以直接使用 Go 的 `new(value)`。

[目录筛选](../examples/applications/modelreuse/directory.go)保留禁用状态，[详情时间](../examples/applications/modelreuse/model.go)保留未填写时间和零时间的区别。
