# 公共 Offset 分页

`pagination` 仅依赖标准库，不绑定 HTTP、SQL 驱动或业务实体。

```go
window, err := pagination.NewWindow(1, 20, pagination.DefaultLimits())
// 必须处理 err；Current/Size 为正数，调用方仅对未提供的输入填默认值。
```

默认政策：每页最多 100 条，偏移最多 1,000,000（包含边界）。业务可以显式传入 `Limits`，它不是客户端请求参数。大小和偏移越界、无效政策、零值 Window 都会返回 `ErrInvalid`。不自动钳制非法输入，先检查除法边界再计算偏移，给多查一条预留整数空间。

排序用 `Sort{Field: "title", Desc: true}` 表达公开字段别名；`ValidateSort` 拒绝未知字段、重复字段、空字段及超过 8 项的排序。允许空排序，由存储层补稳定的唯一排序。SQL 方言和列映射见 [database/query](../database/query/README.md)。

## 普通分页与无总数查询

```go
// COUNT 查询得到 total，列表最多查询 window.Size() 条。
page, err := pagination.NewPage(rows, window, total) // total 为 int64
// 不执行 COUNT 的独立接口：列表查询 window.FetchSize()（size+1）条。
slice, err := pagination.NewSlice(rows, window)
```

`Page` 固定包含五个字段：`current`、`size`、`total`、`pages`、`records`。
总数必须为非负整数；pages 向上取整，总数为 0 时 pages 为 0，空记录输出 `[]`。
不存在 `has_more` 或 null 总数。框架不自动执行 count，也不保证独立 count/list
共享数据库快照；需要一致性时由业务明确选择事务隔离和查询方案。

`Slice` 是独立的无总数结果：`current`、`size`、`has_more`、`records`，没有 total/pages。
它最多接受 size+1 条，自动去掉探测行。调用方必须实际多查一条，才能用
`has_more=false` 判断结束；单纯查 size 条不能证明结束。records 示例采用此类型。
它仍是 Offset 分页，不是游标分页。

两种构造器都会复制记录切片，记录对象中的引用字段仍由调用方负责所有权。
HTTP 层直接使用 `pagination.Page` 和 `pagination.NewPage(rows, window, total)`；
分页能力由 `pagination` 提供。
非法参数返回 ErrInvalid，由 HTTP 边界映射为 400。
Offset 在并发插入/删除时可能出现跨页重复或遗漏，唯一排序只消除同值排序的不确定顺序。大偏移有查询成本，因此政策设上限；需要分批顺序读取时可使用下面的游标查询。

## 转换记录

VO 构造函数只返回一个值时，直接传给 `MapValues` 或 `MapSliceValues`。两者仍返回结果和 error，以便像 `Map` 一样拒绝 nil 函数（即使没有记录也返回 `ErrNilMapper`）。转换按原顺序生成独立的记录切片，空结果编码为 `[]`。计数、页数和 `has_more` 从原结果保留。

```go
publicPage, err := pagination.MapValues(page, model.NewDetailVO)
```

示例见 [Ent 商品分页](../examples/database/ent/http.go) 和 [SQL 无总数列表](../examples/database/sql/internal/record/http.go)。每条记录的转换也可能失败时使用以下入口。

`Map(page, convert)` 按顺序把 Page[A] 转为 Page[B]，原样保留分页统计。转换出错时不返回部分记录。分页上限、默认大小及稳定排序由各业务接口选择。

`MapSlice(slice, convert)` 只转换返回给调用方的记录，保留 `has_more`。两种转换都保留顺序和空数组。转换函数为空返回 `ErrNilMapper`，任一行失败返回原错误和零值结果。

## 一次确定分页范围

HTTP 请求在 DTO 中匿名嵌入 `pagination.Input`。`request.Prepare`、`binding.Query` 和 DTO 路由组都在绑定时生成窗口。缺失时 `current` 为 1，`size` 取策略的 `DefaultSize`。显式空串、null、零、负数、超出限制和整数溢出均拒绝。策略由服务端设置，不从请求读取。

```go
policy := pagination.Policy{
    DefaultSize: 50,
    Limits: pagination.Limits{MaxSize: 2000, MaxOffset: 100_000},
}
if err := policy.Validate(); err != nil {
    return err
}
input, err := policy.Bind(2, 2000) // 非 HTTP 调用方显式给值
if err != nil {
    return err
}
window, err := input.Window() // Offset 为 2000
if err != nil {
    return err
}
```

`Input.Window()` 拒绝未绑定或页码、大小被改写的输入。已拿到 `window` 后，查询和 `NewPage`、`NewSlice` 共用它，避免按其他上限重新计算。`page.Validate(window)` 在不复制记录的情况下核对页码、大小、非负总数、页数和记录数上限。不匹配时返回 `ErrInvalid`。计数和记录可来自不同快照，不要求当前记录数小于等于总数。仅需存储查询时可直接调用 `NewWindow`。`MaxOffset` 为 0 仅允许第一页。默认策略见 `DefaultPolicy()`。

## 游标翻页和分批导出

`CursorQuery[T, C]` 声明每页大小 Size、上限 MaxSize、提取键的 Key、排序比较器 Compare 及读取函数 Fetch。`Page(ctx, nil)` 获取第一页，下一页用 `Page(ctx, page.Next)`。`CursorPage` 返回 records、has_more 和还有数据时的 next。值为 0 的键也可继续翻页。

Fetch 每次按同一权限范围、相同排序读取最多 size+1 条，严格排除上次最后一条可见记录。探测行只判断是否有下一页。按时间排序时，游标还须含唯一 ID 作为次序相同的补充键。比较器须与数据库排序规则一致。重复键、倒序和游标没有向前推进时返回 `ErrCursorOrder`。

`Walk(ctx, nil, consume)` 同步消费非空批次。取消或回调失败后停止读取。业务自行决定是否需要快照、恢复点和对外游标编码。示例 [ExportActive](../examples/database/transactions/export.go) 使用可参数化的 SQL，按唯一文本 ID 遍历。

HTTP 绑定按 `current`、`size` 的声明顺序返回字段问题。下限、每页上限和偏移边界分别使用 `min`、`max` 和 `offset`。`Policy.Bind` 与 `NewWindow` 继续以 `ErrInvalid` 报告无效窗口。

## 有上限的批量导出

`result, err := query.WalkLimit(ctx, after, limit, visit)` 使用正数总上限，单批仍受 `Size` 和 `MaxSize` 约束。最后一批最多请求剩余行数加一。探测行不传给 visit。恰好达到上限且没有更多数据时，`WalkResult.Truncated` 为 false。只有看到多出的一条才为 true。`Count` 表示成功交给回调的记录数。

取消、读取失败、顺序错误或写入失败时立即停止，结果返回零值。已完成的回调无法撤销，特别是已经发送的下载内容。[库存 CSV 示例](../examples/http/download/bounded.go)使用 `respond.GeneratedFile` 分批输出，文件列与超限提示由业务决定，不创建临时文件。

## 自定义绑定错误

```go
g.Binding(binding.Options{Validation: tags.Options{
    Messages: map[string]string{
        "Input.Current.gte": "页码至少为 1",
        "Input.Size.gte": "每页至少 1 条",
        "Input.Size.lte": "每页数量超出上限",
        "Input.Current.offset": "请缩小查询范围",
    },
}})
```

多个字段同时失败时首条消息按声明顺序选择。独立调用 `Policy.Bind` 时沿用 `ErrInvalid`。
