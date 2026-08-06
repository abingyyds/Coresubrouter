package openai

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/logger"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/helper"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

var codexResponsesResponseHeaders = []string{
	"OpenAI-Model",
	"X-Codex-Turn-State",
	"X-Models-Etag",
	"X-Reasoning-Included",
	"X-Request-Id",
}

func passthroughCodexResponsesResponseHeaders(c *gin.Context, resp *http.Response) {
	if c == nil || c.Writer == nil || resp == nil {
		return
	}
	for _, name := range codexResponsesResponseHeaders {
		values := resp.Header.Values(name)
		if len(values) == 0 {
			continue
		}
		c.Writer.Header().Del(name)
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				continue
			}
			c.Writer.Header().Add(name, value)
		}
	}
}

func rememberResponsesOutputItemID(c *gin.Context, itemID string) {
	if c == nil {
		return
	}
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return
	}
	itemIDs, _ := common.GetContextKeyType[[]string](c, constant.ContextKeyOpenAIResponseItemIds)
	for _, existing := range itemIDs {
		if existing == itemID {
			return
		}
	}
	itemIDs = append(itemIDs, itemID)
	common.SetContextKey(c, constant.ContextKeyOpenAIResponseItemIds, itemIDs)
}

func rememberResponsesOutputIdentity(c *gin.Context, response *dto.OpenAIResponsesResponse) {
	if response == nil {
		return
	}
	if response.ID != "" {
		common.SetContextKey(c, constant.ContextKeyOpenAIResponseId, response.ID)
	}
	for i := range response.Output {
		rememberResponsesOutputItemID(c, response.Output[i].ID)
	}
}

func OaiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)
	passthroughCodexResponsesResponseHeaders(c, resp)

	// read response body
	var responsesResponse dto.OpenAIResponsesResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	err = common.Unmarshal(responseBody, &responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := responsesResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}
	responseBody, err = normalizeResponsesResponseArgumentsJSON(responseBody)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}
	rememberResponsesOutputIdentity(c, &responsesResponse)

	if responsesResponse.HasImageGenerationCall() && !responsesResponse.HasCompleteImageGenerationResults() {
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, types.NewOpenAIError(
			fmt.Errorf("image generation response did not contain a usable image result"),
			types.ErrorCodeEmptyResponse,
			http.StatusBadGateway,
			types.ErrOptionWithSkipRetry(),
		)
	}
	if responsesResponse.HasCompleteImageGenerationResults() {
		c.Set("image_generation_call", true)
		c.Set("image_generation_call_quality", responsesResponse.GetQuality())
		c.Set("image_generation_call_size", responsesResponse.GetSize())
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, true)
	}

	// 写入新的 response body
	if writeErr := service.IOCopyBytesGracefullyWithError(c, resp, responseBody); writeErr != nil {
		if responsesResponse.HasImageGenerationCall() {
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		}
		return nil, writeErr
	}

	// compute usage
	usage := dto.Usage{}
	if responsesResponse.Usage != nil {
		usage.PromptTokens = responsesResponse.Usage.InputTokens
		usage.CompletionTokens = responsesResponse.Usage.OutputTokens
		usage.TotalTokens = responsesResponse.Usage.TotalTokens
		usage.Cost = responsesResponse.Usage.Cost
		if responsesResponse.Usage.InputTokensDetails != nil {
			usage.PromptTokensDetails.CachedTokens = responsesResponse.Usage.InputTokensDetails.CachedTokens
			usage.PromptTokensDetails.CacheWriteTokens = responsesResponse.Usage.InputTokensDetails.CacheWriteTokens
		}
	}
	if assistantText, ok := service.ExtractSubrouterResponsesAssistantText(&responsesResponse); ok {
		service.RecordSubrouterResponsesTextContext(c, info, responsesResponse.ID, assistantText)
	}
	if info == nil || info.ResponsesUsageInfo == nil || info.ResponsesUsageInfo.BuiltInTools == nil {
		return &usage, nil
	}
	// 解析 Tools 用量
	for _, tool := range responsesResponse.Tools {
		buildToolinfo, ok := info.ResponsesUsageInfo.BuiltInTools[common.Interface2String(tool["type"])]
		if !ok || buildToolinfo == nil {
			logger.LogError(c, fmt.Sprintf("BuiltInTools not found for tool type: %v", tool["type"]))
			continue
		}
		buildToolinfo.CallCount++
	}
	return &usage, nil
}

func OaiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse)
	}

	defer service.CloseResponseBodyGracefully(resp)
	passthroughCodexResponsesResponseHeaders(c, resp)

	var usage = &dto.Usage{}
	var responseTextBuilder strings.Builder
	hasUsableOutput := false
	hasReasoningOutput := false
	reasoningSummaryTextByKey := make(map[string]string)
	outputTextByKey := make(map[string]string)
	sawNonTextOutput := false
	var completedResponse *dto.OpenAIResponsesResponse
	var streamErr *types.NewAPIError
	var downstreamWriteErr error
	var terminalEventObserved bool
	streamNormalizer := newResponsesStreamNormalizer()
	var bufferedEvents []dto.ResponsesStreamResponse
	var bufferedData []string
	bufferBeforeUsableOutput := info != nil && info.TokenGroup == "subrouter"

	flushBufferedEvents := func() bool {
		if len(bufferedData) == 0 {
			return true
		}
		for i, data := range bufferedData {
			if err := sendResponsesStreamData(c, bufferedEvents[i], data); err != nil {
				downstreamWriteErr = err
				if info != nil {
					info.StreamClientDisconnected = true
				}
				return false
			}
			if isResponsesTerminalEvent(bufferedEvents[i].Type) {
				common.SetContextKey(c, constant.ContextKeyResponsesTerminalEventSent, true)
			}
		}
		bufferedEvents = nil
		bufferedData = nil
		return true
	}

	sendOrBufferStreamData := func(streamResponse dto.ResponsesStreamResponse, data string) bool {
		if bufferBeforeUsableOutput {
			bufferedEvents = append(bufferedEvents, streamResponse)
			bufferedData = append(bufferedData, data)
			return true
		}
		if err := sendResponsesStreamData(c, streamResponse, data); err != nil {
			downstreamWriteErr = err
			if info != nil {
				info.StreamClientDisconnected = true
			}
			return false
		}
		if isResponsesTerminalEvent(streamResponse.Type) {
			common.SetContextKey(c, constant.ContextKeyResponsesTerminalEventSent, true)
		}
		return true
	}

	handleStreamEvent := func(streamResponse dto.ResponsesStreamResponse, data string) bool {
		if isResponsesTerminalEvent(streamResponse.Type) {
			terminalEventObserved = true
		}
		if isResponsesStreamErrorEvent(streamResponse) {
			willWriteErrorEvent := hasUsableOutput || !bufferBeforeUsableOutput
			streamErr = responsesStreamErrorToAPIError(streamResponse, willWriteErrorEvent)
			if willWriteErrorEvent {
				_ = sendOrBufferStreamData(streamResponse, data)
			}
			return false
		}
		if streamResponse.Type == "response.completed" && streamResponse.Response != nil &&
			streamResponse.Response.HasImageGenerationCall() &&
			!streamResponse.Response.HasCompleteImageGenerationResults() {
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
			streamErr = types.NewOpenAIError(
				fmt.Errorf("image generation response did not contain a usable image result"),
				types.ErrorCodeEmptyResponse,
				http.StatusBadGateway,
				types.ErrOptionWithSkipRetry(),
			)
			return false
		}
		if !sendOrBufferStreamData(streamResponse, data) {
			return false
		}
		rememberResponsesOutputIdentity(c, streamResponse.Response)
		if streamResponse.Item != nil {
			rememberResponsesOutputItemID(c, streamResponse.Item.ID)
		}
		rememberResponsesOutputItemID(c, streamResponse.ItemID)
		if reasoningText := strings.TrimSpace(responsesStreamReasoningText(streamResponse)); reasoningText != "" {
			hasUsableOutput = true
			bufferBeforeUsableOutput = false
			if !flushBufferedEvents() {
				return false
			}
			common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
			if streamResponse.Type == "response.completed" {
				if !hasReasoningOutput {
					responseTextBuilder.WriteString(reasoningText)
				}
			} else {
				responseTextBuilder.WriteString(reasoningText)
			}
			hasReasoningOutput = true
		}
		switch streamResponse.Type {
		case "response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
			key := responsesStreamIndexKey(strings.TrimSpace(streamResponse.ItemID), streamResponse.SummaryIndex)
			if key != "" && streamResponse.Part != nil && (streamResponse.Part.Type == "" || streamResponse.Part.Type == "summary_text") {
				prev := reasoningSummaryTextByKey[key]
				next := streamResponse.Part.Text
				if delta := strings.TrimSpace(stringDeltaFromPrefix(prev, next)); delta != "" {
					hasUsableOutput = true
					bufferBeforeUsableOutput = false
					if !flushBufferedEvents() {
						return false
					}
					common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
					hasReasoningOutput = true
					responseTextBuilder.WriteString(delta)
				}
				reasoningSummaryTextByKey[key] = next
			}
		case "response.completed":
			if info != nil {
				info.StreamCompleted = true
			}
			if streamResponse.Response != nil {
				completedResponse = streamResponse.Response
				if streamResponse.Response.Usage != nil {
					usage.Cost = streamResponse.Response.Usage.Cost
					if streamResponse.Response.Usage.InputTokens != 0 {
						usage.PromptTokens = streamResponse.Response.Usage.InputTokens
					}
					if streamResponse.Response.Usage.OutputTokens != 0 {
						usage.CompletionTokens = streamResponse.Response.Usage.OutputTokens
					}
					if streamResponse.Response.Usage.TotalTokens != 0 {
						usage.TotalTokens = streamResponse.Response.Usage.TotalTokens
					}
					if streamResponse.Response.Usage.InputTokensDetails != nil {
						usage.PromptTokensDetails.CachedTokens = streamResponse.Response.Usage.InputTokensDetails.CachedTokens
						usage.PromptTokensDetails.CacheWriteTokens = streamResponse.Response.Usage.InputTokensDetails.CacheWriteTokens
					}
				}
				if streamResponse.Response.HasCompleteImageGenerationResults() {
					c.Set("image_generation_call", true)
					c.Set("image_generation_call_quality", streamResponse.Response.GetQuality())
					c.Set("image_generation_call_size", streamResponse.Response.GetSize())
					hasUsableOutput = true
					bufferBeforeUsableOutput = false
					if !flushBufferedEvents() {
						return false
					}
					common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, true)
					sawNonTextOutput = true
				}
				if service.ExtractVideoMarkdownFromResponsesEventJSON([]byte(data)) != "" {
					hasUsableOutput = true
					bufferBeforeUsableOutput = false
					if !flushBufferedEvents() {
						return false
					}
					sawNonTextOutput = true
				}
			}
		case "response.output_text.delta":
			if streamResponse.Delta != "" {
				key := responsesStreamContentKey(streamResponse.ItemID, streamResponse.OutputIndex, streamResponse.ContentIndex)
				if key != "" {
					outputTextByKey[key] += streamResponse.Delta
				}
				responseTextBuilder.WriteString(streamResponse.Delta)
				hasUsableOutput = true
				bufferBeforeUsableOutput = false
				if !flushBufferedEvents() {
					return false
				}
				common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
			}
		case "response.output_text.done":
			text := streamResponse.Text
			if strings.TrimSpace(text) != "" {
				key := responsesStreamContentKey(streamResponse.ItemID, streamResponse.OutputIndex, streamResponse.ContentIndex)
				previousText := ""
				if key != "" {
					previousText = outputTextByKey[key]
					outputTextByKey[key] = text
				}
				if missingText := stringDeltaFromPrefix(previousText, text); missingText != "" {
					responseTextBuilder.WriteString(missingText)
				}
				hasUsableOutput = true
				bufferBeforeUsableOutput = false
				if !flushBufferedEvents() {
					return false
				}
				common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
			}
		case "response.custom_tool_call_input.done", "response.function_call_arguments.done":
			hasUsableOutput = true
			bufferBeforeUsableOutput = false
			if !flushBufferedEvents() {
				return false
			}
			common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
		case "response.refusal.delta", "response.refusal.done":
			if streamResponse.Type == "response.refusal.delta" && streamResponse.Delta != "" {
				responseTextBuilder.WriteString(streamResponse.Delta)
			}
			hasUsableOutput = true
			bufferBeforeUsableOutput = false
			if !flushBufferedEvents() {
				return false
			}
			common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
		case dto.ResponsesOutputTypeItemDone:
			if streamResponse.Item != nil {
				if streamResponse.Item.HasUsableImageGenerationResult() {
					c.Set("image_generation_call", true)
					c.Set("image_generation_call_quality", streamResponse.Item.Quality)
					c.Set("image_generation_call_size", streamResponse.Item.Size)
					hasUsableOutput = true
					bufferBeforeUsableOutput = false
					if !flushBufferedEvents() {
						return false
					}
					common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, true)
					sawNonTextOutput = true
				}
				if isUsableResponsesToolCallItemType(streamResponse.Item.Type) {
					hasUsableOutput = true
					bufferBeforeUsableOutput = false
					if !flushBufferedEvents() {
						return false
					}
					common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
					responseTextBuilder.WriteString(streamResponse.Item.Name)
					responseTextBuilder.WriteString(streamResponse.Item.ArgumentsString())
					responseTextBuilder.WriteString(streamResponse.Item.Input)
					sawNonTextOutput = true
				}
				switch streamResponse.Item.Type {
				case dto.BuildInCallWebSearchCall:
					if info != nil && info.ResponsesUsageInfo != nil && info.ResponsesUsageInfo.BuiltInTools != nil {
						if webSearchTool, exists := info.ResponsesUsageInfo.BuiltInTools[dto.BuildInToolWebSearchPreview]; exists && webSearchTool != nil {
							common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
							webSearchTool.CallCount++
						}
					}
				case dto.BuildInCallFileSearchCall:
					if info != nil && info.ResponsesUsageInfo != nil && info.ResponsesUsageInfo.BuiltInTools != nil {
						if fileSearchTool, exists := info.ResponsesUsageInfo.BuiltInTools[dto.BuildInToolFileSearch]; exists && fileSearchTool != nil {
							common.SetContextKey(c, constant.ContextKeyResponsesBillableStreamOutput, true)
							fileSearchTool.CallCount++
						}
					}
				}
			}
		}
		return true
	}

	helper.StreamScannerHandler(c, resp, info, func(data string) bool {
		if streamErr != nil {
			return false
		}
		var streamResponse dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
			logger.LogError(c, "failed to unmarshal stream response: "+err.Error())
			return true
		}
		if streamResponse.Type == "response.completed" && streamResponse.Response != nil &&
			streamResponse.Response.HasImageGenerationCall() &&
			!streamResponse.Response.HasCompleteImageGenerationResults() {
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
			streamErr = types.NewOpenAIError(
				fmt.Errorf("image generation response did not contain a usable image result"),
				types.ErrorCodeEmptyResponse,
				http.StatusBadGateway,
				types.ErrOptionWithSkipRetry(),
			)
			return false
		}
		events, err := streamNormalizer.normalize(streamResponse, data)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
			return false
		}
		for _, event := range events {
			if !handleStreamEvent(event.Response, event.Data) {
				return false
			}
		}
		return true
	})
	if downstreamWriteErr != nil {
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, types.NewOpenAIError(
			fmt.Errorf("failed to deliver responses stream to client: %w", downstreamWriteErr),
			types.ErrorCodeBadResponse,
			http.StatusInternalServerError,
			types.ErrOptionWithSkipRetry(),
		)
	}
	if streamErr := service.BuildStreamFirstEventTimeoutError(c, info); streamErr != nil {
		return nil, streamErr
	}
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, hasUsableOutput)
	if streamErr != nil {
		return nil, streamErr
	}

	if completedResponse == nil && !terminalEventObserved {
		if streamErr := service.BuildStreamUpstreamReadError(c, info, hasUsableOutput); streamErr != nil {
			return nil, streamErr
		}
		if streamErr := service.BuildIncompleteStreamError(c, info, hasUsableOutput, "responses stream ended before response.completed"); streamErr != nil {
			return nil, streamErr
		}
	}

	if usage.CompletionTokens == 0 {
		// 计算输出文本的 token 数量
		tempStr := responseTextBuilder.String()
		if len(tempStr) > 0 {
			// 非正常结束，使用输出文本的 token 数量
			completionTokens := service.CountTextToken(tempStr, info.UpstreamModelName)
			usage.CompletionTokens = completionTokens
		}
	}

	if usage.PromptTokens == 0 && usage.CompletionTokens != 0 {
		usage.PromptTokens = info.GetEstimatePromptTokens()
	}

	usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	if info != nil && service.UsageTotalTokens(usage) > 0 {
		info.StreamBillableUsage = true
	}
	if retryErr := service.BuildSubrouterResponsesStreamRetryError(c, info, usage); retryErr != nil {
		logger.LogWarn(c, fmt.Sprintf("responses stream classified as empty: terminal_event=%v completed=%v output_items=[%s] usage_tokens=%d",
			terminalEventObserved, completedResponse != nil, responsesOutputItemTypes(completedResponse), service.UsageTotalTokens(usage)))
		return nil, retryErr
	}
	if !flushBufferedEvents() {
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, types.NewOpenAIError(
			fmt.Errorf("failed to deliver buffered responses stream to client: %w", downstreamWriteErr),
			types.ErrorCodeBadResponse,
			http.StatusInternalServerError,
			types.ErrOptionWithSkipRetry(),
		)
	}
	responseID := strings.TrimSpace(common.GetContextKeyString(c, constant.ContextKeyOpenAIResponseId))
	if completedResponse != nil {
		if assistantText, ok := service.ExtractSubrouterResponsesAssistantText(completedResponse); ok {
			service.RecordSubrouterResponsesTextContext(c, info, responseID, assistantText)
		}
	} else if !sawNonTextOutput && responseID != "" {
		if assistantText := strings.TrimSpace(responseTextBuilder.String()); assistantText != "" {
			service.RecordSubrouterResponsesTextContext(c, info, responseID, assistantText)
		}
	}

	return usage, nil
}

