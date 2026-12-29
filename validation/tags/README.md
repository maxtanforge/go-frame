# 声明式字段校验

对 `time.Time` 和时间指针，`Prepare` 按 `input` 声明的 date、datetime 或 rfc3339 格式检查 `d`，未指定格式时按 Unix 毫秒检查。绑定时区配置和默认值填充由 [request](../../http/request/README.md) 负责。

`validation/tags` 通过 go-playground/validator/v10 执行值规则，公开结果使用独立的 [validation.Errors](../README.md)。无全局引擎或运行时规则注册。校验器只读调用方提供的字段状态。标签校验通过时不建立错误收集器，自定义校验仍使用独立上下文和问题数量上限。HTTP 的请求与响应基础包不依赖第三方引擎；[binding](../../http/binding/README.md) 显式组合这些能力。

```go
type CreateInput struct {
    Name string `v:"required,min=2,max=100" label:"名称"`
    Email string `v:"required,email" label:"邮箱"`
}
rules, err := tags.Prepare(reflect.TypeFor[CreateInput](), tags.Options{
    Language: "zh",
    Messages: map[string]string{"Name.required": "请填写名称"},
})
if err != nil { return err }
err = rules.Validate(&CreateInput{Name: "Ada", Email: "ada@example.com"}, nil)
```

Prepare 在注册时检查类型、规则名、参数与适用类型，返回不可变计划。Validate 的第二个参数是请求解码提供的字段状态；传 nil 表示直接校验已有值，不具备请求缺失信息。普通字段按已赋值处理，optional.Field 仍保留自身 Present/Null。`optional.Field[T]` 只能直接声明为具名字段。用作根类型、匿名嵌入、指针指向的包装器、切片元素或嵌套包装器时，`Prepare` 返回 `validation.ErrSchema`。可用 `optional.Field[[]string]` 表示可选列表。计划可并发复用，输入对象和自定义校验状态不得共享修改。

`tags.New().Validate(value)` 是一次直接校验的便利入口，使用同一 v 规则语义；重复请求优先持有 Prepared，避免重复编译。旧 `validate` 标签被拒绝，不与 v 并存。

支持 required、present、omitempty、min/max/len、gt/gte/lt/lte、oneof、email、uuid 和 dive。present 检查实际存在且非 null，允许 0/false/空串；required 保留非零值语义。d 是缺失默认值声明，不能与 present 同用；自动填默认值属于 request 的绑定阶段，直接值校验不会替调用者填值。omitempty 使用零值跳过语义，不是 PATCH 存在性判断。条件和跨字段校验写在 `Validate(*validation.Context)`，不增加组合表达式。

自定义方法使用 `Validate(*validation.Context)`，值接收者和指针接收者均可。`Prepare` 会拒绝旧式 `Validate() error` 和参数或返回值不符合约定的 Context 校验方法。其他用途的同名方法（例如 `Validate(string) bool`）不参与校验。

匿名嵌入用于复用字段和标签。跨字段校验放在外层 DTO 上。子对象需要自己的 `Validate(*validation.Context)` 时，使用具名字段，例如 `Detail DetailInput` 加上 `json:"detail"`。校验先执行子对象的方法，再执行父对象的方法，各一次。

Go 的方法提升不受 JSON 标签影响。嵌入带自定义校验的类型会在注册时返回 `ErrSchema`，即使设置了 JSON 名称、`json:"-"` 或父类型也声明了 `Validate`。保留平铺请求时，可将共享字段与校验方法拆开，参考[新增与编辑示例](../../examples/http/validation/dto.go)。

命名切片先执行元素校验，再执行切片本身的校验。元素转换或标签校验失败时，仍可检查其他有效元素，跳过依赖整份切片的回调。切片方法可用 `c.Add("[0]", "min", "首项价格必须大于零")` 指向已有元素，用 `c.Add("", "validation", "列表内容不符合要求")` 报告整体错误。

