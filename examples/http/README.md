# HTTP 专项示例

按问题选择一个目录。各示例使用测试请求或注入的业务函数，可以在根目录执行 `go test ./examples/http/... -count=1`。

| 入口 | 重点 |
|---|---|
| [Meta 路由与分页](routing/README.md) | 在路径中校验账户编号，在查询参数中读取分页窗口和排序。 |
| [中间件顺序与方法作用域](middleware/README.md) | 在路由匹配阶段记录跟踪信息，在创建前检查维护状态。 |
| [新增、编辑与日期校验](validation/README.md) | 用同一组可写字段表达新增、编辑、默认值和空值语义。 |
| [暂存上传](upload/README.md) | 为不同文件字段设置数量、大小和类型限制。 |
| [生成 CSV 下载](download/README.md) | 从应用提供的遍历函数逐行写入 CSV 文件。 |
| [选择可公开的接口](openapi/README.md) | 从已编译的接口生成文档并声明下载文件类型。 |
| [认证](authentication/README.md) | 验证凭据、装配路由权限与身份 |
| [表单、XML 与拦截器](protocols/README.md) | 表单绑定、原文验签、协议响应和只读策略 |

需要可访问的页面和接口时，运行 [portal](../applications/portal/README.md)。完整的认证、审计和事务接线见[分类 API](../applications/api/README.md)。
