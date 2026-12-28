# 请求参数 DTO

协议扩展：[表单与流式上传](FORM.md)、[XML 与原始报文](XML.md)。分段上传在文件回调前和流读取时检查请求截止时间。Form 复用 Prepared 默认值和存在性；XML 使用原生 xml 映射与独立值校验，不承诺 JSON 的缺失/null 语义。

`http/request` 负责输入来源、名称、存在性、默认值和类型转换，不导入路由器或第三方标签引擎。完整的强类型 HTTP 接口使用 [binding](../binding/README.md)；需要自行组合时使用 Prepare。

```go
type ListQuery struct {
    Current int64 `d:"1" v:"gte=1"`
    Size int64 `d:"20" v:"gte=1,lte=100"`
    Active *bool
}
plan, err := request.Prepare[ListQuery](request.Options{Source: request.Query})
if err != nil { return err }
// 在 handler 内：
input, states, err := plan.Decode(w, r, nil)
```

Prepare 检查声明并生成可并发复用的计划；每次 Decode 创建新 DTO 和状态。Decode 不执行 v 值规则或自定义 Validate，应把 states 交给 tags.Prepared.Validate，或直接使用 binding 完成合并和错误排序。Fields() 返回字段声明的独立快照，供检查名称、类型、默认值及嵌套关系使用。

## 多传字段

`Prepare`、`binding` 和 DTO 路由组默认忽略查询串、JSON 对象（含嵌套对象和数组元素）及表单里未声明的文本字段。只有 DTO 声明的字段参与转换和校验。

例如 `Count int` 声明 `json:"count" input:"accept=string" v:"present"` 后，`{"count":"3","extra":true}` 得到整数 3。只传 `extra` 仍缺少必填项，传 `"count":"abc"` 仍会转换失败。PATCH 要求至少修改一项时，多余字段不计入可写项。

如果筛选参数拼错时需要报错，可设置 `request.Options{RejectUnknown: true}`。旧版 `IgnoreUnknown: true` 与现在的默认行为一致，同时设置两项会在注册时失败。路径参数始终精确匹配。上传文件字段按上传配置检查。

`local.WithDefaults(base)` 返回一份配置副本，用 `base` 填充未指定的选项。分页策略、未知字段模式、输入规则选择函数分别整体继承。显式调用 `WithInput(nil)` 可单独清除继承的选择函数，字段自身的 `input` 标签仍然生效。显式的 `IgnoreUnknown` 可覆盖父组的严格模式，反之亦然。示例见[报表查询和导出](../../examples/http/validation/validation_test.go)。

请求大小、深度、字段数量和 JSON 重复键检查仍覆盖整个请求。低层 `DecodeJSON` 和 `DecodeQuery` 保留原有严格行为。

## 名称、类型和边界

默认外部名称为 snake_case：Current → current、UserID → user_id、HTTPCode → http_code。json 指定名称，query/path 可覆盖对应来源的名称；只接受最终名称，不兼容多个别名。json:"-" 排除字段，排除字段不得声明 d/v 或来源标签。匿名 struct 可以展平。实现 `Validate(*validation.Context)` 的子对象必须使用具名字段。名称冲突、不可写字段、递归 DTO、旧 validate/default 标签在准备阶段拒绝。

Query/Path 支持平铺标量与指针，Query 还支持以重复键传入的标量切片。文本布尔仅 true/false，整数保持精度，浮点必须有限，不隐式 trim 或把空串改为零；时间点使用 Unix 毫秒。time.Duration 禁止隐式单位，使用带 _ms 的整数字段。Path 必须存在，不能声明 d，不重复解码路由器已解码的路径。

JSON 支持有界嵌套 struct、切片和 optional.Field，默认忽略未声明字段，拒绝重复对象键、多段 JSON 与已声明字段的错误类型。数字字段默认只接受数字。允许数字和字符串两种输入时用 `input:"accept=string"`，只接受带引号的数字时用 `json:",string"`。`Field.StringEncoded` 标记该选项，数值校验仍作用于解码后的值。嵌套对象未出现时，不凭空创建对象以填入其子字段默认值。

