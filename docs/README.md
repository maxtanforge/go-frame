# 文档导航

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

## 交付与验证边界

框架交付可导入的 Go 能力包。业务服务负责授权、数据迁移和部署，服务模板演示依赖装配与资源所有权，开启指标后可查看请求延迟和 HTTP 状态分类计数。

根模块测试覆盖能力包和 `examples/`。`templates/service` 是独立模块，按工作区源码验证运行行为，按模板声明的版本检查编译兼容性。真实数据库、Redis、并发竞争和远程标签消费各有独立的验收入口。[验证说明](verification.md)
