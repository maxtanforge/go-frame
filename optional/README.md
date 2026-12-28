# JSON 请求三态字段

`optional.Field[T]` 用于 PATCH 等请求输入，区别缺失、显式 null 和具体值：

| JSON | Present | Null | Value |
| --- | --- | --- | --- |
| 属性缺失 | false | false | T 的零值 |
| `null` | true | true | T 的零值 |
| `false` / `0` / `""` | true | false | 对应零值 |

```go
type UpdateInput struct {
    Name optional.Field[string] `json:"name"`
    Active optional.Field[bool] `json:"active"`
}
input, err := request.DecodeJSON[UpdateInput](w, r)
// 处理 err 并检查字段可空规则后，把 input.Active.ValuePtr() 传给业务命令。
```

每次请求都解码到新的 DTO；encoding/json 不访问缺失字段，因此复用已有 DTO
不会自动清除缺失属性的旧状态。解码失败会清空被访问字段，不能把整个失败请求当作成功输入。
内部 JSON decoder 拒绝未知结构体字段及多个 JSON 值，保留 `request.DecodeJSON` 的严格字段行为。
与 encoding/json 一样，业务自定义 `UnmarshalJSON` 类型自行负责内部校验。

## 将输入映射为可选值

`Field.ValuePtr()` 对实际传入的非 null 值返回指向浅拷贝的指针。`0`、`false` 和空串都返回非 nil 指针。改写指针指向的标量不会修改原字段，切片、map 等内部引用仍可能共享。缺失和 null 都返回 nil，允许清空时须另外读取 `Null`。例如 [Ent 商品更新](../examples/database/ent/service.go) 在同一事务中明确选择可写字段。

```go
update.SetNillablePrice(in.Price.ValuePtr()).
    SetNillableActive(in.Active.ValuePtr()).
    SetNillableNote(in.Note.ValuePtr())
if in.Note.Present && in.Note.Null {
    update.ClearNote()
}
```

本包只处理输入状态，不提供 sql.Scanner、ORM 自动持久化或自动更新逻辑。
MarshalJSON 明确拒绝将 Field 用作响应，防止输出 Present/Null/Value 内部结构。
响应 VO 需显式选择普通值或可空值；请求缺失语义不能直接作为响应表示。
null 是否允许、哪些字段可更新、如何转换成数据库 NULL 都由业务决定。

`rank.ValueOr(10)` 仅在字段缺失时返回 10，传入 0 或 false 保留原值，显式 null 保留解码后的零值。需要区分清空和赋值时读取 `Null`。后备值不会改写 `Present`，也不参与绑定或校验。新增与局部编辑的共用写法见[报表示例](../examples/http/validation/write_test.go)。
