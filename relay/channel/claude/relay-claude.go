package claude

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/logger"
	"github.com/abingyyds/Coresubrouter/relay/channel/openrouter"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/helper"
	"github.com/abingyyds/Coresubrouter/relay/reasonmap"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/setting/model_setting"
	"github.com/abingyyds/Coresubrouter/setting/reasoning"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	WebSearchMaxUsesLow    = 1
	WebSearchMaxUsesMedium = 5
	WebSearchMaxUsesHigh   = 10
)

func supportsClaudeAdaptiveEffort(model string) bool {
	return strings.HasPrefix(model, "claude-opus-4-6") ||
		(reasoning.IsClaudeModel(model) && !reasoning.IsLegacyClaudeThinkingModel(model))
}

func claudeAdaptiveEffortClearsSampling(model string) bool {
	return reasoning.IsClaudeModel(model) && !reasoning.IsLegacyClaudeThinkingModel(model)
}

func isClaudeAdaptiveEffortValue(effort string) bool {
	switch effort {
	case "minimal", "low", "medium", "high", "xhigh", "max":
		return true
	default:
		return false
	}
}

func applyClaudeAdaptiveEffort(request *dto.ClaudeRequest, effort string) bool {
	if request == nil || !claudeAdaptiveEffortClearsSampling(request.Model) || !isClaudeAdaptiveEffortValue(effort) {
		return false
	}
	request.Thinking = &dto.Thinking{Type: "adaptive", Display: "summarized"}
	request.OutputConfig = json.RawMessage(fmt.Sprintf(`{"effort":"%s"}`, effort))
	request.Temperature = nil
	request.TopP = 0
	request.TopK = 0
	return true
}

func stopReasonClaude2OpenAI(reason string) string {
	return reasonmap.ClaudeStopReasonToOpenAIFinishReason(reason)
}

func maybeMarkClaudeRefusal(c *gin.Context, stopReason string) {
	if c == nil {
		return
	}
	if strings.EqualFold(stopReason, "refusal") {
		common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "claude_stop_reason=refusal")
	}
}

func createClaudeFileSource(file *dto.MessageFile) *types.FileSource {
	if file == nil || file.FileData == "" {
		return nil
	}
	if strings.HasPrefix(file.FileData, "http://") || strings.HasPrefix(file.FileData, "https://") {
		return types.NewURLFileSource(file.FileData)
	}
	mimeType := ""
	if ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(file.FileName)), "."); ext != "" {
		if detected := service.GetMimeTypeByExtension(ext); detected != "application/octet-stream" {
			mimeType = detected
		}
	}
	return types.NewBase64FileSource(file.FileData, mimeType)
}

func buildClaudeFileMessage(c *gin.Context, file *dto.MessageFile) (*dto.ClaudeMediaMessage, error) {
	source := createClaudeFileSource(file)
	if source == nil {
		return nil, nil
	}
	base64Data, mimeType, err := service.GetBase64Data(c, source, "formatting document for Claude")
	if err != nil {
		return nil, fmt.Errorf("get file data failed: %w", err)
	}
	switch strings.ToLower(mimeType) {
	case "application/pdf":
		return &dto.ClaudeMediaMessage{
			Type: "document",
			Source: &dto.ClaudeMessageSource{
				Type:      "base64",
				MediaType: mimeType,
				Data:      base64Data,
			},
		}, nil
	case "text/plain":
		decodedData, err := base64.StdEncoding.DecodeString(base64Data)
		if err != nil {
			return nil, fmt.Errorf("decode text file data failed: %w", err)
		}
		return &dto.ClaudeMediaMessage{
			Type: "text",
			Text: common.GetPointer(string(decodedData)),
		}, nil
	default:
		msg := fmt.Sprintf("claude: skip unsupported file content, filename=%q, mime=%q", file.FileName, mimeType)
		if c != nil {
			logger.LogInfo(c, msg)
		} else {
			common.SysLog(msg)
		}
		return nil, nil
	}
}

