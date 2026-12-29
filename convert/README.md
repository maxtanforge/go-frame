# 结构体字段转换

`github.com/maxtanforge/go-frame/convert` 仅依赖标准库。在来源字段多、目标只需要一部分、两边字段类型相同时使用。相同布局可直接写 `Command(input)`，多个接口共享的字段可嵌入独立结构体。选择顺序见[建模指南](../docs/modeling.md#模型复用与转换)。

## 以目标类型选择字段

```go
type Member struct {
    ID, TeamName, Email string
}
type Summary struct {
    ID   string `json:"id"`
    Team string `json:"team" convert:"TeamName"`
}

func directory(rows []Member) ([]Summary, error) {
    return convert.Slice[Summary](rows)
}
```

`convert.To[Summary](row)` 返回单条记录。列表与详情可以共用同一个公开结构，再由已授权的详情用例单独填入邮箱。完整代码见[会员目录](../examples/applications/modelreuse/model.go)。

## 在装配时检查

```go
func preparePage() (func(*Member) (Summary, error), error) {
    return convert.Prepare[Summary, *Member]()
}
```

检查错误后，可将返回的函数传给 `pagination.Map` 或 `pagination.MapSlice`。函数支持并发复用。三个入口共用按静态类型对缓存的只读字段索引，不缓存业务数据。[商品接口](../examples/database/ent/http.go)在挂载前完成检查，在转换后显式处理毫秒时间。

## 字段规则

- `D` 必须是结构体，`S` 必须是结构体或一级结构体指针。接口类型即使装有结构体也不能代替具体的 `S`。
- 按目标导出字段逐一选择来源。默认要求 Go 字段名大小写和类型完全相同，额外来源字段不复制。只读取 `convert`，不根据 JSON 名、SQL 列名、大小写习惯或方法推断。
- 在目标普通字段上用 `convert:"TeamName"` 指定来源 Go 字段名。标签只支持单个名称，不支持路径、表达式和选项。`convert:"-"` 在来源端禁止选择该字段，在目标端保留零值。需要手写的枚举、时间或脱敏字段可用它排除。
- 展开两端导出的匿名结构体及其指针。嵌入组允许整体跳过，不能改名。只为写入的目标路径创建嵌入指针。未导出字段及未导出嵌入组不参与转换。目标匿名结构体若含有字段却没有导出字段（如 `time.Time`），预检返回 `ErrSchema`，避免静默丢值。需要整体赋值时改用具名字段，需手写时对嵌入组标 `convert:"-"`。空标记结构体可保留。
- **按 Go 赋值语义浅复制**。普通具名字段整体赋值，不递归查看其内部标签。指针、切片、映射仍可能共享底层数据。需要独立快照、嵌套脱敏或深复制时请显式构造。不要复制使用中的锁等禁止复制的值。

## 错误与边界

| 条件 | 返回结果 |
|---|---|
| 类型不支持、缺少目标所需字段、类型不同、嵌入冲突或循环、没有可映射字段 | `errors.Is(err, convert.ErrSchema)`，`Prepare` 返回 nil 函数 |
| 来源指针或选中路径中的嵌入指针为空 | `errors.Is(err, convert.ErrNilSource)`。普通指针字段自身为 nil 时照常复制 |
| 单条失败 | 返回目标零值。错误只定位类型或字段，不包含记录值 |
| 批量失败 | 返回 nil。记录错误含从 0 开始的下标，不返回成功前缀 |
| nil 或空切片 | 同样检查静态类型，成功时返回非 nil 空切片 |

目标结构是字段清单，新增目标字段需要重新评审。转换不会判断可见权限、可写权限或数据来源。禁止直接把外部请求批量赋给持久化实体。授权、PATCH 三态、枚举校验、时间语义和脱敏由业务处理。
