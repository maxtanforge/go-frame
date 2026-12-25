# 暂存上传

[示例代码](upload.go)展示如何为不同文件字段设置数量、大小和类型限制。

`AttachmentRoutes` 用 `WithMultipart` 注册带路径和表单的上传方法。`NewUploadHandler` 演示手动控制解码顺序。保存回调须同步复制需要保留的文件，返回后框架会清理暂存区。测试覆盖非法附件、空文件和异常中断。

在仓库根目录运行 `go test ./examples/http/upload -count=1 -v`，无需启动外部服务。
