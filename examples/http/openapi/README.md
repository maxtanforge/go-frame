# 选择可公开的接口

[示例代码](document.go)展示如何从已编译的接口生成文档并声明下载文件类型。

`StockSpec` 在启动时只选择 `stock.export`，开启严格响应检查。测试与[下载示例](../download/README.md)共用一个真实操作，验证库存 CSV 的媒体类型和内部操作的隔离。文档地址及访问权限由应用决定。

在仓库根目录运行 `go test ./examples/http/openapi -count=1 -v`，无需启动外部服务。
