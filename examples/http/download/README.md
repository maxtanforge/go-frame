# 生成 CSV 下载

[示例代码](download.go)展示如何从应用提供的遍历函数逐行写入 CSV 文件。

用 `g.Bind(walk.Export)` 注册方法。生成器响应取消、检查每行写入和最终 Flush 的错误。测试请求 `GET /stock/v1/export`，检查文件名及表头、数据行。

[有上限的导出](bounded.go)在应用里调用 `StockExport(fetch, limit)` 返回 `respond.GeneratedFile`。按唯一 ID 顺序每批最多输出 500 条，使用 `CursorQuery.WalkLimit` 的探测行区分恰好达到上限与确实截断。只有确实截断时才向 CSV 写入提示行。生成器按批 Flush 并检查错误，已发送内容不能回滚。

在仓库根目录运行 `go test ./examples/http/download -count=1 -v`，无需启动外部服务。
