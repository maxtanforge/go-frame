<a id="manual-integration-and-deployment-validation"></a>

# 真实依赖与部署验收

仓库的集成脚本操作显式指定的专用测试资源。业务服务的发布演练由持有部署环境的团队执行。根模块、race、独立模板和消费工程的验证入口见[仓库验证](verification.md)。

<a id="real-dependencies"></a>

## 真实依赖

[集成工作流](../.github/workflows/integration.yml)在 PR、dev 推送和发布时创建独立的 MySQL、PostgreSQL 和 Redis 实例，串行验证驱动、事务和断连恢复，跳过选中的集成测试会令任务失败。普通本地测试缺少专用环境时会跳过对应项。

Sentinel 需要另行提供隔离环境。设置 `FRAME_TEST_SENTINEL_ADDR` 和 `FRAME_TEST_SENTINEL_MASTER` 后运行 `go test ./redis -run '^TestSentinelCounter
在当前 shell 或密钥管理器中设置所需变量。MySQL 和 PostgreSQL 账号需要在专用测试库内创建和删除测试表。Redis 可另设 `FRAME_TEST_REDIS_USERNAME`、`FRAME_TEST_REDIS_PASSWORD` 和 `FRAME_TEST_REDIS_DB`（默认 0）。凭据通过环境传入，命令和仓库文件中只写变量名。

| 验收范围 | 所需环境变量 | 从仓库根目录执行 |
|---|---|---|
| SQL、Redis、缓存、租约锁和两种 Ent 方言 | `FRAME_TEST_MYSQL_DSN`、`FRAME_TEST_POSTGRES_DSN`、`FRAME_TEST_REDIS_ADDR` | Windows 使用 `./scripts/integration.ps1`，Unix 使用 `sh scripts/integration.sh` |
| 单个 SQL 适配器 | 对应方言的 `FRAME_TEST_*_DSN` | `go test ./database/postgres -run '^TestIntegration$' -count=1 -v` 或 `go test ./database/mysql -run '^TestIntegration$' -count=1 -v` |
| Redis 及其缓存、租约适配器 | `FRAME_TEST_REDIS_ADDR` | `go test ./redis ./cache/redis ./lock/redis -run Integration -count=1 -timeout=2m -v` |
| 分类业务的 PostgreSQL 迁移和 CRUD | `FRAME_BUSINESS_TEST_POSTGRES_DSN` | Windows 使用 `./scripts/integration.ps1 -Business`，Unix 使用 `sh scripts/integration.sh --business` |
| 档案示例的新建表与审计表升级 | 对应方言的 `FRAME_TEST_*_DSN` | `go test ./examples/records/internal/sqlstore -run TestAuditHistoryIntegration -count=1 -v` |

集成脚本在缺少所选模式要求的连接时直接失败。直接运行包测试可能显示 SKIP，应核对对应后端的子测试确实执行。

- SQL 适配器创建带 `frame_test_` 前缀的唯一测试表，检查事务提交与回滚、分页、毫秒审计字段，以及单连接池耗尽时的取消和期限。测试只删除本次创建的表。进程被强制终止后，应确认测试已停止，再到专用库核对和清理遗留对象。
- Redis 使用随机命名空间和有过期时间的键。缓存覆盖未命中、空值、二进制值、有界 Lua 读取、过期和删除。锁覆盖竞争、限时等待、续租超过原 TTL、释放后再次获取、所有者校验和自然过期。清理仅删除夹具键，完成租约清理后关闭借用的客户端。故障转移、fencing、集群拓扑和业务恰好执行一次需另行验证。
- 分类业务使用单连接临时表，权限和范围见[分类服务说明](../examples/business/RUNNING.md)。档案示例在随机命名的表上执行建表或升级，再连续改名两次并核对审计事件。所需 DDL 权限及迁移命令见[档案示例](../examples/records/README.md)。

<a id="ent-crud-integration"></a>

## Ent CRUD 与分页快照

上述综合脚本使用 `-run Integration` 选择两个 Ent 测试。单独执行时使用 `go test ./examples/ent -run Integration -count=1 -v`。

- `TestIntegrationEnt` 按方言读取连接变量，固定一条连接并使用会话内临时表验证 CRUD。未配置的方言会跳过。
- `TestIntegrationPostgresPageSnapshot` 需要 `FRAME_TEST_POSTGRES_DSN` 和建 schema 权限。它在唯一命名的 `frame_page_*` schema 中核对总数与行来自同一快照，结束后使用 `CASCADE` 清理该 schema。连接格式和隔离边界见 [Ent 示例](../examples/ent/README.md)。

## 连接恢复与 HTTP 过载

准备三类测试连接及上文所需的 Redis 凭据后，运行 `./scripts/resilience.ps1` 或 `sh scripts/resilience.sh`。脚本要求连接配置齐全，显式设置 `FRAME_TEST_RECOVERY=1`，依次运行代理与恢复测试、回环 HTTP 过载测试。选中恢复测试后缺少连接或恢复失败都会导致失败。

SQL 与 Redis 的测试连接通过回环转发器拨号。测试先耗尽连接池并验证等待期限，再切断本轮转发并检查访问失败的时间预算，恢复转发后使用同一池或客户端再次 Ping。SQL 保留原认证和 TLS 目标，MySQL 需使用 TCP，PostgreSQL 需使用单主机连接。Redis 测试适用明文 TCP。转发器只影响本轮测试连接，检查限于读取和 Ping。

回环 HTTP 过载也可单独运行：

```sh
go test ./http/middleware -run '^TestAdmissionSustainedHTTPOverload$' -count=1 -v
```

测试以固定的客户端与请求数记录成功和 503 数量、执行峰值与准入 p99，并检查负载结束后的恢复。部署容量与端到端延迟由目标环境测量。

<a id="runtime-and-failure-exercises"></a>

## 故障与部署演练

在业务仓库构建并启动待发布的服务，按[运行约束](operations.md)配置 TLS、探针、连接池与平台终止宽限期。记录服务版本、环境、负载、预算及观察结果。以下演练需要业务或平台团队控制测试资源。

| 场景 | 操作与检查 |
|---|---|
| 启动及业务读写 | 在专用库显式应用档案示例对应的 schema，分别用 MySQL 和 PostgreSQL 检查创建、查询与改名。令依赖在启动时失败，核对先前已启动资源的回滚。 |
| 后端重启或网络黑洞 | 持续发送请求并注入故障，检查 readiness 撤下、liveness 保持健康、错误在配置的超时内返回。恢复后确认成功流量回升。 |
| 滚动发布与排空 | 保持长请求并发送 SIGTERM，核对负载均衡摘流、请求排空、预留清理预算、遥测刷新和实际退出时间。 |
| 持续超载与大响应 | 使用业务实际配置的准入机制（如 `NewBoundedLimiter` 和 `middleware.Admission`），记录执行数、等待数、拒绝数、准入耗时分布和请求 p99。停止负载后检查占用归零。另测大响应的内存峰值，分别观察连接数、goroutine 和内存。 |
| 日志卷故障与轮转 | 在测试卷注入磁盘写满或输出失败，检查归档错误可见性、轮转期间请求尾延迟、退出耗时和重启后的临时文件恢复。 |

部署验收需要实际执行目标平台上的程序并保留观测。交叉编译与本地组件测试的验证范围见[执行与交叉编译](verification.md#执行与交叉编译)。
 -count=1 -v`。该用例验证外部客户端与计数器接入，故障切换需要另行演练。

