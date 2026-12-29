# 版本发布

## 分支与版本

日常 PR 合入 `dev`，发版时将验证过的提交合入 `main`。推送 `dev` 或向 `dev`、`main` 提交 PR 会触发[候选版本检查](../.github/workflows/verify.yml)。只有推送版本标签才会触发 [Release 工作流](../.github/workflows/release.yml)。

| 要确认的状态 | 依据 |
|---|---|
| 源码声明 | [VERSION](../VERSION)、[更新日志](../CHANGELOG.md)、[服务模板](../templates/service/go.mod)和[独立 SQLite 模块](../examples/database/transactions/sqlitetest/go.mod) 的框架版本一致 |
| 标签归属 | 远端标签解析出的提交与待发布提交一致，且属于 `origin/main` 历史 |
| 版本可用 | 无本地替换的独立工程下载、测试并构建成功，报告中的 `source_commit` 与标签提交一致 |
| 发布完成 | [Release 工作流](https://github.com/maxtanforge/go-frame/actions/workflows/release.yml) 成功，并能在 [GitHub Releases](https://github.com/maxtanforge/go-frame/releases) 查看该版本 |

## 选择版本号

在 `v0.x` 阶段，按调用方需要评估的变化选择版本。修复已有行为、保持公开契约的补丁可以递增末位，例如 `v0.4.0` 到 `v0.4.1`。新增公共 API、生成器选项或需要业务单独评估的行为变化时，递增次版本并在升级清单说明影响。例如 `v0.5.0` 包含类型枚举、局部更新模块、Ent 仓储生成和公开契约对比。兼容性以具体变更及消费工程验证为准。

v0.5.1 是该规则的一次例外，包含显式启用的文档选项、同状态错误映射和生成器选项。升级时按 [v0.5.1 清单](README.md#v051-升级清单)核对选项构造和生成结果。

v0.5.2 同样采用补丁版本，集中交付模型转换、分页、校验、业务错误、集合、Ent 写入和导出能力。按 [v0.5.2 清单](README.md#v052-升级清单)核对新增规则与消息模板的适用范围。

## 发布流程

1. 对齐上述版本及根目录和服务模板 README 的安装命令、[验证说明](verification.md)中的声明。将本次发布的条目从“未发布”移到独立的 `## [vMAJOR.MINOR.PATCH]` 标题下。首个版本标题应与 VERSION 精确一致，不能追加日期或说明，正文不可为空。工作流原样提取该节，发布说明中的仓库链接应指向对应标签。
2. 在根目录执行 `go run ./scripts/release-check`。核对候选提交的 Windows、Linux race、独立消费、fuzz、公共 API 对比和[实库集成](integration-testing.md#真实依赖)结果。
3. 将验证过的提交合入 `main` 并推送。比较本地 HEAD 与远端 `main`，检查目标标签尚不存在。若合并产生额外内容，先验证合并结果。
4. 在该提交上创建与 `VERSION` 一致的标签。执行 `go run ./scripts/release-check --tag` 后，仅推送这个标签。

在仓库根目录使用以下只读命令核对提交和标签。附注标签的 `^{}` 行显示最终提交。

```powershell
$version = (Get-Content VERSION -Raw).Trim()
git rev-parse HEAD
git ls-remote origin refs/heads/main "refs/tags/$version" "refs/tags/$version^{}"
```

## 标签触发的检查

1. 复用[集成与依赖检查](../.github/workflows/integration.yml)，启动独立 MySQL、PostgreSQL 和 Redis 服务，核对事务与断连恢复。
2. 校验稳定标签、`VERSION` 和 `main` 归属，读取更新日志，执行 Linux race 和工作区消费验证。
3. 在没有本地 `replace` 的独立工程中直接下载框架标签，验证消费结果与提交号。其他依赖沿用模块代理配置。
4. 验证通过后由工作流创建 GitHub Release。

## 发布后验收

核对发布页与目标标签，再按[远程消费说明](verification.md#独立消费工程验收)检查服务模板、Ent 示例和分类业务工程。可从框架根目录独立复验。

```powershell
$env:GOWORK = 'off'
$version = (Get-Content VERSION -Raw).Trim()
go run ./scripts/consumer --repo . --mode remote --version $version --network --budget 10m
```

若标签已推送但发布工作流失败，Go 用户仍可能下载该版本。先查明失败步骤。临时环境故障可重跑原工作流，已供消费的源码需要修正时另发新版本，保留原标签。
