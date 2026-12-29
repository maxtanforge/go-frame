# 本地验证与性能基准

仓库提供本地统一验证脚本。GitHub Release 工作流在推送版本标签时复用这些脚本。脚本不修改防火墙，也不要求全局安装 lint 工具。
在仓库中运行（脚本也支持从其他目录调用）：

```powershell
./scripts/verify.ps1
./scripts/verify.ps1 -Bench -BenchTime 1s
./scripts/verify.ps1 -Race
./scripts/verify.ps1 -Changed
./scripts/verify.ps1 -Coverage -Timing -Consumer
```

```sh
sh scripts/verify.sh
sh scripts/verify.sh --bench --benchtime 1s
sh scripts/verify.sh --race
sh scripts/verify.sh --changed
sh scripts/verify.sh --coverage --timing --consumer
```

脚本先检查受版本管理及未忽略的新 Go 文件是否符合 gofmt，再执行测试、vet、golangci-lint 和构建。
golangci-lint 以钉住版本 `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0`
执行：无需本机安装，首次运行经模块代理编译，之后命中构建缓存。linter 集与豁免见 `.golangci.yml`
（含 internal 目录与 Ent 生成目录的带理由豁免；取消同类问题截断，门槛必须看到全部结果）。
格式检查不会自动改文件。任何步骤失败都返回失败状态；请求 race 而缺少 CGO 时会明确失败，
不会静默跳过。race 还需要该平台支持的 C 编译器。运行时遵循当前进程的 Go 环境变量，
例如 GOCACHE。统一验证脚本从第一条 Go 命令起使用 `GOWORK=off`，
避免开发机的工作区改变验证所用的模块图。脚本不会执行 `go env -w`。

若直接运行 Go 命令时出现 `go.work` 版本低于模块要求的错误，可在单独终端运行 `$env:GOWORK = 'off'`（PowerShell）或 `export GOWORK=off`（Unix），再核对 `go version` 和 `go env GOWORK`。

## 迭代冒烟与测量

`-Changed` / `--changed` 比较当前工作区与 HEAD，包含暂存、未暂存和未忽略的新文件，
测试修改的包及其传递反向依赖（包括测试导入），同时运行 `internal/architecture`，随后仍执行全模块 vet/build。
重命名同时考虑旧路径和新路径；非 Go 文件变动、删除整个包、独立模板 module 或无法确定范围时，
保守回退为根模块全量测试。它只针对当前平台/构建标签，不检查已经提交的分支差异。
与 `-Race` / `--race` 同用时，依赖图查询也启用 `-race`，纳入 race 条件编译文件中的导入。
没有变动时跳过测试，仍运行 vet/build。冒烟模式跳过 lint，不能代替提交前默认全量验证，
也不能与 Consumer、Bench、Coverage 同用；模板变动还需单独运行 Consumer。

`-Coverage` / `--coverage` 为根模块全量测试写出 `coverage.out`，并打印总体语句覆盖率。
该文件已被 Git 忽略，可用 `go tool cover '-func=coverage.out'` 查看函数覆盖率，
或用 `go tool cover '-html=coverage.out'` 检查未覆盖路径。独立模板不计入该 profile。
比较不同版本时保持 Go、平台、构建标签和测试范围一致；高语句覆盖率不证明所有行为组合正确。

`-Timing` / `--timing` 流式解析 `go test -json`，保留测试输出，汇总最慢的 5 个测试
（包括子测试）及 5 个包，测试失败仍返回失败。时间包含等待和并发调度，父测试包含子测试时间，
不要累加排名项作为总耗时，也不要凭一次结果缩短时序测试的等待预算。

## 发布一致性

在仓库根目录执行：

```powershell
go run ./scripts/release-check
# 已创建本地版本标签后，额外检查 VERSION 对应的标签是否指向 HEAD：
go run ./scripts/release-check --tag
```

入口复用 `TestReleaseVersionConsistency`。VERSION 使用完整稳定版本号。更新日志首个版本标题必须精确匹配 `## [vMAJOR.MINOR.PATCH]`，同一版本只出现一次且有非空正文。允许在其前面保留“未发布”章节。检查同时覆盖模板与独立 SQLite 模块依赖、根及模板 README 中的版本声明与安装命令、本文的当前版本。发布说明内容仍需人工核对。

`--tag` 支持轻量和附注标签；缺失或指向其他提交即失败。它只检查本地版本一致性及标签归属，
不创建/推送标签，不证明工作区干净，也不证明远程发布、race 或消费验收已通过。
分支、标签、GitHub Release 和发布后的消费验收见[版本发布](releases.md)。

