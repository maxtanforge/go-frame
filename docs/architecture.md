# 整体架构设计

本页规定包的依赖方向、公开入口、输入输出契约和资源所有权。能力选择见[使用参考](reference.md)，这些边界的设计原因见[设计说明](design.md)。

## 包边界与依赖方向

包围绕实际能力组织，编译依赖由架构测试约束。底层能力不反向导入启动装配，具体驱动、
协议和 SDK 在适配包内隔离。单 module 共享依赖版本，目录隔离不等于独立发布。

| 职责 | 包 | 边界 |
|---|---|---|
| 独立基础能力 | id、optional、pagination、validation、concurrency | 可选字段只表达输入状态，分页核对窗口与结果，转换记录时保留统计。独立消费，不依赖协议、驱动或启动装配 |
| 结构体字段转换 | convert | 只依赖标准库，按静态类型对复用字段索引，独立于 HTTP、数据库、ORM 和分页。调用方决定字段可见性和引用数据的所有权 |
| 指针和集合 | ptr、collection | 各自只依赖标准库，逐项同步执行。保持浅复制，查询、并发和结果所有权由调用方负责 |
| 业务错误声明 | bizerror | 符号标识与固定文案只依赖标准库。httperror 单向引用业务哨兵，协议状态码和公开清单留在适配层 |
| 业务输入与分页 | validation/tags、http/endpoint、pagination | 字段存在性由 internal/dtofields 共享。路由适配在投影前调用分页包核对返回窗口，游标只借用读取函数和批处理回调，不持有文件或 HTTP 响应 |
| Ent 条件与更新 | database/ent | 组合业务提供的谓词和 builder 方法。适配器单向读取 optional.Field，不依赖 HTTP 或具体生成的客户端 |
| 通用配置 | config、loader、dotenv、yaml、reload | 解码、来源、诊断、可取消的快照更新与独立的变更路径副本；按声明约束省略值，保持部署模型独立 |
| 应用运行 | app、app/resource、app/command | app 核心独立；资源适配器在探活前后检查启动与就绪预算，命令只分发回调 |
| 启动约定 | app/config、app/startup | 部署设置按组件组合，日志启动消费身份、日志设置和可选的字段脱敏策略 |
| HTTP | http/server、client、router、middleware、request、binding、respond、httperror、health | DTO、VO、路由与错误映射属于协议适配，httperror 在启动时校验业务哨兵与公开响应，支持唯一业务码或按 HTTP 状态映射；输入校验、文件上传、响应与完成观测按请求截止时间判断超时。出站客户端持有传输资源，业务决定上游 DTO 和公开错误 |
| 公开接口文档 | http/openapi、http/openapi/internal/document | openapi 独立比较两份已导出文档，生成时读取路由快照，核对选中的操作并提取公开错误码与消息。内部生成器处理字段约束、显式响应标量与枚举、响应模型和认证说明，仅依赖标准库、id、pagination、internal/dtofields 和 internal/timeinput。路由与请求包无须导入生成器 |
| DTO 路由与站点 | http/endpoint、http/site | endpoint 组合路由、绑定与校验并调用 binding 暂存多段上传，request 在结构检查后执行输入规则和显式文本解析，枚举候选值由 internal/dtofields 读取，按来源合并字段问题。request 通过 pagination 生成窗口，与 validation/tags 通过仅依赖标准库的 internal/timeinput 和 internal/dtofields 共享时间格式、具名三态字段布局、nullable 和字段存在性声明和匿名嵌入检查，binding 和 endpoint 通过 http/internal/bindplan 共享默认值格式、校验上限和字段错误合并条件。site 只依赖处理器和路径匹配能力 |
| 日志上下文与输出 | internal/logging、telemetry/logger | internal/logging 只共享 slog 上下文和错误字段，依赖标准库与 internal/errdetail。HTTP、认证、SQL 和操作采集器借用日志对象。telemetry/logger 提供业务入口及输出管理，框架内仅 app/startup 接入该运行时 |
| 日志脱敏 | telemetry/redact | 依赖标准库和 operation 事件模型，供 logger 和操作采集器使用。事件快照与交给 Sink 的嵌套字段独立 |
| SQL 与 Redis | database、mysql、postgres、ent、query、audit；独立 redis | Ent 适配器负责类型化谓词、独立列投影和可选软删除，业务客户端提供具体类型。SQL 和 Ent 共享事务收尾逻辑，SQL 核心不导入驱动或 ORM。Redis 与部署配置通过 internal/redisaddr 共用地址检查，两者互不依赖 |
| SQL 日志 | database/sqllog | 可选适配器借用 database.Executor，与 Ent 共用内部日志策略，数据库核心无日志依赖 |
| 运行支撑 | cache、lock、schedule、health、identity | 适配借用资源；健康报告不依赖 HTTP，调度不自动选择分布式锁 |
| 身份与观测 | auth、telemetry | 值模型与适配隔离，telemetry/otel 借用应用的 provider 记录依赖调用，SQL、Redis 和 HTTP 客户端无须导入 OTel。关联 ID 生成受请求超时约束，失败计入完成统计；日志不依赖 OTel，HTTP 认证借用验证器和业务身份解析函数，内置健康探针共享访问与操作记录的静默标记，访问日志读取路由组静默和慢请求策略，采样不影响操作审计与指标 |
| 工程工具 | cmd/frame、internal/dev、internal/consumer、scripts | 生成服务与模块（含 PATCH、按操作拆分的 Ent 字段、筛选和事务绑定代码），运行工程检查、进程管理及独立消费验收。服务的离线路由检查由模板入口装配。工程工具不进入公开运行能力的依赖链 |

