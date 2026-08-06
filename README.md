# Coresubrouter

Coresubrouter 是 SubRouterAI 对外协作的 AI 调用核心。仓库聚焦模型目录、渠道适配、协议转换和流式响应处理，方便社区独立提交模型升级、新渠道和底层 API 兼容修复。

## 公开范围

- `constant/`、`setting/model_setting/`、`setting/ratio_setting/`：渠道类型、官方模型目录、模型能力与默认参数。
- `dto/`、`types/`：OpenAI、Responses、Claude、Gemini、Embedding、Rerank、图片、音频和视频协议结构。
- `relay/channel/`：OpenAI、Claude、Gemini、Azure、AWS、Vertex、阿里、火山、DeepSeek、xAI、Fal 等渠道适配器。
- `relay/common/`、`relay/common_handler/`、`relay/reasonmap/`：请求路由信息、流式格式与 reasoning 映射。
- `service/openaicompat/` 及核心 `service` 文件：请求/响应转换、HTTP 安全、文件处理、token 统计和错误归一化。

用户、订单、支付、分销、供应商收益、数据库迁移、后台控制器、前端、部署配置、运行日志和生产凭据不属于本仓库。

## 本地验证

需要 Go 1.25.12 或更高版本：

```bash
go test ./...
```

按 [新增模型](docs/ADDING_MODEL.md) 或 [新增渠道](docs/ADDING_CHANNEL.md) 的步骤修改，并为模型映射、URL、header、请求转换或响应转换补充表驱动测试。

## 集成边界

本仓库是可测试的核心库，不是完整网关。`service.PreWssConsumeQuota` 默认返回 `ErrBillingHookNotConfigured`，生产宿主必须注入自己的计费实现；响应上下文持久化同样留给宿主应用。这个边界用于防止把账户、财务和客户数据层带入公开代码。

## 安全

不要在 issue、PR、测试或日志中提交真实 API Key、OAuth token、服务账号 JSON、客户请求或生产 URL。发现漏洞请按 [SECURITY.md](SECURITY.md) 私下报告。

## 许可与来源

项目使用 [GNU AGPLv3](LICENSE)。部分基础实现源自 [QuantumNous/new-api](https://github.com/QuantumNous/new-api)，后续修改与新增实现继续按 AGPLv3 发布，详见 [NOTICE](NOTICE)。
