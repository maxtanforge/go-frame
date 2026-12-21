# 能力目录与导入约定

模块路径为 `github.com/maxtanforge/go-frame`。下表列出相对模块根目录的导入路径。具体能力与限制见[能力参考](reference.md)，包之间的依赖方向见[整体架构](architecture.md)。

## 按职责选择组件

| 职责 | 包路径 |
|---|---|
| 应用与启动 | [app](../app/README.md)、[app/resource](../app/resource/README.md)、[app/command](../app/command/README.md)、[app/startup](../app/startup/README.md) |
| 配置与来源 | [app/config](../app/config/README.md)、[app/config/redis](../app/config/redis)、[config](../config/README.md)、[config/loader](../config/loader/README.md)、[config/dotenv](../config/dotenv)、[config/yaml](../config/yaml)、[config/reload](../config/reload/README.md) |
| 基础值与校验 | [id](../id/README.md)、[identity](../identity/README.md)、[optional](../optional/README.md)、[pagination](../pagination/README.md)、[validation](../validation/README.md)、[validation/tags](../validation/tags/README.md) |
| HTTP 服务、中间件与请求完成观测 | [http/server](../http/server/README.md)、[http/router](../http/router/README.md)、[http/middleware](../http/middleware/README.md)、[http/health](../http/health/README.md) |
| 接口文档 | [http/openapi](../http/openapi/README.md) |
| DTO 路由和同仓站点 | [http/endpoint](../http/endpoint/README.md)、[http/site](../http/site/README.md) |
| 请求与响应 | [http/request](../http/request/README.md)、[http/binding](../http/binding/README.md)、[http/respond](../http/respond/README.md)、[http/httperror](../http/httperror/README.md)、[http/client](../http/client/README.md) |
| SQL 与审计 | [database](../database/README.md)、[database/sqllog](../database/sqllog/README.md)、[database/mysql](../database/mysql)、[database/postgres](../database/postgres)、[database/ent](../database/ent/README.md)、[database/query](../database/query/README.md)、[database/audit](../database/audit/README.md)、[database/audit/principal](../database/audit/principal) |
| Redis、缓存与租约 | [redis](../redis/README.md)、[cache](../cache/README.md)、[cache/memory](../cache/memory)、[cache/redis](../cache/redis)、[lock/redis](../lock/redis/README.md) |
| 运行支撑 | [concurrency](../concurrency/README.md)、[schedule](../schedule/README.md)、[health](../health/README.md) |
| 身份认证 | [auth/principal](../auth/principal/README.md)、[auth/token](../auth/token/README.md)、[auth/http](../auth/http/README.md) |
| 日志与链路 | [telemetry/redact 字段脱敏与事件快照](../telemetry/redact/README.md)、[telemetry/logger](../telemetry/logger/README.md)、[telemetry/trace](../telemetry/trace/README.md)、[telemetry/otel](../telemetry/otel/README.md) |
| 请求延迟、HTTP 状态计数与操作事件 | [telemetry/metric](../telemetry/metric/README.md)、[telemetry/metric/otel](../telemetry/metric/otel)、[telemetry/metric/redis](../telemetry/metric/redis)、[telemetry/operation](../telemetry/operation/README.md)、[telemetry/operation/http](../telemetry/operation/http) |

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

HTTP 接入以 [endpoint.Group](../http/endpoint/README.md) 为起点。[respond.Messages](../http/respond/README.md) 提供可选的默认消息表。[config.Source.EnvKeys](../config/loader/README.md) 用于检查键集合已知的配置来源。

[request](../http/request/README.md) 按字段格式绑定日期默认值，[tags](../validation/tags/README.md) 在启动时检查声明。路径和查询同时出错时的返回顺序见[报表历史示例](../examples/portal/validation_test.go)。

分页接入从 [pagination.Policy](../pagination/README.md) 和 [Group.Pagination](../http/endpoint/README.md) 开始。生成接口说明时使用 [Declared.Describe](../http/router/README.md) 选择可公开的声明。