默认 JSON 1 MiB、Query/Path 4096 字节，整份 JSON 最多 16,384 个值节点（包括根值、对象和数组），最大深度 16、集合元素 1000、声明字段 64；Options 的零值选择默认值，负值拒绝。解析/转换错误为 400，大小或结构资源超限为 413，JSON 媒体类型错误为 415。声明错误为 ErrSchema，运行时按 500 处理。取消/超时保留原有语义。

## 缺失、null 与 PATCH

| 输入 | 行为 |
|---|---|
| 缺失且有 d | 转换默认值；原始 Present 仍为 false |
| 显式 0、false、空字符串 | 保留输入，不套默认值；数值/布尔空串转换失败 |
| JSON null 标量 | 拒绝 |
| JSON null 指针 | 保留 nil |
| optional.Field 未传 | Present=false，业务不调用 setter |
| optional.Field null | 仅 nullable:"true" 允许；业务明确调用 Clear |
| optional.Field 具体值 | Present=true，Null=false，业务调用 Set |

`optional.Field[T]` 应直接用作具名字段，例如 `Name optional.Field[string]` 或 `Tags optional.Field[[]string]`。注册时拒绝将它用作根对象、匿名字段、指针或切片元素，避免将内部状态暴露为请求字段。

d 只支持标量及其指针，不支持切片、复杂对象或 optional.Field；不能与 present 同用。PATCH 不从 Ent nullable 或 Immutable 推导接口可写性。示例见 [Ent 商品](../../examples/database/ent/README.md)。

## 低层显式解码

DecodeQuery、DecodePath、DecodeJSON 继续作为独立低层入口。DecodeQuery/Path 要求显式来源标签，仅处理平铺 string/bool/整数；DecodeQuery 可传默认 DTO。DecodeJSON 使用 DecodeOptions 限制请求体，至多一个，多余按 ErrSchema 拒绝。它们不会自动获得 Prepare 的名称推导、d/v 规则、嵌套状态和完整错误收集能力；使用这些能力请选 Prepared 或 binding。低层入口的超限语义与上文一致：原始输入超过大小上限映射 413，不再按字段校验错误返回 400。

DecodeJSON 与 Prepared 共享重复对象键和结构资源检查：重复键为 400，深度、对象字段或数组元素超限为 413。DecodeOptions 可配置 MaxDepth/MaxFields/MaxItems，零值分别使用 16/64/1000，负值按 ErrSchema 拒绝。低层 DecodeJSON 仍使用 encoding/json 完成目标类型转换，支持非 null 标量与自定义 UnmarshalJSON；Prepared 仍要求 struct DTO，两者的类型和存在性语义保持各自契约。

低层解码可能返回单个 FieldError，声明式绑定返回 Errors 集合。不要直接公开内部 error.Error()；由 respond 统一映射为安全消息和 null data。授权、排序白名单、数据库检查与事务留在业务层。

JSON 两种入口都拒绝非法 UTF-8（400），不让 encoding/json 静默替换输入字符。

## 可信代理客户端 IP

`NewClientIPResolver("10.0.0.0/24,2001:db8::/64")` 在启动时解析显式 IP/CIDR，
`resolver.Middleware` 将结果写入请求 context，使用 `request.ClientIP(r)` 获取；
也可直接调用 `resolver.Resolve(r)`。空配置只使用 RemoteAddr，不信任转发头。
只有直接对端可信时才解析 X-Forwarded-For，从右向左取第一个不可信跳点；没有 XFF 时
使用 X-Real-IP。非法地址、zone、超过 4096 字节或 64 跳的链回退到直接对端；
非法 RemoteAddr 返回 `unknown`。配置最多 4096 字节和 64 项，IPv4-mapped 地址归一化。
不做 DNS，不读取 Forwarded，不从任意头推导认证身份；中间件快照不受 handler 修改头影响。

## 规范 ID 绑定（v0.1.3）

