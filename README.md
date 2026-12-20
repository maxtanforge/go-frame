# go-frame

go-frame 是 Go 服务基础库。业务通过构造函数装配 HTTP、生命周期、数据库、Redis 和观测能力，并持有自己的业务规则和部署配置。路由使用 chi，日志使用 slog，数据库层支持按需接入 Ent 等 ORM。

最低 Go 版本以 `go.mod` 为准，当前版本为 `v0.3.0`。此处为源码声明。GitHub 可下载版本以实际标签为准，见[版本发布](docs/releases.md)。

**第一次使用**　运行下面的示例，然后从 [一个 DTO 到一个可访问接口](docs/business-integration.md#第一个接口) 开始。已有服务升级时先读 [迁移清单](docs/README.md#v030-接入)。

## 快速开始

```sh
go run ./examples/basic
curl http://127.0.0.1:3000/healthz
curl -H 'Content-Type: application/json' -d '{"name":"Ada"}' http://127.0.0.1:3000/greetings
```

未配置 `DATABASE_URL` 或 `REDIS_ADDR` 时也可以运行 basic 示例。启用依赖后，应用会在开始接收请求前检查连接。

示例监听本机回环地址。另开终端执行两条 curl 命令。第一条应返回健康状态，第二条的 `data.message` 为 `Hello, Ada`。Windows PowerShell 可使用 `curl.exe`。

## 如何添加接口

1. 在请求 DTO 上用 `router.Meta` 声明方法、路径和操作 ID。在字段上声明来源和校验规则。
2. 用 `endpoint.NewGroup` 组织模块，将中间件函数传给 `Use`，将处理函数交给 `Bind`。
3. 启动时 `Build` 一次。公开服务用 `router.NewDeclared`，需要认证的服务用 `router.NewAuthenticated`。

[完整代码](examples/basic/internal/greeting/http.go) · [路由组与分页](http/endpoint/README.md) · [请求值转换](http/request/README.md) · [生成 OpenAPI](http/openapi/README.md)

## 下一步

- 创建独立服务，用[服务模板](templates/service/README.md)。
- 实现带持久化的业务接口，从[分类 CRUD 的运行步骤](examples/business/RUNNING.md)开始。
- 查组件、架构、开发、验证与发布流程，见[文档导航](docs/README.md)。

## 许可证

[MIT](LICENSE)
