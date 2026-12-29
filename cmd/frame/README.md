# 框架开发命令

在框架仓库根目录使用 Go 1.27.5 或兼容版本执行。下列命令把新工程放在仓库同级目录，已有目录不会被覆盖。

```sh
go run ./cmd/frame version
go run ./cmd/frame new --dir .. --module example.org/shop --dry-run shop
go run ./cmd/frame new --dir .. --module example.org/shop shop
go run ./cmd/frame module --dir ../shop --style simple orders
go run ./cmd/frame module --dir ../shop --style domain customers
```

模板依赖的标签可下载后，在框架根目录检查新工程。若使用未发布的源码，先按[本地联调](../../templates/service/README.md#本地联调)在新工程设置替换，再回到框架根目录执行。

```sh
go -C ../shop mod tidy
go run ./cmd/frame check --dir ../shop
```

`frame new` 从当前目录下的 `templates/service` 按清单读取源码、示例配置和文档。独立运行二进制时用 `--template` 指向可信模板目录。可在服务名后传 `--module`。省略时使用服务目录名。配置和默认服务名使用目录名，框架仓库内的文档链接固定到模板声明的版本。目标父目录必须存在。模板自带框架版本，新建命令不联网，执行 `go mod tidy` 时才解析依赖。

`frame new` 和 `frame module` 都可以加 `--dry-run`，只列出相对路径。写入使用独占创建，失败时按相反顺序清理此次创建的条目。`frame check` 在指定工程依次运行 `go test -count=1 ./...` 和 `go vet ./...`，沿用当前 Go 工作区和环境配置，只对你信任的项目执行。`frame version` 显示二进制的模块版本及 Go 版本，本地构建可能显示 `(devel)`。

## 业务模块

两种风格都生成需要认证的新增、详情、编辑、删除和列表接口，以及路由测试。按[业务输入的复杂度](../../docs/modeling.md#什么时候需要-command-和-query)选择。

- 普通 CRUD 使用默认的 `simple`。生成的 `service.go` 声明接口，写入传名称或 ID，列表传 `pagination.Window`。业务实现接口并选择存储方式。
- 需要独立业务规则和仓储接口时选 `--style domain`。默认 PUT 模块在领域服务内部构造 `WriteCommand`。需要表达局部更新时选 `--patch`，由请求模型区分创建和修改命令。两者的列表都直接接收窗口。

生成器只在已有 Go 工程的 `internal/<模块名>` 里创建代码。模块名以小写字母开头，最长 48 个小写字母或数字。Go 对 `vendor` 子包有特殊的导入规则，服务模块路径和业务模块名都不能包含名为 `vendor` 的完整路径段。预览和写入执行相同的检查，`vendors` 等名称可正常使用。

业务方实现存储和授权，按[服务模板](../../templates/service/README.md)显式注入 Service、调用 Register，再将构建的组交给 `router.NewAuthenticated`。生成器不修改业务入口、数据库或 go.mod。

### 局部更新

需要创建默认值、状态枚举和可清空字段时，在框架仓库执行以下命令。先生成服务，再选择尚不存在的模块名。

```sh
go run ./cmd/frame module --dir ../shop --style domain --patch --dry-run products
go run ./cmd/frame module --dir ../shop --style domain --patch products
go -C ../shop test ./internal/products/...
```

`--patch` 仅与 `--style domain` 配合。生成的五个认证接口中，编辑改用 `PATCH /{id}` 和 `products.patch`，成功返回 204。未选 `--patch` 和 `--ent` 时生成 PUT。生成代码使用 go-frame v0.5.0 新增的字段与分页方法，标签可用前请按[工作区方式](../../templates/service/README.md)联调。

| 输入 | 创建 | 局部更新 |
|---|---|---|
| `name` | 必填，去除首尾空白 | 可以省略，提供时不能是空白或 null |
| `status` | 缺失时启用，1 启用、2 停用 | 省略保持原值，拒绝 null 和未知状态 |
| `note` | 创建命令不接收备注 | 省略保留，空串写入空串，null 清空 |

`model` 将已绑定的请求转换成 `CreateCommand` 或 `PatchCommand`。`domain` 校验命令并在仓储回调中应用修改。空编辑请求被拒绝。详情和列表复用 `model.NewDetailVO`。生成的 `patch_test.go` 用内存替身验证认证路由、实际写入和 OpenAPI 枚举。

业务实现 `domain.Repository` 并通过 `domain.New` 构造服务。认证只验证请求身份，资源授权由业务落实。更新时在同一事务内锁定当前记录、检查权限、运行回调并保存，发生错误或取消时回滚。参考[分类仓储](../../examples/applications/api/internal/category/store/store.go)。普通 `--patch` 模板只定义存储接口。已有 Ent 客户端时可选下节的仓储生成，路由仍需手动装配。

## 从 Ent 生成模块

已在业务工程的 `internal/ent` 生成客户端时，可以从框架仓库运行以下预览。去掉 `--dry-run` 后创建新模块。首次使用前核对本地工作区或依赖版本。

```sh
go run ./cmd/frame module --dir ../shop --style domain --ent Product --read Name,Status,Active,Note --write Name,Status,Active,Note --clear Note --enum 'Status=0|1' --soft-delete --dry-run products
```

`--ent` 选用 PATCH，读取当前客户端的实体与创建、更新方法声明。工具不执行业务 Schema。`--read` 和 `--write` 分别列出允许公开和写入的 Go 字段名，可按操作覆盖。每个读写操作都要有非空的字段来源。主键固定输出为字符串 `id`。无论 Ent 的主键 JSON 名称是什么，`--read` 和 `--write` 都拒绝显式列出 Go 字段 `ID`。预览和正式生成采用相同检查。新增数据库列不会自动对外公开。

| 参数 | 约束 |
|---|---|
| `--ent` | 使用默认 Ent 文件布局、string/int/int64 主键和显式 JSON 标签。非主键字段沿用 JSON 名称。基础字段支持字符串、布尔、整数、浮点数及其单层指针。时间、自定义金额、关联和特殊编码需业务编写映射 |
| `--read`、`--list`、`--detail` | `--read` 给出列表与详情的默认字段。单独的列表或详情清单完全替换对应默认值。两份清单都单独指定时省略 `--read`。不同清单会生成独立的 domain.ListItem、model.ListVO 和查询投影 |
| `--filter` | 仅从列表已公开字段生成可选的等值筛选，字段之间取交集。参数名沿用 JSON 字段名，保留 current 和 size 给分页。指针保留 0、false，枚举沿用输入校验。生成的 List 接口在窗口前增加 domain.Filter。未选择时保持原签名 |
| `--write`、`--create`、`--update` | `--write` 给出创建与更新的默认字段。分别指定 `--create` 和 `--update` 时省略 `--write`。创建字段需有 Set，更新字段需有 SetNillable。非指针字段默认创建必传，指针字段创建可省略。检查业务默认值、未选必填列和字段校验 |
| `--clear` | 仅允许支持 Clear 的更新指针字段，PATCH 的 null 表示清空。创建不接受 null |
| `--enum` | 如 `'Status=0|1,Level=1|2'`，针对已选中的非指针有符号整数生成命名类型、合法值和校验。只读状态也可声明枚举和筛选，无需加入写入清单。名称显示由 VO 补充 |
| `--soft-delete` | 需使用 [SoftDeleteMixin](../../database/ent/README.md#软删除) 和 Ent intercept 特性。`store.New` 在根客户端显式注册一次过滤器和删除 Hook。已经安装同类 Hook 的项目不要重复安装。未选择时采用客户端自身的删除行为 |

例如列表公开名称、状态和启用标志，详情增加备注，名称只允许创建时写入。命令使用 [示例商品](../../examples/database/ent/testdata/catalog/product.go) 的字段。

```sh
go run ./cmd/frame module --dir ../shop --style domain --ent Product --list Name,Status,Active --detail Name,Status,Active,Note --create Name,Status,Active,Note --update Status,Active,Note --filter Status,Active --enum 'Status=0|1' --clear Note --soft-delete --dry-run catalog
```

沿用统一读写清单时，也可以只设置 `--read Name,Note --list Name --write Name,Note --update Note`。例子中的详情和创建包含两个字段，列表只有名称与主键，PATCH 只能修改备注。未公开的列不允许通过筛选计数推断。过滤条件不承担行级权限检查。

生成器保留所选字段的 `,string` 编码，忽略存储模型上的 `omitempty` 和 `omitzero`。例如 `Amount *int64` 声明 `json:"amount,string,omitempty"` 时，创建和 PATCH 接收 `{"amount":"9007199254740993"}`，拒绝未加引号的数字。响应以字符串返回数值，`"0"` 不会丢失。只有加入 `--clear` 的可空字段才允许 PATCH 用 `null` 清空。OpenAPI 按字符串和实际可空性描述该字段。见[生成模块验收](../../examples/database/ent/testdata/catalog/store_test.go)。

生成的 PATCH 按主键调用 Ent 的 `UpdateOneID`，只回读主键。重复提交相同值仍成功，即使数据库报告零行变更。目标不存在时返回 404。启用 `--soft-delete` 时，已删除的记录也返回 404，允许读取归档记录的上下文不会放宽更新条件。

生成的 `store/mapper_gen.go` 包含静态赋值，`store.Store` 实现读写与事务协作。`Store.WithTx` 传入事务内 Store 和同一个 Ent 客户端，其他仓储用对应包的 `store.BindTx(client)` 借用该客户端，避免再次装配钩子。每个实体在应用装配时注册一次软删除，同一实体的其他投影沿用已注册的客户端。回调结束后不能保留这两个对象。生成器只写入新目录。新增字段时先预览另一个模块，审查后合入所需差异。

生成的路由要求认证。业务接入前仍需落实资源范围、数据访问授权、约束与脱敏。涉及多行或合并状态校验时，在业务事务中加入锁或版本条件。示例见 [SQLite 工程验收](../../examples/database/transactions/sqlitetest/scaffold_test.go)。

## 开发进程管理

从框架根目录运行 `go run ./cmd/frame dev`。默认构建 `./examples/infrastructure/configuration`，使用参数 `run --config examples/infrastructure/configuration/config.yaml --watch-config` 启动示例。需要独立二进制时执行 `go build -o frame.exe ./cmd/frame`。

| 选项 | 行为 |
|---|---|
| `--dir` | 源码根目录，也是应用工作目录。相对路径以此为准 |
| `--package` | 指定要构建的 main 包，显式指定后不再使用示例参数 |
| `--interval`、`--debounce` | 默认每 500 ms 扫描一次，变更稳定 300 ms 后构建 |
| `--stop-timeout` | 等待进程退出的预算，默认 12 秒 |
| `--` | 后面的参数原样传给应用。即使没有后续参数也停用示例参数 |

监督器递归检查 `.go`、`go.mod` 和 `go.sum`，包含测试源码。最多读取 10,000 个匹配文件和 16 MiB 源码，遍历上限为 100,000 个条目和 64 层目录。按批次读取，在文件与批次间检查取消。跳过符号链接和 `.git`、`.frame-dev`、`logs`、`bin`、`vendor`、`node_modules` 目录。只修改 YAML 等配置不会触发构建。扫描失败保留当前进程，在下一轮重试。

构建串行执行。只有最新且成功的构建才替换旧进程。构建失败或过期时旧进程继续服务。新进程启动失败或主动退出后，等待下一次源码变更，不自动回滚或反复重启。每次运行在 `.frame-dev` 下创建独立目录，正常退出时仅清理自己的目录。强制结束进程可能留下临时文件。

Windows 使用关闭时终止成员的 Job Object 分别管理构建与应用进程。内部辅助程序先加入 Job 再通过标准输入获准启动子进程，后代继承相同的进程约束。重启和关闭使用强制终止，不能据此验证优雅退出。内部 `__frame_child` 不供用户调用。替换前必须确认 Job 中没有活动进程。

支持的 Unix 系统先向进程组发送 SIGINT，预算耗尽后发送 SIGKILL。SIGINT 或 SIGTERM 会取消监督器，SIGKILL 无法运行清理程序。替换前必须确认进程组消失，超时即取消本次替换。未回收的僵尸进程可能导致等待超时，需在目标系统验证。子进程直接使用调用者的标准输出和错误流，参数不经 shell 解释。

## 路由绑定与测试

脚手架用 `BindMethods` 显式注册创建、详情、更新、删除和列表五条路由。处理方法和 DTO 的分工见[分类示例](../../examples/applications/api/README.md)。列表 DTO 嵌入 pagination.Input，Service.List 接收已验证的 Window，Handler 使用 Map 输出公开 VO。生成的测试覆盖路由认证声明、正常分页和非法大小。
