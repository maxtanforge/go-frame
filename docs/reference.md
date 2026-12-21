# 能力与使用参考

下表列出可直接复用的能力。导入路径与别名见[能力目录](packages.md)，功能模块的完整接线见[业务装配](business-integration.md)。

## 能力与边界

| 包 | 业务项目可以复用的能力 |
|---|---|
| [endpoint](../http/endpoint/README.md) 与 [router](../http/router/README.md) | 默认 v1、多级路由组、Meta 声明、独立组标识、按阶段注入函数、校验后拦截、内部快照和按操作 ID 选取的公开描述 |
| [openapi](../http/openapi/README.md) | 显式选取已编译操作，生成 OpenAPI 3.1 JSON |
| [app](../app/README.md) 与 [middleware](../http/middleware/README.md) | 模块注册与依赖顺序，服务实例所有权检查、限流和在途防重 |
| [binding](../http/binding/README.md) 与 [数据库](../database/README.md) | 有界临时文件、显式共享 SQL 事务和提交后结果 |
| [sqllog](../database/sqllog/README.md) | 原生 SQL 执行器慢调用和失败记录，不含语句与参数。迭代及 Scan 错误由调用方处理 |
| [OTel](../telemetry/otel/README.md) | 关联请求、SQL 和缓存操作的客户端跨度 |
| [site](../http/site/README.md) | 同端口 API、健康检查、站点和 WebSocket 分流 |
| [redact](../telemetry/redact/README.md) 与 [logger](../telemetry/logger/README.md) | 结构化字段规则、操作快照与修改后的重新脱敏、通过 LOG_SPLIT 分流文件和时间轮换 |
| [auth](../auth/http/README.md) 与 [respond](../http/respond/README.md) | 业务身份、专用资源授权、错误映射与终态观察、流式文件 |
| [request](../http/request/README.md) | 显式空值、数字、字符串和时间策略，默认严格解码 |
| [分页](../pagination/README.md) 与 [Ent](../database/ent/README.md) | 分组策略、已绑定窗口、Page 与 Slice 转换、游标分页与分批遍历、提交成功后返回值 |
| [模块生成](../cmd/frame/README.md) | 在已有 Go 工程里生成可编辑的 CRUD 路由和测试 |
| [`app`](../app/README.md) | 资源生命周期、命名服务组合、可取消后台任务、按成员排空与启动回滚 |
| [`concurrency`](../concurrency/README.md) | 有序批处理、进程内准入及共享执行预算，调用方通过 `Execute` 执行任务、`Shutdown` 排空 |
| [`app/resource`](../app/resource/README.md) | 通用资源装配：延迟创建、可选探活、带 context 的清理、部分初始化回滚 |
| [`http/server`](../http/server/README.md) | 标准库 HTTP 服务、TLS、资源限制及生命周期 |
| [`http/router`](../http/router/README.md) | 可选 chi 路由装配、健康端点、统一 404/405、panic 恢复和声明式认证策略 |
| [`http/binding`](../http/binding/README.md) | 声明式 DTO、Query、JSON、Path、双来源绑定，以及表单、文件和 XML 接入 |
| [`http/middleware`](../http/middleware/README.md) | 请求完成日志、路由模板、响应字节、耗时、指标回调、协作 deadline、并发准入 |
| [`http/health`](../http/health/README.md) | 将 health 报告输出为 HTTP 健康端点 |
| [`http/respond`](../http/respond/README.md)、[`http/httperror`](../http/httperror/README.md) | 响应包络、公开 HTTP 错误、毫秒时间类型 |
| [`pagination`](../pagination/README.md)、[`database/query`](../database/query/README.md) | 受限 Offset 窗口、统一分页结果、排序白名单及 SQL 方言片段 |
| [`database/audit`](../database/audit/README.md)、[`database/audit/principal`](../database/audit/README.md) | 显式操作人、UTC 毫秒创建/更新字段及校验；操作事件主体转换 |
| [`app/command`](../app/command/README.md)、[`cmd/frame`](../cmd/frame/README.md) | 服务 run/version/config 命令分发；开发热重启 |
| [`health`](../health/README.md) | 必需／可选检查、总超时、独立并发池、降级状态、退出就绪门控 |
| [`telemetry/trace`](../telemetry/trace/README.md) | 默认雪花请求关联 ID、上游 ID 校验、context 和响应头传播 |
| [`telemetry/logger`](../telemetry/logger/README.md) | console/JSON slog、受管理的文件轮转、保留/压缩、错误报告、动态级别 |
| [`identity`](../identity/README.md) | 服务/版本/环境/实例元数据，跨平台安全的实例日志路径 |
| [`lock/redis`](../lock/redis/README.md) | 借用 Redis 客户端的租约锁：持有者比对、可选自动续期、失锁取消业务 context |
| [`schedule`](../schedule/README.md) | 本地周期任务：毫秒间隔或五字段 Cron（显式时区），默认同任务不重叠、不补跑 |
| [`database`](../database/README.md) | 通用 `database/sql` 连接池、参数校验、事务提交/回滚、底层 `*sql.DB` |
| [`database/mysql`](../database/README.md)、[`database/postgres`](../database/README.md) | 可选驱动适配，DSN 解析与 connector 构建 |
| [`database/ent`](../database/ent/README.md) | Ent 借用池、安全日志、审计 Hook，以及强类型分页、事务、排序和错误分类 |
| [`validation/tags`](../validation/tags/README.md) | 按声明格式检查时间默认值，区分安全字段诊断与 schema 错误。endpoint 与 binding 对可合并的字段问题均按路径优先返回 |
| [`optional`](../optional/README.md) | PATCH 字段缺失、null 和实际值的三态表示 |
| [`redis`](../redis/README.md) | 连接池硬上限、context 超时、ACL、TLS、自定义读写超时、固定窗口计数器 |
| [`cache`](../cache/README.md)、[`cache/memory`](../cache/README.md)、[`cache/redis`](../cache/README.md) | 缓存契约、对象读写、本地 LRU＋TTL 和 Redis 适配 |
| [`http/client`](../http/client/README.md) | 复用连接池、有界超时、关联 ID 传播及有类型的有界 JSON 调用 |
| [`telemetry/otel`](../telemetry/otel/README.md) | 显式 OpenTelemetry HTTP 观测适配、W3C 传播、slog 链路关联 |
| [`telemetry/metric`](../telemetry/metric/README.md)、[`telemetry/metric/otel`](../telemetry/metric/README.md)、[`telemetry/metric/redis`](../telemetry/metric/README.md) | 请求延迟直方图、HTTP 状态分类计数、进程及连接池指标和 Prometheus 文本导出，按需接入 OTel 或 Redis |
| [`config`](../config/README.md) | 业务配置解码、Prepare 结构预检、来源合并后应用 `default_cap` 并校验，脱敏诊断 |
| [`config/loader`](../config/loader/README.md) | 显式 YAML/dotenv、环境变量快照和 CLI 来源组合 |
| [`config/reload`](../config/reload/README.md) | 配置热重载：快照管理、变更 Diff 与文件 Watch 触发更新 |
| [`app/config`](../app/config/README.md)、[`app/config/redis`](../app/config/README.md) | 可选服务配置组件与 Redis TLS 选项映射；SQL 池选项由业务显式组装，解码时派生省略的空闲连接数 |
| [`config/dotenv`](../config/README.md)、[`config/yaml`](../config/README.md) | dotenv 与 YAML 配置来源解析 |
| [`http/request`](../http/request/README.md) | 严格 JSON/query/path 解码、参数边界和安全字段错误 |
| [`validation`](../validation/README.md) | 无协议依赖的公共字段校验契约和固定规则 |
| [`auth/principal`](../auth/principal/README.md)、[`auth/token`](../auth/token/README.md)、[`auth/http`](../auth/http/README.md) | 请求身份、加密令牌、公开名单与默认认证 |
| [`telemetry/operation`](../telemetry/operation/README.md)、[`telemetry/operation/http`](../telemetry/operation/README.md) | 类型化操作事件、输出适配与 HTTP 自动记录 |
| [`app/startup`](../app/startup/README.md) | 配置映射与 Run 日志生命周期：启动、错误记录和关闭 |
| [`id`](../id/README.md) | 显式节点雪花 ID、回拨检测、可取消的序列耗尽等待 |