## 现有外部 CI 接入

[合并验证](../.github/workflows/verify.yml) 在 Linux 运行 race、消费工程、查询分配与基准、API 对比和两个有时间上限的 fuzz 目标，在 Windows 执行 PowerShell 验证与消费测试。[独立集成任务](../.github/workflows/integration.yml) 由合并和发布工作流共用。MySQL、PostgreSQL、Redis 使用临时服务，故障恢复测试通过本地代理切断连接。按包和测试全名核对通过记录，缺项、跳过或失败都会阻止通过。依赖检查使用固定版本 govulncheck。模块告警和可达调用要分别看待。

本地可单独复现两个 fuzz 目标。

```sh
go test ./http/request -run '^$' -fuzz '^FuzzPreparedJSON$' -fuzztime 15s
go test ./config/yaml -run '^$' -fuzz '^FuzzScalarSource$' -fuzztime 15s
```


如需接入外部 CI，可直接调用统一脚本。以下命令分别适用于 Linux 和 Windows 环境：

```sh
# Linux runner：预装兼容 go.mod 的 Go、Git、C 编译器，启用 CGO。
CGO_ENABLED=1 sh scripts/verify.sh --race --consumer
```

```powershell
# Windows runner：验证平台行为和独立消费工程。
./scripts/verify.ps1 -Consumer
```

`--consumer` / `-Consumer` 在根模块检查后，执行工作区独立服务、Ent 及完整分类业务工程的
tidy/test/vet/build 与综合认证测试。选择 race 时同时将 `--race` 传递到消费验收。
消费验收任一步失败或清理失败都会使统一入口失败；默认不开启进程、实库或远程模式。
根模块测试不会覆盖独立 module，所以正式合并门槛应包含 Consumer。

发布前，在启用 CGO 且具备兼容 C 编译器的目标环境运行上方 Linux 命令，Windows 对应 `./scripts/verify.ps1 -Race -Consumer`。并发、锁、生命周期或后台任务改动在合并前也应执行。记录待验证提交、Go 版本、操作系统、架构和命令，保存完整输出与消费验收 JSON，核对跳过项。缺少工具链时，race 项留待有条件的环境补验。