ID 字段声明为 `id.ID`（导入 `id`），例如 `ID id.ID`，即可统一 JSON 字符串、query、params 与 form 的规范十进制解析。JSON 不需要 `,string`；JSON 数字拒绝，避免客户端先丢失精度。指针、切片、嵌套与 optional.Field 保留各自的存在性语义。零是否允许由接口 `v` 规则决定。普通 int64 的既有转换规则保持不变；自定义命名类型的 UnmarshalJSON 并非 Prepared 的通用扩展点。

## 字段兼容策略

已声明字段仅按配置转换。`request.PrepareType` 为启动时才确定类型的适配器编译 Schema，`DecodeInto` 写入新建的 DTO。原始结构限制与重复键检查先于字段转换。

| 声明 | 处理 |
|---|---|
| `input:"trim,empty=omit"` | 去首尾空白后将空串按缺失处理，允许 d 缺省。empty=reject 拒绝空串。不声明时字符串原样保留 |
| `input:"null=omit"` | JSON null 按省略处理，null=reject 显式拒绝。需要 PATCH 清空语义时使用 optional.Field 和 nullable，不叠加 null 策略 |
| `input:"accept=string"` | 数字字段额外接受十进制文本，按目标类型检查范围。整数拒绝小数和指数文本 |
| `input:"accept=json"` | 将单个 JSON 值编码到字符串，保留数字文本。对象、数组、布尔值和带引号的字符串均可用 |
| `input:"accept=integer"` | 字符串额外接收整数。accept=number 保留小数与指数的 JSON 原文，不经过 float64 |
| `input:"time=date"` | time.Time 按日期解析，另支持 datetime、rfc3339。无偏移的值使用 Options.Location，未提供则使用 UTC |

日期默认值与字段使用相同的格式。例如 `input:"time=date" d:"2026-01-01"` 在参数缺失时取配置时区的当天零点。未声明时间格式时，`d` 使用 Unix 毫秒。见[报表历史示例](../../examples/http/validation/validation_test.go)。

`input:"time=date,accept=millis"` 还允许 JSON 整数毫秒。先转换到指定时区，再取当天零点。datetime 和 rfc3339 配合 accept=millis 时保留时刻。字符串形式的毫秒值、浮点数和指数形式均拒绝。

路径不接受这些转换。校验使用规范化结果，过滤后的字段在状态中标记 Omitted，过滤的 null 同时标记 RawNull。

### 在 DTO 上声明转换和默认值

```go
type CreateInput struct {
    Rank  int      `json:"rank" label:"排序" input:"trim,empty=omit,null=omit,accept=string" d:"10" v:"gte=0"`
    Code  string   `json:"code" input:"accept=integer"`
    Rates []string `json:"rates" input:"accept=number"`
    IDs   []int64  `json:"ids" input:"trim,accept=string"`
}
```

`rank` 传 `12` 或 `"12"` 得到 12，传 `0` 或 `"0"` 得到 0。缺失、空白或 null 按上面的策略取 10。`"12abc"`、整数溢出和非法类型会触发字段错误。`accept` 额外接受指定来源，字段自身的类型仍可用。原始数字转文字不经过浮点数，字符串 `"001"` 保持原样。

