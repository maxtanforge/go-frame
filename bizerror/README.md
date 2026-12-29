# 业务错误哨兵

`github.com/maxtanforge/go-frame/bizerror` 仅依赖标准库，用于 HTTP、任务和消息消费共用的业务条件。普通内部故障仍可使用 `errors.New` 或带 `%w` 的包装。

```go
var ErrUnavailable = bizerror.New("member_unavailable", "成员不可用")
```

在用例中返回或包装这个哨兵，通过 `errors.Is(err, ErrUnavailable)` 判断。不同声明即使代码、文案相同也有不同身份。`Code()` 和 `Error()` 返回稳定的符号标识，`Message()` 返回声明的公开文案。不要使用请求内容或底层错误创建声明。

`New` 只构造声明。装配时可以调用 `Validate()`，非法声明匹配 `ErrInvalid`。标识为 1 到 64 字节，首字符为 ASCII 小写字母，后续允许小写字母、数字和下划线。文案是非空白 UTF-8 文本，最多 1024 字节，不能含控制字符。内容是否适合公开由业务复核。

HTTP 入口通过 [httperror.NewBusinessMapper](../http/httperror/README.md#映射业务声明) 预检并明确允许公开的哨兵。未声明的错误不会根据标识或文案自动公开。符号标识不改变接口的数字业务码。完整接入见[会员目录](../examples/applications/modelreuse/directory.go)。
