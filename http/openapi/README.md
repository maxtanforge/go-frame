# 按操作 ID 生成 OpenAPI

[服务模板](../../templates/service/README.md#离线检查接口)通过 `api openapi export` 导出已选操作。`api openapi diff` 调用 [`openapi.Compare`](#对比公开契约) 列出变化，`api openapi check` 用相同规则检查基线，发现差异就返回失败。新增兼容接口也会触发检查。

`openapi.Generate` 读取已编译的 DTO 路由，在启动或构建时返回 [OpenAPI 3.1.1](https://spec.openapis.org/oas/v3.1.1.html) JSON。路由器可用 `*router.Declared` 或 `*router.Authenticated`。只会输出显式选择的接口。生成失败时不返回部分文档。

```go
spec, err := openapi.Generate(api, openapi.Options{
    Title: "报表", Version: "1.0.0",
    OperationIDs: []string{"report.preview", "report.download"},
    FileMediaTypes: map[string]string{"report.download": "text/plain"},
})
if err != nil {
    return err
}
```

完整示例见 [portal](../../examples/applications/portal/main.go)。生成器不自动开放文档路由。按部署环境决定是将 spec 写入文件、在内部服务提供，还是公开其中的接口。

自定义 `Catalog` 的 `Describe` 必须按请求顺序返回描述。`Policies` 可以包含其他路由，但每个选中的操作 ID 只能匹配一份契约，且 HTTP 方法和路径模板必须与描述完全一致。缺失、重复或错配会让 `Generate` 和 `NewHandler` 整体失败。框架路由器已满足这些条件。

| 范围 | 行为 |
|---|---|
| 选择 | 标题、版本和操作 ID 列表必填。拒绝未知、重复、未绑定 DTO 的声明，以及不支持的通配符和正则路径 |
| 请求 | 从编译结果读取路径、查询、JSON、表单和嵌套字段。支持必填、可空、部分数字边界和类型转换。`x-pagination` 提供服务端分页策略 |
| 成功响应 | 输出信封、响应数据结构、204 或二进制内容。文件类型默认 `*/*`，固定类型在 FileMediaTypes 指定，不带字符集等参数 |
| 访问 | `x-access` 标记 public、authenticated 或 resource。认证协议、签名规则、实际权限及业务错误码由应用补充 |
| 隐私 | 不复制 Go 类型名、内部标签、中间件、原始默认值和自定义规则参数。接口摘要、标签、字段名及公开 VO 需要业务审核 |

DTO 请求体及其嵌套对象的 `additionalProperties` 默认是 `true`。启用 `RejectUnknown` 后为 `false`。此设置与响应模型检查 `StrictResponses` 相互独立。

`empty=omit` 允许把空串视作缺失时，输入模型也接受空串，包括带默认值的数字字段。`empty=reject` 排除空串。配合 `trim` 时纯空白输入按空串处理。空值、枚举、长度和数字文本的空白匹配与 Go 的 `strings.TrimSpace` 一致。`present` 等要求显式传值的规则仍生效。对 `optional.Field`，`v:"omitempty,present"` 仍要求传入字段。`dive` 之后的 `present` 只约束列表元素。自定义 Go 校验逻辑不会自动转换成 Schema。

启用 `IncludeEnums` 时，带 `trim` 和 `oneof` 的字符串会保留 `enum` 供客户端读取标准值，同时用 `anyOf` 的另一个分支描述前后带空白的输入。关闭枚举导出后，两个分支都不会列出候选值。

生成器对未知自定义编码器和过深、过大的响应结构保留开放 Schema。函数校验器、跨字段关系、复杂 JSON 嵌入冲突、时间解析细节和运行时错误映射仍以服务端行为为准。不要直接把内部 `Policies()` 当作公开文档。

`optional.Field[T]` 配置 required 时可以省略，传入具体值后才校验。需要禁用省略及 null 时使用 present。生成器与路由参数目录共用 `Parameter.Required()`，不会把 dive 后的元素规则当成数组的必填声明。

## 省略与显式空值

required 列表描述必须出现的键，可空类型描述是否接受 JSON null。默认值只在键缺失或按输入策略过滤后生效。带默认值且由 required 校验的指针可省略，直接传 null 会被拒绝。文档使用路由编译后的参数元数据，不包含默认值原文。

对声明 `ifpresent,required` 的字段，文档允许省略。切片的 `unique` 约束对应 `uniqueItems: true`。`omitempty,unique` 允许省略字段，传入数组时仍须满足唯一性。UTF-16 码元和字节长度与 OpenAPI 的字符长度语义不同，`utf16max` 和 `bytesmax` 不生成 `maxLength`。见[输入规则](../../validation/tags/README.md#业务输入规则)。

## 在启动时检查并提供文档

```go
doc, err := openapi.NewHandler(api, openapi.Options{
    Title: "报表", Version: "1.0.0",
    OperationIDs: []string{"report.preview"},
    StrictResponses: true,
})
if err != nil {
    return err
}
mux.Handle("GET /openapi.json", doc)
```

`Generate` 和 `NewHandler` 默认允许开放类型。`StrictResponses` 会汇总选中操作的未约束 JSON 响应，包含操作 ID、方法、路径和原因。检查覆盖嵌套字段、集合元素、未知自定义编码器和递归预算。文件、HEAD 和无响应体接口不需要 JSON 模型。已确认的动态接口可用 `AllowDynamicResponses` 按操作 ID 显式豁免，重复、未选中的 ID 或未开启严格检查时设置豁免均报错。

`NewHandler` 构造时生成一次文档，GET 复用同一份内容，HEAD 只返回响应头，其他方法返回 405。请在启动时构造一次。访问范围与认证仍由业务入口决定。

`WithMultipart` 声明生成 `multipart/form-data` 请求体。`MaxFiles: 1` 的文件字段为 binary 字符串，允许多文件时为 binary 数组。`FileLimits` 指定的下限决定必填项，多文件字段同步输出显式 minItems 和 maxItems。跨字段总数和内容校验由服务端执行。

## 认证和失败响应

`Options.BearerAuth` 与 `Options.APIKeyHeader` 仅为选中的 authenticated 操作生成认证描述。两者都设置时表示任选其一，公开接口与独立资源授权不继承该要求。只有服务实际支持的凭据才应写进文档，生成器不改变运行时认证。

使用统一错误响应时可开启 `Options.ErrorEnvelope`。非 HEAD 操作的 default 响应引用共享错误模型，`success` 固定为 false，`data` 固定为 null。业务错误码及自定义写出仍由应用描述。

新增和编辑的 `present` 分别决定各自的 required 列表。数组转换描述在 items 中，`accept=json` 接受任意符合可空策略的 JSON 值。默认值原文不公开。

### 约束与错误状态

数字兼容字符串时，字符串分支用 pattern 区分整数、无符号整数和小数格式。数组元素使用 items 表达。数值范围、目标位宽和转换后校验以服务端为准。

字符串和数组支持长度约束。带 `trim` 的字符串用 `pattern` 描述去掉首尾空白后的字符数。例如 `input:"trim" v:"len=3"` 接受 `" abc "`，拒绝 `" a "`，中间的空格和换行仍计入长度。未配置 `trim` 的字符串继续使用 `minLength` 和 `maxLength`。见[报表名称的边界测试](../../examples/http/validation/write_test.go)。

使用 `json:",string"` 时只描述传输类型，解码后的数值范围不转换为字符串长度。`dive,present` 和 `dive,required` 会从指针元素的允许类型中排除 `null`。显式设置 `Options.IncludeEnums` 后才导出简单 oneof 候选值，带引号或条件规则不展开，请先确认这些候选值适合公开。

`ErrorEnvelope` 为非 HEAD 操作补充 400、500 和 default 响应，有请求体时增加 413、415，受保护操作增加 401、403。框架不会推断业务错误码。

`Options.BusinessErrors` 通过操作 ID 指定 [httperror.Mapper](../httperror/README.md)。开启 `ErrorEnvelope` 后，每个涉及的状态码复用统一错误模型，`x-business-errors` 按声明顺序列出该状态的公开 `code` 和 `message`。相同状态的框架错误仍可能返回其他错误码。未选择的操作、HEAD、空映射器或未启用统一错误响应都会使生成失败。

文档声明不会安装运行时映射。仅为确实可能返回这些错误的操作指定映射器。见[报表示例](../../examples/http/validation/api.go)及其[请求和文档一致性测试](../../examples/http/validation/api_test.go)。

## 响应标量与枚举

[报价预览](../../examples/http/openapi/quote.go)将价格编码成定点字符串。业务确定编码契约后，在生成文档时显式选择相应的值类型。

```go
opts.StrictResponses = true
opts.ResponseScalars = map[reflect.Type]string{
    reflect.TypeFor[cents](): "string",
}
opts.IncludeEnums = true
opts.ResponseEnums = []reflect.Type{reflect.TypeFor[quoteStatus]()}
doc, err := openapi.Generate(api, opts)
```

- `ResponseScalars` 只接受具名非指针值类型，值或指针须实现 JSON 或文本编码。可声明 `string`、`integer`、`number`、`boolean`。仅实现文本编码时只能声明 `string`。不能覆盖框架 ID、毫秒时间、time.Time、json.Number 或 json.RawMessage。生成器不运行编码器，输出格式和空值语义应以业务的真实 JSON 回归为准。可空值通过指针表达，不能把任意对象声明为金额。
- `ResponseEnums` 要求开启 `IncludeEnums`，仅选择声明了 `EnumValues() []T` 的普通整数或字符串类型。拒绝重复声明、无效候选值以及自定义编码类型。只打开 `IncludeEnums` 将保持原来的输入枚举行为。响应中的 `,string` 数字按编码后的字符串描述，不附加数字候选值。
- 类型清单只在本次生成中生效，包括嵌套对象、数组元素、映射值和指针。严格检查按操作报告首个不完整字段的位置，例如 `data.records[].price`。对只返回 error 的声明式方法，默认 200 信封中的 data 已经是 null，无须使用 any 占位。
- 输出类型声明不影响参数绑定、错误映射或运行时写出。候选值需覆盖可能返回的历史状态，避免将只对写入生效的限制误用于读取。按业务公开范围选择文档，动态响应的豁免仍以操作 ID 为单位。

## 对比公开契约

`Compare(previous, current)` 接收两份本包生成的 JSON，返回有序的 `[]Change`。双方都必须有合法的 `info.version`，比较时忽略其值、对象键顺序和排版。重复键、非法编码或多段 JSON 会报错。比较整数不会经过浮点数。`Change.Kind` 为 `ChangeKind`，`Operation` 和 `Field` 标记位置，报告不复制枚举或默认值。

| 变化 | 分类 |
|---|---|
| 操作删除、访问策略变化 | `OperationRemoved`、`AccessChanged` |
| 增加必传输入、枚举缩小、移除 null | `InputRequired`、`EnumNarrowed`、`NullRejected` |
| 字段类型变化、响应字段删除、响应退化为开放结构或扩大响应枚举范围 | `TypeChanged`、`ResponseFieldRemoved`、`ResponseOpened` |
| 新增操作或未归类差异 | `Review` |

这是对已导出接口的差异摘要。它检查框架生成的内联参数、请求体、响应、数组与可空结构，不能穷举同一操作的所有变化，也不会解析外部引用或推断业务校验。只有相等时返回空列表。模板的 `openapi diff` 输出 JSON，`openapi check` 遇到差异继续失败。

`v:"enum"` 与简单 `oneof` 同样受 `IncludeEnums` 控制。`input:"text"` 总是描述原始字符串，内部转换后的数字和枚举不作为文本候选项发布。
