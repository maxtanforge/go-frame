# 新增、编辑与日期校验

[NewWriteAPI](api.go) 用同一份规则配置响应和 OpenAPI。创建或重命名时，服务返回 `ErrNameTaken`，客户端收到 HTTP 409 和业务码 40901。[请求测试](api_test.go)逐个接口核对文档，还覆盖缺失字段与未知内部错误。

[示例代码](dto.go)展示如何用同一组可写字段表达新增、编辑、默认值和空值语义。`ReportFields` 只声明字段和标签，`EditReq.Validate` 负责判断是否至少修改一项。需要独立校验的子对象使用具名字段。

[路由组](router.go)通过 `WriteRoutes` 注册新增和编辑，通过 `PeriodRoute` 绑定日期范围。测试直接构造请求，无需数据库。

| 请求 | 预期结果 |
|---|---|
| `POST /reports/v1/create`，正文 `{"name":"A","enabled":false,"priority":"0"}` | 接受显式 false，优先级为 0，格式默认为 csv |
| `POST /reports/v1/create`，正文 `{}` | HTTP 400，提示填写报表名称 |
| `PATCH /reports/v1/42`，正文 `{"note":null}` | 清空备注，其余字段不变 |
| `PATCH /reports/v1/42`，正文 `{}` | HTTP 400，提示至少修改一个字段 |
| `POST /reports/v1/period`，正文 `{"start":"2026-02-29","end":"2026-03-01"}` | HTTP 400，开始日期无效 |

[写入测试](write_test.go)还检查字符串和数字双向转换及 OpenAPI 的 required 列表。[日期测试](validation_test.go)覆盖闰日、默认日期、起止顺序与后台任务共用校验。

[类型枚举测试](enum_test.go)将 `GET /reports/v1/status?status=draft` 解析为状态 0，无法识别的名称或已移除的状态返回 400。查询按文本输入，局部更新使用数字。启用 `IncludeEnums` 后只为数字字段导出 `[0,1]`，查询仍声明为字符串。

在仓库根目录运行 `go test ./examples/http/validation -count=1 -v`，无需启动外部服务。