func isResponsesStreamErrorEvent(streamResponse dto.ResponsesStreamResponse) bool {
	return streamResponse.Type == "response.error" || streamResponse.Type == "response.failed"
}

func responsesOutputItemTypes(response *dto.OpenAIResponsesResponse) string {
	if response == nil {
		return ""
	}
	itemTypes := make([]string, 0, len(response.Output))
	for i := range response.Output {
		itemTypes = append(itemTypes, response.Output[i].Type)
	}
	return strings.Join(itemTypes, ",")
}

// isUsableResponsesToolCallItemType reports whether a completed output item is a
// real model tool invocation. Codex-style turns often end with only such a call
// (e.g. an apply_patch custom_tool_call) and must not be classified as a stream
// that finished without usable output.
func isUsableResponsesToolCallItemType(itemType string) bool {
	switch itemType {
	case "function_call", "custom_tool_call", "local_shell_call", "computer_call", "mcp_call", "code_interpreter_call":
		return true
	}
	return false
}

func isResponsesTerminalEvent(eventType string) bool {
	switch eventType {
	case "response.completed", "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
		return true
	default:
		return false
	}
}

func responsesStreamErrorToAPIError(streamResponse dto.ResponsesStreamResponse, skipRetry bool) *types.NewAPIError {
	var options []types.NewAPIErrorOptions
	if skipRetry {
		options = append(options, types.ErrOptionWithSkipRetry())
	}
	if streamResponse.Response != nil {
		if oaiError := streamResponse.Response.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
			return types.WithOpenAIError(*oaiError, inferResponsesStreamErrorStatusCode(oaiError), options...)
		}
	}
	return types.NewOpenAIError(fmt.Errorf("responses stream error: %s", streamResponse.Type), types.ErrorCodeBadResponse, http.StatusInternalServerError, options...)
}

func inferResponsesStreamErrorStatusCode(oaiError *types.OpenAIError) int {
	if oaiError == nil {
		return http.StatusInternalServerError
	}
	message := strings.ToLower(oaiError.Message)
	code := strings.ToLower(fmt.Sprintf("%v", oaiError.Code))
	errType := strings.ToLower(oaiError.Type)
	if isRateLimitErrorText(message) || isRateLimitErrorText(code) || isRateLimitErrorText(errType) {
		return http.StatusTooManyRequests
	}
	return http.StatusInternalServerError
}

func isRateLimitErrorText(value string) bool {
	return strings.Contains(value, "429") ||
		strings.Contains(value, "too many requests") ||
		strings.Contains(value, "rate_limit")
}