func RequestOpenAI2ClaudeMessage(c *gin.Context, textRequest dto.GeneralOpenAIRequest) (*dto.ClaudeRequest, error) {
	claudeTools := make([]any, 0, len(textRequest.Tools))

	for _, tool := range textRequest.Tools {
		if params, ok := tool.Function.Parameters.(map[string]any); ok {
			claudeTool := dto.Tool{
				Name:        tool.Function.Name,
				Description: tool.Function.Description,
			}
			claudeTool.InputSchema = make(map[string]interface{})
			if params["type"] != nil {
				claudeTool.InputSchema["type"] = params["type"].(string)
			}
			claudeTool.InputSchema["properties"] = params["properties"]
			claudeTool.InputSchema["required"] = params["required"]
			for s, a := range params {
				if s == "type" || s == "properties" || s == "required" {
					continue
				}
				claudeTool.InputSchema[s] = a
			}
			claudeTools = append(claudeTools, &claudeTool)
		}
	}

	// Web search tool
	// https://docs.anthropic.com/en/docs/agents-and-tools/tool-use/web-search-tool
	if textRequest.WebSearchOptions != nil {
		webSearchTool := dto.ClaudeWebSearchTool{
			Type: "web_search_20250305",
			Name: "web_search",
		}

		// 处理 user_location
		if textRequest.WebSearchOptions.UserLocation != nil {
			anthropicUserLocation := &dto.ClaudeWebSearchUserLocation{
				Type: "approximate", // 固定为 "approximate"
			}

			// 解析 UserLocation JSON
			var userLocationMap map[string]interface{}
			if err := json.Unmarshal(textRequest.WebSearchOptions.UserLocation, &userLocationMap); err == nil {
				// 检查是否有 approximate 字段
				if approximateData, ok := userLocationMap["approximate"].(map[string]interface{}); ok {
					if timezone, ok := approximateData["timezone"].(string); ok && timezone != "" {
						anthropicUserLocation.Timezone = timezone
					}
					if country, ok := approximateData["country"].(string); ok && country != "" {
						anthropicUserLocation.Country = country
					}
					if region, ok := approximateData["region"].(string); ok && region != "" {
						anthropicUserLocation.Region = region
					}
					if city, ok := approximateData["city"].(string); ok && city != "" {
						anthropicUserLocation.City = city
					}
				}
			}

			webSearchTool.UserLocation = anthropicUserLocation
		}

		// 处理 search_context_size 转换为 max_uses
		if textRequest.WebSearchOptions.SearchContextSize != "" {
			switch textRequest.WebSearchOptions.SearchContextSize {
			case "low":
				webSearchTool.MaxUses = WebSearchMaxUsesLow
			case "medium":
				webSearchTool.MaxUses = WebSearchMaxUsesMedium
			case "high":
				webSearchTool.MaxUses = WebSearchMaxUsesHigh
			}
		}

		claudeTools = append(claudeTools, &webSearchTool)
	}

	claudeRequest := dto.ClaudeRequest{
		Model:         textRequest.Model,
		MaxTokens:     textRequest.GetMaxTokens(),
		StopSequences: nil,
		Temperature:   textRequest.Temperature,
		TopP:          textRequest.TopP,
		TopK:          textRequest.TopK,
		Stream:        textRequest.Stream,
		Tools:         claudeTools,
	}

	// 处理 tool_choice 和 parallel_tool_calls
	if textRequest.ToolChoice != nil || textRequest.ParallelTooCalls != nil {
		claudeToolChoice := mapToolChoice(textRequest.ToolChoice, textRequest.ParallelTooCalls)
		if claudeToolChoice != nil {
			claudeRequest.ToolChoice = claudeToolChoice
		}
	}

	if claudeRequest.MaxTokens == 0 {
		claudeRequest.MaxTokens = uint(model_setting.GetClaudeSettings().GetDefaultMaxTokens(textRequest.Model))
	}

	if baseModel, effortLevel, ok := reasoning.TrimEffortSuffix(textRequest.Model); ok && effortLevel != "" &&
		supportsClaudeAdaptiveEffort(textRequest.Model) {
		claudeRequest.Model = baseModel
		claudeRequest.Thinking = &dto.Thinking{
			Type: "adaptive",
		}
		claudeRequest.OutputConfig = json.RawMessage(fmt.Sprintf(`{"effort":"%s"}`, effortLevel))
		if claudeAdaptiveEffortClearsSampling(baseModel) {
			claudeRequest.Thinking.Display = "summarized"
			claudeRequest.Temperature = nil
			claudeRequest.TopP = 0
			claudeRequest.TopK = 0
		} else {
			claudeRequest.TopP = 0
			claudeRequest.Temperature = common.GetPointer[float64](1.0)
		}
	} else if model_setting.GetClaudeSettings().ThinkingAdapterEnabled &&
		strings.HasSuffix(textRequest.Model, "-thinking") {

		trimmedModel := strings.TrimSuffix(textRequest.Model, "-thinking")
		if claudeAdaptiveEffortClearsSampling(trimmedModel) {
			claudeRequest.Thinking = &dto.Thinking{Type: "adaptive", Display: "summarized"}
			claudeRequest.OutputConfig = json.RawMessage(`{"effort":"high"}`)
			claudeRequest.Temperature = nil
			claudeRequest.TopP = 0
			claudeRequest.TopK = 0
		} else {
			// 因为BudgetTokens 必须大于1024
			if claudeRequest.MaxTokens < 1280 {
				claudeRequest.MaxTokens = 1280
			}

			// BudgetTokens 为 max_tokens 的 80%
			claudeRequest.Thinking = &dto.Thinking{
				Type:         "enabled",
				BudgetTokens: common.GetPointer[int](int(float64(claudeRequest.MaxTokens) * model_setting.GetClaudeSettings().ThinkingAdapterBudgetTokensPercentage)),
			}
			// TODO: 临时处理
			// https://docs.anthropic.com/en/docs/build-with-claude/extended-thinking#important-considerations-when-using-extended-thinking
			claudeRequest.TopP = 0
			claudeRequest.Temperature = common.GetPointer[float64](1.0)
		}
		if !model_setting.ShouldPreserveThinkingSuffix(textRequest.Model) {
			claudeRequest.Model = trimmedModel
		}
	}

	if textRequest.ReasoningEffort != "" {
		if !applyClaudeAdaptiveEffort(&claudeRequest, textRequest.ReasoningEffort) {
			switch textRequest.ReasoningEffort {
			case "low":
				claudeRequest.Thinking = &dto.Thinking{
					Type:         "enabled",
					BudgetTokens: common.GetPointer[int](1280),
				}
			case "medium":
				claudeRequest.Thinking = &dto.Thinking{
					Type:         "enabled",
					BudgetTokens: common.GetPointer[int](2048),
				}
			case "high":
				claudeRequest.Thinking = &dto.Thinking{
					Type:         "enabled",
					BudgetTokens: common.GetPointer[int](4096),
				}
			}
		}
	}

	// 指定了 reasoning 参数,覆盖 budgetTokens
	if textRequest.Reasoning != nil {
		var requestReasoning openrouter.RequestReasoning
		if err := common.Unmarshal(textRequest.Reasoning, &requestReasoning); err != nil {
			return nil, err
		}

		effort := requestReasoning.Effort
		if effort == "" && (requestReasoning.Enabled || requestReasoning.MaxTokens > 0) {
			effort = "high"
		}
		if !applyClaudeAdaptiveEffort(&claudeRequest, effort) {
			budgetTokens := requestReasoning.MaxTokens
			if budgetTokens > 0 {
				claudeRequest.Thinking = &dto.Thinking{
					Type:         "enabled",
					BudgetTokens: &budgetTokens,
				}
			}
		}
	}

	// 统一在所有 thinking 赋值路径之后清理
	if claudeRequest.Thinking != nil && (claudeRequest.Thinking.Type == "enabled" || claudeRequest.Thinking.Type == "adaptive") {
		claudeRequest.TopP = 0
		if claudeAdaptiveEffortClearsSampling(claudeRequest.Model) && claudeRequest.Thinking.Type == "adaptive" {
			claudeRequest.Temperature = nil
			claudeRequest.TopK = 0
		} else {
			// Claude API 开启 budget thinking 时不允许设置 top_p，temperature 必须为 1.0
			claudeRequest.Temperature = common.GetPointer[float64](1.0)
		}
	}

	if textRequest.Stop != nil {
		// stop maybe string/array string, convert to array string
		switch textRequest.Stop.(type) {
		case string:
			claudeRequest.StopSequences = []string{textRequest.Stop.(string)}
		case []interface{}:
			stopSequences := make([]string, 0)
			for _, stop := range textRequest.Stop.([]interface{}) {
				stopSequences = append(stopSequences, stop.(string))
			}
			claudeRequest.StopSequences = stopSequences
		}
	}
	formatMessages := make([]dto.Message, 0)
	lastMessage := dto.Message{
		Role: "tool",
	}
	for i, message := range textRequest.Messages {
		if message.Role == "" {
			textRequest.Messages[i].Role = "user"
		}
		fmtMessage := dto.Message{
			Role:    message.Role,
			Content: message.Content,
		}
		if message.Role == "tool" {
			fmtMessage.ToolCallId = message.ToolCallId
		}
		if message.Role == "assistant" && message.ToolCalls != nil {
			fmtMessage.ToolCalls = message.ToolCalls
		}
		if lastMessage.Role == message.Role && lastMessage.Role != "tool" {
			if lastMessage.IsStringContent() && message.IsStringContent() {
				fmtMessage.SetStringContent(strings.Trim(fmt.Sprintf("%s %s", lastMessage.StringContent(), message.StringContent()), "\""))
				// delete last message
				formatMessages = formatMessages[:len(formatMessages)-1]
			}
		}
		if fmtMessage.Content == nil && fmtMessage.ToolCalls == nil {
			fmtMessage.SetStringContent("...")
		}
		formatMessages = append(formatMessages, fmtMessage)
		lastMessage = fmtMessage
	}

	claudeMessages := make([]dto.ClaudeMessage, 0)
	isFirstMessage := true
	// 初始化system消息数组，用于累积多个system消息
	var systemMessages []dto.ClaudeMediaMessage

	for _, message := range formatMessages {
		if message.Role == "system" {
			// 根据Claude API规范，system字段使用数组格式更有通用性
			if message.IsStringContent() {
				systemMessages = append(systemMessages, dto.ClaudeMediaMessage{
					Type: "text",
					Text: common.GetPointer[string](message.StringContent()),
				})
			} else {
				// 支持复合内容的system消息（虽然不常见，但需要考虑完整性）
				for _, ctx := range message.ParseContent() {
					if ctx.Type == "text" {
						systemMessages = append(systemMessages, dto.ClaudeMediaMessage{
							Type: "text",
							Text: common.GetPointer[string](ctx.Text),
						})
					}
					// 未来可以在这里扩展对图片等其他类型的支持
				}
			}
		} else {
			if isFirstMessage {
				isFirstMessage = false
				if message.Role != "user" {
					// fix: first message is assistant, add user message
					claudeMessage := dto.ClaudeMessage{
						Role: "user",
						Content: []dto.ClaudeMediaMessage{
							{
								Type: "text",
								Text: common.GetPointer[string]("..."),
							},
						},
					}
					claudeMessages = append(claudeMessages, claudeMessage)
				}
			}
			claudeMessage := dto.ClaudeMessage{
				Role: message.Role,
			}
			if message.Role == "tool" {
				if len(claudeMessages) > 0 && claudeMessages[len(claudeMessages)-1].Role == "user" {
					lastMessage := claudeMessages[len(claudeMessages)-1]
					if content, ok := lastMessage.Content.(string); ok {
						lastMessage.Content = []dto.ClaudeMediaMessage{
							{
								Type: "text",
								Text: common.GetPointer[string](content),
							},
						}
					}
					lastMessage.Content = append(lastMessage.Content.([]dto.ClaudeMediaMessage), dto.ClaudeMediaMessage{
						Type:      "tool_result",
						ToolUseId: message.ToolCallId,
						Content:   message.Content,
					})
					claudeMessages[len(claudeMessages)-1] = lastMessage
					continue
				} else {
					claudeMessage.Role = "user"
					claudeMessage.Content = []dto.ClaudeMediaMessage{
						{
							Type:      "tool_result",
							ToolUseId: message.ToolCallId,
							Content:   message.Content,
						},
					}
				}
			} else if message.IsStringContent() && message.ToolCalls == nil {
				claudeMessage.Content = message.StringContent()
			} else {
				claudeMediaMessages := make([]dto.ClaudeMediaMessage, 0)
				for _, mediaMessage := range message.ParseContent() {
					switch mediaMessage.Type {
					case dto.ContentTypeText:
						claudeMediaMessages = append(claudeMediaMessages, dto.ClaudeMediaMessage{
							Type: "text",
							Text: common.GetPointer[string](mediaMessage.Text),
						})
					case dto.ContentTypeImageURL:
						imageUrl := mediaMessage.GetImageMedia()
						if imageUrl == nil {
							continue
						}
						claudeMediaMessage := dto.ClaudeMediaMessage{
							Type: "image",
							Source: &dto.ClaudeMessageSource{
								Type: "base64",
							},
						}
						// 使用统一的文件服务获取图片数据
						var source *types.FileSource
						if strings.HasPrefix(imageUrl.Url, "http") {
							source = types.NewURLFileSource(imageUrl.Url)
						} else {
							source = types.NewBase64FileSource(imageUrl.Url, "")
						}
						base64Data, mimeType, err := service.GetBase64Data(c, source, "formatting image for Claude")
						if err != nil {
							return nil, fmt.Errorf("get file data failed: %s", err.Error())
						}
						claudeMediaMessage.Source.MediaType = mimeType
						claudeMediaMessage.Source.Data = base64Data
						claudeMediaMessages = append(claudeMediaMessages, claudeMediaMessage)
					case dto.ContentTypeFile:
						claudeFileMessage, err := buildClaudeFileMessage(c, mediaMessage.GetFile())
						if err != nil {
							return nil, err
						}
						if claudeFileMessage != nil {
							claudeMediaMessages = append(claudeMediaMessages, *claudeFileMessage)
						}
					default:
						continue
					}
				}
				if message.ToolCalls != nil {
					for _, toolCall := range message.ParseToolCalls() {
						inputObj := make(map[string]any)
						if args := toolCall.Function.Arguments; args != "" {
							if err := json.Unmarshal([]byte(args), &inputObj); err != nil {
								common.SysLog("tool call function arguments is not a map[string]any: " + fmt.Sprintf("%v", args))
							}
						}
						claudeMediaMessages = append(claudeMediaMessages, dto.ClaudeMediaMessage{
							Type:  "tool_use",
							Id:    toolCall.ID,
							Name:  toolCall.Function.Name,
							Input: inputObj,
						})
					}
				}
				claudeMessage.Content = claudeMediaMessages
			}
			claudeMessages = append(claudeMessages, claudeMessage)
		}
	}

	// 设置累积的system消息
	if len(systemMessages) > 0 {
		claudeRequest.System = systemMessages
	}

	claudeRequest.Prompt = ""
	claudeRequest.Messages = claudeMessages
	return &claudeRequest, nil
}

