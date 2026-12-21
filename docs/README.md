# 文档导航

**入门**　按 [运行服务](../README.md#快速开始) → [添加接口](business-integration.md#第一个接口) → [创建独立项目](../templates/service/README.md) 阅读。

**进阶**　按需选择 [认证与中间件](../http/router/README.md)、[事务与分页](../examples/transactions/README.md)、[静态站点和 API 共用端口](../http/site/README.md) 或 [可观测性](operations.md#配置日志与密钥)。

**查表**　找包名看 [包目录](packages.md)，查行为看 [能力边界](reference.md)，决定代码归属看 [架构分组索引](architecture.md#公共方法放在哪里)。

## 按任务阅读

| 任务 | 从这里开始 |
|---|---|
| 第一次运行服务 | [快速开始](../README.md#快速开始) |
| 新建业务服务 | [独立服务模板](../templates/service/README.md) · [业务装配顺序](business-integration.md) |
| 实现业务功能 | [建模与分层](modeling.md) · [可运行示例](../examples/README.md) · [使用 AI 开发业务服务](ai-coding.md) |
| 选择包、查导入名 | [能力目录与导入约定](packages.md) |
| 查公共能力及限制 | [能力与边界](reference.md) |
| 修改框架 | [协作约定](../AGENTS.md) · [设计取舍](design.md) · [架构与公共入口](architecture.md) · [命名规范](naming.md) |
| 本地开发和验收 | [开发与独立消费](development.md) · [验证命令](verification.md) · [实库与部署演练](integration-testing.md) |
| 部署或发版 | [运行约束](operations.md) · [版本发布](releases.md) · [更新日志](../CHANGELOG.md) |

## v0.3.0 接入

从 v0.2.7 升级时，先核对下表中的行为变化。已有路由可以保留显式声明。新模块参考 [DTO 路由组](../http/endpoint/README.md) 和 [portal](../examples/portal/README.md)，多个模块共享 URL 前缀时用 `BuildNamed` 区分。

| 检查项 | 升级动作 | 验证重点 |
|---|---|---|
| 工具链 | 开发机和构建机都执行 `go version`，使用 Go 1.27.5 或更高兼容版本 | 显式使用的 `go.work` 满足各模块版本要求。精简镜像提供命名时区数据 |
| [请求 DTO](../http/request/README.md) | GET、HEAD 普通字段默认从 query 读取，可用 JSON 标签命名。路径和正文共存时使用 `Body` | 分别测试缺失、显式 null、非法输入和日期默认值。多来源可合并问题先报告路径字段 |
| [分页](../pagination/README.md) | 手工输入用 `Policy.Bind`，嵌入 `pagination.Input` 后使用 `Window()` | 分别测试省略、显式传 0 和超过最大页大小 |
| [配置](../config/loader/README.md) | 清理显式 dotenv 中未声明的键，检查 YAML 数字原文 | 验证前导零和部署时使用的真实环境名 |
| [Redis](../lock/redis/README.md) | 为锁、缓存分配不同且无冒号的命名空间 | 切换前处理存量租约，避免新旧锁名同时生效 |
| [日志](../telemetry/logger/README.md) | 仅输出到 stdout 时移除文件轮转和分流配置 | 验证启动配置。启用文件分流时检查访问与操作日志去向 |
| [操作事件](../telemetry/operation/README.md) | 按接口显式开启需要的 query、路径参数或 JSON 正文，设置字段白名单 | 检查默认不采集、敏感字段遮盖和修改事件后的重新脱敏 |
| [上传与下载](../http/binding/README.md) | 暂存回调使用 `binding.StagedFile`，下载处理函数返回 [`respond.File`](../http/respond/README.md) 值 | 暂存路径仅在回调内使用。客户端收到 200 后仍须检查读完正文时的错误 |

升级后在业务模块内运行 `go test ./...`。完整变更见[更新日志](../CHANGELOG.md)。从 v0.2.6 跨版本升级还需把 `budget.Do(ctx, fn)` 改为 `budget.Execute(ctx, fn)`，并按 [trace](../telemetry/trace/README.md) 检查自定义请求 ID 生成器的 context 签名。

## 交付与验证边界

框架提供可导入的 Go 包、独立服务模板、CRUD 骨架与示例。[OpenAPI 生成器](../http/openapi/README.md) 仅导出显式选择的 DTO 接口。业务服务负责权限、文档发布、数据迁移、前端构建和部署。

| 想确认什么 | 验收入口 |
|---|---|
| 能力包和示例是否通过测试 | [根模块验证](verification.md) |
| 跨模块事务回滚、并发竞争和重放 | [独立 SQLite 测试](../examples/transactions/README.md#跨模块共享事务) |
| 业务工程能否编译和运行 | [模板验证](verification.md#独立服务模板) · [独立消费验收](verification.md#独立消费工程验收) |
| 真实依赖与断连恢复 | [实库测试](integration-testing.md#真实依赖) |
| 指定版本是否已发布且能下载 | [发布后验收](releases.md#发布后验收) |
