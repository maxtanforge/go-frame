# 更新日志

## [v0.5.2]

- 新增可选的 `convert` 包。`To` 和 `Slice` 按目标结构选择同类型字段，`Prepare` 在装配时检查映射，返回可复用的单条转换函数。支持显式改名、排除和匿名字段组合。批量失败时不返回部分记录。
- 新增 `ptr`、`collection`、`bizerror`。支持可空字段取值、稳定去重、批量关联、业务哨兵和显式的 HTTP 公开清单。分页处理方法可直接复用查询和 VO 构造函数，转换前通过 `Page.Validate` 核对窗口与返回结果。
- DTO 支持 `ifpresent`、`utf16max`、`bytesmax`、`unique` 及规则级消息模板。OpenAPI 区分可省略字段与数组唯一性，不把字节和 UTF-16 上限误作字符长度。
- Ent 支持类型化条件组合和三态字段更新。游标导出可设置总行数上限，只有实际读到额外记录才报告截断。
- 会员目录示例演示输入组合、Go 原生类型转换和列表与详情的字段隔离。Ent 商品接口复用预检结果，保留字符串 ID、毫秒时间和原有响应字段。

接入方式见 [v0.5.2 升级清单](https://github.com/maxtanforge/go-frame/blob/v0.5.2/docs/README.md#v052-升级清单)。

## [v0.5.1]

- Ent 模块生成支持分别指定列表、详情、创建和更新字段。可按列表公开字段生成等值筛选，查询与计数共享筛选条件。原有 `--read`、`--write` 用法继续有效。
- 生成的仓储提供 `BindTx`，供协作仓储借用同一个事务客户端，避免在请求中重复注册软删除钩子。
- OpenAPI 可为自定义编码类型显式声明 JSON 标量，并按类型选择响应枚举。严格检查会定位无法描述的嵌套字段，契约对比会标记响应枚举扩大或取消限制。已有服务应使用带字段名的 `openapi.Options` 初始化方式。
- 旧接口可通过 `httperror.NewStatusMapper` 为同一 HTTP 状态配置多条公开消息。原有 `NewMapper` 继续校验状态与业务码组合唯一。

用法和验证范围见 [v0.5.1 升级清单](https://github.com/maxtanforge/go-frame/blob/v0.5.1/docs/README.md#v051-升级清单)。

## [v0.5.0]

已有服务可先升级依赖，按需采用新能力。详见 [v0.5.0 升级清单](https://github.com/maxtanforge/go-frame/blob/v0.5.0/docs/README.md#v050-升级清单)。

### 输入与响应

- 具名类型可声明枚举候选值。字段可显式选择文本解析，兼容按名称查询、按数字更新的接口。OpenAPI 通过 `IncludeEnums` 控制普通枚举的公开范围。
- `optional.Field.ValuePtr` 保留显式零值，缺失和 null 都返回 nil。可清空字段需单独检查 Null。见 [Ent 商品更新](https://github.com/maxtanforge/go-frame/blob/v0.5.0/examples/database/ent/service.go)。
- `pagination.MapValues` 和 `MapSliceValues` 可直接接收单值 VO 构造函数，保留分页信息和空数组。

### 模块生成与存储

- `frame module --style domain --patch` 生成带状态枚举、可空备注和响应白名单的局部更新模块。未选择 `--patch` 或 `--ent` 时，默认生成 PUT。
- `frame module --style domain --ent` 按独立的读、写、清空白名单生成 DTO、命令、实体、VO 和 Ent 仓储，可选整数枚举和软删除。事务回调可共享同一客户端。
- 生成的创建、PATCH 和响应模型保留 Ent 字段的 `,string` 编码。自定义主键 JSON 名称时，生成器也会拒绝把 `ID` 重复列入读写白名单。
- 生成的 Ent 仓储允许重复提交相同的 PATCH 值。数据库报告零行变更时，已有记录的同值更新返回 204，缺失或已软删除的记录返回 404。
- Ent 适配器增加关键词、半开时间范围和投影分页。软删除按实体接入，读取已删除记录和物理清理分别选择显式作用域。

### 接口与验证

- `openapi.Compare` 和服务模板的 `api openapi diff` 对已导出的接口变化分类。`api openapi check` 保持严格比较。
- 固定版本模板验证在离线检查前下载框架版本元数据，避免仅有源码缓存时无法确认实际版本。

## [v0.4.0]

本次更新覆盖工程生成、接口契约、依赖观测与运行时可靠性。已有服务请先阅读 [v0.4.0 升级清单](https://github.com/maxtanforge/go-frame/blob/v0.4.0/docs/README.md#v040-升级清单)。

### 升级注意

- Redis 配置预检和连接池共用单地址检查。端口只能使用十进制数字，主机不能包含空白、凭据或路径，库号上限统一为 2147483647。
- 启动取消后跳过后续初始化和探活，已取得的资源仍由 Stop 释放。运行中的探活返回前再次检查取消和截止时间。配置热更新在提交前到期时保留旧快照。
- SQL 与 Ent 事务在开启前后及提交前检查截止时间。超时后跳过后续回调或提交，保留回滚错误，只有提交成功才返回事务结果。
- 路由和 OpenAPI 共享显式 null 与字段缺失的判断。自定义 `Catalog` 需要保证选中的操作 ID 唯一且方法、路径与描述一致。使用 `openapi.Options` 的代码请按字段名初始化。
- 静态绑定的校验失败跳过业务错误映射。错误映射器返回空指针时保留原始错误。绑定和上传在进入业务回调前检查请求截止时间。
- 服务模板启用 SQL 后，配置预检会拒绝未接入的驱动。默认支持 `postgres` 和 `mysql`，通用配置包仍允许业务自行选择驱动。

### 新增能力

- `frame new` 和 `frame module` 支持预览，业务模块可选择 simple 或 domain 风格。新增工程检查和版本查询。模板提供离线路由检查、OpenAPI 导出及基线对比，拒绝重复键、无效编码和缺失或无效的版本字段。
- `httperror.NewMapper` 在启动时校验业务错误规则并保留内部原因。`openapi.Options.BusinessErrors` 按操作复用规则，在相应状态码下列出公开业务码和文案。
- `telemetry.Adapter.NewDependency` 为 SQL、Redis、缓存和出站 HTTP 固定操作名。接入 MeterProvider 后，`Dependency.Run` 按操作和结果记录耗时。

### 示例与验证

- 分类编辑示例验证认证、越权回滚、提交失败和操作事件。订单示例增加分批恢复投递及单连接 SQLite 验证。认证路由加入内存分配预算回归。
- 独立消费工程回读导出的 OpenAPI 文档。远程验收区分缺失提交证据与来源不匹配。Windows 清理临时目录时允许有限重试。
- 发布检查核对稳定版本、更新日志标题和正文、模板与独立 SQLite 依赖，以及安装命令与版本声明。

### 架构与性能

- 请求日志上下文与日志输出管理分离。OpenAPI 生成核心只接收选中的接口契约和公开错误信息。`Describe` 仅为请求的操作 ID 建立索引。
- 服务模板为每个启用的资源统一生成启动钩子、就绪检查和组合依赖。离线检查与正式启动共用路由构造逻辑。

### 接口兼容性与修复

- 声明式路由复用已编译的策略，减少请求上下文复制。访问日志只保留最终选定的 trace ID。分类示例使用 `domain.Entity` 表示业务实体，编辑命令独立存放。
- 服务模板统一编译完整路由声明，生成的 CRUD 模块通过认证路由验证请求。候选版本检查同时比较最近已合入的稳定标签和历史基线。
- 路由目录和 OpenAPI 按三态字段的实际校验顺序判断必填。操作与访问记录共享首次完成时间和取消原因。
- 文件下载的 HEAD 请求不再读取正文。下载与 204 响应在提交前检查请求截止时间，访问事件同步标记超时。
- 出站 JSON 调用识别自定义 Doer 返回的空指针响应体，短响应读到 EOF 后停止读取。
- `tags.Prepare` 与请求解码器统一检查 `optional.Field[T]` 的声明位置。热重载返回的变更路径不再受后续更新影响。
- OpenAPI 按 `trim` 处理后的字符数描述字符串长度，并统一空值、枚举与数字文本的 Unicode 空白规则。严格解码时，嵌套未知键的提示排在具体字段错误之后。
- 模板问候路由显式忽略多余字段，兼容旧版框架的消费验收。
- 减少 DTO 校验成功时的状态复制和嵌套字段路径分配。单条错误可直接定位同路径字段，出现多条问题时再建立反向索引。
- 统一静态绑定和 Meta 路由的校验配置与字段错误分类。已取消的 HTTP 请求在进入校验前停止处理。
- 新增 32 行批量校验基准，候选版本检查同时限制简单 DTO 的分配次数和分配字节数。

## [v0.3.2]

- 路由组 `Binding` 继承未指定的输入与校验选项，消息按键覆盖。`g.With().RejectUnknown()` 只收紧一个接口。查询参数的契约标记和 OpenAPI 的空串规则与绑定行为对齐。
- 自定义校验支持查询缺失对象的已声明子字段。子字段错误会标记父对象无效，命名切片可按下标报告错误。修复直接校验 nil 指针的解码状态。
- **升级检查**　匿名嵌入只复用字段和标签。带 `Validate(*validation.Context)` 的子对象请使用具名字段，匿名嵌入在注册时返回 `ErrSchema`。`optional.Field[T]` 也必须直接声明为具名字段。
- `WithInput(nil)` 可清除组级输入选择函数，`tags.Options.WithDefaults` 支持按键继承消息。启用枚举导出时，OpenAPI 保留 `trim` 字段的候选值并描述带空白的输入。
- **行为变更**　与 v0.3.1 相比，DTO 默认忽略未声明的查询参数、JSON 字段和表单文本字段。需要保留严格检查的接口请在 `binding.Options.Limits` 设置 [`request.Options{RejectUnknown: true}`](https://github.com/maxtanforge/go-frame/blob/v0.3.2/http/request/README.md#多传字段)。必填、类型转换、请求限制和路径匹配规则保持不变。
- 将 `golang.org/x/tools` 更新到 v0.50.0，修复 Ent 生成器无法读取 Go 1.27.5 编译数据的问题。候选验证会重新生成两套示例客户端并检查差异。
- 示例按完整应用、HTTP、数据库和基础设施分类。完整分类服务的五个接口使用 DTO Meta 路由组，保留原路径、访问策略和创建审计顺序。
- 服务模板、CRUD 脚手架和分类模块统一使用 `router.go`、`handler.go`、`model/dto.go` 和 `model/vo.go`。新增、编辑、日期校验、上传、下载和 OpenAPI 提供独立示例。
- 示例路径和默认开发启动配置已调整，使用旧路径的脚本需按文档导航更新。框架库的导入路径保持不变。

## [v0.3.1]

本版完善 DTO 输入、文件传输和 OpenAPI。升级时请核对健康检查日志和分页校验消息的变化。

- 修复嵌入字段的必填声明与 `dive,present` 冲突。OpenAPI 区分数组元素的可空性与字段必填，避免将数字下限误作字符串长度。严格响应模式拒绝 JSON 不支持的映射键。
- 修复单方法策略重复绑定、null 消息覆盖、组级日期默认值、非法 JSON 默认值和上传空占位的处理。DTO 可用 `msg`、数组通用消息和 `Context.AnyPresent`。
- `Group.AccessLog` 支持组级静默与慢请求阈值。OpenAPI 描述数字文本、字段长度、常见错误状态及可选枚举。
- `Group.WithMultipart` 支持带路径和表单字段的暂存上传，文件数量与大小沿用上传限额，OpenAPI 同步描述文件字段。表单解码现在也检查字段名和值的 UTF-8。
- `respond.GeneratedFile` 支持按需生成下载，保留原有 `respond.File` 的字段和可比较性。
- `Group.BindMethods` 支持显式选择方法。新增与编辑可用嵌入字段的 `present` 分别声明必填项，`optional.Field.ValueOr` 仅在字段省略时使用后备值。自定义消息覆盖路径参数和正文格式错误。
- DTO 支持按字段保留 JSON 子树，数字与字符串转换可用于数组元素。`FileLimits` 可为不同上传字段设置数量、大小、类型与空文件策略。
- `middleware.AccessPolicy` 按模板过滤成功日志、采样和保留慢请求，指标与操作审计保持独立。OpenAPI 可描述 Bearer、API Key 和标准错误响应。
- 分页校验可以通过 `tags.Options.Messages` 覆盖字段消息。Ent 示例使用独立 SQLite 连接验证提交后刷新和失败边界。
- 内置 `/readyz` 和 `/healthz` 成功时默认静默访问与操作记录。需要保留时设置 `router.Options.LogHealth` 并关闭显式 `QuietHealth`。失败记录和指标继续保留。
- `request.Options.WithInput` 在结构检查后应用组级输入规则。分页绑定问题改为按字段返回 `min`、`max`、`offset`，请核对依赖旧错误码和首条消息的调用方。
- `auth.ResolveIdentity` 在一次验证后加载业务身份。`openapi.NewHandler` 复用生成结果，`StrictResponses` 可在启动时检查响应模型。

## [v0.3.0]

本版将 DTO 路由声明、输入校验、操作日志和 OpenAPI 文档串在同一套接口定义上。已有服务可继续使用显式路由，逐个模块迁移。

- [迁移清单](https://github.com/maxtanforge/go-frame/blob/v0.3.0/docs/README.md#v030-接入) · [服务模板](https://github.com/maxtanforge/go-frame/tree/v0.3.0/templates/service) · [可运行示例](https://github.com/maxtanforge/go-frame/tree/v0.3.0/examples)
- 在已有业务模块中运行 `go get github.com/maxtanforge/go-frame@v0.3.0`，再执行 `go mod tidy` 和 `go test ./...`。

### 升级时需要调整

- Go 最低补丁版本为 1.27.5。更新 JOSE、OpenTelemetry 和 HTTP 插桩依赖。应用或宿主需提供命名时区数据。
- 操作事件的查询参数、路径参数和 JSON 正文改为显式启用。HTTP span 仅保留方法、状态码、路由模板和协议。错误日志文本上限为 2 KiB。
- 分页从固定的 `d` 和 `lte` 标签迁移到路由组策略。手工构造输入改用 `Policy.Bind`，只需要窗口时用 `NewWindow`。
- 显式 dotenv 文件拒绝未知键，进程环境仍按声明读取。YAML 单个数值标量保留原始拼写。环境名支持 `staging` 等标识。
- Redis 锁与缓存命名空间不再允许冒号，逻辑键仍可包含冒号。升级前协调旧键与在途锁，见 [Redis 锁迁移说明](https://github.com/maxtanforge/go-frame/blob/v0.3.0/lock/redis/README.md)。
- 仅使用 stdout 时移除轮换间隔和分流配置。下载处理函数返回 `respond.File` 值，指针声明在启动期报错。示例上传回调改用 `binding.StagedFile`。

### 新能力

- 新接口推荐 DTO Meta 路由组。按阶段装配函数中间件、Handler 拦截器、认证身份和资源访问策略。独立模块可通过 `BuildNamed` 共用 URL 前缀。
- 请求、日志和操作事件共享接口标识。可按操作 ID 选择 `Describe` 结果和 OpenAPI 3.1 文档内容。支持站点和 API 共用端口。
- 支持字段级空值处理、类型转换、时间解析、统一错误观测及 `respond.Messages` 默认文案。
- DTO 嵌入 `pagination.Input` 后通过 `Window()` 复用结果。新增 `Map`、`MapSlice`、游标遍历、分批读取和事务提交后返回值。
- 支持结构化日志脱敏、按小时或按日轮换、访问与操作日志分流（`LOG_SPLIT=true`）、[原生 SQL 日志](https://github.com/maxtanforge/go-frame/blob/v0.3.0/database/sqllog/README.md)及 SQL 和缓存子跨度。
- 支持依赖有序的模块注册、上传暂存、进程内限流和并发防重。`frame module` 可生成含分页列表与测试的 CRUD 模块。

### 正确性与可靠性

- 逐包核对 MySQL、PostgreSQL 和 Redis 集成测试，缺项、跳过或失败均阻止通过。新增分页查询的内存分配回归检查。

- 修复操作事件快照共享嵌套字段的问题。自定义 Sink 修改数组或 map 内的值后，同一策略的日志处理器会重新脱敏。
- 日期默认值按声明格式检查。DTO 路由合并多来源字段问题时优先报告路径。减少普通字段校验和多次注册服务的内存分配。
- 服务启动前检查重复实例、共享子组和依赖环。修复并发停机和分类日志关闭回调。日志轮转失败时报告故障、退避重试，临时追加上限为配置大小的两倍。
- 修复重复构建路由时共享元数据、可选认证混合错误处理、资源鉴权前查询串可变和签发错误误报 401 的问题。
- GET 和 HEAD 支持按 JSON 字段名读取查询参数，嵌入字段参与来源判断。文本输入拒绝无效 UTF-8。OpenAPI 区分缺失与显式 null。
- JSON 解码增加总节点预算，修复列表编码与 multipart 结束检测。自定义校验器引用未知字段返回 schema 错误，`oneof` 按字段位宽检查。
- 下载中途失败会中止响应。拦截器返回值遵守方法签名。框架内部错误跳过业务映射，序列化失败事件使用最终响应码。

## [v0.2.7]

- 修复出站 HTTP 观测回调异常中断业务响应的问题。追踪初始化纳入请求超时与完成统计，认证路由复用同一套中间件阶段组装。
- 服务模板支持按路由开启操作日志，成功探针保留指标并静默访问日志。Prometheus 新增按状态类别汇总的请求计数，敏感路径支持按路由模板记录。
- 服务组在注册时识别重复持有的子组，改进排空、启动回滚和健康检查取消处理。
- 完善配置、校验和日志处理，并补充事务审计、分页、HTTP 绑定和可观测性示例。

## [v0.2.6]

go-frame 在 GitHub 上的首个正式 Release。

- Go 模块路径为 `github.com/maxtanforge/go-frame`。
- 提供显式服务装配、启动探活、失败回滚和协作式停机，以及按需接入的 HTTP、SQL、Redis 和观测能力。
- 出站 HTTP 客户端提供分阶段错误和响应体超限标识。
- 服务模板和业务示例覆盖配置预检、分类 CRUD、档案 PATCH、设备同步及事务接线。

- 修复日志轮转占位文件与后台归档扫描并发时的偶发错误。
- 分开执行 race 功能验证与普通构建的分配预算测试。