func StreamResponseClaude2OpenAI(claudeResponse *dto.ClaudeResponse, claudeInfo *ClaudeResponseInfo) *dto.ChatCompletionsStreamResponse {
	if claudeInfo == nil {
		claudeInfo = &ClaudeResponseInfo{}
	}
	var response dto.ChatCompletionsStreamResponse
	response.Object = "chat.completion.chunk"
	response.Model = claudeResponse.Model
	response.Choices = make([]dto.ChatCompletionsStreamResponseChoice, 0)
	tools := make([]dto.ToolCallResponse, 0)
	blockIdx := 0
	if claudeResponse.Index != nil {
		blockIdx = *claudeResponse.Index
	}
	var choice dto.ChatCompletionsStreamResponseChoice
	if claudeResponse.Type == "message_start" {
		if claudeResponse.Message != nil {
			response.Id = claudeResponse.Message.Id
			response.Model = claudeResponse.Message.Model
		}
		//claudeUsage = &claudeResponse.Message.Usage
		choice.Delta.SetContentString("")
		choice.Delta.Role = "assistant"
	} else if claudeResponse.Type == "content_block_start" {
		if claudeResponse.ContentBlock != nil {
			// 如果是文本块，尽可能发送首段文本（若存在）
			if claudeResponse.ContentBlock.Type == "text" && claudeResponse.ContentBlock.Text != nil {
				choice.Delta.SetContentString(*claudeResponse.ContentBlock.Text)
			}
			if claudeResponse.ContentBlock.Type == "tool_use" {
				tools = append(tools, dto.ToolCallResponse{
					Index: common.GetPointer(claudeInfo.toolCallIndex(blockIdx)),
					ID:    claudeResponse.ContentBlock.Id,
					Type:  "function",
					Function: dto.FunctionResponse{
						Name:      claudeResponse.ContentBlock.Name,
						Arguments: "",
					},
				})
			}
		} else {
			return nil
		}
	} else if claudeResponse.Type == "content_block_delta" {
		if claudeResponse.Delta != nil {
			choice.Delta.Content = claudeResponse.Delta.Text
			switch claudeResponse.Delta.Type {
			case "input_json_delta":
				tools = append(tools, dto.ToolCallResponse{
					Type:  "function",
					Index: common.GetPointer(claudeInfo.toolCallIndex(blockIdx)),
					Function: dto.FunctionResponse{
						Arguments: *claudeResponse.Delta.PartialJson,
					},
				})
			case "signature_delta":
				// 加密的不处理
				signatureContent := "\n"
				choice.Delta.ReasoningContent = &signatureContent
			case "thinking_delta":
				choice.Delta.ReasoningContent = claudeResponse.Delta.Thinking
			}
		}
	} else if claudeResponse.Type == "message_delta" {
		if claudeResponse.Delta != nil && claudeResponse.Delta.StopReason != nil {
			finishReason := stopReasonClaude2OpenAI(*claudeResponse.Delta.StopReason)
			if finishReason != "null" {
				choice.FinishReason = &finishReason
			}
		}
		//claudeUsage = &claudeResponse.Usage
	} else if claudeResponse.Type == "message_stop" {
		return nil
	} else {
		return nil
	}
	if len(tools) > 0 {
		choice.Delta.Content = nil // compatible with other OpenAI derivative applications, like LobeOpenAICompatibleFactory ...
		choice.Delta.ToolCalls = tools
	}
	response.Choices = append(response.Choices, choice)

	return &response
}

