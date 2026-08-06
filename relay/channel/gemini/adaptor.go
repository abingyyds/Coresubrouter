package gemini

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/relay/channel"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/setting/model_setting"
	"github.com/abingyyds/Coresubrouter/setting/reasoning"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

type Adaptor struct {
}

func (a *Adaptor) ConvertGeminiRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeminiChatRequest) (any, error) {
	if len(request.Contents) > 0 {
		for i, content := range request.Contents {
			if i == 0 {
				if request.Contents[0].Role == "" {
					request.Contents[0].Role = "user"
				}
			}
			for _, part := range content.Parts {
				if part.FileData != nil {
					if part.FileData.MimeType == "" && strings.Contains(part.FileData.FileUri, "www.youtube.com") {
						part.FileData.MimeType = "video/webm"
					}
				}
			}
		}
	}
	return request, nil
}

func (a *Adaptor) ConvertClaudeRequest(c *gin.Context, info *relaycommon.RelayInfo, req *dto.ClaudeRequest) (any, error) {
	oaiReq, err := service.ClaudeToOpenAIRequest(*req, info)
	if err != nil {
		return nil, err
	}
	if info.SupportStreamOptions && info.IsStream {
		oaiReq.StreamOptions = &dto.StreamOptions{
			IncludeUsage: true,
		}
	}
	return a.ConvertOpenAIRequest(c, info, oaiReq)
}

func (a *Adaptor) ConvertAudioRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	//TODO implement me
	return nil, errors.New("not implemented")
}

func (a *Adaptor) ConvertImageRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.ImageRequest) (any, error) {
	if !strings.HasPrefix(info.UpstreamModelName, "imagen") {
		if !model_setting.IsGeminiModelSupportImagine(info.UpstreamModelName) {
			return nil, errors.New("not supported model for image generation")
		}
		if strings.TrimSpace(request.Prompt) == "" {
			return nil, errors.New("prompt is required for image generation")
		}
		if request.N > 1 {
			return nil, errors.New("Gemini image generation currently supports n=1")
		}

		generationConfig := dto.GeminiChatGenerationConfig{
			ResponseModalities: []string{"TEXT", "IMAGE"},
		}
		imageConfig := make(map[string]any)
		if aspectRatio := geminiImageAspectRatio(request); aspectRatio != "" {
			imageConfig["aspectRatio"] = aspectRatio
		}
		if imageSize := geminiImageSize(request, info.OriginModelName); imageSize != "" {
			imageConfig["imageSize"] = imageSize
		}
		if len(imageConfig) > 0 {
			encoded, err := common.Marshal(imageConfig)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal Gemini image config: %w", err)
			}
			generationConfig.ImageConfig = encoded
		}
		return &dto.GeminiChatRequest{
			Contents: []dto.GeminiChatContent{{
				Role:  "user",
				Parts: []dto.GeminiPart{{Text: strings.TrimSpace(request.Prompt)}},
			}},
			GenerationConfig: generationConfig,
		}, nil
	}

	// convert size to aspect ratio but allow user to specify aspect ratio
	aspectRatio := "1:1" // default aspect ratio
	size := strings.TrimSpace(request.Size)
	if size != "" {
		if strings.Contains(size, ":") {
			aspectRatio = size
		} else {
			switch size {
			case "256x256", "512x512", "1024x1024":
				aspectRatio = "1:1"
			case "1536x1024":
				aspectRatio = "3:2"
			case "1024x1536":
				aspectRatio = "2:3"
			case "1024x1792":
				aspectRatio = "9:16"
			case "1792x1024":
				aspectRatio = "16:9"
			}
		}
	}

	// build gemini imagen request
	geminiRequest := dto.GeminiImageRequest{
		Instances: []dto.GeminiImageInstance{
			{
				Prompt: request.Prompt,
			},
		},
		Parameters: dto.GeminiImageParameters{
			SampleCount:      int(request.N),
			AspectRatio:      aspectRatio,
			PersonGeneration: "allow_adult", // default allow adult
		},
	}

	// Set imageSize when quality parameter is specified
	// Map quality parameter to imageSize (only supported by Standard and Ultra models)
	// quality values: auto, high, medium, low (for gpt-image-1), hd, standard (for dall-e-3)
	// imageSize values: 1K (default), 2K
	// https://ai.google.dev/gemini-api/docs/imagen
	// https://platform.openai.com/docs/api-reference/images/create
	if request.Quality != "" {
		imageSize := "1K" // default
		switch request.Quality {
		case "hd", "high":
			imageSize = "2K"
		case "2K":
			imageSize = "2K"
		case "standard", "medium", "low", "auto", "1K":
			imageSize = "1K"
		default:
			// unknown quality value, default to 1K
			imageSize = "1K"
		}
		geminiRequest.Parameters.ImageSize = imageSize
	}

	return geminiRequest, nil
}

