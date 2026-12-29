# 示例导航

在仓库根目录执行下列命令。第一次运行建议先看 basic，再挑一个应用跟读。新建工程时使用[独立服务模板](../templates/service/README.md)，只复制需要的功能。

| 想完成的任务 | 阅读入口 | 验证命令 |
|---|---|---|
| 预览服务脚手架 | [生成服务与模块](../cmd/frame/README.md) | `go run ./cmd/frame new --dry-run --module example.org/shop shop` |
| 离线检查服务路由 | [服务诊断](../templates/service/README.md#离线检查接口) | `go -C templates/service run ./cmd/api routes check`，先按模板说明执行 `go mod tidy` 或配置工作区 |
| 跑通第一个请求 | [basic](basic/README.md) | `go run ./examples/basic` |
| 复用 DTO、转换公开字段、隔离详情信息 | [会员目录](applications/modelreuse/README.md) | `go test ./examples/applications/modelreuse` |
| 分页、按团队分组与业务错误 | [会员目录接口](applications/modelreuse/directory.go) · [有上限的 CSV 导出](http/download/README.md) | `go test ./examples/applications/modelreuse ./examples/http/download` |
| 实现带权限和事务的 CRUD | [分类 API](applications/api/README.md) | `go test ./examples/applications/api/...` |
| 同一端口提供前端、API 和文档 | [portal](applications/portal/README.md) | `go run ./examples/applications/portal` |
| 实现具体 HTTP 能力 | [HTTP 专项示例](http/README.md) | `go test ./examples/http/...` |
| 选择数据访问方式 | [SQL](database/sql/README.md) · [Ent](database/ent/README.md) · [事务与重放](database/transactions/README.md) | `go test ./examples/database/...` |
| 装配运行环境 | [配置](infrastructure/configuration/README.md) · [观测](infrastructure/observability/README.md) · [后台任务](infrastructure/background/README.md) · [工具组合](infrastructure/toolkit/README.md) | `go test ./examples/infrastructure/...` |

## 如何读一个功能

从[请求 DTO](applications/api/internal/category/model/dto.go)看路径、方法和输入规则，再看[路由组](applications/api/internal/category/router.go)如何选择处理方法。沿着 [Handler](applications/api/internal/category/handler.go) 进入[业务用例](applications/api/internal/category/domain/service.go)，最后对照[输出 VO](applications/api/internal/category/model/vo.go)确认允许公开的字段。

[业务建模](../docs/modeling.md)说明何时需要独立的 domain 和 store。还可以参考[嵌套更新与授权](applications/api/internal/profile/README.md)和[接收与重放](applications/api/internal/devicesync/README.md)，这两个专项示例没有挂载到分类服务。

## 验证边界

`go test ./examples/... -count=1` 编译和测试根模块中的示例。应用启动所需的数据库和凭据见各自说明。另行运行以下检查。

- 独立 SQLite 模块执行 `go -C examples/database/transactions/sqlitetest test ./... -count=1`。
- 模板和生成模块执行 `./scripts/verify-service.ps1` 或 `sh scripts/verify-service.sh`。
- 外部数据库、Redis 和故障恢复见[实库验收](../docs/integration-testing.md)。
