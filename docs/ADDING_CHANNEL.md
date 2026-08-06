# 新增或更新渠道

1. 在 `constant/channel.go` 分配渠道类型，避免复用已有编号。
2. 在 `relay/channel/<provider>/` 实现 `channel.Adaptor`；异步媒体渠道实现 `channel.TaskAdaptor`。
3. 明确定义 base URL、认证 header、API version、模型列表和流式行为。
4. 将厂商请求转换限制在适配器目录中，通用协议转换放到 `service/openaicompat/`。
5. 使用 `httptest.Server` 测试 URL、header、请求 JSON、错误响应、usage 和 SSE 终止事件。

禁止在常量、示例和测试里写入真实凭据。日志必须经过敏感信息遮罩，出站 URL 必须沿用现有 SSRF 校验。
