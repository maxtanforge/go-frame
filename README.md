# go-frame

go-frame 是 Go 服务基础库。业务通过构造函数装配 HTTP、生命周期、数据库、Redis 和观测能力，并持有自己的业务规则和部署配置。路由使用 chi，日志使用 slog，数据库层支持按需接入 Ent 等 ORM。

最低 Go 版本以 `go.mod` 为准，当前版本为 `v0.3.0`。此处为源码声明。GitHub 可下载版本以实际标签为准，见[版本发布](docs/releases.md)。

## 快速开始

```sh
go run ./examples/basic
curl http://localhost:3000/healthz
curl -H 'Content-Type: application/json' -d '{"name":"Ada"}' http://localhost:3000/greetings
```

未配置 `DATABASE_URL` 或 `REDIS_ADDR` 时也可以运行 basic 示例。启用依赖后，应用会在开始接收请求前检查连接。

## 下一步

- 创建独立服务，用[服务模板](templates/service/README.md)。
- 实现带持久化的业务接口，从[分类 CRUD 的运行步骤](examples/business/RUNNING.md)开始。
- 查组件、架构、开发、验证与发布流程，见[文档导航](docs/README.md)。

## 许可证

[MIT](LICENSE)