根包只提供库说明，不提供资源查询容器或符号别名。业务入口持有具体资源，分别注入
消费者定义的小接口；显式 SQL 事务和双写接线见 [事务示例](../examples/database/transactions/README.md)。

HTTP 协议包由服务入口装配。`internal/architecture` 检查 `http/...` 的生产依赖图，禁止直接或间接引入框架的 `app`、`config`、`database` 和 `redis` 包及其子包。

`app` 负责启动顺序、失败回滚、排空与逆序清理，不导入配置、资源或启动适配子包。
`app/resource` 将打开、探活与关闭接入 Hook。具体连接和健康报告由业务 bootstrap 组装。
Redis Pool 拥有原生客户端，缓存、租约与指标适配借用，不重复关闭。

`config` 保存 Decode、Prepared、Source、Result 和安全诊断契约。部署验证器通过
`config.Invalid` 与 `PrefixValidation` 返回规则；解码器检查声明字段并保留来源，
不泄露输入或自定义错误。`app/config` 提供可独立验证的组件设置，Config 是可选完整预设。
模板自己组合部署模型；未启用的 SQL/Redis 不执行业务约束验证，所有显式输入仍执行
类型、大小和有限值检查。通用配置不限制驱动。服务模板用同一函数为配置预检和启动选择已接入的 SQL 适配器，只有启动钩子会打开连接。

`app/startup` 复用加载诊断、日志构造、运行结果记录与日志关闭；业务回调组装资源、用例
和路由。信号与退出码由消费程序管理。配置预检不连接资源，正式启动才连接、探活并回滚。
热重载只更新显式允许的快照字段，不自动重建连接池。

`templates/service` 是独立消费 module。模板由 `NewDeclared` 统一编译公开路由，要求认证的模块通过 `NewAuthenticated` 装配。验收复制模板，在受控临时副本接入工作区代码。
业务可选择目录布局，frame module 只生成可编辑的功能骨架。开发 CLI 和 Ent 代码生成属于
工程工具；只有依赖成本或发布周期实际分化时才拆 module。

### 装配与依赖边界的验证

资源启动后，组合 Hook 通过 `DependsOn` 声明所需资源、构造服务，再调用 `Group.Add`。启动失败时先关闭 Group 已接纳的服务，再逆序停止已进入的 Hook。配置、用例、适配器的接线见[业务装配](business-integration.md)。

[架构测试](../internal/architecture/dependencies_test.go) 检查生产包的传递依赖。根模块测试与模板验证分别执行，发布还需从无本地 replace 的消费工程验证指定标签。[验证方式](verification.md) · [发布验收](releases.md)

## 公共方法放在哪里

进入框架的方法至少应满足：多服务会重复使用、有明确语义、可独立测试、有清楚的资源所有权和错误行为。不要为标准库一行调用创建另一套 API，也不要建立 utils/common/base 杂物包。

新接口优先从请求 DTO 生成路由、日志元数据和 OpenAPI。路由分组由 endpoint 负责，router 负责挂载和认证。已有原生处理器、上传及特殊协议见本节末尾的底层适配表。

