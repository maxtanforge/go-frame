# Frame development CLI

Build with `go build -o frame.exe ./cmd/frame`. This tool supervises local
development; service structure is maintained in the business repository using
[the reference template](../../templates/service/README.md).

## Development supervisor

From the repository root, run `go run ./cmd/frame dev`. The default package is
`./examples/infrastructure/configuration`, with application arguments
`run --config examples/infrastructure/configuration/config.yaml --watch-config`.

Use `--dir`, `--package`, `--interval` (500ms), `--debounce` (300ms), and
`--stop-timeout` (12s) to configure the supervisor. Application arguments follow
`--`; even an empty `--` disables the sample arguments. Explicit `--package`
also disables sample arguments. Paths are relative to `--dir`.

The supervisor hashes `.go`, `go.mod`, and `go.sum` files recursively, including
test sources, with limits of 10,000 matching files and 16 MiB of source content.
Directory traversal also caps 100,000 total entries and 64 directory levels,
reads entries in batches, and checks cancellation between batches and files.
It skips symlinks and `.git`, `.frame-dev`, `logs`, `bin`, `vendor`, and
`node_modules` directories. YAML/config-only edits do not rebuild the process.
Scan failures retain the current app and retry at the next scan interval.

Builds run serially. Each successful, current build replaces the old process;
failed or stale builds retain it. An app that fails to start or exits waits for
the next source change rather than entering a restart loop. There is no
automatic rollback after a replacement starts. Each supervisor run owns a
unique directory under `.frame-dev`, cleaned on normal shutdown. Abruptly killing
the supervisor can leave that directory behind. Existing run directories are
never cleaned by another supervisor.

On Windows, builds and apps run inside separate kill-on-close Job Objects. A
private stdin-gated helper is assigned to its job before executing the program,
so descendants inherit containment. Restart/shutdown uses forced termination;
Windows graceful drain hooks are not promised. The internal `__frame_child`
entry point is not a user command. On supported Unix systems, process groups
receive SIGINT and then SIGKILL within the stop budget. SIGINT/SIGTERM cancel
the supervisor. Unix SIGKILL of the supervisor cannot run cleanup handlers.
Replacement waits for the Windows job to report zero active processes or the
Unix process group to disappear. A timeout prevents replacement. Unreaped Unix
zombies can conservatively cause a drain timeout; native Unix behavior must be
validated on the target platform.

Child output goes directly to the supplied stdout/stderr (terminal by default).
No shell evaluates user flags or application arguments.

## 按需生成业务模块

从框架根目录执行 `go run ./cmd/frame module --dir ../myservice orders`。目标必须已有 go.mod，名称以小写字母开头，仅含小写英文字母或数字。生成 internal/orders 下的 router.go、handler.go、model/dto.go、model/vo.go 和路由测试。

实现 Service 后显式调用 Register。生成的组要求认证，不自动注册、不写数据库、不修改 go.mod。已存在的模块目录会报错。若写入过程中出现磁盘错误，检查并处理新建目录中的部分文件后再运行。

脚手架用 `BindMethods` 显式注册创建、详情、更新、删除和列表五条路由。处理方法和 DTO 的分工见[分类示例](../../examples/applications/api/README.md)。列表 DTO 嵌入 pagination.Input，Service.List 接收已验证的 Window，Handler 使用 Map 输出公开 VO。生成的测试覆盖路由认证声明、正常分页和非法大小。