切片字段显式配置 `accept=string`、`accept=integer` 或 `accept=number` 后逐元素转换，可配合 `trim`。`null=omit` 针对数组字段本身。元素失败保留下标，禁止 `empty=omit` 和 `empty=reject`。组级 `WithInput` 只选择标量。转换同样适用于嵌套结构和 `optional.Field`，详见[新增和编辑](../endpoint/README.md#新增和编辑共用字段)。

`accept=json` 在结构检查后只重新编码指定子树，保留内部 null 和数字精度。字段自身的 null 遵循原可空策略，普通字符串可用 `null=omit`。不可同时配置 trim、empty 或自定义 Text。键顺序、转义和空白可能变化，验签请使用原始报文。编码后的字段也受 MaxBytes 限制。

## 分页输入

在值结构体中嵌入 [pagination.Input](../../pagination/README.md)，通过 `Options.Pagination` 为 Query、Form 或 JSON 设置分页策略。零值配置采用默认策略，部分配置必须完整有效。`Schema.Pagination()` 返回有效策略和是否含分页字段。绑定成功后使用 `input.Window()`。`DecodeQuery` 等低层解码函数不做这一步。

`Field.WireType()` 返回移除可选值包装后的类型，JSON 的 string 选项反映为字符串。生成文档时还要结合来源、可空性和字段转换策略，见 [OpenAPI](../openapi/README.md)。

查询、路径和表单在类型转换前检查 UTF-8。纯路径 GET 和 HEAD 默认忽略多余查询键。

## 边界与选择

multipart 的文本字段也要求有效 UTF-8。毫秒时间限定在公元 1 到 9999 年。启用 `RejectUnknown` 后，`Prepared.Decode` 和 `Schema.DecodeInto` 先按声明与下标顺序报告具体字段错误，再报告无路径的未知参数问题，包括嵌套对象和数组元素中的未知键。低层 DecodeJSON 使用 encoding/json 的字段匹配规则，大小写不敏感。需要按声明名称精确匹配、默认值和校验规则时，优先使用 [DTO 路由组](../endpoint/README.md)。

## 为一组接口配置输入规则

`Options.WithInput` 返回一份配置副本。准备 DTO 时，每个没有显式 `input` 标签的合格标量调用一次选择函数，包括匿名嵌入的分页字段。路径、`id.ID`、JSON 的 `,string` 选项和容器不参与。显式标签完整覆盖组规则。类型转换与未知字段策略独立。

```go
limits := request.Options{}.WithInput(func(src request.Source, f reflect.StructField) request.InputRule {
    if src == request.JSON && f.Tag.Get("wire") == "reference" {
        return request.InputRule{Input: "trim,accept=integer"}
    }
    return request.InputRule{}
})
g.Binding(binding.Options{Limits: limits})
```

`InputRule.Input` 复用字段标签语法，编译后进入接口描述。`First` 仅适用于 Query 和 Form，显式开启才允许重复键取首值。`Text` 可在内置转换后处理文本，返回新值、是否省略和错误。省略时保留 `Omitted`，随后按原规则应用默认值。错误统一映射为字段格式问题。回调应并发安全，不保存请求数据。自定义转换语义由应用补充到接口说明。

原始输入仍受大小、深度、UTF-8 和 JSON 重复键检查。数字转换使用原始数字文本。不要在中间件中把整个请求解成通用对象再重新序列化。

分页问题按 DTO 字段顺序返回。页码和数量下限使用 `min`，数量上限使用 `max`，偏移越界使用 `offset` 并指向 `current`。多个值同时无效时保留各字段的问题。

多段上传的动态字段解码使用 [Schema.DecodeFormValuesInto](FORM.md)，声明式接口使用 [Group.WithMultipart](../endpoint/README.md#文件上传)。

### 默认值校验

`accept=json` 的 `d` 在注册时按 JSON 值检查，拒绝 null、重复键、尾随值和超限结构。默认值保留声明文本。组级时间格式也用于对应字段的默认值检查，显式标签优先。手工组合校验器时可将 `schema.DefaultInputs("")` 传给 `tags.Options.DefaultInputs`，路径和正文共用外层 DTO 时传入 `"Body"` 前缀。框架的 binding 和 endpoint 自动传递。另见[日期范围示例](../endpoint/README.md#日期和时间范围)与[上传字段限制](FORM.md#单个上传字段)。

## 类型化文本输入

`input:"trim,empty=omit,text"` 让命名标量通过指针接收者实现的 `encoding.TextUnmarshaler` 读取单个文本值。查询、表单和 JSON 字符串都可以使用。结构检查、去空白和空串策略先执行，解析成功后再做值校验。解析失败只返回字段格式问题，内部错误不会发给客户端。

`text` 必须显式选择或由组级输入策略指定。它不支持路径、切片、时间对象、框架 ID、默认值、`accept`、`time`、`json:",string"` 或同一输入策略中的 `InputRule.Text` 回调。JSON 数字不会隐式转为字符串。缺失和 null 沿用原字段策略。解析函数应为有界纯函数，业务兼容规则留在业务类型中。参考[按名称查询、按数字更新](../../examples/http/validation/enum_test.go)。
