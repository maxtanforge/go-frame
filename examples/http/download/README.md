# 生成 CSV 下载

[示例代码](download.go)展示如何从应用提供的遍历函数逐行写入 CSV 文件。

用 `g.Bind(walk.Export)` 注册方法。生成器响应取消、检查每行写入和最终 Flush 的错误。测试请求 `GET /stock/v1/export`，检查文件名及表头、数据行。

在仓库根目录运行 `go test ./examples/http/download -count=1 -v`，无需启动外部服务。
