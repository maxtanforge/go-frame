# Meta 路由与分页

[示例代码](http.go)展示如何在路径中校验账户编号，在查询参数中读取分页窗口和排序。

`Routes` 只注册选定的操作，交给 `router.NewAuthenticated` 绑定身份。测试对比已有显式路由的分页结果与错误处理，并验证大整数 ID 保持精度。

在仓库根目录运行 `go test ./examples/http/routing -count=1 -v`，无需启动外部服务。