func StreamResponseClaude2Responses(claudeResponse *dto.ClaudeResponse, claudeInfo *ClaudeResponseInfo) *dto.ResponsesStreamResponse {
	if claudeInfo == nil {
		claudeInfo = &ClaudeResponseInfo{}
	}
	blockIdx := 0
	if claudeResponse.Index != nil {
		blockIdx = *claudeResponse.Index
	}

	switch claudeResponse.Type {
	case "message_start":
		if claudeResponse.Message != nil {
			claudeInfo.ResponseId = claudeResponse.Message.Id
			claudeInfo.Model = claudeResponse.Message.Model
		}
		return &dto.ResponsesStreamResponse{
			Type: "response.created",
			Response: &dto.OpenAIResponsesResponse{
				ID:        claudeInfo.ResponseId,
				Object:    "response",
				CreatedAt: int(claudeInfo.Created),
				Status:    "in_progress",
				Model:     claudeInfo.Model,
			},
		}
	case "content_block_start":
		if claudeResponse.ContentBlock == nil {
			return nil
		}
		switch claudeResponse.ContentBlock.Type {
		case "text":
			return &dto.ResponsesStreamResponse{
				Type: "response.output_item.added",
				Item: &dto.ResponsesOutput{
					Type:   "message",
					ID:     responsesOutputItemID("msg", claudeInfo.ResponseId, blockIdx),
					Status: "in_progress",
					Role:   "assistant",
					Content: []dto.ResponsesOutputContent{
						{
							Type: "output_text",
							Text: "",
						},
					},
				},
				OutputIndex: common.GetPointer(blockIdx),
			}
		case "tool_use":
			callID := strings.TrimSpace(claudeResponse.ContentBlock.Id)
			if callID == "" {
				callID = responsesOutputItemID("call", claudeInfo.ResponseId, blockIdx)
			}
			itemID := responsesOutputItemID("fc", callID, blockIdx)
			claudeInfo.rememberToolCall(blockIdx, itemID, callID, claudeResponse.ContentBlock.Name)
			return &dto.ResponsesStreamResponse{
				Type: "response.output_item.added",
				Item: &dto.ResponsesOutput{
					Type:      "function_call",
					ID:        itemID,
					Status:    "in_progress",
					CallId:    callID,
					Name:      claudeResponse.ContentBlock.Name,
					Arguments: json.RawMessage("{}"),
				},
				OutputIndex: common.GetPointer(claudeInfo.toolCallIndex(blockIdx)),
			}
		}
	case "content_block_delta":
		if claudeResponse.Delta == nil {
			return nil
		}
		switch claudeResponse.Delta.Type {
		case "text_delta":
			if claudeResponse.Delta.Text == nil {
				return nil
			}
			return &dto.ResponsesStreamResponse{
				Type:         "response.output_text.delta",
				Delta:        *claudeResponse.Delta.Text,
				OutputIndex:  common.GetPointer(blockIdx),
				ContentIndex: common.GetPointer(0),
			}
		case "thinking_delta":
			if claudeResponse.Delta.Thinking == nil {
				return nil
			}
			return &dto.ResponsesStreamResponse{
				Type:         "response.reasoning_summary_text.delta",
				Delta:        *claudeResponse.Delta.Thinking,
				OutputIndex:  common.GetPointer(blockIdx),
				ContentIndex: common.GetPointer(0),
			}
		case "input_json_delta":
			if claudeResponse.Delta.PartialJson == nil {
				return nil
			}
			itemID := claudeInfo.toolItemID(blockIdx)
			claudeInfo.appendToolArgs(blockIdx, *claudeResponse.Delta.PartialJson)
			return &dto.ResponsesStreamResponse{
				Type:        "response.function_call_arguments.delta",
				Delta:       *claudeResponse.Delta.PartialJson,
				OutputIndex: common.GetPointer(claudeInfo.toolCallIndex(blockIdx)),
				ItemID:      itemID,
			}
		}
	case "content_block_stop":
		callID := ""
		if claudeInfo.ToolCallIDMap != nil {
			callID = claudeInfo.ToolCallIDMap[blockIdx]
		}
		if callID == "" {
			return nil
		}
		args := "{}"
		if claudeInfo.ToolArgsMap != nil {
			args = strings.TrimSpace(claudeInfo.ToolArgsMap[blockIdx])
			if args == "" {
				args = "{}"
			}
		}
		return &dto.ResponsesStreamResponse{
			Type: dto.ResponsesOutputTypeItemDone,
			Item: &dto.ResponsesOutput{
				Type:      "function_call",
				ID:        claudeInfo.toolItemID(blockIdx),
				Status:    "completed",
				CallId:    callID,
				Name:      claudeInfo.ToolNameMap[blockIdx],
				Arguments: responsesJSONRawArguments(args),
			},
			OutputIndex: common.GetPointer(claudeInfo.toolCallIndex(blockIdx)),
		}
	case "message_delta":
		return nil
	case "message_stop":
		return nil
	}
	return nil
}

func responsesOutputItemID(prefix string, responseID string, index int) string {
	responseID = strings.TrimSpace(responseID)
	if responseID == "" {
		return fmt.Sprintf("%s_%d", prefix, index)
	}
	responseID = strings.TrimPrefix(responseID, "msg_")
	responseID = strings.TrimPrefix(responseID, "resp_")
	return fmt.Sprintf("%s_%s_%d", prefix, responseID, index)
}

func sendResponsesStreamObject(c *gin.Context, streamResponse *dto.ResponsesStreamResponse) *types.NewAPIError {
	if streamResponse == nil {
		return nil
	}
	body, err := common.Marshal(streamResponse)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	helper.ResponseChunkData(c, *streamResponse, string(body))
	return nil
}

func responsesJSONRawArguments(args string) json.RawMessage {
	args = strings.TrimSpace(args)
	if args == "" {
		return json.RawMessage("{}")
	}
	if json.Valid([]byte(args)) {
		return json.RawMessage(args)
	}
	body, err := common.Marshal(args)
	if err != nil {
		return json.RawMessage("{}")
	}
	return body
}

