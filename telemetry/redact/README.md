# 结构化字段脱敏

使用 `redact.New(redact.Rule{Path:"contact", Prefix:3, Suffix:2}, redact.Rule{Path:"fields.note", Drop:true})` 创建服务独享的策略。规则按键名或点分组路径命中，忽略大小写、下划线和短横线。默认遮盖，Drop 删除，Prefix 和 Suffix 以字符计。自定义 Mask 仅接收字符串，必须并发安全。空结果、原样返回、异常及无效输出均按全遮盖处理。删除优先，内置敏感键不能通过自定义规则放宽。

把同一策略传入 `logger.Options.Redaction` 与 `operationhttp.Options.Redaction`，后者在调用自定义 Sink 前处理操作字段、捕获的请求和选定主体字段。可用 `Policy.Wrap` 接入已有 slog.Handler。直接投递事件的调用方可自己调用 `Policy.Event`。未安装策略时保留原日志行为。

支持预绑定属性、分组、结构化 map 和数组。未知复合值、字节序列及超限子树保守遮盖，每条记录最多处理 4096 个节点，深度上限 12。不要在自由文本消息、键名、堆栈或错误字符串里拼入秘密。路径优先在路由层选择模板记录。请求采集需另行开启。