`local.WithDefaults(base)` 继承未设置的语言和校验上限。`Messages` 为 nil 时继承全部消息，非空时按键覆盖，显式空 map 清除继承消息。返回值持有独立的消息副本。`DefaultInputs` 只属于当前解码器，不从父组继承。

每个字段可适用的各项规则独立执行，收集多字段、多规则及嵌套数组错误。转换失败的字段跳过依赖有效值的规则，其他字段继续。规则遵循声明顺序，业务自定义错误按追加顺序保存。HTTP binding 合并转换与规则诊断并按 DTO 字段/数组顺序整理。

默认中文，Language 可选 zh/en；Messages 使用 Go 字段路径加规则名，例如 Name.required。数组元素的键带下标，例如 `Items[0].Name.required`；未声明 nullable 的 optional 字段收到 null 时按 `<字段>.nullable` 覆盖，只报告一次。覆盖值必须是开发者静态、安全消息，不插入原始输入；label 控制展示名称。自定义 Context.Add 的显式消息不受模板改写。数值范围、Unicode 字符数和集合长度使用不同提示，字节上限使用 `bytesmax`。

递归 DTO、不支持的类型、错误规则和不合法消息返回 ErrSchema，不能统一映射为 400。规则、嵌套和校验工作量受边界限制，超过限制时整个校验失败，不返回部分集合冒充完整结果。

Options 还可设置 MaxWork（默认 65536）、MaxCustomIssues（4096）、MaxDepth（16）、MaxFields（64）、MaxRules（每字段 32）。零值选择默认值，负值为声明错误。执行前按展开后的实际对象/数组计算工作量，超出 MaxWork 或自定义 Add 预算返回 validation.ErrLimit（tags.ErrLimit 为同一错误）；它是输入限制，也匹配 ErrInvalid，不是声明错误 ErrSchema。超限不返回部分结果。Prepared.Collect 分开返回字段规则和自定义错误，供组合层维持字段/规则顺序与自定义追加顺序；普通业务使用 Validate 即可。

oneof 的数字候选必须适合目标字段位宽，例如 int8 的候选值不能包含 300。自定义校验使用对应作用域的 Go 字段名，未知字段按 schema 错误处理。

## 业务输入规则

| 规则 | 行为 |
|---|---|
| `ifpresent` | 必须位于规则开头并带后续规则。仅省略时跳过，显式零值继续校验。不能与同层 `present` 或默认值 `d` 同用 |
| `utf16max=N` | 字符串最多 N 个 UTF-16 码元。一个普通汉字占 1 个，大部分 emoji 占 2 个 |
| `bytesmax=N` | 限制 Go 字符串的字节数。一个 UTF-8 普通汉字占 3 字节 |
| `unique` | 用于元素为字符串、布尔或整数的切片，支持这些类型的具名类型。按值精确比较，首个重复项按下标定位。可配合 `dive` 使用 |

两种长度上限使用非负十进制整数，返回规则码 `max`，普通 `max` 仍按 Unicode 字符数计算。`unique` 返回规则码 `unique`，扫描计入校验工作量限制。报错路径定位到首个重复元素。文案优先查 `IDs[1].unique` 和 `IDs[].unique`，然后查集合上的 `IDs.unique`、字段 `msg` 和通用模板。嵌套集合也支持 `Lines[].IDs.unique`。规则声明无效时在准备阶段返回 `validation.ErrSchema`。

```go
type Edit struct {
    Name string   `json:"name" label:"姓名" v:"ifpresent,required,utf16max=32"`
    IDs  []string `json:"ids" v:"required,min=1,max=200,unique,dive,required,bytesmax=64"`
}
```

`ifpresent` 使用解码器提供的字段状态，受 `input` 归一化策略影响。普通结构体直接校验时，无法还原请求缺失信息。需要 PATCH 三态时使用 `optional.Field`。`required` 检查普通指针是否非 nil，指针指向的字符串还要非空时加 `min=1`。完整调用和 HTTP 测试见[会员分组](../../examples/applications/modelreuse/directory.go)。

