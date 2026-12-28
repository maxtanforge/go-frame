# Managed logging

`Open(RuntimeOptions)` validates the format, level and file settings and opens the log
file before returning. Keep the returned `Runtime`, use `Logger()` for records,
and call `Close()` at shutdown. `New(Options)` remains a stdout convenience.

用 `logger.IntoContext(ctx, lg)` 传递请求日志。HTTP、认证、SQL 和 Ent 适配器共享这个 `*slog.Logger`，保留已绑定的字段与脱敏处理器。`logger.FromContextOr(ctx, fallback)` 优先使用上下文中的日志对象，缺失时使用显式后备值，两者均为空时使用 `slog.Default()`。适配器不打开或关闭日志文件。

The default format is `console`, for stdout and files alike. It uses the layout `[YYYY-MM-DD HH:mm:ss.SSS] [level] message`, with
lowercase levels and ordered, inspect-style metadata objects:

```text
[2026-10-10 12:00:00.000] [info] service started { service: 'orders' }
[2026-10-10 12:00:00.015] [info] request complete { method: 'GET', path: '/orders', status: 200 }
```

访问与操作日志的 `duration_ms` 在控制台和 SLS 文本中四舍五入到最多两位小数，例如 `4.99863` 显示为 `5`，`0.12687` 显示为 `0.13`。JSON 日志保留原始数值。

Metadata stays on one line, including long nested objects and arrays. Scalar
newlines are escaped; values are never split or truncated. Console and files use
the same layout, and SLS puts that text in its `message` while retaining one JSON
line per record. JSON formatting is unchanged.

`context` and `service` are ordinary metadata; no PID or module header is added.
Groups stay nested and strings/control characters are escaped. A root string
`stack` is displayed as indented continuation lines, written together with the
header so concurrent records and rotation cannot split a stack block. Nested
stack fields remain ordinary metadata. Messages escape non-printing characters,
including terminal controls and Unicode line separators. Stack blocks preserve
newlines and tabs for indentation while escaping other non-printing characters.
File and redirected stdout output are plain text; terminal stdout colors info
green, warn yellow, error red and debug blue. `NO_COLOR` or `TERM=dumb` disables
colors. Coloring happens at the stdout sink, so files and JSON never contain ANSI
color codes. Terminal detection uses go-isatty for Windows and Unix support.
`Options.Timezone` selects an IANA display timezone; empty preserves the record's
timezone. Service `LOG_TIMEZONE` (UTC by default) controls both record timestamps
and archive filenames. Service configuration enables automatic source locations for JSON; direct
logger construction supports `AddSource` for either format.

Set `Options.Format: "json"` (or service config `LOG_FORMAT=json` / `log.format: json`)
for general newline-delimited structured JSON. The existing
`time`, `level`, `msg`, source, stack and application fields remain structured;
groups are nested JSON objects. One format applies to all enabled sinks.
Deployments parsing JSON should explicitly select `json`.

For the four-field SLS JSON format, use `Options.Format: "sls"` or
`LOG_FORMAT=sls` / YAML `log.format: sls`:

```json
{"message":"[2026-10-10 12:00:00.123] [info] service started { service: 'orders' }","env":"prod","level":"INFO","pid":"1234"}
```

`message` is the same uncolored text as console/file format, including metadata
and stack blocks (escaped inside one JSON line); `level` is uppercase and `pid`
is a decimal string. `Options.Environment` supplies `env`, defaulting to
`production` for direct logger construction. Service configuration supplies
`APP_ENV` verbatim (for example `dev`, `staging`, `prod`). Application fields cannot override
the four SLS fields; they remain in the formatted message. Use `json` when
individual application fields must remain separate structured JSON properties.
SLS format emits the content object for a collector, not the API request envelope.
The shipping agent owns the SLS record timestamp, topic and source. No SLS SDK
or shipping agent is included. One selected format applies to stdout and files;
file output defaults to readable console text and is always uncolored.

`Open` accepts empty (console), console, json or sls, case-insensitively, and rejects
unknown formats or timezones before opening files. `New` falls back to console
for an unknown format, or the record's timezone for an unknown timezone, and warns.
Service configuration accepts `console`, `json` or `sls`.

```go
runtime, err := logger.Open(logger.RuntimeOptions{
    Options: logger.Options{Level: "info", AddSource: true},
    File: &logger.FileOptions{Path: "logs/service.log"},
    Stdout: true,
})
if err != nil { return err }
defer runtime.Close()
runtime.Logger().Info("service started")
```

File defaults are 100 MiB, 10 archives, 7 days, gzip enabled, UTC archive names.
`MaxSizeMB: 0` selects the 100 MiB default.
`MaxBackups`, `MaxAgeDays`, and `Compress` are pointers: nil selects the default;
explicit zero retention means unlimited, and explicit false disables gzip.
Count and age limits both apply: an archive is removed when either limit excludes
it. These settings do not impose a hard disk quota: rotation and compression need
temporary disk space, including space for the original and compressed archive.
Timezone accepts IANA names. Provide zoneinfo on the host or embed time/tzdata
in the application entry point.
Parent directories are created automatically. A single encoded record larger
than the file size limit is rejected without truncating it.
If rotation fails while the active file remains writable, the writer continues
appending up to twice the configured file limit and retries rotation after
one second. ErrorCount and OnError still report the failure. Beyond that limit
writes fail until recovery. The maximum size of an individual record is unchanged.
Relative file paths are resolved to absolute paths when opened, so later working
directory changes do not redirect rotation or maintenance.

