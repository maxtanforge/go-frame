# 按操作 ID 生成 OpenAPI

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

完整示例见 [portal](../../examples/portal/main.go)。生成器不自动开放文档路由。按部署环境决定是将 spec 写入文件、在内部服务提供，还是公开其中的接口。

| 范围 | 行为 |
|---|---|
| 选择 | 标题、版本和操作 ID 列表必填。拒绝未知、重复、未绑定 DTO 的声明，以及不支持的通配符和正则路径 |
| 请求 | 从编译结果读取路径、查询、JSON、表单和嵌套字段。支持必填、可空、部分数字边界和类型转换。`x-pagination` 提供服务端分页策略 |
| 成功响应 | 输出信封、响应数据结构、204 或二进制内容。文件类型默认 `*/*`，固定类型在 FileMediaTypes 指定，不带字符集等参数 |
| 访问 | `x-access` 标记 public、authenticated 或 resource。认证协议、签名规则、实际权限及业务错误码由应用补充 |
| 隐私 | 不复制 Go 类型名、内部标签、中间件、原始默认值和自定义规则参数。接口摘要、标签、字段名及公开 VO 需要业务审核 |

生成器对未知自定义编码器和过深、过大的响应结构保留开放 Schema。函数校验器、跨字段关系、复杂 JSON 嵌入冲突、时间解析细节和运行时错误映射仍以服务端行为为准。不要直接把内部 `Policies()` 当作公开文档。

`optional.Field[T]` 配置 required 时可以省略，传入具体值后才校验。需要禁用省略及 null 时使用 present。生成器与路由参数目录共用 `Parameter.Required()`，不会把 dive 后的元素规则当成数组的必填声明。

## 省略与显式空值

required 列表描述必须出现的键，可空类型描述是否接受 JSON null。默认值只在键缺失或按输入策略过滤后生效。带默认值且由 required 校验的指针可省略，直接传 null 会被拒绝。文档使用路由编译后的参数元数据，不包含默认值原文。