在当前 shell 或密钥管理器中设置所需变量。MySQL 和 PostgreSQL 账号需要在专用测试库内创建和删除测试表。Redis 可另设 `FRAME_TEST_REDIS_USERNAME`、`FRAME_TEST_REDIS_PASSWORD` 和 `FRAME_TEST_REDIS_DB`（默认 0）。凭据通过环境传入，命令和仓库文件中只写变量名。

| 验收范围 | 所需环境变量 | 从仓库根目录执行 |
|---|---|---|
| SQL、Redis、缓存、租约锁和两种 Ent 方言 | `FRAME_TEST_MYSQL_DSN`、`FRAME_TEST_POSTGRES_DSN`、`FRAME_TEST_REDIS_ADDR` | Windows 使用 `./scripts/integration.ps1`，Unix 使用 `sh scripts/integration.sh` |
| 单个 SQL 适配器 | 对应方言的 `FRAME_TEST_*_DSN` | `go test ./database/postgres -run '^TestIntegration$' -count=1 -v` 或 `go test ./database/mysql -run '^TestIntegration$' -count=1 -v` |
| Redis 及其缓存、租约适配器 | `FRAME_TEST_REDIS_ADDR` | `go test ./redis ./cache/redis ./lock/redis -run Integration -count=1 -timeout=2m -v` |
| 分类业务的 PostgreSQL 迁移和 CRUD | `FRAME_BUSINESS_TEST_POSTGRES_DSN` | Windows 使用 `./scripts/integration.ps1 -Business`，Unix 使用 `sh scripts/integration.sh --business` |
| 档案示例的新建表与审计表升级 | 对应方言的 `FRAME_TEST_*_DSN` | `go test ./examples/records/internal/sqlstore -run TestAuditHistoryIntegration -count=1 -v` |

