# 协议接入示例

此包可直接编译、测试，不主动监听端口。业务在路由注册处装配返回的 handler。

- `NewUploadHandler`：每请求创建私有临时文件，完整 DTO 校验后调用业务保存函数；返回前关闭/删除暂存文件。文件路径只在 save 回调内有效，需要持久化时由业务同步复制到最终存储。将认证、授权和上传额度控制挂在业务路由外层。
- `NewXMLCallback`：读取有界原始 XML，调用显式业务验签回调，再解码、校验、处理，最后输出原始文本确认。消息 ID 保持字符串，支持 CDATA。这是明文回调接线示例；微信具体验签算法、重放校验、加密包解密及平台响应要求由业务 SDK/适配层处理，不表示已经完成微信平台联调。
- `NewXMLEcho`：`binding.XML` 一步完成原生 XML 解码与值校验，回调返回值经 `respond.XML` 输出 XML 响应（不套 JSON 信封）。适合无验签步骤的协议；需要先读原始报文验签时用 `NewXMLCallback`。
- `NewQueryHandler`：`binding.Form` 处理 application/x-www-form-urlencoded 搜索表单，默认值只作用于缺失字段。
- `NewEventHandler` / `NewNoteHandler`：`binding.InterceptPair` / `binding.Intercept` 在校验之后、回调之前包装类型化处理函数；示例用只读开关拒绝写操作，业务错误经 `binding.Options{MapError}` 集中映射（503 只读、400 校验、其余保持私有 500）。

公开回调不使用登录令牌认证，但仍需平台验签。仅把精确方法/路径加入公开路由名单，业务处理成功并完成必要持久化之后才返回确认；重复投递的幂等键由业务维护。若要求 XML 回复，使用 `respond.XML`；默认安全错误仍为 JSON，可在业务协议适配层显式选择平台要求的错误响应。

运行 `go test ./examples/protocols`，使用 httptest、临时目录和伪验签，不连接外部平台。

[上传入口](upload.go) 使用 binding.WithStagedFiles。完整流和表单校验通过后才调用业务保存函数，返回前自动清理暂存路径。

[AttachmentRoutes](upload.go) 为 DTO 路由组注册受保护的单文件上传，`FileLimits` 要求必须提交一个文件，方法接收标题和暂存文件。低层协议示例见 [TestStagedFormDiagnostics](upload_test.go)，演示动态表单解码及错误消息映射。
