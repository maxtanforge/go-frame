# 同仓页面与 API

从框架根目录运行 `go run ./examples/applications/portal`，访问 http://127.0.0.1:8080/ 。页面以 embed.FS 打包。只有根路径公开页面，未知 URL 保留真实 404。试填长编号，响应保留原值，操作记录仅保留末两位。下载示例直接返回文件。使用 `go test ./examples/applications/portal` 验证分流与日志。

开发时可在项目自己的 Vite 配置中加入以下代理，后端用 `go run ./cmd/frame dev --package ./examples/applications/portal` 重启。前端继续独立热更新，保留原 Host 和 Origin，后端按开发来源白名单检查 WebSocket。

```ts
server: {
  proxy: {
    "^/api(?:/|$)": { target: "http://127.0.0.1:8080", ws: true }
  }
}
```

生产构建先产出前端静态文件，再由 Go embed 编译。同仓多页站点可直接用已有清单处理器替换 pages。路由分流不会代管浏览器缓存或 CSP。示例只提供 HTTP 页面、预览与下载，业务自行注册 WebSocket。

[多入口回归](../../http/validation/validation_test.go) 演示分页、即时导出和异步任务共享月份规则。使用指针区分缺失和显式 0，用 tags.Prepare 在任务入口执行同一 DTO 校验。匿名嵌入只复用纯字段组，绑定时检测重名并验证字段没有丢失。

[认证装配](auth.go) 展示路由组、类型化账户、权限函数与统一错误映射。示例服务器没有账户后端，未挂载消息接口。[回归测试](auth_test.go) 注入验证器，覆盖公开回调、受保护请求和允许访客的页面。

`portalToken` 演示在业务侧兼容旧 Access-Token。它只接受一种来源，拒绝重复凭据和冲突来源。默认提取器仍仅处理 Bearer。

示例用 `app.RegisterModules` 注册报表路由，再由 app 管理服务器生命周期。访问 [/openapi.json](http://127.0.0.1:8080/openapi.json) 查看选定的预览与下载接口。示例主动公开文档，生产环境自行决定访问限制。

这里使用 `BuildNamed("reports")`，使同一 API 前缀下的独立模块各有注册标识。[真实连接回归](../../../http/site/upgrade_test.go) 使用固定测试握手，检查 WebSocket 升级和首帧通过共用端口。业务仍需验证代理、来源策略和连接排空。

报表组用 `request.Options.WithInput` 配置编号转换，`BindMethods` 列出预览与下载方法。`openapi.NewHandler` 在启动时严格检查响应模型并保存文档。消息接口通过 `auth.ResolveIdentity` 验证一次凭据，再调用业务身份查询函数，分别覆盖账号失效与查询故障。

[新增和编辑](../../http/validation/write_test.go) 演示字段复用、必填提示、默认参数和字符串与数字的双向转换。[认证示例](auth_test.go) 校验两种凭据的公开描述以及统一失败响应。

[日期校验](../../http/validation/validation_test.go) 展示日期必填、日历有效性、默认日期和起止顺序。报表组在 [router.go](internal/report/router.go) 单独配置慢请求阈值。请求声明见 [model/dto.go](internal/report/model/dto.go)，预览与下载实现见 [handler.go](internal/report/handler.go)。
