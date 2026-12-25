# 协议接入示例

此包可直接编译、测试，不主动监听端口。业务在路由注册处装配返回的 handler。

- `NewXMLCallback`：读取有界原始 XML，调用显式业务验签回调，再解码、校验、处理，最后输出原始文本确认。消息 ID 保持字符串，支持 CDATA。这是明文回调接线示例；微信具体验签算法、重放校验、加密包解密及平台响应要求由业务 SDK/适配层处理，不表示已经完成微信平台联调。
- `NewXMLEcho`：`binding.XML` 一步完成原生 XML 解码与值校验，回调返回值经 `respond.XML` 输出 XML 响应（不套 JSON 信封）。适合无验签步骤的协议；需要先读原始报文验签时用 `NewXMLCallback`。
- `NewQueryHandler`：`binding.Form` 处理 application/x-www-form-urlencoded 搜索表单，默认值只作用于缺失字段。
- `NewEventHandler` / `NewNoteHandler`：`binding.InterceptPair` / `binding.Intercept` 在校验之后、回调之前包装类型化处理函数；示例用只读开关拒绝写操作，业务错误经 `binding.Options{MapError}` 集中映射（503 只读、400 校验、其余保持私有 500）。

公开回调不使用登录令牌认证，但仍需平台验签。仅把精确方法/路径加入公开路由名单，业务处理成功并完成必要持久化之后才返回确认；重复投递的幂等键由业务维护。若要求 XML 回复，使用 `respond.XML`；默认安全错误仍为 JSON，可在业务协议适配层显式选择平台要求的错误响应。

运行 `go test ./examples/http/protocols`，使用 httptest 和伪验签，不连接外部平台。

上传暂存、表单校验和独立附件限额见[上传示例](../upload/README.md)。
