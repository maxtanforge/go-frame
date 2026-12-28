# 分类 API

本例提供五个带身份认证的分类接口。先在仓库根目录执行 `go test ./examples/applications/api/... -count=1`，普通测试无需数据库。启动服务前按[运行步骤](RUNNING.md)配置数据库、迁移、凭据和签发方。

## 跟读一次请求

1. [启动装配](internal/bootstrap/http.go)将验证器、操作记录器和路由声明交给 `router.NewAuthenticated`。只有健康探针显式公开。
2. [路由组](internal/category/router.go)绑定五个方法。[请求模型](internal/category/model/dto.go)通过 `router.Meta` 声明方法、路径和 operationId。为保留已有 URL，本例使用 `WithoutVersion()`。列表和详情默认忽略 `?ts=123` 等多余查询参数。新增和编辑只绑定声明的字段，多传 `owner` 或 `system` 无法改变归属或系统标记。
3. [Handler](internal/category/handler.go)从上下文获取可信身份，生成[编辑命令](internal/category/domain/command.go)，再从[分类实体](internal/category/domain/entity.go)中提取[允许公开的字段](internal/category/model/vo.go)。客户端不能提交所有者或系统标志。
4. [Service](internal/category/domain/service.go)负责详情与编辑，[Catalog](internal/category/domain/catalog.go)负责新增、列表与删除。两者只依赖标准库，后台调用也执行相同的所有权、状态和文本检查。
5. [仓储接口](internal/category/domain/repository.go)由业务用例定义，[Ent 实现](internal/category/store/store.go)负责将生成的 `Category` 映射为 `domain.Entity`，在事务中锁定、授权和写入。创建时检查父账本，更新与删除时检查分类。回调失败或观察到取消时丢弃修改。

[分类编辑链路测试](internal/bootstrap/category_test.go)从服务实际使用的路由入口发起请求，使用测试身份验证器和模拟 PostgreSQL 连接，执行 Ent 生成的查询、锁定与更新。覆盖未登录、越权回滚、提交失败和后续独立请求成功，核对每次响应与操作事件的 trace ID、状态和操作人。提交失败时不返回尚未确认的快照。成功的就绪探测不增加操作事件。此测试不验证真实数据库的锁竞争或断线行为。

## 输入与输出

[分类 ID](internal/category/domain/id.go)采用正 int64 的规范十进制字符串。拒绝零、负数、前导零、加号、空白和溢出。输出使用字符串保持大整数精度。名称必须包含非空白字符且不超过 100 个 UTF-8 字节，备注最多 1000 字节，两者均拒绝非法 UTF-8 和 NUL。

| PATCH 请求中的 note | 对应操作 |
|---|---|
| 省略 | 保留原值 |
| `null` | 清除备注 |
| `""` | 存为空字符串 |
| 其他字符串 | 覆盖备注 |

`name` 不接受 null。空补丁、互相冲突的更新命令和对系统分类的修改会被业务层拒绝。可运行的[请求测试](internal/category/contract_test.go)覆盖用户权限、字段白名单和大整数。

## 创建审计

`POST /books/{bookId}/categories` 在认证后进入[单方法中间件](internal/category/audit.go)。先校验父 ID 并记录账本，再读取请求体。无效父 ID 或缺少记录器时不读取正文。正文或用例失败时保留父资源，成功且返回合法 ID 后才切换到新分类。见[审计顺序测试](internal/category/create_test.go)。

## 错误映射

[应用映射](internal/category/errors.go)保留内部原因，只向客户端发送安全提示。输入解码失败使用框架的字段错误。取消和超时保留原始语义。

| 业务错误 | HTTP 状态 | 应用码 |
|---|---|---|
| ErrInvalid | 400 | 40001 |
| ErrUnauthenticated | 401 | 40101 |
| ErrForbidden | 403 | 40301 |
| ErrNotFound | 404 | 40401 |
| ErrImmutable | 409 | 40901 |
| 未知存储错误 | 500 | 50001 |

[档案授权](internal/profile/README.md)与[设备同步](internal/devicesync/README.md)是额外的独立测试场景，未挂载到分类服务。创建自己的工程请从[服务模板](../../../templates/service/README.md)开始。