func responsesOutputFromClaudeInfo(claudeInfo *ClaudeResponseInfo) []dto.ResponsesOutput {
	if claudeInfo == nil {
		return nil
	}
	outputs := make([]dto.ResponsesOutput, 0, 1+len(claudeInfo.ToolCallIDMap))
	if text := strings.TrimSpace(claudeInfo.ResponseText.String()); text != "" {
		outputs = append(outputs, dto.ResponsesOutput{
			Type:   "message",
			ID:     responsesOutputItemID("msg", claudeInfo.ResponseId, len(outputs)),
			Status: "completed",
			Role:   "assistant",
			Content: []dto.ResponsesOutputContent{
				{
					Type: "output_text",
					Text: claudeInfo.ResponseText.String(),
				},
			},
		})
	}
	for blockIndex, callID := range claudeInfo.ToolCallIDMap {
		callID = strings.TrimSpace(callID)
		if callID == "" {
			continue
		}
		args := "{}"
		if claudeInfo.ToolArgsMap != nil {
			args = strings.TrimSpace(claudeInfo.ToolArgsMap[blockIndex])
			if args == "" {
				args = "{}"
			}
		}
		outputs = append(outputs, dto.ResponsesOutput{
			Type:      "function_call",
			ID:        claudeInfo.toolItemID(blockIndex),
			Status:    "completed",
			CallId:    callID,
			Name:      claudeInfo.ToolNameMap[blockIndex],
			Arguments: responsesJSONRawArguments(args),
		})
	}
	return outputs
}

func completedResponsesStreamResponse(info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo) *dto.ResponsesStreamResponse {
	if claudeInfo == nil {
		return nil
	}
	model := claudeInfo.Model
	if model == "" && info != nil {
		model = info.UpstreamModelName
	}
	usage := buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage)
	response := &dto.OpenAIResponsesResponse{
		ID:                claudeInfo.ResponseId,
		Object:            "response",
		CreatedAt:         int(claudeInfo.Created),
		Status:            "completed",
		Model:             model,
		Output:            responsesOutputFromClaudeInfo(claudeInfo),
		ParallelToolCalls: true,
		ToolChoice:        "auto",
		Usage:             &usage,
	}
	if reasoning := strings.TrimSpace(claudeInfo.ReasoningText.String()); reasoning != "" {
		response.Reasoning = &dto.Reasoning{Summary: reasoning}
	}
	return &dto.ResponsesStreamResponse{
		Type:     "response.completed",
		Response: response,
	}
}

func ResponseClaude2OpenAI(claudeResponse *dto.ClaudeResponse) *dto.OpenAITextResponse {
	choices := make([]dto.OpenAITextResponseChoice, 0)
	fullTextResponse := dto.OpenAITextResponse{
		Id:      fmt.Sprintf("chatcmpl-%s", common.GetUUID()),
		Object:  "chat.completion",
		Created: common.GetTimestamp(),
	}
	var responseText string
	var responseThinking string
	if len(claudeResponse.Content) > 0 {
		responseText = claudeResponse.Content[0].GetText()
		if claudeResponse.Content[0].Thinking != nil {
			responseThinking = *claudeResponse.Content[0].Thinking
		}
	}
	tools := make([]dto.ToolCallResponse, 0)
	thinkingContent := ""

	fullTextResponse.Id = claudeResponse.Id
	for _, message := range claudeResponse.Content {
		switch message.Type {
		case "tool_use":
			args, _ := json.Marshal(message.Input)
			tools = append(tools, dto.ToolCallResponse{
				ID:   message.Id,
				Type: "function", // compatible with other OpenAI derivative applications
				Function: dto.FunctionResponse{
					Name:      message.Name,
					Arguments: string(args),
				},
			})
		case "thinking":
			// 加密的不管， 只输出明文的推理过程
			if message.Thinking != nil {
				thinkingContent = *message.Thinking
			}
		case "text":
			responseText = message.GetText()
		}
	}
	choice := dto.OpenAITextResponseChoice{
		Index: 0,
		Message: dto.Message{
			Role: "assistant",
		},
		FinishReason: stopReasonClaude2OpenAI(claudeResponse.StopReason),
	}
	choice.SetStringContent(responseText)
	if len(responseThinking) > 0 {
		choice.ReasoningContent = &responseThinking
	}
	if len(tools) > 0 {
		choice.Message.SetToolCalls(tools)
	}
	if thinkingContent != "" {
		choice.Message.ReasoningContent = &thinkingContent
	}
	fullTextResponse.Model = claudeResponse.Model
	choices = append(choices, choice)
	fullTextResponse.Choices = choices
	return &fullTextResponse
}

type ClaudeResponseInfo struct {
	ResponseId      string
	Created         int64
	Model           string
	ResponseText    strings.Builder
	ReasoningText   strings.Builder
	Usage           *dto.Usage
	Done            bool
	HasUsableOutput bool
	ToolIndexMap    map[int]int
	ToolItemIDMap   map[int]string
	ToolCallIDMap   map[int]string
	ToolNameMap     map[int]string
	ToolArgsMap     map[int]string
}

func (info *ClaudeResponseInfo) toolCallIndex(blockIndex int) int {
	if info.ToolIndexMap == nil {
		info.ToolIndexMap = make(map[int]int)
	}
	if idx, ok := info.ToolIndexMap[blockIndex]; ok {
		return idx
	}
	idx := len(info.ToolIndexMap)
	info.ToolIndexMap[blockIndex] = idx
	return idx
}

func (info *ClaudeResponseInfo) toolItemID(blockIndex int) string {
	if info.ToolItemIDMap == nil {
		info.ToolItemIDMap = make(map[int]string)
	}
	if itemID, ok := info.ToolItemIDMap[blockIndex]; ok {
		return itemID
	}
	itemID := responsesOutputItemID("fc", info.ResponseId, blockIndex)
	info.ToolItemIDMap[blockIndex] = itemID
	return itemID
}

func (info *ClaudeResponseInfo) rememberToolCall(blockIndex int, itemID string, callID string, name string) {
	if itemID != "" {
		if info.ToolItemIDMap == nil {
			info.ToolItemIDMap = make(map[int]string)
		}
		info.ToolItemIDMap[blockIndex] = itemID
	}
	if callID != "" {
		if info.ToolCallIDMap == nil {
			info.ToolCallIDMap = make(map[int]string)
		}
		info.ToolCallIDMap[blockIndex] = callID
	}
	if name != "" {
		if info.ToolNameMap == nil {
			info.ToolNameMap = make(map[int]string)
		}
		info.ToolNameMap[blockIndex] = name
	}
}

func (info *ClaudeResponseInfo) appendToolArgs(blockIndex int, delta string) string {
	if info.ToolArgsMap == nil {
		info.ToolArgsMap = make(map[int]string)
	}
	info.ToolArgsMap[blockIndex] += delta
	return info.ToolArgsMap[blockIndex]
}

