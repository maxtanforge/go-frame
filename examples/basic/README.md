# 启动第一个服务

从仓库根目录运行 `go run ./examples/basic`。不设置 `DATABASE_URL` 和 `REDIS_ADDR` 时无需外部存储。默认监听 `127.0.0.1:3000`。

```sh
curl http://127.0.0.1:3000/healthz
curl -H 'Content-Type: application/json' -d '{"name":"Ada"}' http://127.0.0.1:3000/greetings
```

检查 `data.status` 为 `ok`、`data.message` 为 `Hello, Ada`。在服务终端按 Ctrl+C 退出。PowerShell 命令见[快速开始](../../README.md#快速开始)。

先看[请求声明与注册](internal/greeting/http.go)，再看[问候逻辑](internal/greeting/service.go)和[启动装配](main.go)。这个最小功能把 DTO 与处理函数放在同一文件。添加多个资源时参考[分类 API](../applications/api/README.md)。运行 `go test ./examples/basic/...` 验证。