`SetLevel` accepts debug, info, warn, error, or empty (info), case-insensitively.
Existing child loggers see level changes. `Rotate` archives the current nonempty
file; empty rotations still schedule retention. Unique archive names survive rapid
rotations and restarts. Retention also runs on open and only recognizes archive
names belonging to the configured base file. Each path must have a single owner;
sharing the same file between runtimes or processes is unsupported.

Writes and archive publication are serialized. Each file runtime owns one
maintenance worker with a 16-job queue for gzip and retention. Logging continues
during compression; when the queue fills, rotation waits for capacity while
holding the write lock, applying bounded backpressure. Retention protects queued
archives until their compression attempt finishes, so count limits may temporarily
be exceeded. Opening still performs startup retention synchronously. Close drains
all queued work before returning; slow storage or compression can delay shutdown.
Successful writes are not an
fsync durability promise. After `Close`, records fail and cannot reopen the file;
repeated and concurrent close returns the same result, and stdout is never closed.

All configured sinks are attempted independently. Output and lifecycle failures
(including short writes) increment `ErrorCount`. Since slog discards handler
errors, an `OnError` callback reports them outside handler/writer locks. Reports
are limited to one per second, recursive/concurrent reports are suppressed, and
callback panics are isolated; a panicking callback does not hide the failure, which
is written to stderr together with the panic value. Suppressed failures still
increment the counter.
Callbacks should return promptly, be concurrency-safe with their other callers,
and report through an independent output channel. Callback execution is synchronous
and can add latency to the operation reporting the failure.
Without a callback, reports go to stderr. `Rotate` returns archive publication
errors directly; `Close` returns file close errors and the first background failure.
Background failures increment ErrorCount
immediately and the latest unreported failure is reported by the next logging,
Rotate, or Close call. Close also returns the first background failure, even if
already reported. Only the first failure and latest pending report are retained
to bound error storage; individual failures still increment the counter. This
keeps callbacks outside the worker so a callback can safely call Close. Validation
errors are returned directly. Compression failures
preserve the uncompressed archive unless independent count/age retention removes it. Compression is attempted for newly rotated
files only. Opening a runtime runs retention but does not retry compression of
older uncompressed archives, including archives left by a compression failure or
an interrupted process. Gzip enabled therefore does not guarantee that every
existing archive is compressed; recovering those archives requires separate
maintenance.

Gzip intermediates use `.<archive filename>.logger-gzip-<digits>` names. Opening
or maintaining a runtime removes interrupted regular intermediates belonging to
its exact log basename, even when compression is disabled. Cleanup failures are
returned (and counted/reported for runtime operations). Symlinks, directories,
other basenames, and legacy ownerless `.logger-gzip-*` files are left untouched;
legacy intermediates require operator cleanup. This recovery assumes one owner
per path; worker retention and recovery never run concurrently with compression.
The original archive remains available after interrupted compression, subject to retention.
An interruption after publishing the gzip but before removing the source can
leave both copies; they remain separate archives for retention, without automatic
deduplication. Recovery does not promise durability across storage failure.

Archive and intermediate filename patterns are compiled once per owned file
writer. Maintenance retains the same literal-basename ownership rules without
rebuilding matchers on every rotation. The `LogMaintenance` benchmark isolates
this work, including worker coordination. LogRotate waits for completed background
maintenance to measure total rotation and gzip work rather than enqueue latency.

启用 `StackOnError` 后，错误记录的自动堆栈始终写入根级 `stack`。显式根级 `stack` 优先；
`WithGroup` 内的同名字段保留为嵌套元数据。Console 与 SLS 在消息正文后输出缩进堆栈，JSON 保留根字段。

When `StackOnError` adds an attribute, the handler clones the slog record first.
This allows copies of one record to pass through multiple handlers without
modifying shared attribute storage.

Stack capture reuses an 8 KiB scratch buffer through sync.Pool. Each stack
attribute copies its bytes into an owned string before returning the buffer, so
handlers may retain records safely. BenchmarkErrorStack measures the full ERROR
logging path with stack capture.

## 可选字段策略与分类轮换

`Options.Redaction` 接受 [redact 策略](../redact/README.md)。`FileOptions.Interval` 可选 hourly 或 daily，留空仅按大小轮换。使用文件时区，在跨界后的首次写入前轮换，重启参考非空活动文件的修改时间。时钟回拨不重复切片，空闲不创建空归档。容量和时间同时命中只轮换一次。

`RuntimeOptions.AccessFile` 与 `OperationFile` 根据顶层 kind 的 access 和 operation 选择单独的主文件，要求同时配置 File。路径必须独立。每个文件单独计算保留份数、天数和压缩。同步 stdout 时同条只写一次。Close 等待全部类别的归档维护完成。


分流依据脱敏前的顶层 kind。即使规则删除该字段，记录仍写到原定文件。通过 With 预先绑定的字段在绑定时执行一次脱敏，同一份处理结果供各输出使用。分组中的同名字段不会改变分流。

启动时清理当前文件名下符合轮换占位格式的空文件。运行中的归档维护保留在用占位文件。应用可直接使用 [startup.LogSettings](../../app/startup/README.md) 配置业务字段策略与分类文件。

## 诊断与关闭

ErrAttrs 的错误文本最多保留 2048 字节，内部错误仍需避免包含敏感值。分类文件关闭期间统一收集错误，父级完成关闭并通知等待者后执行回调。回调应快速返回，并使用独立的故障报告通道。
