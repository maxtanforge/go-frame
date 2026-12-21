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

| 升级时检查 | 推荐操作 |
|---|---|
| 工具链 | 使用根模块声明的 Go 1.27.5 或更新的兼容补丁。在构建机和运行测试的机器上分别核对 go version |
| 请求 DTO | GET 和 HEAD 的普通字段默认从 query 取值，JSON 标签可提供外部名称。路径与正文同时存在时用 Body。省略和显式 null 分开测试。时间默认值应匹配声明格式，多来源字段问题按路径优先返回 |
| 访问与操作记录 | 访问日志不包含 query 或 body。操作事件的 query、params 和 JSON body 默认关闭。确需采集时为指定接口开启并选择字段 |
| 分页 | 用 `Policy.Bind` 构造输入，使用已绑定的 `Window()`。前端直接传 0 会被拒绝 |
| 配置 | 清理显式 dotenv 中未声明的键。检查带前导零的标量。精简镜像由应用提供时区数据 |
| Redis | 锁和缓存使用不同且无冒号的命名空间。更名前处理存量租约，避免两个名称同时生效 |
| 下载 | 客户端必须检查读完正文时的错误，已收到 200 仍可能发生中断 |

完整变更见 [更新日志](../CHANGELOG.md)。

新模块可从 [DTO 路由组](../http/endpoint/README.md) 或 [同仓服务](../examples/portal/README.md) 开始。旧路由继续使用显式声明。共用 URL 前缀的独立模块可通过 BuildNamed 区分组标识。由 v0.2.6 升级时，将 `budget.Do(ctx, fn)` 改为 `budget.Execute(ctx, fn)`，这是 v0.2.7 已有的变化。使用自定义请求 ID 生成器的项目应按 [trace](../telemetry/trace/README.md) 的 context 签名更新。业务负责错误码、权限、签名和具体投递流程。

## 交付与验证边界

框架交付按操作 ID 选择的路由描述、[分页策略](../pagination/README.md)、字段策略、文件输出、分类日志轮换、[原生 SQL 日志](../database/sqllog/README.md)、站点分流和可选 CRUD 骨架。[OpenAPI 生成器](../http/openapi/README.md) 可导出显式选中的 DTO 接口。文档发布与权限、前端构建链、外部转换服务与业务数据库并发验证分别由下游接入。

框架交付可导入的 Go 能力包。业务服务负责授权、数据迁移和部署，服务模板演示依赖装配与资源所有权，开启指标后可查看请求延迟和 HTTP 状态分类计数。

独立 SQLite 测试覆盖跨模块事务回滚、并发竞争、请求重放和游标分批读取。根模块测试覆盖能力包和 `examples/`。`templates/service` 是独立模块，按工作区源码验证运行行为，按模板声明的版本检查编译兼容性。真实数据库、Redis、并发竞争和远程标签消费各有独立的验收入口。[验证说明](verification.md)
