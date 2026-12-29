# 能力目录与导入约定

模块路径为 `github.com/maxtanforge/go-frame`。下表列出相对模块根目录的导入路径。具体能力与限制见[能力参考](reference.md)，包之间的依赖方向见[整体架构](architecture.md)。

## 按职责选择组件

| 职责 | 包路径 |
|---|---|
| 应用启动、资源探活与回滚 | [app](../app/README.md)、[app/resource](../app/resource/README.md)、[app/command](../app/command/README.md)、[app/startup](../app/startup/README.md) |
| 配置来源、校验和热更新 | [app/config](../app/config/README.md)、[app/config/redis](../app/config/redis)、[config](../config/README.md)、[config/loader](../config/loader/README.md)、[config/dotenv](../config/dotenv)、[config/yaml](../config/yaml)、[config/reload](../config/reload/README.md) |
| 基础值、类型枚举与校验 | [id](../id/README.md)、[identity](../identity/README.md)、[optional](../optional/README.md)、[pagination](../pagination/README.md)、[validation](../validation/README.md)、[validation/tags](../validation/tags/README.md) |
| 结构体字段转换 | [convert](../convert/README.md)（导入名 `convert`），提供 `To`、`Slice` 和 `Prepare`，仅依赖标准库 |
| 业务值与集合 | [ptr](../ptr/README.md)（导入名 `ptr`）、[collection](../collection/README.md)（导入名 `collection`），分别处理指针和集合，均只依赖标准库 |
| 业务错误声明 | [bizerror](../bizerror/README.md)（导入名 `bizerror`），只依赖标准库。公开范围由 [httperror](../http/httperror/README.md) 显式配置 |
| HTTP 服务、中间件与请求完成观测 | [http/server](../http/server/README.md)、[http/router](../http/router/README.md)、[http/middleware](../http/middleware/README.md)、[http/health](../http/health/README.md) |
| 按操作 ID 核对路由契约、生成与比较接口文档，选择公开错误码、响应标量和枚举 | [http/openapi](../http/openapi/README.md) |
| DTO 路由和同仓站点 | [http/endpoint](../http/endpoint/README.md)、[http/site](../http/site/README.md) |
| 请求绑定、类型化文本转换、上传、响应与按状态映射业务错误 | [http/request](../http/request/README.md)、[http/binding](../http/binding/README.md)、[http/respond](../http/respond/README.md)、[http/httperror](../http/httperror/README.md)、[http/client](../http/client/README.md) |
| SQL、事务、Ent 过滤、投影分页、软删除与审计 | [database](../database/README.md)、[database/sqllog](../database/sqllog/README.md)、[database/mysql](../database/mysql)、[database/postgres](../database/postgres)、[database/ent](../database/ent/README.md)、[database/query](../database/query/README.md)、[database/audit](../database/audit/README.md)、[database/audit/principal](../database/audit/principal) |
| Redis 地址校验、连接池、缓存与租约 | [redis](../redis/README.md)、[cache](../cache/README.md)、[cache/memory](../cache/memory)、[cache/redis](../cache/redis)、[lock/redis](../lock/redis/README.md) |
| 运行支撑 | [concurrency](../concurrency/README.md)、[schedule](../schedule/README.md)、[health](../health/README.md) |
| 身份认证 | [auth/principal](../auth/principal/README.md)、[auth/token](../auth/token/README.md)、[auth/http](../auth/http/README.md) |
| 日志、链路与依赖调用耗时 | [telemetry/redact 字段脱敏与事件快照](../telemetry/redact/README.md)、[telemetry/logger 上下文与输出管理](../telemetry/logger/README.md)、[telemetry/trace](../telemetry/trace/README.md)、[telemetry/otel](../telemetry/otel/README.md) |
| 请求延迟、HTTP 状态计数与操作事件 | [telemetry/metric](../telemetry/metric/README.md)、[telemetry/metric/otel](../telemetry/metric/otel)、[telemetry/metric/redis](../telemetry/metric/redis)、[telemetry/operation](../telemetry/operation/README.md)、[telemetry/operation/http](../telemetry/operation/http) |
| 开发工具与服务模板 | [cmd/frame](../cmd/frame/README.md) 提供 new、module（domain 支持 --patch 和 --ent，可分别配置读写字段与列表筛选）、check、version 和 dev，[服务模板](../templates/service/README.md) 提供 routes 与 openapi 子命令。两者均为可执行程序，无导入别名 |