func cacheCreationTokensForOpenAIUsage(usage *dto.Usage) int {
	if usage == nil {
		return 0
	}
	splitCacheCreationTokens := usage.ClaudeCacheCreation5mTokens + usage.ClaudeCacheCreation1hTokens
	if splitCacheCreationTokens == 0 {
		return usage.PromptTokensDetails.CachedCreationTokens
	}
	if usage.PromptTokensDetails.CachedCreationTokens > splitCacheCreationTokens {
		return usage.PromptTokensDetails.CachedCreationTokens
	}
	return splitCacheCreationTokens
}

func buildOpenAIStyleUsageFromClaudeUsage(usage *dto.Usage) dto.Usage {
	if usage == nil {
		return dto.Usage{}
	}
	clone := *usage
	clone.ClaudeCacheCreation5mTokens, clone.ClaudeCacheCreation1hTokens = service.NormalizeCacheCreationSplit(
		usage.PromptTokensDetails.CachedCreationTokens,
		usage.ClaudeCacheCreation5mTokens,
		usage.ClaudeCacheCreation1hTokens,
	)
	cacheCreationTokens := cacheCreationTokensForOpenAIUsage(usage)
	totalInputTokens := usage.PromptTokens + usage.PromptTokensDetails.CachedTokens + cacheCreationTokens
	clone.PromptTokens = totalInputTokens
	clone.InputTokens = totalInputTokens
	clone.TotalTokens = totalInputTokens + usage.CompletionTokens
	return clone
}

func buildMessageDeltaPatchUsage(claudeResponse *dto.ClaudeResponse, claudeInfo *ClaudeResponseInfo) *dto.ClaudeUsage {
	usage := &dto.ClaudeUsage{}
	if claudeResponse != nil && claudeResponse.Usage != nil {
		*usage = *claudeResponse.Usage
	}
	if claudeInfo == nil || claudeInfo.Usage == nil {
		return usage
	}
	if usage.InputTokens == 0 && claudeInfo.Usage.PromptTokens > 0 {
		usage.InputTokens = claudeInfo.Usage.PromptTokens
	}
	if usage.CacheReadInputTokens == 0 && claudeInfo.Usage.PromptTokensDetails.CachedTokens > 0 {
		usage.CacheReadInputTokens = claudeInfo.Usage.PromptTokensDetails.CachedTokens
	}
	if usage.CacheCreationInputTokens == 0 && claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens > 0 {
		usage.CacheCreationInputTokens = claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens
	}
	cacheCreation5m := 0
	cacheCreation1h := 0
	if usage.CacheCreation != nil {
		cacheCreation5m = usage.CacheCreation.Ephemeral5mInputTokens
		cacheCreation1h = usage.CacheCreation.Ephemeral1hInputTokens
	} else {
		cacheCreation5m = claudeInfo.Usage.ClaudeCacheCreation5mTokens
		cacheCreation1h = claudeInfo.Usage.ClaudeCacheCreation1hTokens
	}
	cacheCreation5m, cacheCreation1h = service.NormalizeCacheCreationSplit(
		usage.CacheCreationInputTokens,
		cacheCreation5m,
		cacheCreation1h,
	)
	if usage.CacheCreation == nil && (cacheCreation5m > 0 || cacheCreation1h > 0) {
		usage.CacheCreation = &dto.ClaudeCacheCreationUsage{}
	}
	if usage.CacheCreation != nil {
		usage.CacheCreation.Ephemeral5mInputTokens = cacheCreation5m
		usage.CacheCreation.Ephemeral1hInputTokens = cacheCreation1h
	}
	return usage
}

func setMessageDeltaUsageInt(data string, path string, localValue int) string {
	if localValue <= 0 {
		return data
	}
	upstreamValue := gjson.Get(data, path)
	if upstreamValue.Exists() && upstreamValue.Int() > 0 {
		return data
	}
	patchedData, err := sjson.Set(data, path, localValue)
	if err != nil {
		return data
	}
	return patchedData
}

func patchClaudeMessageDeltaUsageData(data string, usage *dto.ClaudeUsage) string {
	if data == "" || usage == nil {
		return data
	}
	data = setMessageDeltaUsageInt(data, "usage.input_tokens", usage.InputTokens)
	data = setMessageDeltaUsageInt(data, "usage.cache_read_input_tokens", usage.CacheReadInputTokens)
	data = setMessageDeltaUsageInt(data, "usage.cache_creation_input_tokens", usage.CacheCreationInputTokens)
	if usage.CacheCreation != nil {
		data = setMessageDeltaUsageInt(data, "usage.cache_creation.ephemeral_5m_input_tokens", usage.CacheCreation.Ephemeral5mInputTokens)
		data = setMessageDeltaUsageInt(data, "usage.cache_creation.ephemeral_1h_input_tokens", usage.CacheCreation.Ephemeral1hInputTokens)
	}
	return data
}

func FormatClaudeResponseInfo(claudeResponse *dto.ClaudeResponse, oaiResponse *dto.ChatCompletionsStreamResponse, claudeInfo *ClaudeResponseInfo) bool {
	if claudeInfo == nil {
		return false
	}
	if claudeInfo.Usage == nil {
		claudeInfo.Usage = &dto.Usage{}
	}
	if claudeResponse.Type == "message_start" {
		if claudeResponse.Message != nil {
			claudeInfo.ResponseId = claudeResponse.Message.Id
			claudeInfo.Model = claudeResponse.Message.Model
		}

		// message_start, 获取usage
		if claudeResponse.Message != nil && claudeResponse.Message.Usage != nil {
			claudeInfo.Usage.PromptTokens = claudeResponse.Message.Usage.InputTokens
			claudeInfo.Usage.PromptTokensDetails.CachedTokens = claudeResponse.Message.Usage.CacheReadInputTokens
			claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = claudeResponse.Message.Usage.CacheCreationInputTokens
			claudeInfo.Usage.ClaudeCacheCreation5mTokens = claudeResponse.Message.Usage.GetCacheCreation5mTokens()
			claudeInfo.Usage.ClaudeCacheCreation1hTokens = claudeResponse.Message.Usage.GetCacheCreation1hTokens()
			claudeInfo.Usage.CompletionTokens = claudeResponse.Message.Usage.OutputTokens
		}
	} else if claudeResponse.Type == "content_block_delta" {
		if claudeResponse.Delta != nil {
			if claudeResponse.Delta.Text != nil {
				claudeInfo.ResponseText.WriteString(*claudeResponse.Delta.Text)
				if *claudeResponse.Delta.Text != "" {
					claudeInfo.HasUsableOutput = true
				}
			}
			if claudeResponse.Delta.Thinking != nil {
				claudeInfo.ReasoningText.WriteString(*claudeResponse.Delta.Thinking)
				if strings.TrimSpace(*claudeResponse.Delta.Thinking) != "" {
					claudeInfo.HasUsableOutput = true
				}
			}
		}
	} else if claudeResponse.Type == "content_block_start" {
		if claudeResponse.ContentBlock != nil {
			switch claudeResponse.ContentBlock.Type {
			case "tool_use", "image", "document":
				claudeInfo.HasUsableOutput = true
			}
		}
	} else if claudeResponse.Type == "message_delta" {
		// 最终的usage获取
		if claudeResponse.Usage != nil {
			if claudeResponse.Usage.InputTokens > 0 {
				// 不叠加，只取最新的
				claudeInfo.Usage.PromptTokens = claudeResponse.Usage.InputTokens
			}
			if claudeResponse.Usage.CacheReadInputTokens > 0 {
				claudeInfo.Usage.PromptTokensDetails.CachedTokens = claudeResponse.Usage.CacheReadInputTokens
			}
			if claudeResponse.Usage.CacheCreationInputTokens > 0 {
				claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = claudeResponse.Usage.CacheCreationInputTokens
			}
			if cacheCreation5m := claudeResponse.Usage.GetCacheCreation5mTokens(); cacheCreation5m > 0 {
				claudeInfo.Usage.ClaudeCacheCreation5mTokens = cacheCreation5m
			}
			if cacheCreation1h := claudeResponse.Usage.GetCacheCreation1hTokens(); cacheCreation1h > 0 {
				claudeInfo.Usage.ClaudeCacheCreation1hTokens = cacheCreation1h
			}
			if claudeResponse.Usage.OutputTokens > 0 {
				claudeInfo.Usage.CompletionTokens = claudeResponse.Usage.OutputTokens
			}
			claudeInfo.Usage.TotalTokens = claudeInfo.Usage.PromptTokens + claudeInfo.Usage.CompletionTokens
		}

		// 判断是否完整
		claudeInfo.Done = true
	} else {
		return false
	}
	if oaiResponse != nil {
		oaiResponse.Id = claudeInfo.ResponseId
		oaiResponse.Created = claudeInfo.Created
		oaiResponse.Model = claudeInfo.Model
	}
	return true
}

