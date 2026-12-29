# 会员目录的模型复用

分组查询向仓储传入独立的 ID 切片，仓储对查询参数排序也不会改变输出顺序。重复编号按 `IDs.unique` 定制提示，分组标签长度使用组内通用的 `*.utf16max` 模板。

[模型](model.go)只在用例含义一致的地方共享字段。运行 `go test ./examples/applications/modelreuse -count=1` 验证输入和输出契约。

| 边界 | 复用方式 | 单独处理 |
|---|---|---|
| 创建与完整替换 | `MemberInput` 声明姓名与团队，创建直接嵌入，替换放在 `Body` | 替换目标取自路径。服务端决定归属 |
| 请求与业务 | `Change(in)` 由编译器检查布局，允许两端标签不同 | PATCH 需要保留三态，见[分类更新](../api/internal/category/handler.go) |
| 列表与详情 | `convert.Slice[Summary]` 和 `convert.To[Summary]` 共用公开字段，`Team` 显式读取 `TeamName` | 详情在调用方授权后单独加入邮箱，任何响应都不携带所有者 |

[路由测试](model_test.go)为这两个写入口显式启用 `RejectUnknown()`。默认声明式绑定会忽略多传字段，示例选择拒绝并返回 400。两种策略都由请求字段清单决定可以绑定的值。

列表不包含邮箱字段。测试直接检查 JSON 键集合，避免复用详情结构时意外多出敏感键。若同一个字段在两个接口上需要不同的脱敏规则，将它移到各自的 VO 构造函数中。

分页和时间字段的处理见 [Ent 商品接口](../../database/ent/http.go)。

## 从接口到批量查询

[会员目录](directory.go)把同一查询提供给列表和下拉框。前者用 `endpoint.Page` 接收预编译的转换函数，后者用 `PageValues` 输出精简选项。缺少 active 才使用 true，传入 false 不会被覆盖。分页组限制每页最多 200 条、偏移最多 10000。查询结果必须匹配请求窗口，错页或超量时不会调用 VO 构造函数。

批量分组先用 `unique` 拒绝重复 ID，再一次性加载可见成员。通过 `IndexBy` 检查结果唯一性，按请求顺序重排，用 `GroupBy` 和 `Distinct` 保留组内及组间顺序。成员不可见和不存在共用一个 `bizerror` 声明，由启动时装配的映射器返回同一条 400 文案。

运行 `go test ./examples/applications/modelreuse -count=1`，检查 HTTP 响应、校验失败是否跳过查询及生成的 OpenAPI。