[首选路径与接口声明](#首选路径与接口声明) · [从配置到服务停机](#从配置到服务停机) · [持久化与数据交换](#持久化与数据交换) · [流量、任务与依赖调用](#流量任务与依赖调用) · [日志与观测](#日志与观测) · [工程与工具](#工程与工具) · [专用协议与底层适配](#专用协议与底层适配)

### 首选路径与接口声明

| 常用需求 | 入口 | 行为边界 |
|---|---|---|
| 探针日志 | `router.Options.LogHealth`、`router.Options.AccessLog`、`Group.AccessLog`、`router.RouteLog`、`middleware.AccessPolicy`、`middleware.AccessOptions.Policy` | 默认只省略内置探针成功时的访问与操作记录，指标照常采集 |
| DTO 路由组 | `endpoint.NewGroup`、`Group.Bind/BindMethods/Build/BuildNamed`、`Group.WithMultipart`、`request.MultipartOptions.Clone`、`request.MultipartOptions.FileLimits`、`request.FileLimits`、`router.Parameter.MinFiles/MaxFiles/Multiple`、`router.ParameterDescription.Multiple`、`router.Parameter.Required`、`router.Meta`、`NewDeclared/NewAuthenticated` | 启动编译，默认 v1。完整声明提供 Policies、Contract 和中间件执行顺序。必填判断区分三态字段和 `dive` 之后的元素规则 |
| 身份与单资源授权 | `auth.Bearer`、`auth.ResolveIdentity`、`WithIdentity`、`Identity[T]`、`AccessFunc` | 一次验证，独立资源策略不产生用户身份 |
| DTO 与错误 | `input:"text"`、`request.PrepareType`、`Group.RejectUnknown`、`request.Options.WithDefaults`、`request.Options.RejectUnknown`、`request.Options.WithInput`、`request.InputRule`、`binding.ValidateDecoded`、`respond.ErrorPolicy`、`respond.Messages`、`respond.WriteFile`、`respond.GeneratedFile`、`GeneratedFile.Send` | 输入策略逐字段声明。严格解码先报告具体字段错误，再报告未知键。业务映射错误，框架负责输出和错误观察。HEAD 只校验下载元数据并释放文件流 |
| 中间件装配 | `router.Middleware`、`Group`、`Policy`、`binding.Intercept/InterceptPair` | 应用/分组/路由三层启动期排序；Response 包围匹配请求，Matched/AuthenticatedPhase/BeforeHandler 固定边界；DTO 拦截器在校验后、序列化前执行，不缓存流式响应；禁止匹配后改写目标继续分发，允许标准 HTTP 重定向 |
| 响应、业务错误、时间字段 | `respond.Adapter`、`httperror.Error`、`httperror.NewMapper`、`httperror.NewStatusMapper`、`Mapper.MapError/Rules`、`respond.MillisTime` | 绑定层标记输入失败，业务映射只处理业务回调错误。分页统一采用 pagination 值模型 |
| 业务哨兵与公开范围 | `bizerror.New`、`Error.Code/Message/Validate`、`httperror.NewBusinessMapper` | 按哨兵身份选择声明的公开文案，拒绝无效声明或重复标识，保留原始错误链 |
| 条件校验与集合约束 | `tags.Prepare`、`ifpresent`、`utf16max`、`bytesmax`、`unique`、`Options.Messages` | 模板在准备时只展开静态元数据。数组重复项定位到下标，OpenAPI 仅发布可以直接表达的约束 |
| 分页处理方法 | `endpoint.Page`、`endpoint.PageValues`、`pagination.Page.Validate` | 使用绑定后的窗口和原始 ctx 查询，核对返回的窗口、统计和记录数上限后按记录转换，取消或失败时不返回部分结果 |
| 声明式字段校验 | `v:"enum"`、`EnumValues() []T`、`validation/tags.Prepare`、`Prepared.Validate`、`Prepared.BindingIssues`、`Context.AnyPresent`、`request.Schema.DefaultInputs`、`tags.Options.DefaultInputs`、`tags.Options.WithDefaults` | 按字段声明检查时间默认值，保留完整有序 Issues 和自定义 Context。带校验方法的子对象和 `optional.Field[T]` 使用具名字段。HTTP 仅输出首条安全消息，schema 错误为内部错误 |
| 部分更新字段 | `optional.Field[T]`、`Field.ValueOr`、`Field.ValuePtr`、嵌入字段的 `present` | 未传、null、具体值分离；业务决定可写列与可空规则 |
| 接口文档 | `openapi.Compare`、`Change`、`ChangeKind`、`openapi.Generate`、`openapi.NewHandler`、`Options.BearerAuth/APIKeyHeader/ErrorEnvelope/BusinessErrors/IncludeEnums/ResponseScalars/ResponseEnums`、`request.Field.WireType` | 只导出按 ID 选择的 DTO 接口。描述与路由策略须按 ID 唯一匹配，方法和路径一致。`trim` 字符串按去除首尾空白后的长度生成约束。文档访问由应用控制 |
| 分页与公开目录 | `endpoint.Group.Pagination`、`request.Schema.Pagination`、`router.Declared.Describe`、`Authenticated.Describe` | 请求与目录共享策略。公开描述按操作 ID 选择，内部快照保留规则与类型 |
| 同端口分流 | `site.New`、`MatchesPath` | API、探针、站点分别交给原处理器，保留错误方法语义 |

### 从配置到服务停机

| 常用需求 | 入口 | 行为边界 |
|---|---|---|
| 配置预检与解码 | `config.Prepare`、`Prepared.Decode`、`config.Decode` | 预检结构与默认值；来源合并后应用声明的 `default_cap`，再执行业务 Validate |
| 启动来源组合 | `config/loader.New`、`Load` | 显式文件、环境快照与 CLI；不启动资源、不修改进程环境 |
| 启动日志所有权 | `app/startup.Run`、`startup.LogSettings.Redaction` | 加载后、打开日志前和进入业务前检查取消与截止时间，日志由启动层关闭 |
| 运行时配置快照 | `config/reload.Manager`、`Watch` | 消费方声明动态字段、克隆和校验规则,可选 `Diff` 声明路径词汇、`Update` 分阶段检查截止时间，提交前取消保留旧版本。只监听显式文件，不自动重建连接池 |
| 注册与依赖 | `app.RegisterModules`、`app.Module` | 共享 Hook 依赖顺序，注册失败丢弃构建对象，运行时资源由 Start 和 Stop 持有 |
| 资源启动、检查、清理 | `resource.New` 的 Hook/Probe/Value | 按启动顺序装配，打开后已取消则跳过探活并由 Stop 清理 |
| 模块启动依赖 | `app.Hook.DependsOn` | 启动前编译稳定拓扑序，缺失/重复/循环依赖阻止启动；服务排空后反向清理，失败 Hook 的部分初始化也回滚 |
| 多服务与后台任务 | `app.NewGroup`、`Group.Add`、`app.NewTask` | 支持组合阶段注册与启动回滚；Run 时仍为空则失败，Run/停机后冻结；嵌套 Group 按成员排空并汇总运行诊断，业务负责有序停止的依赖 |
| 组合期资源回收 | `app.Cleanup.Add/Stop` | 零值可用，Stop 接入组合 Hook；逆序执行、逐项隔离 panic 并聚合错误、重复停止复用结果；无资源查询与自动注入 |
| 可降级依赖健康 | `health.Check.Optional` | 报告包含每项探测状态；可选失败返回 degraded；独立探测池，启动失败策略仍由应用决定 |
| 实例与日志路径 | `identity.New`、`Metadata.LogPath` | 每实例隔离；不是 Snowflake 节点分配器 |

### 持久化与数据交换

| 常用需求 | 入口 | 行为边界 |
|---|---|---|
| 结构体与切片的字段选择 | `convert.To`、`convert.Slice`、`convert.Prepare` | 目标决定字段清单，按 Go 名和完全相同的类型浅复制。预检冲突、缺失和无法展开的目标值对象，失败无部分结果。只识别 `convert` 标签，不执行业务方法 |
| 指针取值与转换 | `ptr.Value`、`ValueOr`、`Map` | 保留显式零值，不能还原请求缺失状态 |
| 关联查询结果 | `collection.Key`、`Map`、`Distinct`、`IndexBy`、`GroupBy` | 去重保持首次顺序，唯一索引拒绝重复键，分组保留组内顺序 |
| 有上限的遍历 | `pagination.CursorQuery.WalkLimit`、`WalkResult` | 探测行确认截断，最后一批按剩余数量缩小。不能撤销已执行的回调 |
| Ent 条件与字段操作 | `entdb.Filters`、`NewFilters`、`Filters.AddIf/Values`、`AddValue`、`ApplyField` | 缺省条件跳过，零值参与。更新只选择 Set 或 Clear，业务负责授权、校验和事务 |
| 事务结果与分页转换 | `database.WithTxResult`、`entdb.WithTxResult`、`pagination.Map`、`MapSlice`、`MapValues`、`MapSliceValues` | 不返回未提交的结果或部分映射记录 |
| 分页请求与结果 | `pagination.DefaultPolicy`、`Policy.Validate/Bind`、`Input.Window`、`NewWindow`、`NewPage`、`NewSlice` | 普通 Page 固定五个字段；无总数使用独立 Slice，多查一条 |
| 顺序遍历 | `pagination.CursorQuery.Page`、`Walk`、`CursorPage` | 以独立唯一键续页，不执行 COUNT |
| 创建/更新审计元数据 | `audit.New`、`Fields.WithUpdate` | 显式 Actor 与 UTC 毫秒时间；不处理权限、事务、完整审计历史或并发版本 |
| SQL 排序与分页后缀 | `database/query.OrderBy`、`LimitOffset` | 严格列白名单、显式方言和参数起点；业务负责查询主体和唯一排序声明 |
| 数据库事务 | `database.DB.WithTx`、`database/ent.WithTx` | 显式 SQL/Ent 事务，提交前检查截止时间，失败时尝试回滚，不自动重试 |
| Ent 连接适配 | `database/ent.New` | 借用 SQL 池，安全日志；原生 Ent 事务，不导入具体数据库驱动 |
| Ent 建模约定 | `IDMixin`、`CreatedMixin`、`AuditMixin`、`NewIDHook`、`NewAuditHook` | 审计 runtime hook 一次注册，通过生成接口识别标准 Mixin；身份 ID/Name 自动填充，不配置表名、不自动迁移 |
| Ent 分页、排序与错误分类 | `database/ent.QueryPage`、`QuerySlice`、`NewSorter`、`Sorter.Resolve`、`ErrorClassifier` | 泛型列表执行器复用已过滤 query，多查一条推导 has_more；排序走类型化白名单；错误分类只返回类别并保留原始错误，公开文案由业务决定 |
| Ent 查询组合 | `entdb.Keyword`、`TimeRange`、`ErrTimeRange`、`QueryPageSelect` | 生成类型化谓词，时间范围前闭后开。列表选列与计数分开，字段常量由服务端选择 |
| Ent 软删除 | `entdb.SoftDeleteMixin`、`NewSoftDeleteHook`、`FilterDeleted`、`WithDeleted`、`WithPurge` | 按实体显式接入，遍历过滤与删除改写分别注册。读取归档记录和清理已归档行分开授权 |

| 连接池与探活 | `mysql.Open`、`postgres.Open`、`database.Open`、`redis.Open/OpenReady` | 适配包解析 DSN，核心接收 connector。Redis 启动前校验单地址和库号，默认关闭命令重试 |
| SQL 操作日志 | `sqllog.New` | 包装连接池或事务执行器，仅记录固定操作名、耗时和结果 |
| 规范 ID 传输 | `id.ID`、`id.Parse`、`ID.Int64` | JSON 字符串保留 int64 精度；request/binding 统一 JSON/query/params/form 的规范十进制转换，业务定义是否必须正数 |
| 有序整数 ID | `id.NewSnowflake`、`NextContext` | 显式配置 ID_NODE 并保证节点唯一；records 使用 BIGINT，JSON 输出字符串；见 [节点部署约束](../id/README.md) |

### 流量、任务与依赖调用

| 常用需求 | 入口 | 行为边界 |
|---|---|---|
| HTTP 流量及文件 | `middleware.RateLimit`、`RejectConcurrent`、`binding.WithStagedFiles` | 单进程限流及并发防重，上传完成校验后同步保存，回收临时文件 |
| 共享执行预算 | `concurrency.NewExecutor`、`Execute/Shutdown/Stats` | 默认并发快照 GOMAXPROCS；运行/等待数量和时间显式预算，关闭准入后排空；不改全局 CPU 配置，不产生隐式后台任务 |
| 可信代理客户端 IP | `request.NewClientIPResolver`、`ClientIP` | 显式 IP/CIDR，默认只取直接对端；有界 XFF 链从右向左检查，不作身份依据 |
| 本地定时任务 | `schedule.New` | 间隔毫秒、五字段 Cron 显式时区；默认同任务不重叠、不补跑、不自动重试；多副本默认分别调度 |
| Redis 租约 | `lock/redis.New`、`Locker.Acquire` | 借用连接、持有者检查、自动续期可选、失锁取消；释放等待受各自 context 限制，后台清理可能继续到原命令期限 |
| 批量与并发准入 | `concurrency.Map`、`NewBoundedLimiter`、`middleware.Admission` | 固定 worker、有序结果、失败取消；显式等待数量/时间上限与过载拒绝，非分布式配额；NewLimiter 仅限制执行数 |
| 出站 JSON 请求 | `httpclient.Client.DoJSON[T]`、`httpclient.DoJSON`、`DoJSONRequest` | 有限响应读取、统一状态错误、自动关闭响应体；泛型方法返回有类型值，包级入口接受任意 Doer，空指针响应体按缺失处理 |
| 原始出站请求／流式消费 | `httpclient.Client.Do` | 调用方负责关闭响应体，仍受客户端超时约束 |

### 日志与观测

| 常用需求 | 入口 | 行为边界 |
|---|---|---|
| 字段与输出分类 | `redact.New`、`Policy.Wrap/Event/ProtectEvent`、`logger.Open` | 自定义 Sink 前过滤，同一策略仅复用未改动的事件。独立文件按容量、时间、份数和天数管理 |
| 依赖追踪与耗时 | `telemetry.Adapter.TraceDependency`、`Adapter.NewDependency`、`Dependency.Run` | SQL、Redis、缓存、HTTP 使用固定操作名。Run 可按结果记录耗时，HTTP 逻辑跨度与传输层的客户端跨度分开 |
| HTTP 请求完成与路径保护 | `middleware.RequestEvent.TimedOut`、`router.Options.RedactPath` | 访问和操作记录共用首次完成的时间与请求错误，以该时间判断截止，敏感路径在访问与操作记录中使用路由模板 |
| 指标方法标签 | `middleware.MetricMethod`、`RequestEvent.MetricMethod` | 标准方法或 `_OTHER`；原始 Method 仅用于日志等非指标场景 |
| 请求关联与日志 | `trace.IntoContext`、`trace.ValidID`、`logger.IntoContext/FromContext/FromContextOr`、`logger.ErrAttrs` | 出入站共享关联 ID 格式校验。日志优先取请求上下文，再取显式后备值，最后取 slog.Default。关联 ID 不能用作身份凭据或标准分布式 span |
| 标准 HTTP 链路与日志关联 | `telemetry.New`、Adapter.Handler/Transport、`LogHandler` | 显式注入 OpenTelemetry provider，使用 W3C 传播；SDK/exporter 由应用关闭 |
| 请求延迟指标 | `metric.NewRequestRecorder`、`RequestRecorder.Observe/ObserveHTTP/Prometheus`、`metricotel.NewRequestRecorder` | 零依赖定桶直方图,键控 (路由模板, 标准方法) 上限 512；HTTP 状态计数按服务分六类；文本导出由业务自挂端点;OTLP 双写为可选绑定 |
| 资源占用指标 | `metric.NewResourceRecorder`、`Snapshot/Prometheus`、`metric.SQLPool`、`metricredis.Pool` | 按抓取采样 Go 堆/GC/goroutine、Windows/Linux 进程 CPU/RSS 和固定名称连接池，不启动采样协程；Redis 驱动在可选子包 |
| 请求关联 ID | `trace.Middleware`、`WithGenerator`、`WithErrorWriter` | 生成器接收请求 context；路由层负责生成失败的公开响应 |

### 工程与工具

| 常用需求 | 入口 | 行为边界 |
|---|---|---|
| 生成模块 | `frame module --style simple`、`--style domain`、`--style domain --patch`、`--style domain --ent`、`--list/--detail/--create/--update/--filter`、生成仓储的 `store.BindTx` | 创建新模块目录，实体按所选风格放入 model 或 domain。Ent 字段按 JSON 名称检查冲突，DTO 与 VO 共享 `,string` 编码，主键单独映射。装配交给业务入口 |
| 独立业务工程 | `frame new`、`templates/service` | 从模板清单创建服务并更新 module 和导入路径。生成服务与模块均支持 `--dry-run` |
| 工程与工具检查 | `frame check`、`frame version` | 执行目标工程测试和 vet，或显示工具构建版本 |
| 路由与文档检查 | 模板的 `api routes`、`api routes check`、`api openapi export`、`api openapi check`、`api openapi diff` | 离线编译相同路由，内部清单与允许公开的操作分开。严格比较和差异分类共用基线解析 |
| 开发代码重启 | `cmd/frame dev` | 构建成功后切换进程；开发工具隔离在 `internal/dev`，不进入业务运行时依赖 |

### 专用协议与底层适配

| 常用需求 | 入口 | 行为边界 |
|---|---|---|
| 声明式请求 DTO | `request.Prepare`、`binding.Query/JSON/Path/JSONWithPath` | 路由组通过 request 和 tags 各自的 `Options.WithDefaults` 继承未设置的输入与校验选项。查询、JSON 和表单文本默认忽略多余字段，路径始终精确匹配 |
| HTTP 入口声明 | `router.Route.Bind`、`Collect`、`NewAuthenticated` | 保留构造错误；启动前拒绝同方法的重复路径与等价模式覆盖，合并模块后再检查；不同匹配器的语义交集由应用评审 |
| 表单与流式文件 | `binding.Form`、`binding.PrepareMultipart`、`binding.WithStagedForm`、`request.Schema.DecodeFormValuesInto`、`request.StreamMultipart` | 字段复用声明式校验；声明式上传在指定目录暂存，业务完成校验后提交；请求错误时业务负责回滚 |
| XML 协议接入 | `request.ReadXML/DecodeXMLBytes`、`binding.PrepareXML/XML`、`respond.XML/Text` | 原生 xml 标签、有界解码、原始报文供验签；XML 为值校验，不支持 JSON 的默认值与存在性；第三方协议签名和解密由应用负责 |
| 低层 query/path DTO | `request.DecodeQuery`、`DecodePath` | 显式平铺标签，不自动执行 d/v |
| 请求 JSON 解码、大小限制、验证 | `request.DecodeJSON` | 入站协议工具；业务约束仍由业务决定 |

通用能力须有明确的复用场景、输入限制、取消语义、资源所有权和独立消费验证。OpenAPI 发布与业务扩展、SDK、权限模型、补偿策略与持久化任务状态由业务工程维护。

## 核心依赖与声明所有权

以下为关键依赖子图，箭头表示导入；标准库、内部工具与观测依赖省略。实际传递依赖由 [架构测试](../internal/architecture/dependencies_test.go) 检查，覆盖根入口与全部能力目录。

```mermaid
flowchart TD
    startup[业务启动装配] --> router[http/router]
    startup --> logs[telemetry/logger]
    logs --> logctx[internal/logging]
    respond --> logctx
    querylog[database/internal/querylog] --> logctx
    startup --> binding[http/binding]
    startup --> config[通用配置]
    startup --> settings[组件部署配置]
    startup --> lifecycle[app 与 app/resource]
    router --> auth[auth/http]
    router --> respond[http/respond]
    binding --> request[http/request]
    binding --> tags[validation/tags]
    binding --> respond
    request --> validation[validation]
    tags --> validation
    respond --> validation
    auth --> principal[auth/principal]
    startup --> database[database]
    startup --> redis[Redis 适配]
    startup --> ent[database/ent]
```

HTTP 方法、路径和操作 ID 可在请求 DTO 的 `router.Meta` 上声明。`endpoint.Group` 在启动时组合路由、访问策略和输入规则。已有显式路由可用 `Route.Bind` 和 `router.Collect`。构造失败返回错误，不挂载部分声明。用例接收简单值、筛选条件与分页窗口，或按需定义[业务命令和查询](modeling.md#什么时候需要-command-和-query)。

`request.Prepared`、`tags.Prepared` 和绑定处理器在启动时准备并复用。DTO、字段状态、校验上下文、字段问题和操作记录按请求创建。显式组合绑定可使用独立 DTO。Meta 路由可以在同一请求类型中声明路径字段和 `Body`。先解析路径，再处理第二来源，按来源顺序合并字段问题。遇到终止错误或请求取消时停止后续处理。默认值仅作用于归一化后缺失的字段，保留显式零值。

业务用例接收已验证主体和业务参数。公共纯值规则可同时被 DTO 与 Ent Schema 引用；响应字段、持久化更新和授权由业务显式决定。需要先记录父资源再读正文时，使用 Prepared/Adapter 编排输入时序。业务层的拆分及示例见[建模指南](modeling.md)和[业务装配](business-integration.md)。

## 输入输出与失败契约

| 契约 | 语义 |
| --- | --- |
| 请求结构 | 路径字段直接声明，查询字段使用 query，带路径的 JSON 请求使用 Body；JSON 正文直接表达业务字段，没有框架级请求信封 |
| 部分更新 | optional.Field 区分省略、null 和值；业务决定可空政策，Field 禁止作为响应序列化 |
| 标识符 | HTTP 保留原始字符串用于规范格式校验；大整数 ID 输出十进制字符串 |
| 普通 JSON 响应 | code、data、message、success、timestamp、traceId；timestamp 为 Unix 毫秒，HTTP 状态与业务 code 分开 |
| 普通分页 | current、size、total、pages、records；空 records 为数组 |
| 无总数分页 | current、size、has_more、records，使用独立 Slice |
| 字段错误 | 内部保留完整 Issues，HTTP 只输出首条公开消息和 null data |
| 预算与 schema | 原始 ErrLimit 和 binding 标签校验工作量超限返回安全 400；JSON 结构或正文超限返回 413；静态/运行时 ErrSchema 属内部错误 |
| 业务错误 | httperror.Error 显式分离公开消息与内部 cause，Mapper 按声明顺序匹配并保留完整原始错误，OpenAPI 按操作列出公开码和消息；MapError 只映射业务回调，nil 与带类型的 nil 映射均保留原始错误，未知内部原因不公开 |
| 子操作超时 | 保留显式 HTTP 错误，否则内部 500；自定义校验的子取消/超时不公开 joined 内部诊断 |
| 请求取消/超时 | 请求自身取消不追加写出；请求自身超时在未提交时为 504，已提交不追加包络 |
| 特殊输出 | XML、文件和流式输出使用专用入口，不强制 JSON 信封 |

router.NewAuthenticated 默认 fail-closed。其健康探针需显式公开 GET/HEAD，仍受保护时启动告警；router.New 本身不添加认证。认证服务由各 feature 返回 endpoint 分组或 Route.Bind/Collect 声明，在 bootstrap 汇总后通过 NewAuthenticated 的 Routes/Groups 一次编译，并在开始服务前完成注册。后补和嵌套挂载作为原生组合入口仍受政策检查，但后补路由不进入启动目录；需要完整命名阶段与操作元数据的业务入口使用声明路径。路由声明的公开性不等同于业务授权，Service 仍保护非 HTTP 调用的权限、状态和业务不变量。

Prepared JSON 不承诺调用 DTO 的自定义 UnmarshalJSON；低层 DecodeJSON 保留原生自定义解码，并共享重复键与结构预算预检。原始格式、跨字段规则和业务授权分别由合适的输入校验与 Service 负责。

## 资源与事务所有权

多个数据库由业务组装层显式命名和选择，构造适配器时传入对应连接池。事务适配器使用该池的 WithTx；资源打开、探测和关闭由 app/resource 钩子管理。

database.Executor 为池和 SQL 事务共享的执行接口。一个原子用例中的多个仓储必须收到同一个事务执行器；context 只传递取消和观测，不自动绑定事务。Rows 由调用方关闭；回调结束后不能保留事务。Ent 使用当前事务生成客户端，不能用相同 context 代替相同 tx。

SQL 与 Ent 在开启前、开启后和提交前同时检查取消信号与截止时间。回调失败或已知取消时回滚，panic/Goexit 尝试清理并继续传播。回调失败与 context 取消同时发生时，两个原因均保留。提交结果不明不能自动重试；SQL Commit 后事务可能已终结，Ent 的提交 hook 可能在实际提交前失败，因此两者清理行为遵循各自生命周期。清理时只忽略最终指向 sql.ErrTxDone 的单条包装链；复合错误完整保留，避免丢失独立的回滚钩子失败。再次 WithTx 不自动加入已有事务，不提供 savepoint、跨 DB 原子性或 Redis 回滚；幂等、outbox 和补偿由业务选择。

跨仓储事务与事务外副作用的完整接线见[事务示例](../examples/database/transactions/README.md)。远端已执行而本地尚未确认时，恢复处理可能重放；接收端幂等契约见[设备同步](../examples/applications/api/internal/devicesync/README.md)。

数据库驱动、Schema 和迁移归业务。Redis 后端故障以错误返回；Pipeline 不保证原子性，TxPipeline 和 Lua 也不提供业务错误回滚。[SQL 适配](../database/README.md) · [Redis 适配](../redis/README.md)

Hook Start/Stop 的 panic 转为 PanicError，启动失败包含半初始化资源的逆序清理；单个 Stop 失败不截断其余清理。OnShutdown 通知的 panic 同样保留诊断，服务排空和逆序资源清理继续执行。App 在构造时确定直接管理服务的排空、强制关闭、回滚和诊断策略，包装后的服务按自己的公开生命周期执行。App 和 Group 调用 Service.Run/Shutdown/Close 时也保留 PanicError；Shutdown 失败后尝试 Close，Close 失败仍继续其余清理，各阶段错误合并返回。Group 在子服务回调所在 goroutine 内恢复，Close 的失败诊断按成员缓存；回调自行创建的 goroutine 不在恢复范围内。等待 Run 仍受排空预算约束，回调须配合 context，Close 须及时返回。具体排空与强制关闭行为见[应用生命周期](../app/README.md)。
