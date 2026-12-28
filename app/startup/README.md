# Startup and logger ownership

Run 在加载配置前后、打开日志前和调用业务入口前检查取消和截止时间。配置加载或日志设置回调期间收到取消时，不再打开日志文件。打开后才发现取消时，仍由 Run 关闭日志。正在执行的同步回调不会被强制中断。

`LoggerOptions(LogSettings)` validates service identity and logging settings and maps them into logger options. `Run` also owns the
logging lifecycle around an explicitly supplied application callback.

`Log.Format` defaults to `console`, with readable text output for stdout
and files. Set `LOG_FORMAT=json` for structured JSON, or `LOG_FORMAT=sls` for
SLS JSON fields (`message`, `env`, `level`, `pid`). SLS `env` comes
from `APP_ENV`; `message` contains the same uncolored console-format text.
Format selection is independent of `LOG_OUTPUT=stdout|file|both`.
Console omits automatic source locations; JSON includes them. Direct logger
construction can explicitly enable `Options.AddSource` for either format.
`LOG_TIMEZONE` controls both record timestamps and archive filenames.

Import `github.com/maxtanforge/go-frame/app/startup` as `startup` and
`github.com/maxtanforge/go-frame/app/config` as `appconfig`.

```go
err := startup.Run(ctx, startup.RunOptions[appconfig.Config]{
    Load: appconfig.Load,
    Logging: func(c appconfig.Config) startup.LogSettings {
        return startup.LogSettings{Service: c.Service, Log: c.Log}
    },
    Run: runApplication,
})
// main translates err into an exit status; it does not log the same error again.
```

For business-owned settings, use that type as T and validate them in Load.
Logging extracts only ServiceConfig and LogConfig into LogSettings. Run validates
these two components, opens the logger, adds Service.Metadata() attributes, then
invokes the application. HTTP, database, Redis, lifecycle and ID settings are
outside startup logging. It starts no signal handling, SQL pools, HTTP listeners or global container.
Basic and records demonstrate explicit resource composition in their callbacks.

The logger stays alive until the callback has returned, so application shutdown
and resource cleanup can still write diagnostics. Early failures are logged once
through Fallback (slog.Default when omitted). Application errors are logged once
before close. A distinct close failure goes through the fallback and is joined
with the application error. Supply an independent fallback sink; it must not be
the owned logger being closed. Runtime panic closes the logger and propagates,
without claiming normal completion. No default global logger is changed.

Applications needing direct ownership of the logger runtime, such as configured's
dynamic SetLevel operation, may continue composing LoggerOptions and logger.Open.
They must retain the same single-owner reporting and cleanup responsibility.

## 日志扩展

`LogSettings.Redaction` 接收业务编译好的字段策略。`Run` 负责日志生命周期。使用 `LOG_OUTPUT=file`、`LOG_SPLIT=true`、`LOG_INTERVAL=daily` 时，实例目录内的 service.log、access.log、operation.log 各自按大小和自然日轮换。分流只处理已产生的事件。请将同一策略传入操作记录器，见 [服务模板](../../templates/service/internal/bootstrap/http.go)。