func HandleStreamResponseData(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, data string) *types.NewAPIError {
	var claudeResponse dto.ClaudeResponse
	err := common.UnmarshalJsonStr(data, &claudeResponse)
	if err != nil {
		common.SysLog("error unmarshalling stream response: " + err.Error())
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return types.WithClaudeError(*claudeError, http.StatusInternalServerError)
	}
	if claudeResponse.StopReason != "" {
		maybeMarkClaudeRefusal(c, claudeResponse.StopReason)
	}
	if claudeResponse.Delta != nil && claudeResponse.Delta.StopReason != nil {
		maybeMarkClaudeRefusal(c, *claudeResponse.Delta.StopReason)
	}
	if info.RelayFormat == types.RelayFormatClaude {
		FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo)
		if claudeInfo.Done {
			info.StreamCompleted = true
		}

		if claudeResponse.Type == "message_start" {
			// message_start, 获取usage
			if claudeResponse.Message != nil {
				info.UpstreamModelName = claudeResponse.Message.Model
			}
		} else if claudeResponse.Type == "message_delta" {
			data = patchClaudeMessageDeltaUsageData(data, buildMessageDeltaPatchUsage(&claudeResponse, claudeInfo))
		}
		helper.ClaudeChunkData(c, claudeResponse, data)
	} else if info.RelayFormat == types.RelayFormatOpenAI {
		response := StreamResponseClaude2OpenAI(&claudeResponse, claudeInfo)

		if !FormatClaudeResponseInfo(&claudeResponse, response, claudeInfo) {
			return nil
		}
		if claudeInfo.Done {
			info.StreamCompleted = true
		}

		err = helper.ObjectData(c, response)
		if err != nil {
			logger.LogError(c, "send_stream_response_failed: "+err.Error())
		}
	} else if info.RelayFormat == types.RelayFormatOpenAIResponses {
		response := StreamResponseClaude2Responses(&claudeResponse, claudeInfo)

		formatted := FormatClaudeResponseInfo(&claudeResponse, nil, claudeInfo)
		if !formatted && response == nil {
			return nil
		}
		if claudeInfo.Done {
			info.StreamCompleted = true
		}

		if err := sendResponsesStreamObject(c, response); err != nil {
			return err
		}
	}
	return nil
}