func geminiImageAspectRatio(request dto.ImageRequest) string {
	if aspectRatio := strings.TrimSpace(request.AspectRatio); aspectRatio != "" {
		return aspectRatio
	}
	size := strings.TrimSpace(request.Size)
	if strings.Contains(size, ":") {
		return size
	}
	switch strings.ToLower(size) {
	case "256x256", "512x512", "1024x1024":
		return "1:1"
	case "1536x1024":
		return "3:2"
	case "1024x1536":
		return "2:3"
	case "1024x1792":
		return "9:16"
	case "1792x1024":
		return "16:9"
	default:
		return ""
	}
}

func geminiImageSize(request dto.ImageRequest, originModelName string) string {
	for _, value := range []string{request.ImageSize, request.OutputResolution} {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "1k":
			return "1K"
		case "2k":
			return "2K"
		case "4k":
			return "4K"
		}
	}
	originModelName = strings.ToLower(strings.TrimSpace(originModelName))
	switch {
	case strings.Contains(originModelName, "-4k"):
		return "4K"
	case strings.Contains(originModelName, "-2k"):
		return "2K"
	}
	switch strings.ToLower(strings.TrimSpace(request.Quality)) {
	case "4k":
		return "4K"
	case "2k", "hd", "high":
		return "2K"
	case "1k", "standard", "medium", "low":
		return "1K"
	default:
		return ""
	}
}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {
	if info != nil {
		info.UpstreamModelName = normalizeGeminiUpstreamModelName(info.UpstreamModelName)
	}
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {

	if model_setting.GetGeminiSettings().ThinkingAdapterEnabled &&
		!model_setting.ShouldPreserveThinkingSuffix(info.OriginModelName) {
		// 新增逻辑：处理 -thinking-<budget> 格式
		if strings.Contains(info.UpstreamModelName, "-thinking-") {
			parts := strings.Split(info.UpstreamModelName, "-thinking-")
			info.UpstreamModelName = parts[0]
		} else if strings.HasSuffix(info.UpstreamModelName, "-thinking") { // 旧的适配
			info.UpstreamModelName = strings.TrimSuffix(info.UpstreamModelName, "-thinking")
		} else if strings.HasSuffix(info.UpstreamModelName, "-nothinking") {
			info.UpstreamModelName = strings.TrimSuffix(info.UpstreamModelName, "-nothinking")
		} else if baseModel, level, ok := reasoning.TrimEffortSuffix(info.UpstreamModelName); ok && level != "" {
			info.UpstreamModelName = baseModel
		}
	}
	info.UpstreamModelName = normalizeGeminiUpstreamModelName(info.UpstreamModelName)

	version := model_setting.GetGeminiVersionSetting(info.UpstreamModelName)

	if strings.HasPrefix(info.UpstreamModelName, "imagen") {
		return fmt.Sprintf("%s/%s/models/%s:predict", info.ChannelBaseUrl, version, info.UpstreamModelName), nil
	}

	if strings.HasPrefix(info.UpstreamModelName, "text-embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "gemini-embedding") {
		action := "embedContent"
		if info.IsGeminiBatchEmbedding {
			action = "batchEmbedContents"
		}
		return fmt.Sprintf("%s/%s/models/%s:%s", info.ChannelBaseUrl, version, info.UpstreamModelName, action), nil
	}

	action := "generateContent"
	if info.IsStream {
		action = "streamGenerateContent?alt=sse"
		if info.RelayMode == constant.RelayModeGemini {
			info.DisablePing = true
		}
	}
	return fmt.Sprintf("%s/%s/models/%s:%s", info.ChannelBaseUrl, version, info.UpstreamModelName, action), nil
}

func normalizeGeminiUpstreamModelName(modelName string) string {
	switch strings.TrimSpace(modelName) {
	case "gemini-3.5-flash-preview":
		return "gemini-3.5-flash"
	case "gemini-3.1-flash-lite-preview":
		return "gemini-3.1-flash-lite"
	case "gemini-3-pro-image-preview", "nano-banana-pro-preview":
		return "gemini-3-pro-image"
	case "gemini-3.1-flash-image-preview":
		return "gemini-3.1-flash-image"
	case "gemini-embedding-2-preview":
		return "gemini-embedding-2"
	default:
		return model_setting.NormalizeGeminiImageModelName(modelName)
	}
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	channel.SetupApiRequestHeader(info, c, req)
	req.Set("x-goog-api-key", info.ApiKey)
	return nil
}

func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}

	geminiRequest, err := CovertOpenAI2Gemini(c, *request, info)
	if err != nil {
		return nil, err
	}

	return geminiRequest, nil
}

func (a *Adaptor) ConvertRerankRequest(c *gin.Context, relayMode int, request dto.RerankRequest) (any, error) {
	return nil, nil
}

