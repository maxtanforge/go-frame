# HTTP 响应与错误

`respond.Adapter` 将返回 `(any, error)` 的 handler 转为 HTTP handler，统一响应包络、
错误映射与 panic 处理。请求解码位于 [request](../request/README.md)，公开错误类型位于
`http/httperror`；这些组件不要求业务用例依赖 HTTP。

```go
import (
    "github.com/maxtanforge/go-frame/http/httperror"
    "github.com/maxtanforge/go-frame/http/respond"
)

// 在 respond.Handler 中返回；cause 仅用于内部诊断。
return nil, &httperror.Error{Status: 409, Code: 1001, Message: "订单状态冲突", Err: cause}
```

示例是 handler 内的片段。`Message` 公开给客户端，`Err` 保留内部原因；
HTTP 边界统一使用 `httperror.Error`。

## 响应契约

```json
{"code":200,"data":null,"message":"成功","success":true,"timestamp":1790000000000,"traceId":"..."}
```

成功默认为 HTTP/code 200；nil 数据输出 null，`respond.WithMessage` 修改成功文案。
`timestamp` 是 Unix 毫秒；业务的 `time.Time` 仍遵循 encoding/json，需要毫秒整数时
显式使用 `respond.MillisTime`。分页直接返回 [pagination.Page 或 Slice](../../pagination/README.md)。

| 情况 | 行为 |
|---|---|
| `httperror.Error` | Status 限于 400–599，否则记录 ERROR 并返回安全的 500（忽略公开 Message/Code）；有效状态的 Code <= 0 时使用 Status；Err 不输出 |
| `validation.Errors` | 400，仅首条安全 Message，data 为 null；业务 `%w` 包装的集合经 errors.As 同样识别，完整集合仍可供内部读取 |
| 低层 `validation.FieldError` | 400，安全通用消息，data 为 null |
| `validation.ErrLimit` | 400，安全通用消息；与 ErrSchema 合并仍为 500，不公开部分校验结果 |
| `principal.ErrUnauthenticated` | 401，添加 WWW-Authenticate: Bearer |
| 未知错误、序列化失败、未提交前 panic | 500，公开通用文案并保留内部日志 |
| 请求 context 的 deadline 到期 | 响应未提交时 504 |
| 子操作返回 DeadlineExceeded，请求 context 仍有效 | 按显式 httperror.Error 映射，否则走正常错误分类；裸超时为 500 |
| 请求 context 已取消 | 不追加写出；按 DEBUG 记录一次，默认级别不输出；单独的业务操作取消不等于请求取消 |
| 响应已提交后错误／panic | 不追加包络；panic 通过 ErrAbortHandler 中止传输 |

错误匹配有顺序：请求取消、请求 deadline 优先于公开错误；显式 httperror.Error 的内部原因
不会再被展开为客户端字段诊断。直接写 ResponseWriter 会绕过成功包络；流式接口自行
管理输出。原生 handler 可用 `respond.Recoverer`，需要输出错误时用 `respond.WriteError`，
必须在提交响应前调用。超时是协作式取消，框架不强制终止业务 goroutine。
提交前同时检查取消状态和绝对截止时间；即使 deadline 定时器尚未发布取消状态，
已经过期的响应也返回 504。JSON 序列化耗尽预算时同样执行此检查。

字段错误集合没有安全消息时使用“请求参数不正确”。ErrSchema 为声明错误，返回 500；适配器不修改原始集合，不从任意内部 error 文本生成公开消息。

自动校验映射先检查整条错误链的 Schema 分类：声明错误与字段错误或集合通过
`errors.Join` 合并、再经 `%w` 包装，仍返回 500 并保留内部日志。`request.ErrSchema`
同时归入 `validation.ErrSchema`，诊断文字与原有 `errors.Is` 匹配保持有效。
请求取消、deadline 和显式公开错误的优先级仍按上面的契约执行。

响应映射与序列化失败的处理见[输入输出与失败契约](../../docs/architecture.md#输入输出与失败契约)。

## 错误策略与流式下载

在 router.Options.Errors 配置 `ErrorPolicy`。MapError 将业务错误转成带公开提示的 httperror.Error，业务码由调用方定义。解码、校验、认证和上下文错误跳过业务映射。绑定阶段的普通内部错误沿用安全的 500 响应。映射器返回 nil 或带类型的 nil 指针时，保留原始错误。OnError 在请求结束时观察一次终态，包含 HTTP 状态、业务码、阶段、接口标识、trace ID 与内部原因。直接写出的错误状态也会触发观察，但可能没有 Go 错误。

`WriteFile` 接管 File.Body，取消时 Close 必须能打断 Read。HEAD 校验文件名、类型和正文来源后直接返回响应头，关闭流且不读取正文。GET 首次读取失败可返回标准错误。提交前请求已到期时，`Adapter` 返回 504。传输未完成时把错误返回给 `Adapter`，由它记录 stream 失败并通过 `http.ErrAbortHandler` 中止传输，不追加 JSON。客户端须检查读取错误。全部发送完成后出现的 Close 错误单独记录，保留已完成的响应。名称使用文件名，不允许路径。示例见[已有文件的 GET 和 HEAD](../../examples/http/download/download_test.go)。

## 默认公开消息

将以下策略传给 router.Options.Errors。未设置的字段保留默认文案，显式业务文案和校验消息优先。

```go
policy := &respond.ErrorPolicy{
    Messages: respond.Messages{
        Success: "OK", Failure: "Failed", Internal: "Service unavailable",
        Invalid: "Invalid input", Unauthorized: "Unauthorized", Timeout: "Gateway timeout",
    },
}
```

响应编码失败时，回退包络与 OnError 事件均使用 500。下载已开始后，取消引起的提前 EOF 会中止传输。调用方必须检查完整读取结果。

## 直接生成下载内容

已有文件流使用 `File.Body`。编码器接收 `io.Writer` 时可使用 `GeneratedFile`。原生 HTTP 入口可调用 `file.Send(w, r)`，DTO 方法直接返回该值。

```go
return respond.GeneratedFile{
    Name: "report.csv",
    ContentType: "text/csv; charset=utf-8",
    Write: func(ctx context.Context, dst io.Writer) error {
        return exportCSV(ctx, dst)
    },
}, nil
```

生成器在请求内同步执行，第一次非空写入时才提交响应头。成功且没有内容时返回空文件。HEAD 只校验元数据，不调用生成器。生成器需自行关闭所创建的资源、检查编码器的 Flush 错误并响应取消，不能保留 writer。写出之前的错误走标准错误响应，部分写出后的失败会中止传输。参见 [portal 下载](../../examples/applications/portal/internal/report/handler.go)。