## 绑定阶段的字段消息

`binding.ValidateDecoded` 调用 `Prepared.BindingIssues`，按已编译的 `Messages` 覆盖绑定问题的公开消息。使用完整 Go 字段路径，嵌入分页对应 `Input.Current.gte`、`Input.Size.gte`、`Input.Size.lte`、`Input.Current.offset`，格式问题使用 `Input.Size.type`。路径找不到或不能唯一对应时保留原消息。返回副本保留原始问题代码、顺序和协议字段路径。

## 共用字段的必填范围

在匿名嵌入的值结构体上声明 `present:"Name,Enabled"`，会为选定的直接 `optional.Field` 增加 `v:"present"` 检查。填写导出 Go 字段名，未知、重复、已声明 present 或非可选字段在启动时拒绝。用于 JSON DTO。`required` 在三态字段有值时检查非零，布尔字段要允许 false 时只用 present。三态字段缺失时跳过值规则，`omitempty` 不会阻止后续 `present` 检查。

字段缺失使用 `ReportFields.Name.present`，非空校验用 `ReportFields.Name.required`，格式转换用 `ReportFields.Rank.type`。路径加 JSON 正文的编辑 DTO 使用 `Body.Rank.type`。默认消息结合 label 和规则生成，HTTP 400 的 `message` 返回首条安全提示。参见[完整断言](../../examples/http/validation/write_test.go)。

## 提示优先级

字段通过 `msg:"请指定启用状态"` 配置通用提示。校验与绑定的消息先查 `Options.Messages` 中的精确规则键，再查将下标替换成 `[]` 的通用键，随后采用字段 msg，最后使用默认消息。比如 `Rows[1].Rank.type` 优先于 `Rows[].Rank.type`。拒绝 null 时先查 nullable 消息。提示仅使用开发者声明的静态文本，不能含控制字符，长度不超过 1024 字节。

`DefaultInputs` 供解码器传入已编译的默认值输入策略，按 Go 字段路径索引，例如 `Body.Rows[].Date`。显式 input 标签优先。这样 `WithInput` 选择的日期格式与校验器使用同一套声明。

### 按校验规则复用文案

```go
options := tags.Options{Messages: map[string]string{
    "*.required": "请填写{label}",
    "*.utf16max": "{label}最多{param}个码元",
    "IDs[].unique": "请勿重复选择成员",
}}
```

`*.规则名` 在字段 msg 之后、内置消息之前匹配。仅此类键启用模板。准备时按 DTO 的静态 label 或字段名替换 `{label}`，数字比较和长度规则还支持 `{param}`。支持 present、required、email、uuid、oneof、enum、unique、min、max、len、gt、gte、lt、lte、bytesmax、utf16max。其他占位符、控制字符或展开后超出 1024 字节的消息会使准备失败。模板不读取请求值，也不影响解码错误和自定义校验文案。

## 类型枚举

具名整数或字符串可以声明值方法，校验和领域代码共用同一份候选值。

```go
type Status int

func (Status) EnumValues() []Status { return []Status{0, 1} }

type Filter struct {
    Status *Status `query:"status" v:"enum"`
}
```

`EnumValues() []T` 在类型零值上调用，应当无副作用、可并发调用、始终返回相同的非空集合。重复值、错误签名和非法 UTF-8 会导致注册失败。注册后的校验使用独立快照。支持指针、`optional.Field[T]`、`dive,enum` 和默认值检查。非法候选项的规则码为 `enum`。如需允许 0，必传规则使用 `present`。

展示名称由 VO 决定。OpenAPI 只有启用 `IncludeEnums` 才发布普通枚举候选值。文本自定义解析只公布输入类型。见[状态筛选示例](../../examples/http/validation/enum_test.go)。