集成脚本在缺少所选模式要求的连接时直接失败。直接运行包测试可能显示 SKIP，应核对对应后端的子测试确实执行。

- SQL 适配器创建带 `frame_test_` 前缀的唯一测试表，检查事务提交与回滚、分页、毫秒审计字段，以及单连接池耗尽时的取消和期限。测试只删除本次创建的表。进程被强制终止后，应确认测试已停止，再到专用库核对和清理遗留对象。
- Redis 使用随机命名空间和有过期时间的键。缓存覆盖未命中、空值、二进制值、有界 Lua 读取、过期和删除。锁覆盖竞争、限时等待、续租超过原 TTL、释放后再次获取、所有者校验和自然过期。清理仅删除夹具键，完成租约清理后关闭借用的客户端。故障转移、fencing、集群拓扑和业务恰好执行一次需另行验证。
- 分类业务使用单连接临时表，权限和范围见[分类服务说明](../examples/business/RUNNING.md)。档案示例在随机命名的表上执行建表或升级，再连续改名两次并核对审计事件。所需 DDL 权限及迁移命令见[档案示例](../examples/records/README.md)。

<a id="ent-crud-integration"></a>

## Ent CRUD 与分页快照

上述综合脚本使用 `-run Integration` 选择两个 Ent 测试。单独执行时使用 `go test ./examples/ent -run Integration -count=1 -v`。

- `TestIntegrationEnt` 按方言读取连接变量，固定一条连接并使用会话内临时表验证 CRUD。未配置的方言会跳过。
- `TestIntegrationPostgresPageSnapshot` 需要 `FRAME_TEST_POSTGRES_DSN` 和建 schema 权限。它在唯一命名的 `frame_page_*` schema 中核对总数与行来自同一快照，结束后使用 `CASCADE` 清理该 schema。连接格式和隔离边界见 [Ent 示例](../examples/ent/README.md)。

## 连接恢复与 HTTP 过载

准备三类测试连接及上文所需的 Redis 凭据后，运行 `./scripts/resilience.ps1` 或 `sh scripts/resilience.sh`。脚本要求连接配置齐全，显式设置 `FRAME_TEST_RECOVERY=1`，依次运行代理与恢复测试、回环 HTTP 过载测试。选中恢复测试后缺少连接或恢复失败都会导致失败。

SQL 与 Redis 的测试连接通过回环转发器拨号。测试先耗尽连接池并验证等待期限，再切断本轮转发并检查访问失败的时间预算，恢复转发后使用同一池或客户端再次 Ping。SQL 保留原认证和 TLS 目标，MySQL 需使用 TCP，PostgreSQL 需使用单主机连接。Redis 测试适用明文 TCP。转发器只影响本轮测试连接，检查限于读取和 Ping。

回环 HTTP 过载也可单独运行：

```sh
go test ./http/middleware -run '^TestAdmissionSustainedHTTPOverload$' -count=1 -v
```

测试以固定的客户端与请求数记录成功和 503 数量、执行峰值与准入 p99，并检查负载结束后的恢复。部署容量与端到端延迟由目标环境测量。

<a id="runtime-and-failure-exercises"></a>

## 故障与部署演练

在业务仓库构建并启动待发布的服务，按[运行约束](operations.md)配置 TLS、探针、连接池与平台终止宽限期。记录服务版本、环境、负载、预算及观察结果。以下演练需要业务或平台团队控制测试资源。

| 场景 | 操作与检查 |
|---|---|
| 启动及业务读写 | 在专用库显式应用档案示例对应的 schema，分别用 MySQL 和 PostgreSQL 检查创建、查询与改名。令依赖在启动时失败，核对先前已启动资源的回滚。 |
| 后端重启或网络黑洞 | 持续发送请求并注入故障，检查 readiness 撤下、liveness 保持健康、错误在配置的超时内返回。恢复后确认成功流量回升。 |
| 滚动发布与排空 | 保持长请求并发送 SIGTERM，核对负载均衡摘流、请求排空、预留清理预算、遥测刷新和实际退出时间。 |
| 持续超载与大响应 | 使用业务实际配置的准入机制（如 `NewBoundedLimiter` 和 `middleware.Admission`），记录执行数、等待数、拒绝数、准入耗时分布和请求 p99。停止负载后检查占用归零。另测大响应的内存峰值，分别观察连接数、goroutine 和内存。 |
| 日志卷故障与轮转 | 在测试卷注入磁盘写满或输出失败，检查归档错误可见性、轮转期间请求尾延迟、退出耗时和重启后的临时文件恢复。 |

部署验收需要实际执行目标平台上的程序并保留观测。交叉编译与本地组件测试的验证范围见[执行与交叉编译](verification.md#执行与交叉编译)。