## HTTP 入口与响应

新模块从 [第一个接口](business-integration.md#第一个接口) 开始。对接已有 http.Handler 或特殊协议时再使用低层适配器。

每条请求链使用一个框架 router。认证服务在启动时汇总功能模块的路由声明，`NewAuthenticated` 先匹配方法和路径，再执行认证。GET 和 HEAD 单独声明。只注册 GET 时，对应的 HEAD 返回 405 和 `Allow: GET`。公开健康端点时需同时声明两种方法。认证主体来自请求 context，业务用例负责资源级授权。[路由与认证](../http/router/README.md)

普通入口由 endpoint.Group 在启动时完成输入与校验编译，请求到达后完成解码和字段校验。业务回调可通过 `MapError` 映射错误，`respond.Messages` 配置框架默认消息，`httperror.Error.Message` 对客户端公开，`Err` 保存内部原因。字段错误、取消、超时与响应已提交时的处理见[输入输出与失败契约](architecture.md#输入输出与失败契约)。

普通 API 与 SSE 共用服务时，可关闭全局路由超时，单独为普通 API 组设置 `middleware.Deadline`。SSE 还需检查服务端写超时，使用请求 context 管理断开和心跳；首次提交响应后只能继续流式输出或结束传输。[HTTP 服务](../http/server/README.md) · [流式协议示例](../examples/protocols/README.md)

出站 client 按上游或超时策略复用。JSON 入口限制响应大小并关闭 body，原生 `Do` 的响应体由调用方关闭。传输、解码、非 2xx 等错误由业务映射为公开错误。`OnRequest` 只观测至响应头，完整业务调用的耗时还包括读取、解码与信封校验。[出站 HTTP](../http/client/README.md)

## 生命周期与健康检查

组合 Hook 显式声明所依赖的资源，资源启动并完成探活后构造服务，通过 `Group.Add` 注册。Hook 的启动 context 只用于初始化，后台任务有独立生命周期。启动失败时关闭 Group 已接纳的服务，再逆序清理已进入的 Hook，包含部分初始化的资源。[应用生命周期](../app/README.md) · [资源适配](../app/resource/README.md)

退出时先撤下 readiness，再用同一总预算完成摘流、服务排空和逆序清理。`CleanupReserve` 为清理预留时间。运行期可选探测失败可返回 degraded，必需探测失败返回 503，资源的启动失败策略由业务决定。[健康检查](../health/README.md) · [运行指南](operations.md)

## 配置与基础设施

配置预检只解析部署设置。SQL 池选项由业务显式组装，Redis TLS 配置在相应适配器中转换。使用已打开的连接池进行缓存、租约或采样时，由创建池的组件统一关闭。非幂等命令遇到传输错误可能已经执行，重试和结果确认由业务按操作语义决定。[服务配置](../app/config/README.md) · [Redis](../redis/README.md)

## 日志、指标与追踪边界

`RedactPath` 选中的请求在访问与操作记录中使用路由模板，并省略路径参数。指标使用有界的 `RequestEvent.Route` 和 `MetricMethod`；`OnRequest` 同步执行。操作事件另行配置参数采集，recorder 默认关闭 query、params 和 body 采集，服务模板只对显式启用的业务路由记录操作，参数采集由各接口按白名单开启。正常完成的健康探针可通过 `QuietHealth` 静默，中止、取消或超时仍保留已提交的状态。[访问日志](../http/middleware/README.md) · [操作事件](../telemetry/operation/README.md)

请求关联 ID 通过 context 和响应头传播。默认生成器使用进程共享的节点 0，服务模板按 `ID_NODE` 创建生成器，多副本须分配不同节点。业务可用 `trace.WithSnowflake` 共用已有生成器。生成失败时 router 记录原因，默认返回通用 JSON 500。W3C 追踪另由 OTel 适配器包裹 router，并通过路由中间件补全模板。应用拥有 provider 和 exporter，须在关闭日志前完成 flush 和 shutdown。[请求关联](../telemetry/trace/README.md) · [标准追踪](../telemetry/otel/README.md)
