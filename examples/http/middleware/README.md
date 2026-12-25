# 中间件顺序与方法作用域

[示例代码](middleware.go)展示如何在路由匹配阶段记录跟踪信息，在创建前检查维护状态。

`UseAt(router.Matched, trace)` 早于普通 `Use(audit)`。`With` 只保护创建方法。测试验证维护期间 GET 仍可用，POST 在解析正文前返回 503。

在仓库根目录运行 `go test ./examples/http/middleware -count=1 -v`，无需启动外部服务。
