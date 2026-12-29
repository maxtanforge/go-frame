# 文档导航

**入门**　按 [运行服务](../README.md#快速开始) → [添加接口](business-integration.md#第一个接口) → [创建独立项目](../templates/service/README.md) 阅读。

**进阶**　按需选择 [认证与中间件](../http/router/README.md)、[事务与分页](../examples/database/transactions/README.md)、[静态站点和 API 共用端口](../http/site/README.md) 或 [可观测性](operations.md#配置日志与密钥)。

**查表**　找包名看 [包目录](packages.md)，查行为看 [能力边界](reference.md)，决定代码归属看 [架构分组索引](architecture.md#公共方法放在哪里)。

## 按任务阅读

| 任务 | 从这里开始 |
|---|---|
| 第一次运行服务 | [快速开始](../README.md#快速开始) |
| 新建业务服务 | [生成服务与两种模块](../cmd/frame/README.md) · [独立服务模板](../templates/service/README.md) · [业务装配顺序](business-integration.md) |
| 离线检查接口 | [路由清单、文档导出、差异分类和基线检查](../templates/service/README.md#离线检查接口) |
| 装配业务路由 | [分组权限](business-integration.md#一组接口的权限怎么放) · [同端口分流](business-integration.md#前端和-api-共用端口) · [服务模板接入业务模块](../templates/service/README.md#显式注入业务依赖) |
| 选择模块结构 | [何时使用 Command 和 Query](modeling.md#什么时候需要-command-和-query) · [可运行示例](../examples/README.md) · [使用 AI 开发业务服务](ai-coding.md) |
| 简化业务接口 | [字段校验](business-integration.md#字段校验放在哪里) · [列表与导出](business-integration.md#列表与导出如何共用筛选条件) · [新增与编辑](business-integration.md#新增与编辑) |
| 选择包、查导入名 | [能力目录与导入约定](packages.md) |
| 查公共能力及限制 | [能力与边界](reference.md) |
| 修改框架 | [协作约定](../AGENTS.md) · [设计取舍](design.md) · [架构与公共入口](architecture.md) · [命名规范](naming.md) |
| 本地开发和验收 | [开发与独立消费](development.md) · [验证命令](verification.md) · [实库与部署演练](integration-testing.md) |
| 部署或发版 | [运行约束](operations.md) · [版本发布](releases.md) · [更新日志](../CHANGELOG.md) |

## v0.5.2 升级清单

- [会员目录](../examples/applications/modelreuse/directory.go)演示分页、批量索引、可空筛选和业务错误映射。使用 `endpoint.Page` 或 `PageValues` 前把旧的偏移上限配置到路由组。如果报表和普通接口的偏移限制不同，在 HTTP 绑定时复制并调整 `pagination.Policy`，保留内部查询策略。查询层用同一窗口构造 `NewPage`，结果不符将停止转换。
- [校验规则](../validation/tags/README.md#业务输入规则)新增按存在性校验、两种长度单位、切片唯一性及 `*.规则名` 消息模板。核对省略、null、零值和多字节文本。检查原消息配置是否已占用 `*.` 前缀。
- [Ent 适配](../database/ent/README.md#组合条件与局部更新)由业务显式选择列和更新方法。[导出上限](../pagination/README.md#有上限的批量导出)只限制总行数，仍需业务保证每批权限和稳定排序。
- 现有服务可以直接升级，原有 DTO、Ent Schema、生成命令和手写转换无需改动。标签可下载前使用[本地联调](../templates/service/README.md#本地联调)。
- 先按[模型复用与转换](modeling.md#模型复用与转换)检查重复结构。完全相同的字段可组合，布局一致且含义相同的输入可用 Go 原生转换。
- 选用 [convert](../convert/README.md) 时逐项核对目标的公开范围、别名和引用字段。在装配时用 `Prepare` 预检，分别测试列表、详情的真实 JSON 和失败分支。PATCH、权限、脱敏及类型变化继续显式处理。

## v0.5.1 升级清单

- [Ent 生成器](../cmd/frame/README.md#从-ent-生成模块)沿用既有读写清单。首次拆分字段时在新目录预览，逐项核对查询列、请求标签、VO、筛选权限和生成的服务接口。已有业务模块不会自动更新。事务内用 `store.BindTx` 借用客户端。
- [报价预览](../examples/http/openapi/quote.go)展示金额输入、定点输出、响应枚举与多条 400 文案。自定义编码类型只在明确声明后参与标量建模。新增的 `openapi.Options` 字段要求按位置构造选项的调用方改用字段名。保持 `IncludeEnums` 和响应类型清单与实际公开范围一致。
- 用 [严格模式](../http/openapi/README.md#响应标量与枚举)检查嵌套字段，比较升级前后的响应示例和文档。纯空数据端点可只返回 error，默认继续输出 200 和 data 为 null 的信封。显式 204 的端点保持无响应体。
- [错误映射](../http/httperror/README.md)沿用原有唯一业务码时继续用 `NewMapper`。旧协议要求 code 等于 HTTP 状态时按需使用 `NewStatusMapper`。

## v0.5.0 升级清单

从 v0.4.0 升级时，可以先保留现有 DTO、路由和仓储。标签发布前按[本地联调](../templates/service/README.md#本地联调)验证。发布后按[固定版本安装](../README.md#在已有-go-模块中使用)操作，检查 `go list -m` 输出中没有本地替换路径。从更早版本升级时，继续核对下方对应版本的行为变化。

| 业务场景 | 可选改动 | 回归重点 |
|---|---|---|
| 查询与分页 | [`MapValues` 和 `MapSliceValues`](../pagination/README.md#转换记录)直接接收单值 VO 构造函数。转换可能失败时保留 `Map` 和 `MapSlice`。 | 核对空记录返回 `[]`、分页总数和下一页标记。 |
| 状态筛选 | 用[类型枚举](../validation/tags/README.md#类型枚举)共用候选值。旧客户端传名称时，按字段选择[文本解析](../http/request/README.md#类型化文本输入)。 | 分别验证数字、文本、空串和非法值。`IncludeEnums` 控制候选值公开范围。 |
| 新增和编辑 | [局部更新示例](business-integration.md#新增与编辑)区分新增默认值与编辑缺省。`ValuePtr()` 可传给 Ent 的 `SetNillableXxx`。 | 仅修改备注时保留原状态。分别覆盖显式零值、清空和字段缺失。 |
| 新建模块 | [`--patch`](../cmd/frame/README.md#局部更新)生成局部更新入口。[`--ent`](../cmd/frame/README.md#从-ent-生成模块)按读、写、清空白名单生成仓储。 | 核对资源授权、事务和公开字段。启用[软删除](../database/ent/README.md#软删除)前检查迁移、唯一约束和已有 Hook。 |
| 对外接口 | 用 [`openapi.Compare`](../http/openapi/README.md#对比公开契约) 或[模板命令](../templates/service/README.md#接口变化分类)比较升级前后的导出结果。 | 两次导出使用相同的操作清单和选项。单独回归未导出的下载、上传和自定义业务校验。 |

升级依赖不会改写已有工程的源码。需要 `api openapi diff` 时，同步模板的命令解析和文档生成逻辑，或在自己的检查工具中调用 `openapi.Compare`。

## v0.4.0 升级清单

在业务模块执行 `go get github.com/maxtanforge/go-frame@v0.4.0`、`go mod tidy` 和 `go test ./...`。使用 `go list -m github.com/maxtanforge/go-frame` 确认解析到目标版本。从 v0.3.2 升级时，按下表核对行为变化。更早版本还需阅读[旧版迁移检查](#旧版迁移检查)。

### 先核对已有行为

| 范围 | 需要检查的行为 |
|---|---|
| [Redis 连接](../redis/README.md) | 启用时使用 `host:port` 或 `[IPv6]:port`。移除空格、凭据和路径，端口使用 1–65535 的无符号十进制数字。直接调用 Open 时库号与配置预检同限，最大为 2147483647。 |
| [资源生命周期](../app/resource/README.md) | 检查启动时的取消和超时处理。已打开的资源仍进入清理，未开始的探活和后续 Hook 会跳过。运行期 Probe 只在本次检查仍有效时报告成功。 |
| [热更新](../config/reload/README.md)与[事务](../database/README.md) | 在提交前检查截止时间，即使取消信号尚未送达也会停止。更新被拒时保留旧版本，事务未确认提交时不返回结果。不要因提交报错自动重放写操作。 |
| [HTTP 契约](../http/openapi/README.md) | 自定义校验失败由绑定层处理，不再调用路由的业务错误映射器。复核带默认值的字段分别在缺失、显式 null、`null=omit` 下的行为。用带字段名的 `openapi.Options{Title: "报表", Version: "1", OperationIDs: ids}` 初始化选项，避免新增字段影响按位置赋值的代码。 |
| [请求绑定](../http/binding/README.md)与[文件下载](../http/respond/README.md) | 核对 `optional.Field[T]` 的声明位置、严格解码的首条错误及 OpenAPI 必填和长度约束。回归文件下载的 HEAD、204 和超时响应。 |

### 按需接入

- [报表写入](../examples/http/validation/api.go)在启动时构造 `httperror.NewMapper`。把 `MapError` 接入路由错误策略，在 OpenAPI 中仅为选中的操作声明 `BusinessErrors`。已有自定义错误策略可继续使用。
- 自行实现 [`openapi.Catalog`](../http/openapi/README.md) 时，检查 `Describe` 的返回顺序，并保证每个选中 ID 在 `Policies` 中唯一，且两处的方法和路径一致。直接使用框架路由器的调用方无须调整。
- [依赖观测](../examples/infrastructure/observability/README.md)用 `Adapter.NewDependency` 固定操作名。传入 MeterProvider 后，`Run` 按操作和结果记录耗时直方图，单位为秒。原有 `TraceDependency` 仍只记录跨度。
- [工程生成](../cmd/frame/README.md)支持预览。新模板启用 SQL 时会在配置检查阶段拒绝尚未接入的驱动。轻量模块保留 `model.Entity`，含业务规则的模块使用 `domain.Entity`。已有工程升级库依赖不会改写业务源码，也不会自动添加[离线检查命令](../templates/service/README.md#离线检查接口)。迁移命令时一起核对路由编译入口和公开操作白名单。

## v0.3.2 示例路径

[示例导航](../examples/README.md)按入门、完整应用、HTTP、数据库和基础设施组织。从 `v0.3.1` 或更早的源码迁移时，请按下表更新示例目录。切换源码版本时请同步调整本地启动配置和脚本路径。

| 原目录 | 当前目录 |
|---|---|
| `examples/business`、`examples/portal` | `examples/applications/api`、`examples/applications/portal` |
| `examples/authenticated`、`examples/protocols` | `examples/http/authentication`、`examples/http/protocols`，上传独立在 `examples/http/upload` |
| `examples/contracts` | [路由组](../examples/http/routing/README.md)与[中间件](../examples/http/middleware/README.md)使用正式 API |
| `examples/ent`、`examples/records`、`examples/transactions` | `examples/database/ent`、`examples/database/sql`、`examples/database/transactions` |
| `examples/configured`、`examples/observability`、`examples/background`、`examples/toolkit` | `examples/infrastructure/` 下的 `configuration`、`observability`、`background`、`toolkit` |

## 旧版迁移检查

从 v0.3.1 或更早版本升级时，还需核对下表。从 v0.2.x 升级请先阅读[迁移说明](#v030-接入)。

| 检查项 | 升级后需要验证的行为 |
|---|---|
| [多传字段](../http/request/README.md#多传字段) | 查询、JSON 和表单文本默认忽略未声明字段。需要拒绝时使用 `g.RejectUnknown()` 或单接口的 `g.With().RejectUnknown()`。 |
| [自定义校验](../validation/tags/README.md) | 共享字段用匿名嵌入。带校验方法的子对象和 `optional.Field[T]` 使用具名字段。检查原有路由注册及 PATCH 的缺失、null 与零值场景。 |
| [组级配置](../http/endpoint/README.md) | 局部 `Binding` 继承未指定的配置，`WithInput(nil)` 清除输入选择函数，空消息 map 清除继承的消息。 |
| [探针和访问日志](operations.md#生命周期与健康检查) | 内置探针成功时默认静默，失败和指标保留。若告警依赖成功日志，开启 `LogHealth` 并检查显式过滤与采样设置。 |
| [分页消息](../pagination/README.md#自定义绑定错误) | 路由绑定按字段报告 `min`、`max`、`offset`。检查依赖首条消息或规则码的客户端。独立调用 `Policy.Bind` 仍返回 `ErrInvalid`。 |
| [请求与校验](business-integration.md#新增与编辑) | 分别测试缺失、空串、null、零值、日期与数组元素。表单字段名和值必须是有效 UTF-8。 |
| [方法绑定](../http/endpoint/README.md) | `With` 派生的单方法配置只能使用一次。需要绑定多个方法时，在普通路由组调用 `BindMethods`。 |
| [OpenAPI](../http/openapi/README.md) | 重新生成文档并比较必填字段、数组和文件模型。启用 `StrictResponses` 后，在启动测试中检查自定义编码器与响应类型。 |

按需接入[多段上传](../http/endpoint/README.md#文件上传)和[生成式下载](../http/respond/README.md#直接生成下载内容)。使用 Ent 时，可参考[提交后刷新](../examples/database/transactions/README.md#ent-事务提交与刷新)示例，用独立连接检查事务可见性。

## v0.3.0 接入

从 v0.2.7 升级时，先核对下表中的行为变化。已有路由可以保留显式声明。新模块参考 [DTO 路由组](../http/endpoint/README.md) 和 [portal](../examples/applications/portal/README.md)，多个模块共享 URL 前缀时用 `BuildNamed` 区分。

| 检查项 | 升级动作 | 验证重点 |
|---|---|---|
| 工具链 | 开发机和构建机都执行 `go version`，使用 Go 1.27.5 或更高兼容版本 | 显式使用的 `go.work` 满足各模块版本要求。精简镜像提供命名时区数据 |
| [请求 DTO](../http/request/README.md) | 查询、JSON 和表单文本默认忽略多余字段。路径和正文共存时使用 `Body` | 验证单接口严格模式保留组级配置，覆盖嵌套字段缺失、显式 null、切片元素错误路径和日期默认值 |
| [分页](../pagination/README.md) | 手工输入用 `Policy.Bind`，嵌入 `pagination.Input` 后使用 `Window()` | 分别测试省略、显式传 0 和超过最大页大小 |
| [配置](../config/loader/README.md) | 清理显式 dotenv 中未声明的键，检查 YAML 数字原文 | 验证前导零和部署时使用的真实环境名 |
| [Redis](../lock/redis/README.md) | 为锁、缓存分配不同且无冒号的命名空间 | 切换前处理存量租约，避免新旧锁名同时生效 |
| [日志](../telemetry/logger/README.md) | 仅输出到 stdout 时移除文件轮转和分流配置 | 验证启动配置。启用文件分流时检查访问与操作日志去向 |
| [操作事件](../telemetry/operation/README.md) | 按接口显式开启需要的 query、路径参数或 JSON 正文，设置字段白名单 | 检查默认不采集、敏感字段遮盖和修改事件后的重新脱敏 |
| [上传与下载](../http/binding/README.md) | 暂存回调使用 `binding.StagedFile`，下载处理函数返回 [`respond.File`](../http/respond/README.md) 值 | 暂存路径仅在回调内使用。HEAD 校验元数据后关闭文件流，不读取正文。GET 收到 200 后仍须检查读完正文时的错误 |

升级后在业务模块内运行 `go test ./...`。完整变更见[更新日志](../CHANGELOG.md)。从 v0.2.6 跨版本升级还需把 `budget.Do(ctx, fn)` 改为 `budget.Execute(ctx, fn)`，并按 [trace](../telemetry/trace/README.md) 检查自定义请求 ID 生成器的 context 签名。

## 交付与验证边界

[会员目录](../examples/applications/modelreuse/README.md)在仓库内和独立消费模块中验证输入复用与输出字段隔离，[Ent 示例](../examples/database/ent/README.md)验证商品响应契约。`convert` 只负责结构体赋值，数据可见范围和业务规则由调用方验证。

业务适配验证覆盖声明式分页、校验文案、分组顺序和错误公开范围。[CSV 示例](../examples/http/download/bounded.go)用受控数据源验证上限探测和读取失败，实际导出吞吐、快照一致性、授权和文件存储需在服务环境验证。

框架提供可导入的 Go 包、独立服务模板、CRUD 骨架与示例。独立 SQLite 验证会在临时工程生成 Ent 客户端和模块，实际执行创建与更新字段隔离、带筛选的投影分页、列表与详情分离、软删除、物理清理和跨仓储事务回滚。它只覆盖测试模型与 SQLite。[OpenAPI 生成器](../http/openapi/README.md) 仅导出显式选择的 DTO 接口，可在启动时严格检查响应并生成文档处理器。[报表写入示例](../examples/http/validation/api.go)展示响应与文档如何共享业务错误码，文档不会自动枚举或注册业务错误。用 [portal](../examples/applications/portal/README.md) 验证新增与编辑共用字段、默认参数与类型转换、身份补全及鉴权文档。成功访问日志可[按路由模板过滤和采样](../http/middleware/README.md#成功请求的访问日志策略)，指标与操作审计独立验证。业务服务负责权限、文档发布、数据迁移、前端构建和部署。

| 想确认什么 | 验收入口 |
|---|---|
| 能力包和示例是否通过测试 | [根模块验证](verification.md) |
| 跨模块事务回滚、并发竞争和重放 | [独立 SQLite 测试](../examples/database/transactions/README.md#跨模块共享事务) |
| 业务工程能否编译和运行 | [模板验证](verification.md#独立服务模板) · [独立消费验收](verification.md#独立消费工程验收) |
| 依赖调用追踪与耗时 | [Redis 与 SQL 模拟驱动、HTTP 回环验证](../examples/infrastructure/observability/README.md) |
| 真实依赖与断连恢复 | [实库测试](integration-testing.md#真实依赖) |
| 指定版本是否已发布且能下载 | [发布后验收](releases.md#发布后验收) |

[日期校验](../http/endpoint/README.md#日期和时间范围) 覆盖必填、格式和起止顺序。[上传限制](../http/request/FORM.md#单个上传字段) 只检查客户端声明的媒体类型，业务负责验证实际内容。枚举公开范围和编辑可写字段由业务选择。