[会员目录](../examples/applications/modelreuse/directory.go)用 `endpoint.Page`、`PageValues`（内置 `pagination.Page.Validate` 校验）、`httperror.NewBusinessMapper` 和 [DTO 规则](../validation/tags/README.md#业务输入规则)组合接口。[Ent 适配](../database/ent/README.md#组合条件与局部更新)提供 `Filters`、`AddValue` 和 `ApplyField`。[游标导出](../pagination/README.md#有上限的批量导出)使用 `CursorQuery.WalkLimit`。

## 导入路径与包名

多数包名与路径末段相同；以下入口需要留意，含与其他包同名、同时导入需要别名的情况。别名用于避免同时引用时冲突，不创建第二套 API。

| 导入路径后缀 | 声明的包名 | 建议写法 |
|---|---|---|
| `database/sqllog` | `sqllog` | `"github.com/maxtanforge/go-frame/database/sqllog"` |
| `http/openapi` | `openapi` | `"github.com/maxtanforge/go-frame/http/openapi"` |
| `http/endpoint` | `endpoint` | `"github.com/maxtanforge/go-frame/http/endpoint"` |
| `http/site` | `site` | `"github.com/maxtanforge/go-frame/http/site"` |
| `telemetry/redact` | `redact` | `"github.com/maxtanforge/go-frame/telemetry/redact"` |
| `database/ent` | `entdb` | `entdb "github.com/maxtanforge/go-frame/database/ent"` |
| `auth/http` | `auth` | `auth "github.com/maxtanforge/go-frame/auth/http"` |
| `http/client` | `httpclient` | `httpclient "github.com/maxtanforge/go-frame/http/client"` |
| `http/health` | `healthhttp` | `healthhttp "github.com/maxtanforge/go-frame/http/health"` |
| `telemetry/operation/http` | `operationhttp` | `operationhttp "github.com/maxtanforge/go-frame/telemetry/operation/http"` |
| `telemetry/otel` | `telemetry` | `telemetry "github.com/maxtanforge/go-frame/telemetry/otel"` |
| `telemetry/metric/otel` | `metricotel` | `metricotel "github.com/maxtanforge/go-frame/telemetry/metric/otel"` |
| `telemetry/metric/redis` | `metricredis` | `metricredis "github.com/maxtanforge/go-frame/telemetry/metric/redis"` |
| `redis` | `redis` | `redisdb "github.com/maxtanforge/go-frame/redis"` |
| `cache/redis` | `redis` | `rediscache "github.com/maxtanforge/go-frame/cache/redis"` |
| `lock/redis` | `redis` | `redislock "github.com/maxtanforge/go-frame/lock/redis"` |
| `database/audit/principal` | `principal` | `auditprincipal "github.com/maxtanforge/go-frame/database/audit/principal"` |
| `app/config/redis` | `redis` | `redisconf "github.com/maxtanforge/go-frame/app/config/redis"` |

实际签名可使用 `go doc github.com/maxtanforge/go-frame/<组件路径>` 查看。

HTTP 接入以 [endpoint.Group](../http/endpoint/README.md) 为起点。业务模块交付完整声明，公开服务用 `router.NewDeclared`，保护路由用 `router.NewAuthenticated`。[respond.Messages](../http/respond/README.md) 提供可选的默认消息表。[config.Source.EnvKeys](../config/loader/README.md) 用于检查键集合已知的配置来源。

[request](../http/request/README.md) 默认忽略 DTO 未声明的查询、JSON 和表单文本字段，`Group.With().RejectUnknown()` 可为单个接口开启严格检查。`request.Options.WithDefaults` 继承未设置的选项。请求按字段格式绑定日期默认值，[tags](../validation/tags/README.md) 在启动时检查声明。路径和查询同时出错时的返回顺序见[报表历史示例](../examples/http/validation/validation_test.go)。

`pagination.MapValues` 与 `pagination.MapSliceValues` 可直接接收单值 VO 构造函数。分页接入从 [pagination.Policy](../pagination/README.md) 和 [Group.Pagination](../http/endpoint/README.md) 开始。生成接口说明时使用 [Declared.Describe](../http/router/README.md) 选择可公开的声明。

[输入规则](../http/request/README.md#为一组接口配置输入规则) 通过 `request.Options.WithInput` 与 `InputRule` 按组复用。[身份补全](../auth/http/README.md#一次验签后补全身份) 使用 `auth.ResolveIdentity`。[文档处理器](../http/openapi/README.md#在启动时检查并提供文档) 用 `openapi.NewHandler` 预生成文档。[路由器](../http/router/README.md#健康探针日志) 默认静默内置探针的成功记录，`LogHealth` 可恢复。

[声明式文件上传](../http/endpoint/README.md#文件上传) 使用 `Group.WithMultipart`。底层适配器使用 `binding.WithStagedForm` 和 `request.Schema.DecodeFormValuesInto`。文件参数在路由契约和描述中通过 `Multiple` 标明可重复性。[已有文件下载](../examples/http/download/download_test.go) 使用 `respond.WriteFile`，HEAD 不读取正文。[下载生成器](../http/respond/README.md#直接生成下载内容) 使用 `respond.GeneratedFile`。[绑定问题](../validation/tags/README.md#绑定阶段的字段消息) 使用 `tags.Prepared.BindingIssues`。

[新增和编辑](../http/endpoint/README.md#新增和编辑共用字段) 通过 `Group.BindMethods` 显式注册，用 `present`、`d` 和 `optional.Field.ValueOr` 区分必填与缺省值。`optional.Field.ValuePtr` 将实际值转成指针，清空操作单独判断 `Null`。[输入转换](../http/request/README.md#在-dto-上声明转换和默认值) 支持数字、文本、数组和 JSON 子树。[上传](../http/request/FORM.md) 可用 `FileLimits` 指定各键数量。[访问日志](../http/middleware/README.md#成功请求的访问日志策略) 可用 `middleware.AccessPolicy` 过滤与采样。[认证与错误响应](../http/openapi/README.md#认证和失败响应) 在生成文档时显式开启。

[日期与编辑校验](../http/endpoint/README.md#日期和时间范围) 使用 `Context.AnyPresent`、`msg` 和数组通用提示。独立子对象校验和 `optional.Field[T]` 使用具名字段，跨字段规则放在外层 DTO。`http/internal/bindplan` 仅供框架的绑定与路由入口共用校验策略。手工组合时用 `tags.Options.WithDefaults` 继承校验配置，由当前 `Schema.DefaultInputs` 提供默认值格式。[路由组日志](../http/endpoint/README.md#路由组配置边界) 使用 `Group.AccessLog` 与 `router.RouteLog`。上传配置可用 `MultipartOptions.Clone` 复制。OpenAPI 可通过 `IncludeEnums` 显式导出枚举，按 `trim` 策略生成[字符串长度约束](../http/openapi/README.md#约束与错误状态)。