runner 需要可写的 `GOCACHE` 与 `GOLANGCI_LINT_CACHE`。lint 首次编译时需要已缓存的工具依赖或可访问的模块代理。消费验收的依赖预热方式见[独立消费工程验收](#独立消费工程验收)。

源码当前版本为 `v0.5.2`。发布前核对[更新日志](../CHANGELOG.md)，使用工作区模式验证候选代码。标签发布后再用新标签执行[远程消费验收](#独立消费工程验收)，核对下载来源和提交。版本声明与标签检查见[发布一致性](#发布一致性)。

## 独立服务模板

| 验证对象 | Windows 命令 | Unix 命令 | 执行内容 |
|---|---|---|---|
| 当前框架工作区 | `./scripts/verify-service.ps1` | `sh scripts/verify-service.sh` | 在临时模板副本中设置本地 replace，生成 simple、domain 和 domain --patch 模块，实际运行行为测试、vet 并构建服务 |
| 模板 go.mod 固定版本 | `./scripts/verify-service.ps1 -PinnedBuild` | `sh scripts/verify-service.sh --pinned-build` | 核对解析出的版本，编译测试、执行 vet 并构建服务；行为断言在工作区模式运行 |

两个模式都从第一条 Go 命令起关闭工作区，先按当前代理配置预热依赖，再离线执行 tidy 和后续验证。固定版本模式额外下载框架版本元数据，供离线 `go list -m` 核对。模板源文件保持原样。开发监督器的 Windows 进程级测试见[开发指南](development.md#工具取舍及验证)。

## 独立消费工程验收

在框架仓库运行以下工程工具。它会在自有临时目录复制服务模板为独立业务 module，
并检查模板副本、独立 Ent fixture 和完整分类业务工程的 tidy、测试、vet 与构建。工作区及 v0.5.2 起的正式版本在独立业务模块内一并运行[会员目录](../examples/applications/modelreuse/README.md)，覆盖分页、模型转换、请求校验和业务错误映射。服务二进制执行路由检查，并把 OpenAPI 导出到本次验收的临时目录，随后用同一二进制读取该文件并校验。`service_openapi_export` 和 `service_openapi_check` 分别报告导出与回读结果。临时目录随验收清理。

```powershell
go run ./scripts/consumer --repo . --mode workspace
```

临时 CI 节点把框架、模板和独立消费分开验证。消费步骤显式加 `--network` 允许下载缺失依赖，模板副本在预热后仍执行离线检查。

默认工作区模式离线运行，依赖需已缓存；仅临时业务工程使用本地 replace。
不会连接数据库或监听端口，也不会修改系统 Go 配置、Git 和模板源文件。
JSON 验收报告写入 stdout，步骤进度写入 stderr；模式、解析版本和各项状态分别记录。
原始子进程输出不直接透传，避免配置或实库诊断中夹带秘密。
验收子进程隔离宿主机的服务配置，包括节点与实例标识、启停预算、数据库连接池、可信代理和指标开关。工具链仍可使用 `HTTP_PROXY` 等代理设置。仅在显式选择实库测试时，才向对应测试进程传入所选数据库的 DSN。
首次运行若报告 `dependency_not_cached`，可显式加 `--network` 获取所选版本的缺失依赖，
再重跑离线模式。Ent fixture 复用所选源码的依赖版本、校验文件及模块图，避免自动选择最新工具依赖。
工作区报告中的 `workspace_dirty` 标识未提交改动；`source_commit` 只是该工作区的 HEAD，
不能把带改动的验收结果当作该提交原始源码的结果。

检查真实进程需要显式开启，仅监听回环地址：

```powershell
go run ./scripts/consumer --repo . --mode workspace --process --budget 10m
```

进程检查验证健康、就绪与请求输入输出。模板的 `/greetings` 显式忽略多余字段，模板测试和进程检查都要求带有额外字段的合法请求成功。`http/request` 的测试单独验证框架默认策略。

进程检查通过取消业务 bootstrap 的 context 验证关闭行为。操作系统信号关闭和 Windows 强制终止分别记录，三者不能相互替代。

远程消费要求具体已推送版本或提交，并显式允许网络下载：

```powershell
go run ./scripts/consumer --repo . --mode remote --version (Get-Content VERSION -Raw).Trim() --network --budget 10m
```

远程模式使用独立模块缓存，不添加 replace，禁用 GOWORK，凭据仍由本机管理。验收仓库根模块必须精确匹配 `github.com/maxtanforge/go-frame`。远程选择允许完整的 v0/v1 语义版本（含预发布版本）或 7 至 40 位十六进制提交号。版本选择核对 Go 解析的版本，提交号选择核对下载来源的提交前缀。`source_commit` 必须是完整的 40 位十六进制提交号。`remote_revision_mismatch` 表示下载来源与请求不符，不能据此确认发布成功。

若报告中的 `resolve_framework` 给出 `remote_commit_unavailable`，表示下载结果缺少可核验的源码提交号。可按发布工作流为当前进程设置 `GONOPROXY=github.com/maxtanforge/go-frame` 后重试，保留 Go 校验库检查。Windows 删除过程中短暂的目录非空、共享冲突或拒绝访问会触发有界重试。重试后仍失败时，`owned_cleanup_access_denied`、`owned_cleanup_sharing_violation` 和 `owned_cleanup_directory_not_empty` 分别表示拒绝访问、共享冲突和目录仍有文件。即使构建成功，也要单独核对 `retained_temp` 和目录归属，不能把清理失败记为通过。
发布验收使用已推送的版本标签。也可以指定已推送的完整提交 SHA 做预发布验证，Go 会将 SHA 解析为对应版本并记录解析结果。Ent fixture 取自解析后的模块目录，工作区模式取当前源码。
旧提交的验收不代表未提交的新接口已远程可用。

可选 `--race` 要求平台具备 cgo 和 C 编译器，不具备条件不能记为通过。
实库检查通过 `--engine mysql` 或 `--engine postgres` 明确选择，要求相应的
`FRAME_TEST_MYSQL_DSN` 或 `FRAME_TEST_POSTGRES_DSN`；未选择时屏蔽这些实库变量。
工具只运行既有会话临时表测试，不执行持久化业务迁移，也不自动寻找生产连接。
请不要在命令参数中填写 DSN；实库、mock 与未执行项分别记录。
所选远程版本若尚无综合认证测试，会以 `selected_version_test_unavailable` 单独列出，
不借用工作区的新测试冒充该版本的能力。清理失败会保留所有权标记并报告 `retained_temp`，
整体验收仍失败；外部强制终止进程后，工具无法保证执行临时目录清理。

检查消费验收 JSON 中的通过、跳过和平台字段。
业务使用 AI 修改代码时，按[接入与验证指南](ai-coding.md)选择对应版本和示例，
在业务仓库运行自身测试；框架消费验收工具用于框架改动验证，两者不能相互替代。

## 连接恢复与 HTTP 过载

常规测试只在回环地址启动临时 HTTP/TLS 服务。需要验证真实连接、断连恢复或持续过载时，按[集成与部署验收](integration-testing.md)选择后端、配置和命令，核对实际执行的测试与跳过项。

## 基准测量什么

对比路由开销时固定 Go 版本、机器、日志输出和处理器，至少执行三次并比较中位数。两套路由基准的响应和日志开销不同，分别比较各自的前后变化。

```sh
go test ./concurrency ./convert ./telemetry/logger ./http/router ./http/endpoint -run '^$' -bench . -benchmem -benchtime=1s -count=5
```

| 基准 | 每次操作与边界 |
|---|---|
| Projection/To、Prepared、Slice100 | 相同的指针来源和公开字段，分别测量单条转换、复用已预检函数、一次转换 100 条记录。预检在计时前完成，不含首次反射分析、数据库和 JSON 编码 |
| QueryHandler/Binding、QueryHandler/Meta | 相同分页查询的直接绑定和 DTO 路由处理，包含创建请求、记录器及写入响应，不含路由查找 |
| Map/sequential、workers_1、workers_8 | 处理固定 256 个整数；回调仅做乘法，用于衡量调度和分配开销，不代表网络 I/O 加速比 |
| AuthenticatedDeclaredPublicRoute | 认证路由器中的公开路由，返回 204，包含创建 `httptest.NewRecorder` 和访问日志，不执行凭据验证 |
| JSONRoute/Chi、JSONRoute/Protected | 相同 JSON 处理函数和可复用写入器，日志丢弃。受保护路由用固定验证器，不含实际凭据校验或数据库耗时 |
| JSONRoute/ProtectedWithLogsAndMetrics | 复用相同认证和响应逻辑，增加访问与操作事件的 JSON 格式化和本地请求指标记录。日志写入 `io.Discard`，不计网络、落盘或采集器耗时 |
| Limiter/parallel_capacity_* | 并发申请、立即释放一个许可；无业务工作和等待队列长度保证 |
| LogWrite/discard | 并发 JSON slog 编码后写入 io.Discard；预热一次排除时区初始化 |
| LogWrite/file | 相同记录写入临时目录的受管理文件，包含锁竞争、系统调用和偶发轮转；关闭压缩，保留一个归档 |
| LogRotate/compress_* | 轮转固定 64 KiB 文件并等待本轮维护，包含归档、保留清理和可选 gzip；填充文件的时间不计入，最多保留一个归档 |
| LogMaintenance | 空活动文件及无归档目录的维护；不创建归档，单独观察目录扫描和匹配开销 |

轮转输入是高度可压缩的重复文本。生产日志的压缩率、记录大小、文件系统、杀毒软件、
存储延迟和并发量都会影响结果。Go benchmark 的 ns/op 是平均耗时；RunParallel 的 ns/op
是总时间除以完成量，不能视作单次调用延迟，更不是 p95/p99。

这些基准没有 fsync、容器采集器或真实业务负载。跨机器比较时应固定 Go 版本、CPU 配额、
GOMAXPROCS 和文件系统，多次采样。需要评估日志对请求尾延迟的影响时，应在部署环境压测
业务请求并同时观察轮转时段，而不是从平均 ns/op 推算。

## 执行与交叉编译

Linux 上运行脚本才是 Linux 执行验证。在 Windows 上设置 GOOS=linux 后成功 build 或
`go test -c`，只能证明交叉编译通过。Git Bash 执行 Windows Go 也仍属于 Windows 验证。

发布版本以根目录 VERSION 为准，workspace 消费验收读取该文件。版本一致性测试检查 README、本文、独立 SQLite 和服务模板依赖；升级时须同步更新这些声明。

解析器 fuzz 在本地显式执行：`go test ./http/request -run '^$' -fuzz '^FuzzJSONPreflight$' -fuzztime=15s -parallel=2`。另两个目标为 FuzzXMLPreflight / FuzzStreamMultipart，分别执行同样命令并替换目标名称。

## 分页、事务和接口比较

```powershell
go test ./http/endpoint -run '^$' -bench BenchmarkQueryHandler -benchmem -count=3
go -C examples/database/transactions/sqlitetest test ./... -count=5
go install golang.org/x/exp/cmd/apidiff@v0.0.0-20261218190411-d2ce13eaf1d9
./scripts/api-diff.ps1 -CheckLibrary
./scripts/api-diff.ps1 -Base v0.2.7 -CheckLibrary
```

基准使用相同 DTO、分页查询、处理函数和响应写入，包含 httptest 请求与记录器开销。SQLite 测试使用独立模块，标准库 database/sql 不含驱动，测试驱动不会进入框架依赖。它检查本地文件库中的事务可见性，生产方言和隔离级别需另测。

候选版本的 Linux 任务还会执行 `go generate ./examples/applications/api/internal/ent ./examples/database/ent/ent`，检查两个生成目录中是否出现修改、删除或未跟踪文件。本地复现会写入生成目录，先保存已有改动。`go test ./internal/architecture -run TestExample` 检查模板与完整示例的目录结构、示例 README 和本地文件链接。

候选版本的 Linux 任务单独运行三轮无 race 插桩的查询和 DTO 基准。本地复现命令如下。

```sh
go test ./http/endpoint -run '^Test(QueryHandler|DTOValidation)AllocationBudget$' -bench '^Benchmark(QueryHandler|DTOValidation|BatchValidation)$' -benchmem -benchtime=250ms -count=3 -v
```

| 基准 | 验证范围 | 回归检查 |
|---|---|---|
| `BenchmarkQueryHandler` | 同一个分页请求分别走 Binding 和 Meta | 两条路径各自平均不超过 49 次分配 |
| `BenchmarkDTOValidation` | 直接校验已构造的两字段 DTO，分别测通过和拒绝 | 成功路径平均不超过 10 次分配。CI 还会检查三轮成功样本，每次操作不超过 512 B |
| `BenchmarkBatchValidation` | 32 行嵌套 DTO、可选字段与跨行校验，拒绝样本的最后一行缺少名称 | 记录耗时、字节数和分配次数，用于版本对比 |

分配次数测试预热后执行 100 次。分配次数下降时，总字节数仍可能上升，因此 CI 同时检查小 DTO 的 `B/op`。共享运行器的耗时只供观察。工具链或请求流程变动时，先核对重复测量结果及分配来源，再决定是否调整上限。

不指定 `-Base` 时，脚本在已合入 HEAD 的本地标签里按版本号选择最高的 `v主版本.次版本.补丁`，排除预发布标签。运行前确认已获取完整标签和提交历史。缺少匹配标签时脚本报错，可显式指定基线。第二次比较保留 `v0.2.7` 的历史约束。

比较脚本要求 apidiff 在 PATH 内，也可用 -ApiDiff 传可执行文件绝对路径。脚本从本地 Git 标签导出源码，与当前工作目录分别生成模块 API，在临时目录保留结果。默认仅输出差异。传入 `-CheckLibrary` 时，正式库的不兼容导出变化会使脚本失败。示例差异继续输出，分页构造方式、Redis 命名空间等行为兼容性需单独核对。

推送 dev 或对 dev、main 发起 PR 时，[候选版本检查](../.github/workflows/verify.yml) 运行 Linux race、独立 SQLite、模板生成、最近已合入的稳定标签和 `v0.2.7` 两次 API 比较。完整 verify 包含独立 SQLite，快速 Changed 模式跳过。`./scripts/verify.ps1 -Consumer` 或 `sh scripts/verify.sh --consumer` 还会验证 `frame new` 生成的工程和 orders、customers 两种模块。固定版本模式只生成服务并对固定依赖编译。候选检查用非 race 构建执行 `TestJSONRouteAllocationBudget`，模拟认证和带日志、指标的请求上限分别为 48 和 78 次分配。运行时间仅供对比。

从仓库根目录运行 `go test ./http/openapi ./examples/applications/portal` 验证文档选择、分页、转换、表单、文件及路由。执行 `go test ./http/middleware ./app ./telemetry/otel ./examples/http/protocols ./examples/http/upload` 覆盖流量、模块依赖、调用链路和暂存文件清理。独立 SQLite 模块另测重复请求、事务回滚及游标导出。

## Ent 生成模块

独立 SQLite 套件的 `TestEntScaffold` 在临时目录编译根模块锁定的 Ent 工具，生成带拦截器的客户端及业务模块。验证需要根仓库源码和已缓存或可下载的 Go 工具依赖。它通过认证路由和真实 SQLite 连接验证 `,string` 大整数往返、OpenAPI 类型、缺省、零值、null、查询投影、软删除、清理和共享事务的回滚，不覆盖 MySQL 或 PostgreSQL 的部署迁移。