func HandleStreamFinalResponse(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo) {
	if claudeInfo.Usage.PromptTokens == 0 {
		//上游出错
	}
	if claudeInfo.Usage.CompletionTokens == 0 || !claudeInfo.Done {
		if common.DebugEnabled {
			common.SysLog("claude response usage is not complete, maybe upstream error")
		}
		// 只补缺失字段，避免覆盖 message_start 中已拿到的 cache 计费信息。
		fallback := service.ResponseText2Usage(c, claudeInfo.ResponseText.String()+claudeInfo.ReasoningText.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		if claudeInfo.Usage.CompletionTokens == 0 ||
			(!claudeInfo.Done && fallback.CompletionTokens > claudeInfo.Usage.CompletionTokens) {
			claudeInfo.Usage.CompletionTokens = fallback.CompletionTokens
		}
		if claudeInfo.Usage.PromptTokens == 0 {
			claudeInfo.Usage.PromptTokens = fallback.PromptTokens
		}
		claudeInfo.Usage.TotalTokens = claudeInfo.Usage.PromptTokens + claudeInfo.Usage.CompletionTokens
	}
	if service.UsageTotalTokens(claudeInfo.Usage) > 0 {
		info.StreamBillableUsage = true
	}

	if info.RelayFormat == types.RelayFormatClaude {
		//
	} else if info.RelayFormat == types.RelayFormatOpenAI {
		if info.ShouldIncludeUsage {
			response := helper.GenerateFinalUsageResponse(claudeInfo.ResponseId, claudeInfo.Created, info.UpstreamModelName, buildOpenAIStyleUsageFromClaudeUsage(claudeInfo.Usage))
			err := helper.ObjectData(c, response)
			if err != nil {
				common.SysLog("send final response failed: " + err.Error())
			}
		}
		helper.Done(c)
	} else if info.RelayFormat == types.RelayFormatOpenAIResponses {
		if err := sendResponsesStreamObject(c, completedResponsesStreamResponse(info, claudeInfo)); err != nil {
			common.SysLog("send final responses response failed: " + err.Error())
		}
		helper.Done(c)
	}
}

func ClaudeStreamHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	claudeInfo := &ClaudeResponseInfo{
		ResponseId:   helper.GetResponseID(c),
		Created:      common.GetTimestamp(),
		Model:        info.UpstreamModelName,
		ResponseText: strings.Builder{},
		Usage:        &dto.Usage{},
	}
	var err *types.NewAPIError
	helper.StreamScannerHandler(c, resp, info, func(data string) bool {
		err = HandleStreamResponseData(c, info, claudeInfo, data)
		if err != nil {
			return false
		}
		return true
	})
	if timeoutErr := service.BuildStreamFirstEventTimeoutError(c, info); timeoutErr != nil {
		return nil, timeoutErr
	}
	if err != nil {
		return nil, err
	}

	hasUsableOutput := claudeInfo.HasUsableOutput
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, hasUsableOutput)
	if !claudeInfo.Done {
		if readErr := service.BuildStreamUpstreamReadError(c, info, hasUsableOutput); readErr != nil {
			return nil, readErr
		}
		if incompleteErr := service.BuildIncompleteStreamError(c, info, hasUsableOutput, "claude stream ended before message_stop"); incompleteErr != nil {
			return nil, incompleteErr
		}
	}

	// 空响应检测：如果没有收到任何 SSE data 事件，说明上游返回了空流（可能是上游超时）
	if info.ReceivedResponseCount == 0 {
		return claudeInfo.Usage, types.NewOpenAIError(fmt.Errorf("empty stream response from upstream (no data events received)"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
	}

	HandleStreamFinalResponse(c, info, claudeInfo)

	if retryErr := service.BuildSubrouterClaudeStreamRetryError(c, info, claudeInfo.Usage); retryErr != nil {
		return nil, retryErr
	}

	return claudeInfo.Usage, nil
}

func HandleClaudeResponseData(c *gin.Context, info *relaycommon.RelayInfo, claudeInfo *ClaudeResponseInfo, httpResp *http.Response, data []byte) *types.NewAPIError {
	var claudeResponse dto.ClaudeResponse
	err := common.Unmarshal(data, &claudeResponse)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if claudeError := claudeResponse.GetClaudeError(); claudeError != nil && claudeError.Type != "" {
		return types.WithClaudeError(*claudeError, http.StatusInternalServerError)
	}
	maybeMarkClaudeRefusal(c, claudeResponse.StopReason)
	if claudeInfo.Usage == nil {
		claudeInfo.Usage = &dto.Usage{}
	}

	// 空响应检测：如果上游返回无 content 且无 usage，说明上游可能超时或异常
	if len(claudeResponse.Content) == 0 && claudeResponse.Usage == nil {
		return types.NewOpenAIError(fmt.Errorf("empty response from upstream (no content and no usage)"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
	}

	hasThinkingOutput := false
	for _, message := range claudeResponse.Content {
		if strings.TrimSpace(message.GetText()) != "" {
			hasThinkingOutput = true
			break
		}
		if message.Thinking != nil && strings.TrimSpace(*message.Thinking) != "" {
			hasThinkingOutput = true
			break
		}
	}

	// 空输出检测：上游返回了 usage（有 prompt tokens）但没有实际输出内容
	if len(claudeResponse.Content) == 0 && claudeResponse.Usage != nil && claudeResponse.Usage.OutputTokens == 0 && !hasThinkingOutput {
		claudeInfo.Usage.PromptTokens = claudeResponse.Usage.InputTokens
		claudeInfo.Usage.PromptTokensDetails.CachedTokens = claudeResponse.Usage.CacheReadInputTokens
		claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = claudeResponse.Usage.CacheCreationInputTokens
		return types.NewOpenAIError(fmt.Errorf("empty response from upstream (has usage but no output content)"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
	}

	if claudeResponse.Usage != nil {
		claudeInfo.Usage.PromptTokens = claudeResponse.Usage.InputTokens
		claudeInfo.Usage.CompletionTokens = claudeResponse.Usage.OutputTokens
		claudeInfo.Usage.TotalTokens = claudeResponse.Usage.InputTokens + claudeResponse.Usage.OutputTokens
		claudeInfo.Usage.PromptTokensDetails.CachedTokens = claudeResponse.Usage.CacheReadInputTokens
		claudeInfo.Usage.PromptTokensDetails.CachedCreationTokens = claudeResponse.Usage.CacheCreationInputTokens
		claudeInfo.Usage.ClaudeCacheCreation5mTokens = claudeResponse.Usage.GetCacheCreation5mTokens()
		claudeInfo.Usage.ClaudeCacheCreation1hTokens = claudeResponse.Usage.GetCacheCreation1hTokens()
	}
	var responseData []byte
	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		openaiResponse := ResponseClaude2OpenAI(&claudeResponse)
		openaiResponse.Usage = *claudeInfo.Usage
		responseData, err = json.Marshal(openaiResponse)
		if err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
	case types.RelayFormatOpenAIResponses:
		openaiResponse := ResponseClaude2OpenAI(&claudeResponse)
		openaiResponse.Usage = *claudeInfo.Usage
		responsesResponse, _, err := service.ChatCompletionsResponseToResponsesResponse(openaiResponse)
		if err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseData, err = json.Marshal(responsesResponse)
		if err != nil {
			return types.NewError(err, types.ErrorCodeBadResponseBody)
		}
	case types.RelayFormatClaude:
		responseData = data
	}

	if claudeResponse.Usage != nil && claudeResponse.Usage.ServerToolUse != nil && claudeResponse.Usage.ServerToolUse.WebSearchRequests > 0 {
		c.Set("claude_web_search_requests", claudeResponse.Usage.ServerToolUse.WebSearchRequests)
	}

	if hasThinkingOutput {
		claudeInfo.HasUsableOutput = true
	}

	service.IOCopyBytesGracefully(c, httpResp, responseData)
	return nil
}

func ClaudeHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	claudeInfo := &ClaudeResponseInfo{
		ResponseId:   helper.GetResponseID(c),
		Created:      common.GetTimestamp(),
		Model:        info.UpstreamModelName,
		ResponseText: strings.Builder{},
		Usage:        &dto.Usage{},
	}
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if common.DebugEnabled {
		println("responseBody: ", common.LocalLogPreview(string(responseBody)))
	}
	handleErr := HandleClaudeResponseData(c, info, claudeInfo, resp, responseBody)
	if handleErr != nil {
		return nil, handleErr
	}

	hasUsableOutput := claudeInfo.HasUsableOutput || claudeInfo.Usage.CompletionTokens > 0
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, hasUsableOutput)

	return claudeInfo.Usage, nil
}

func mapToolChoice(toolChoice any, parallelToolCalls *bool) *dto.ClaudeToolChoice {
	var claudeToolChoice *dto.ClaudeToolChoice

	// 处理 tool_choice 字符串值
	if toolChoiceStr, ok := toolChoice.(string); ok {
		switch toolChoiceStr {
		case "auto":
			claudeToolChoice = &dto.ClaudeToolChoice{
				Type: "auto",
			}
		case "required":
			claudeToolChoice = &dto.ClaudeToolChoice{
				Type: "any",
			}
		case "none":
			claudeToolChoice = &dto.ClaudeToolChoice{
				Type: "none",
			}
		}
	} else if toolChoiceMap, ok := toolChoice.(map[string]interface{}); ok {
		// 处理 tool_choice 对象值
		if function, ok := toolChoiceMap["function"].(map[string]interface{}); ok {
			if toolName, ok := function["name"].(string); ok {
				claudeToolChoice = &dto.ClaudeToolChoice{
					Type: "tool",
					Name: toolName,
				}
			}
		}
	}

	// 处理 parallel_tool_calls
	if parallelToolCalls != nil {
		if claudeToolChoice == nil {
			// 如果没有 tool_choice，但有 parallel_tool_calls，创建默认的 auto 类型
			claudeToolChoice = &dto.ClaudeToolChoice{
				Type: "auto",
			}
		}

		// Anthropic schema: tool_choice.type=none does not accept extra fields.
		// When tools are disabled, parallel_tool_calls is irrelevant, so we drop it.
		if claudeToolChoice.Type != "none" {
			// 如果 parallel_tool_calls 为 true，则 disable_parallel_tool_use 为 false
			claudeToolChoice.DisableParallelToolUse = !*parallelToolCalls
		}
	}

	return claudeToolChoice
}
