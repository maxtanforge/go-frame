# 同端口站点

`site.New(site.Options{API: api, Site: pages, Prefixes: []string{"/api"}})` 将 /api 和 /api/ 下的请求交给 API，/api-docs 仍属于页面。声明式路由自动按任意已登记方法匹配模板，包含探针和错误方法。若 API 外面另包了来源检查等中间件，请显式传 `Match: routes.MatchesPath`。原生处理器也可以提供自己的精确匹配函数。

分流不会重复执行认证或日志，也不会替换 ResponseWriter。探针访问控制、WebSocket 来源检查、超时和连接排空仍由各自的处理器管理。含非规范 RawPath、重复斜杠、点段、反斜杠或解码后仍带百分号的路径返回 400。业务有特殊编码路径时先做兼容测试。

站点处理器自行决定别名、缓存、压缩、CSP 和 HTML 404。不要将未知 API 或缺失资源一律改写为首页。参见 [embed 与开发代理示例](../../examples/applications/portal/README.md)。
