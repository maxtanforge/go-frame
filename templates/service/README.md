# 独立业务服务起点

本目录用于创建自己的业务工程，包含问候功能、配置、日志、健康检查和资源生命周期。
SQL/Redis 默认关闭，认证按业务需要显式接入。业务按功能聚合，库组件仍从各自能力包导入。

只想理解启动机制，可先读 [basic](../../examples/basic/main.go)；
需要 DTO、VO、Service、Store 和事务的完整参考，读[分类业务](../../examples/applications/api/README.md)。
档案授权、强类型下游调用和设备事件恢复见分类业务目录中的
[profile](../../examples/applications/api/internal/profile/README.md) 与
[devicesync](../../examples/applications/api/internal/devicesync/README.md)。
其他能力接线见[示例导航](../../examples/README.md)。

## 创建业务工程

推荐在框架源码根目录运行 `go run ./cmd/frame new --dir .. --module example.org/shop shop`。生成器已写好 module 和 Go 源码导入路径，直接从第 3 步开始。以下手动步骤也可用于已有项目。

1. 使用 Go 1.27.5 或更高兼容版本，从所选标签复制整个 `templates/service` 目录到业务仓库。该目录有自己的 `go.mod`。
2. 把 `go.mod` 中的 `example.com/service` 和 `cmd/api`、`internal` 源文件中的同名导入前缀替换为业务模块路径。
3. 在业务仓库根目录执行以下命令，核对版本并运行模板测试。开发未发布的框架代码时改用[本地联调](#本地联调)。

```sh
go mod tidy
go list -m github.com/maxtanforge/go-frame
go test ./...
```

当前模板固定 `v0.5.2`。可选的 `convert` 仅在业务代码显式调用时参与字段转换。接口对比中的 `response_opened` 也会报告响应枚举新增候选值或移除限制。从候选分支创建工程时，先确认对应标签可下载，否则按[本地联调](#本地联调)验证。使用发布版本时，`go list -m` 应显示这个版本且没有本地替换路径。将 `go.mod` 和 `go.sum` 提交到业务仓库。

## 离线检查接口

在生成的服务根目录执行。命令加载同一份配置，复用启动时的路由编译过程，不连接数据库、Redis，不监听端口，也不创建日志文件。

```sh
go run ./cmd/api routes --config config.yaml
go run ./cmd/api routes check --config config.yaml
go run ./cmd/api openapi export --config config.yaml > baseline.json
```

在改动前导出并保留基线。修改 DTO 或升级依赖后，在相同配置下运行以下命令。已有基线时直接比较，避免用当前结果覆盖旧文件。

```sh
go run ./cmd/api openapi diff baseline.json --config config.yaml
go run ./cmd/api openapi check baseline.json --config config.yaml
```

`routes` 输出按路径和方法排序的内部检查清单，包含公开性、资源检查、命名中间件执行顺序、操作 ID、必填字段和路由级慢请求阈值。省略阈值表示继承。不要把内部清单当作公开接口。新增依赖时，保留可离线构造的声明，不能把探活当成编译的先决条件。

`routes check` 编译完整路由并严格检查所选公开响应。导出范围由 [inspect.go](internal/bootstrap/inspect.go) 中的 `OperationIDs` 明确指定，默认只包含 `greeting.create`。

`openapi diff` 和 `openapi check` 后先写基线文件路径，再写配置选项。文件名以 `-` 开头时，请写成 `./-baseline.json`，避免与选项混淆。基线必须是 UTF-8 编码的单份 JSON 文档，不能重复声明同一对象键。`info.version` 必须是非空白字符串。对比时忽略 JSON 排版、对象键顺序和合法的 `info.version` 值变化，其他差异都会使检查失败。差异须人工评估，新增接口也会触发检查。

### 接口变化分类

`go run ./cmd/api openapi diff ./baseline.json` 返回按操作、字段和类别排序的差异数组。访问策略、必填、枚举、null、响应字段和类型是重点检查项。只有选择导出的接口可见。需比较公开枚举时，在导出两份文档前统一启用 `IncludeEnums`。`diff` 允许有差异时查看报告，严格验收继续使用 `openapi check`。

## 装配接口与依赖

复制模板后先调整模块路径。需要按字段更新的模块可在框架仓库执行 `go run ./cmd/frame module --dir ../myservice --style domain --patch products`，再由业务实现 `domain.Repository` 并注入 `domain.New`。要生成普通 CRUD，在框架仓库执行 `go run ./cmd/frame module --dir ../myservice orders`，可选生成 `internal/orders`。实现生成的 Service 接口，在启动处调用 Register，再将根组 Build 的结果交给 NewAuthenticated。已有目录不会被覆盖。

Dockerfile、编排清单和发布流程由业务工程按实际环境维护；本模板只提供应用代码和开发入口。

请求关联 ID 使用雪花生成器，`ID_NODE` / `framework.id.node` 默认 0；多实例须分配不同节点。
生成器在启动时创建并复用，日志、响应头和响应包络使用同一个十进制字符串 traceId。
普通请求写访问日志。问候路由组启用操作事件，动作名来自 DTO 的 `operationId`。查询、路径参数和 JSON 正文默认关闭。升级时逐条核对需要留存的字段，显式开启对应来源并设置白名单。
自定义脱敏名单与内置、上层名单累加。
字段选择、内置脱敏和大小限制见 [操作日志](../../telemetry/operation/README.md)。

在 [router.go](internal/greeting/router.go) 中，若确需留存经审核的 `name` 字段，可改用以下声明。启用后字段值会进入日志，生产环境需先确认数据保留策略。

```go
g := endpoint.NewGroup("").WithoutVersion().Operation(operationhttp.Metadata{
    Mode: operationhttp.Enabled,
    Request: operationhttp.RequestOptions{
        Body: operationhttp.Enabled, BodyFields: []string{"name"},
    },
})
if err := g.Bind(Handler{service: service}.Greet); err != nil {
    return nil, err
}
```

`WithoutVersion()` 保持原有路径 `POST /greetings`。新功能默认使用 `/v1` 前缀。

接入认证时，保留 feature 返回的 Route 声明和现有 Service/Handler，在 bootstrap
集中汇总声明并通过 router.NewAuthenticated 的 Routes/Groups 编译，显式注入 Verifier
及公开的健康端点。依赖资源的 feature 在资源就绪的组合 Hook 中构造，所有路由装配
都须在 HTTP 开始监听前完成。后续增加数据库或多个 feature 时，继续由 bootstrap
注入具体依赖，事务范围由用例定义；业务层无需接收整个框架配置或资源集合。

`TRUSTED_PROXIES` / `trusted_proxies` 可配置逗号分隔的代理 IP/CIDR，默认不信任转发头；
HTTP 使用 `request.ClientIP(r)` 取得已解析的地址。

## 本地联调

若业务项目与框架源码是同级目录，且框架目录名为 `go-frame`，在业务项目中临时使用本地源码。

```sh
go mod edit "-replace=github.com/maxtanforge/go-frame=../go-frame"
go mod tidy
go test ./...
```

正式版本可下载后，移除替换并复核最终依赖。若使用外层 `go.work`，在独立终端设置 `GOWORK=off` 后再检查。

```sh
go mod edit -dropreplace=github.com/maxtanforge/go-frame
go get github.com/maxtanforge/go-frame@v0.5.2
go mod tidy
go list -m github.com/maxtanforge/go-frame
go test ./...
```

## 开发、检查和构建

以下命令在复制后的业务目录执行：

```powershell
go mod tidy
go run ./cmd/api config check --config config.yaml
go run ./cmd/api config explain --config config.yaml
go run ./cmd/api version
go run ./cmd/api run --config config.yaml
go test ./...
go vet ./...
go build -o bin/api.exe ./cmd/api
```

Unix 将输出路径改为 `bin/api`。注入版本信息的构建示例：

```powershell
go build -ldflags '-X main.version=1.0.0 -X main.commit=YOUR_COMMIT -X main.buildTime=2026-09-29T00:00:00Z' -o bin/api.exe ./cmd/api
./bin/api.exe version
```

自动重建使用业务 go.mod 已选择的框架版本（本地 replace 同样生效）：

```powershell
go run github.com/maxtanforge/go-frame/cmd/frame dev --dir . --package ./cmd/api -- run --config config.yaml
```

业务模板没有 `./cmd/frame`。开发 CLI 监视 Go 源码；修改 YAML/dotenv 后应重启，
本模板没有启用配置热重载。Windows 开发重启会终止子进程；验证优雅退出时直接运行服务。

## 配置和业务入口

优先级：默认值 < 显式 YAML < 显式开发 dotenv < 环境变量 < `--set path=value`。
不会自动寻找配置文件。开发可使用 `--env-file .env.local`，最终 `APP_ENV` 必须是
`dev`，生产配置拒绝 dotenv。覆盖示例：

```powershell
go run ./cmd/api config check --config config.yaml --set greeting.prefix=Welcome
```

默认 `LISTEN_HOST=127.0.0.1`、`HTTP_PORT=3000`、`GREETING_PREFIX=Hello`。
需要容器对外监听时显式设置 `LISTEN_HOST=0.0.0.0`。检查、解释、版本命令不打开
监听端口、SQL/Redis 连接或日志文件；解释命令输出脱敏配置及来源，检查不代表连通性测试。

`POST /greetings` 接受 `{"name":"Ada"}`，返回框架 JSON 信封，其中业务数据为
`{"message":"Hello, Ada"}`。空白名称返回 400。问候路由显式设置 `IgnoreUnknown: true`，即使使用默认拒绝多余字段的旧版框架，也会忽略未声明的 JSON 字段。

`GET /healthz` 检查存活，
`GET /readyz` 包含已启用的依赖检查。

- `cmd/api`：进程入口、退出码和构建信息。
- `internal/bootstrap`：命令、配置、信号、日志、资源、HTTP 和应用生命周期的显式组装。
- [路由注册](internal/greeting/router.go)在启动时绑定 `Handler.Greet`。请求声明位于 [model/dto.go](internal/greeting/model/dto.go)，响应字段位于 [model/vo.go](internal/greeting/model/vo.go)。
- [处理方法](internal/greeting/handler.go)调用[业务服务](internal/greeting/service.go)，错误映射见 [errors.go](internal/greeting/errors.go)。

新功能使用 `internal/<功能>/router.go`、`handler.go` 与 `model`。需要复用纯业务规则时可独立为 `domain` 包，需要持久化时再实现 `store`。资源和路由由 bootstrap 统一装配。

需要业务 CRUD 时按 [可选 Ent 接入](docs/ent-crud.md) 装配生成客户端、审计、事务和分页；该扩展要求锁定包含 CRUD 辅助函数的提交。默认问候服务无需 Ent。

数据库和 Redis 默认关闭。预检和启动按同一条件启用资源。配置 `DATABASE_URL` 后，
`DATABASE_DRIVER` 必须为 `postgres`（默认）或 `mysql`。添加驱动时在 `databaseOpener` 中扩展选择逻辑。
离线检查只验证适配器是否已接入，连接串解析和探活留到启动时执行。Redis 使用 `REDIS_ADDR`、可选的 `REDIS_USERNAME`、
`REDIS_PASSWORD`、`REDIS_DB`；框架也支持 `REDIS_TLS_ENABLED` 和证书配置。
凭据放入部署环境或被忽略的本地文件，不写入样例 YAML。启用依赖后，启动探测及就绪检查
成为必需；HTTP 排空后逆序关闭资源，启动失败会回滚。问候业务本身不访问这些可选依赖。
运行错误由日志生命周期记录，入口设置退出码；检查及命令错误写入 stderr。

## 显式注入业务依赖

`bootstrap.resources` 保留数据库和 Redis 的具体类型资源句柄。构造阶段不打开连接；
资源启动与探测成功后，最后一个 `compose` 启动钩子调用 `resolve`，取得
`dependencies.Database`（`*database.DB`）和 `dependencies.Cache`（`*redis.Pool`）。
未配置的依赖为 nil；配置了却尚未启动或已经关闭的依赖会返回错误。
离线检查与服务启动共用 `compileRoutes`，由它根据 `ID_NODE` 构造请求关联 ID 生成器。`composeFeatures` 只接收问候功能的配置，构造业务服务并收集路由。bootstrap 汇总业务路由和可选的 `/metrics`，交给 `router.NewDeclared` 一次编译。声明中的中间件、标签和操作 ID 会随路由一起生效。重复路由或要求认证的声明会阻止公开服务启动。所有钩子完成后 HTTP 服务才开始监听。

接入生成的 CRUD 模块时，在 bootstrap 调用 `orders.Register` 并将根组 `Build` 的结果传给 `router.NewAuthenticated` 的 `Groups`，已有声明仍通过 `Routes` 传入。生成模块的测试会检查未提供凭据、凭据无效、已认证和输入错误四种请求。不要单独取出 `route.Handler` 挂载，认证与路由级中间件由路由器在编译声明时组装。

`config check` 验证配置加载和静态约束。模板的 bootstrap 测试另外覆盖离线路由装配和资源回滚，可通过框架仓库的 `scripts/verify-service.ps1` 执行。真实连接、探活和端口监听在目标环境启动时验证。

`runApplication` 先创建空 `app.Group`；组合 Hook 内构造完整 HTTP 路由和服务，再通过
`Group.Add` 注册。新增关键后台任务沿用该入口，无需额外 lazyGroup。正常停机先排空
服务，组合 Hook 的 Stop 回收组合期资源，最后关闭 SQL/Redis。
启动失败时，App 先关闭已注册服务，再逆序停止已进入的 Hook。

需要在组合期打开客户端、provider 或流资源时，命名回调中的 `cleanup *app.Cleanup`
参数，取得资源后立即 `cleanup.Add("具体名称", closeCallback)`；失败时调用者仍须自行
释放未被接纳的资源。Cleanup 逐项逆序关闭、汇总错误和 panic，不让某个失败中断后续
回收；业务服务仍只接收具体依赖，不接收 Cleanup 或整个 dependencies。

greeting 的 `Handler.Greet` 调用 `httpError` 将用例错误转换为公开错误。解码与字段校验失败时不会调用该方法。需要跨接口映射时，在 `router.Options.Errors` 配置统一策略。
组装错误与资源启动错误一样触发逆序回滚，不会开始接收请求。

新增需要数据库的业务时，从 `handler` 向 `composeFeatures` 传入所需依赖，先检查
`deps.Database != nil`，再显式调用例如 `orders.NewService(deps.Database)`；缓存同理
通过 `deps.Cache` 传给确实需要它的构造函数。依赖缺失或构造失败时返回错误。
构造函数也可接收由具体数据库适配器实现的业务接口，避免领域包导入框架。
不要把整个资源集合传入业务服务，也不要让业务服务自行关闭这些借用的连接。
问候业务只接收前缀，因此示例不会为它虚构 SQL 或 Redis 操作。

业务逻辑放在特性包，HTTP 解码和错误映射放在相应的 `*http` 包。bootstrap 负责
配置、依赖构造、生命周期和路由组装。新增资源时，在 `resources` 中保留具体类型的句柄，
在 `newResources` 中按配置构造，在 `resources.plan` 中调用一次 `add`，同步生成启动钩子、
就绪检查和 `compose` 的依赖。通过 `resolve` 把业务需要的值显式注入 `dependencies`。
进入 `compose` 时若启动上下文已取消，跳过业务构造，由应用回滚已启动的资源。

## 在框架仓库中验证模板

根模块的 `go test ./...` 不覆盖模板。运行 `./scripts/verify-service.ps1` 或 `sh scripts/verify-service.sh` 可在临时副本中验证工作区源码、生成模块并运行行为测试。加 `-PinnedBuild` 或 `--pinned-build` 可核对模板固定版本并编译测试。远程下载与运行验证见[独立消费工程验收](../../docs/verification.md#独立消费工程验收)。

## 可选认证和操作日志

模板默认不启用认证。启用时在业务 bootstrap 中显式组装：

1. 在业务配置中定义认证设置，密钥字段标记 `secret:"true"`。结构检查不打开资源；
   运行入口加载受管理的验证公钥和 32 字节加密密钥，调用 `token.NewVerifier`
   （`github.com/maxtanforge/go-frame/auth/token`）。验证服务只持有公钥，不接收签名私钥。
2. 实现并注入 `operation.Sink`（`github.com/maxtanforge/go-frame/telemetry/operation`），
   用 `operationhttp.New`（`github.com/maxtanforge/go-frame/telemetry/operation/http`）创建记录器。
   Sink 的存储、容量与失败处理由业务决定，不在框架中自动写入数据库。
3. 用 `router.NewAuthenticated` 替换普通路由构造，向 `AuthenticatedOptions` 传入
   `Verifier`、`Operations`、`PublicEndpoints` 和 `Routes`。在 `PublicEndpoints` 显式列出
   GET/HEAD `/healthz`、`/readyz`；登录等业务公开路由设置 `Public: true`。
   其余路由默认要求认证，指标端点也需明确决定访问策略。
   将 Timeout、Health、Trace、客户端 IP 解析等共同设置传入 `AuthenticatedOptions.Router`。
   NewAuthenticated 已含完整基础中间件，不再放进 router.New；操作日志通过 Operations
   装配一次。需要路径前缀时才使用不含框架中间件的 chi 父路由。
4. HTTP 用例从 `principal.Require(r.Context())` 取得认证身份；数据写入通过
   `auditprincipal.FromContext`（`github.com/maxtanforge/go-frame/database/audit/principal`）取得审计操作者，
   显式传入事务内的业务用例。为路由设置 `Operation` 元数据，写入成功后按需调用
   `operationhttp.SetResource`，不要从客户端提交的操作者字段推导身份。

账号校验、登录签发、会话禁用检查和权限规则由业务实现。仅在账号凭据校验成功后签发令牌；
对外到期时间通过 `ExpiresAt.UnixMilli()` 输出毫秒。多副本必须使用一致且受管理的
issuer、audience、key ID 和密钥集合，密钥与令牌不能提交到仓库。

设置 `METRICS_ENABLED=true` 或 `metrics_enabled: true` 后，`/metrics` 输出 HTTP 请求耗时直方图（按路由模板和方法分组，`_count` 为请求次数）、Go 运行时、进程 CPU/RSS 和已配置的 SQL/Redis 连接池统计。探针静默时仍计入请求指标。默认关闭，启用后应限制抓取网络。

接口 ID DTO 使用 `id.ID`（如 `ID id.ID`），由 binding/Prepared 统一解析 JSON 字符串、query 和 params，无需业务再次规范化或检查整数精度。

## 文件日志示例

配置 `LOG_OUTPUT=file`、`LOG_DIR=logs`、`LOG_SPLIT=true`、`LOG_INTERVAL=daily` 后，日志写入实例目录下的 service.log、access.log 和 operation.log。可用 hourly 按小时轮换，空间隔仅按大小轮换。终端模式不配置分流和间隔。模板在 [加载配置](internal/bootstrap/config.go) 时编译 customer_reference 规则，只保留末四位。启动日志和操作采集共用策略，应用可在此处增加自己的字段。
