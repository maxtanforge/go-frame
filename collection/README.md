# 批量查询结果的索引与分组

`github.com/maxtanforge/go-frame/collection` 仅依赖标准库。适合批量加载后在内存中恢复请求顺序、检查数据唯一性和分组，不启动并发任务或数据库查询。

```go
byID, err := collection.IndexBy(rows, func(m Member) string { return m.ID })
if err != nil {
    return nil, err
}
```

| 入口 | 顺序与失败语义 |
|---|---|
| `Map` | 按输入顺序逐个执行纯转换，返回新切片 |
| `Distinct` | 只保留每个键第一次出现的位置 |
| `IndexBy` | 重复键返回 `ErrDuplicateKey` 和下标，不输出键值或部分结果。缺少选择器返回 `ErrNilSelector` |
| `GroupBy` | 每组内保留原顺序，组间按 Go map 语义无序 |

`Key` 支持字符串、布尔值、常用有符号和无符号整数及其具名类型。浮点数、接口、结构体和指针不能作为这里的键。切片和 map 内容按值浅复制。

选择器有效时，nil 输入和空输入都得到非 nil 空结果。`Map`、`GroupBy` 传 nil 函数返回 nil。不要用 nil 函数表达筛选条件。需要保留分组顺序时，按 `Distinct(Map(...))` 得到的首次出现顺序取组。

[会员分组示例](../examples/applications/modelreuse/directory.go)先按 ID 批量查询，检查返回值的唯一性并恢复输入顺序，然后按团队分组。查询授权、缺失记录的语义与数量限制由业务决定。