func (a *Adaptor) ConvertEmbeddingRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.EmbeddingRequest) (any, error) {
	if request.Input == nil {
		return nil, errors.New("input is required")
	}

	inputs := request.ParseInput()
	if len(inputs) == 0 {
		return nil, errors.New("input is empty")
	}
	// We always build a batch-style payload with `requests`, so ensure we call the
	// batch endpoint upstream to avoid payload/endpoint mismatches.
	info.IsGeminiBatchEmbedding = true
	// process all inputs
	geminiRequests := make([]map[string]interface{}, 0, len(inputs))
	for _, input := range inputs {
		geminiRequest := map[string]interface{}{
			"model": fmt.Sprintf("models/%s", info.UpstreamModelName),
			"content": dto.GeminiChatContent{
				Parts: []dto.GeminiPart{
					{
						Text: input,
					},
				},
			},
		}

		// set specific parameters for different models
		// https://ai.google.dev/api/embeddings?hl=zh-cn#method:-models.embedcontent
		switch info.UpstreamModelName {
		case "text-embedding-004", "gemini-embedding-exp-03-07", "gemini-embedding-001":
			// Only newer models introduced after 2024 support OutputDimensionality
			if request.Dimensions > 0 {
				geminiRequest["outputDimensionality"] = request.Dimensions
			}
		}
		geminiRequests = append(geminiRequests, geminiRequest)
	}

	return map[string]interface{}{
		"requests": geminiRequests,
	}, nil
}

func (a *Adaptor) ConvertOpenAIResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (any, error) {
	// Gemini only accepts function tools. Responses custom tools are not
	// representable as Gemini function declarations/function responses, so
	// remove them (and their outputs) before converting the conversation.
	filterGeminiResponsesRequest(&request)
	chatRequest, err := service.ResponsesRequestToChatCompletionsRequest(&request)
	if err != nil {
		return nil, err
	}
	return CovertOpenAI2Gemini(c, *chatRequest, info)
}

func filterGeminiResponsesRequest(request *dto.OpenAIResponsesRequest) {
	if request == nil {
		return
	}
	if len(request.Tools) > 0 {
		var tools []map[string]any
		if err := common.Unmarshal(request.Tools, &tools); err == nil {
			filtered := make([]map[string]any, 0, len(tools))
			for _, tool := range tools {
				if strings.TrimSpace(common.Interface2String(tool["type"])) == "function" {
					filtered = append(filtered, tool)
				}
			}
			if len(filtered) == 0 {
				request.Tools = nil
			} else if data, err := common.Marshal(filtered); err == nil {
				request.Tools = data
			}
		}
	}
	if len(request.Input) == 0 || common.GetJsonType(request.Input) != "array" {
		return
	}
	var items []map[string]any
	if err := common.Unmarshal(request.Input, &items); err != nil {
		return
	}
	customCallIDs := make(map[string]struct{})
	for _, item := range items {
		if strings.TrimSpace(common.Interface2String(item["type"])) == "custom_tool_call" {
			if callID := strings.TrimSpace(common.Interface2String(item["call_id"])); callID != "" {
				customCallIDs[callID] = struct{}{}
			}
		}
	}
	filtered := make([]map[string]any, 0, len(items))
	for _, item := range items {
		itemType := strings.TrimSpace(common.Interface2String(item["type"]))
		switch itemType {
		case "custom_tool_call", "custom_tool_call_output":
			continue
		case "function_call_output":
			if _, ok := customCallIDs[strings.TrimSpace(common.Interface2String(item["call_id"]))]; ok {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	if data, err := common.Marshal(filtered); err == nil {
		request.Input = data
	}
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	return channel.DoApiRequest(a, c, info, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage any, err *types.NewAPIError) {
	if info.RelayMode == constant.RelayModeResponses {
		if info.IsStream {
			return GeminiResponsesStreamHandler(c, info, resp)
		}
		return GeminiResponsesHandler(c, info, resp)
	}

	if info.RelayMode == constant.RelayModeGemini {
		if strings.Contains(info.RequestURLPath, ":embedContent") ||
			strings.Contains(info.RequestURLPath, ":batchEmbedContents") {
			return NativeGeminiEmbeddingHandler(c, resp, info)
		}
		if info.IsStream {
			return GeminiTextGenerationStreamHandler(c, info, resp)
		} else {
			return GeminiTextGenerationHandler(c, info, resp)
		}
	}

	if strings.HasPrefix(info.UpstreamModelName, "imagen") {
		return GeminiImageHandler(c, info, resp)
	}
	if info.RelayMode == constant.RelayModeImagesGenerations && model_setting.IsGeminiModelSupportImagine(info.UpstreamModelName) {
		return GeminiContentImageHandler(c, info, resp)
	}

	// check if the model is an embedding model
	if strings.HasPrefix(info.UpstreamModelName, "text-embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "embedding") ||
		strings.HasPrefix(info.UpstreamModelName, "gemini-embedding") {
		return GeminiEmbeddingHandler(c, info, resp)
	}

	if info.IsStream {
		return GeminiChatStreamHandler(c, info, resp)
	} else {
		return GeminiChatHandler(c, info, resp)
	}

}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
