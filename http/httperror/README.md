# HTTP 错误契约

`httperror.Error{Status, Code, Message, Err}` 在请求解析和响应输出之间共享。
Message 是明确允许公开的文案，Err 保留内部原因。respond 优先处理请求取消和超时，
再映射 HTTP 错误；不会因为内部原因包含 validation.FieldError 而公开它。

业务领域可以返回普通 Go error，由 HTTP 入口选择状态码和公开文案，领域层不必依赖本包。

## 启动时校验业务错误

```go
mapper, err := httperror.NewMapper(
    httperror.Rule{Target: ErrNameTaken, Status: 409, Code: 40901, Message: "报表名称已存在"},
)
if err != nil {
    return err
}
policy := &respond.ErrorPolicy{MapError: mapper.MapError}
```

把 policy 传给 `router.Options.Errors`。独立绑定也可配置 `binding.Options.MapError`，同一入口只选一处。映射按声明顺序用 `errors.Is` 判断，多个错误命中时取首条，原始错误树留在 Err 中。已有 HTTP 错误、取消、超时和未知错误原样返回。router 的框架校验与认证错误仍由原策略处理。

- 规则不能为空。Target 使用可比较且不可变的业务哨兵，不能重复或包含取消、超时及已有 HTTP 错误。调用者负责保证自定义匹配逻辑并发安全。
- Status 限 400–599。Code 非负，零值取 Status。相同 Status 下 Code 唯一。Message 必须是非空白的有效 UTF-8 公开文案，不能使用内部错误文本。
- `Rules()` 返回按匹配顺序排列的副本，Target 保留原身份。只向客户端提供公开字段。通过 [OpenAPI](../openapi/README.md) 按操作发布，见[报表写入示例](../../examples/http/validation/api.go)。

## 多条消息使用同一个 HTTP 状态

旧协议的 code 固定等于 HTTP 状态时使用 `httperror.NewStatusMapper(rules...)`。不同 Target 可以共用同一状态，每条规则的 Code 只能省略或等于 Status。原有 `NewMapper` 继续要求同一状态下的 Code 唯一。

[报价示例](../../examples/http/openapi/quote.go)将金额格式错误和小数位数超限分别映射到 400。运行时保留第一条命中的公开消息和完整错误链，OpenAPI 通过 `BusinessErrors` 列出两条消息。双重包装、请求取消和超时的处理规则与 `NewMapper` 相同。
