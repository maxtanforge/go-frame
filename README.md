# go-frame

go-frame 是 Go 服务基础库。业务通过构造函数装配 HTTP、生命周期、数据库、Redis 和观测能力，并持有自己的业务规则和部署配置。路由使用 chi，日志使用 slog，数据库层支持按需接入 Ent 等 ORM。

最低 Go 版本为 [1.27.5](go.mod)，当前版本为 `v0.5.0`。源码版本见 [VERSION](VERSION)，可下载的版本见 [GitHub Releases](https://github.com/maxtanforge/go-frame/releases)。

| 你的目标 | 入口 |
|---|---|
| 先跑一个 HTTP 服务 | [快速开始](#快速开始) · [阅读第一个接口](docs/business-integration.md#第一个接口) |
| 从零创建业务工程 | [独立服务模板](templates/service/README.md) |
| 给现有服务增加能力 | [按职责选包](docs/packages.md) · [查看 API 边界](docs/reference.md) |
| 升级已有项目 | [v0.5.0 升级清单](docs/README.md#v050-升级清单) · [从 v0.2.x 升级](docs/README.md#v030-接入) · [完整更新日志](CHANGELOG.md) |

v0.5.0 支持[类型枚举与文本输入](docs/README.md#v050-升级清单)、[Ent 模块生成](cmd/frame/README.md#从-ent-生成模块)、[软删除与投影分页](database/ent/README.md)和[接口差异分类](http/openapi/README.md#对比公开契约)。同一版本新增[局部更新脚手架](cmd/frame/README.md#局部更新)、[输入字段转指针](optional/README.md)和[分页记录转换](pagination/README.md#转换记录)。已有工程可继续使用[生成服务和业务模块](cmd/frame/README.md)、[离线检查接口](templates/service/README.md#离线检查接口)、[复用业务错误映射](http/httperror/README.md)和[记录依赖耗时](telemetry/otel/README.md)。

## 快速开始

在框架仓库根目录启动示例。默认监听 `127.0.0.1:3000`。未设置 `DATABASE_URL` 和 `REDIS_ADDR` 时，无需启动数据库或 Redis。

```sh
go run ./examples/basic
```

另开终端，先检查健康状态，再提交一个名字。

```sh
curl http://127.0.0.1:3000/healthz
curl -H 'Content-Type: application/json' -d '{"name":"Ada"}' http://127.0.0.1:3000/greetings
```

PowerShell 可直接读取响应字段。

```powershell
(Invoke-RestMethod http://127.0.0.1:3000/healthz).data.status
(Invoke-RestMethod http://127.0.0.1:3000/greetings -Method Post -ContentType 'application/json' -Body '{"name":"Ada"}').data.message
```

预期分别得到 `ok` 和 `Hello, Ada`。示例用 `WithoutVersion()` 保留 `/greetings`，新路由组默认带 `/v1`。在启动终端按 Ctrl+C 停止服务。

## 在已有 Go 模块中使用

在业务模块内导入所需的能力包，例如 `github.com/maxtanforge/go-frame/pagination`。确认目标标签可用后，固定版本并运行项目测试。

```sh
go get github.com/maxtanforge/go-frame@v0.5.0
go mod tidy
go test ./...
```

## 如何添加接口

1. 在请求 DTO 上用 `router.Meta` 声明方法、路径和操作 ID。在字段上声明来源和校验规则。
2. 用 `endpoint.NewGroup` 组织模块，将中间件函数传给 `Use`，用 `Bind` 绑定一个方法或控制器，用 `BindMethods` 显式列出多个方法。
3. 启动时 `Build` 一次。公开服务用 `router.NewDeclared`，需要认证的服务用 `router.NewAuthenticated`。

[完整代码](examples/basic/internal/greeting/http.go) · [路由组与分页](http/endpoint/README.md) · [请求值转换](http/request/README.md) · [生成 OpenAPI](http/openapi/README.md)

## 下一步

[按任务查找示例](examples/README.md) · [HTTP 专项示例](examples/http/README.md) · [新增、编辑和日期校验](examples/http/validation/README.md)

- 在同一端口提供 API、页面和 OpenAPI 文档，参考 [portal](examples/applications/portal/README.md)。
- 实现带持久化的业务接口，从[分类 CRUD 的运行步骤](examples/applications/api/RUNNING.md)开始。
- 查组件、架构、开发、验证与发布流程，见[文档导航](docs/README.md)。

## 许可证

[MIT](LICENSE)
