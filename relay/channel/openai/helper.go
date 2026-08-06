package openai

import (
	"encoding/json"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/common_handler"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/relay/helper"
	"github.com/abingyyds/Coresubrouter/service"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

func isDoneStreamItem(data string) bool {
	return common_handler.IsDoneStreamItem(data)
}

func filterUsableStreamItems(streamItems []string) []string {
	filtered := make([]string, 0, len(streamItems))
	for _, item := range streamItems {
		item = strings.TrimSpace(item)
		if item == "" || isDoneStreamItem(item) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func resolveLastUsableStreamData(lastStreamData string, streamItems []string) string {
	lastStreamData = strings.TrimSpace(lastStreamData)
	if lastStreamData != "" && !isDoneStreamItem(lastStreamData) {
		return lastStreamData
	}
	for i := len(streamItems) - 1; i >= 0; i-- {
		item := strings.TrimSpace(streamItems[i])
		if item == "" || isDoneStreamItem(item) {
			continue
		}
		return item
	}
	return ""
}

func ProcessStreamResponse(streamResponse dto.ChatCompletionsStreamResponse, responseTextBuilder *strings.Builder, toolCount *int) error {
	for _, choice := range streamResponse.Choices {
		responseTextBuilder.WriteString(choice.Delta.GetContentString())
		responseTextBuilder.WriteString(choice.Delta.GetReasoningContent())
		if choice.Delta.ToolCalls != nil {
			if len(choice.Delta.ToolCalls) > *toolCount {
				*toolCount = len(choice.Delta.ToolCalls)
			}
			for _, tool := range choice.Delta.ToolCalls {
				responseTextBuilder.WriteString(tool.Function.Name)
				responseTextBuilder.WriteString(tool.Function.Arguments)
			}
		}
	}
	return nil
}

func processTokens(relayMode int, streamItems []string, responseTextBuilder *strings.Builder, toolCount *int) error {
	streamItems = filterUsableStreamItems(streamItems)
	if len(streamItems) == 0 {
		return nil
	}
	streamResp := "[" + strings.Join(streamItems, ",") + "]"

	switch relayMode {
	case relayconstant.RelayModeChatCompletions:
		return processChatCompletions(streamResp, streamItems, responseTextBuilder, toolCount)
	case relayconstant.RelayModeCompletions:
		return processCompletions(streamResp, streamItems, responseTextBuilder)
	}
	return nil
}

func processChatCompletions(streamResp string, streamItems []string, responseTextBuilder *strings.Builder, toolCount *int) error {
	var streamResponses []dto.ChatCompletionsStreamResponse
	if err := json.Unmarshal(common.StringToByteSlice(streamResp), &streamResponses); err != nil {
		// 一次性解析失败，逐个解析
		common.SysLog("error unmarshalling stream response: " + err.Error())
		for _, item := range streamItems {
			var streamResponse dto.ChatCompletionsStreamResponse
			if err := json.Unmarshal(common.StringToByteSlice(item), &streamResponse); err != nil {
				return err
			}
			if err := ProcessStreamResponse(streamResponse, responseTextBuilder, toolCount); err != nil {
				common.SysLog("error processing stream response: " + err.Error())
			}
		}
		return nil
	}

	// 批量处理所有响应
	for _, streamResponse := range streamResponses {
		for _, choice := range streamResponse.Choices {
			responseTextBuilder.WriteString(choice.Delta.GetContentString())
			responseTextBuilder.WriteString(choice.Delta.GetReasoningContent())
			if choice.Delta.ToolCalls != nil {
				if len(choice.Delta.ToolCalls) > *toolCount {
					*toolCount = len(choice.Delta.ToolCalls)
				}
				for _, tool := range choice.Delta.ToolCalls {
					responseTextBuilder.WriteString(tool.Function.Name)
					responseTextBuilder.WriteString(tool.Function.Arguments)
				}
			}
		}
	}
	return nil
}

func processCompletions(streamResp string, streamItems []string, responseTextBuilder *strings.Builder) error {
	var streamResponses []dto.CompletionsStreamResponse
	if err := json.Unmarshal(common.StringToByteSlice(streamResp), &streamResponses); err != nil {
		// 一次性解析失败，逐个解析
		common.SysLog("error unmarshalling stream response: " + err.Error())
		for _, item := range streamItems {
			var streamResponse dto.CompletionsStreamResponse
			if err := json.Unmarshal(common.StringToByteSlice(item), &streamResponse); err != nil {
				continue
			}
			for _, choice := range streamResponse.Choices {
				responseTextBuilder.WriteString(choice.Text)
			}
		}
		return nil
	}

	// 批量处理所有响应
	for _, streamResponse := range streamResponses {
		for _, choice := range streamResponse.Choices {
			responseTextBuilder.WriteString(choice.Text)
		}
	}
	return nil
}

func handleLastResponse(lastStreamData string, responseId *string, createAt *int64,
	systemFingerprint *string, model *string, usage **dto.Usage,
	containStreamUsage *bool, info *relaycommon.RelayInfo,
	shouldSendLastResp *bool) error {

	var lastStreamResponse dto.ChatCompletionsStreamResponse
	if err := common.Unmarshal(common.StringToByteSlice(lastStreamData), &lastStreamResponse); err != nil {
		return err
	}

	*responseId = lastStreamResponse.Id
	*createAt = lastStreamResponse.Created
	*systemFingerprint = lastStreamResponse.GetSystemFingerprint()
	*model = lastStreamResponse.Model

	if service.ValidUsage(lastStreamResponse.Usage) {
		*containStreamUsage = true
		*usage = lastStreamResponse.Usage
		if !info.ShouldIncludeUsage {
			*shouldSendLastResp = lo.SomeBy(lastStreamResponse.Choices, func(choice dto.ChatCompletionsStreamResponseChoice) bool {
				return choice.Delta.GetContentString() != "" || choice.Delta.GetReasoningContent() != ""
			})
		}
	}

	return nil
}

func sendResponsesStreamData(c *gin.Context, streamResponse dto.ResponsesStreamResponse, data string) error {
	if data == "" {
		return nil
	}
	if err := helper.ResponseChunkDataWithError(c, streamResponse, data); err != nil {
		return err
	}
	if streamResponse.SequenceNumber != nil {
		common.SetContextKey(c, constant.ContextKeyResponsesLastSequenceNumber, *streamResponse.SequenceNumber)
	}
	return nil
}

func hasUsableAssistantMessage(msg *dto.Message) bool {
	if msg == nil {
		return false
	}
	if strings.TrimSpace(msg.StringContent()) != "" {
		return true
	}
	if strings.TrimSpace(msg.GetReasoningContent()) != "" {
		return true
	}
	if len(msg.ParseToolCalls()) > 0 {
		return true
	}
	for _, part := range msg.ParseContent() {
		switch part.Type {
		case dto.ContentTypeText:
			if strings.TrimSpace(part.Text) != "" {
				return true
			}
		case dto.ContentTypeVideoUrl:
			if video := part.GetVideoUrl(); video != nil && strings.TrimSpace(video.Url) != "" {
				return true
			}
		case dto.ContentTypeImageURL:
			if image := part.GetImageMedia(); image != nil && strings.TrimSpace(image.Url) != "" {
				return true
			}
		case dto.ContentTypeFile:
			if file := part.GetFile(); file != nil && (strings.TrimSpace(file.FileData) != "" || strings.TrimSpace(file.FileId) != "") {
				return true
			}
		case dto.ContentTypeInputAudio:
			if audio := part.GetInputAudio(); audio != nil && strings.TrimSpace(audio.Data) != "" {
				return true
			}
		}
	}
	return false
}

func appendJSONPath(path []string, segments ...string) []string {
	out := make([]string, 0, len(path)+len(segments))
	out = append(out, path...)
	out = append(out, segments...)
	return out
}

func jsonStringValue(value any) string {
	str, _ := value.(string)
	return strings.TrimSpace(str)
}

func isImageOutputType(typeValue string) bool {
	if typeValue == "" {
		return false
	}
	return strings.Contains(typeValue, "image") && !strings.HasPrefix(typeValue, "input_")
}

func pathContainsImageHint(path []string) bool {
	for _, segment := range path {
		if segment == "" {
			continue
		}
		if strings.Contains(segment, "image") && !strings.HasPrefix(segment, "input_") {
			return true
		}
	}
	return false
}

func pathContainsImageBase64Key(path []string) bool {
	for _, segment := range path {
		switch segment {
		case "b64_json", "bytes_base64_encoded", "binary_data_base64", "image_base64":
			return true
		}
	}
	return false
}

func hasImageExtension(candidate string) bool {
	trimmed := candidate
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	return strings.HasSuffix(trimmed, ".png") ||
		strings.HasSuffix(trimmed, ".jpg") ||
		strings.HasSuffix(trimmed, ".jpeg") ||
		strings.HasSuffix(trimmed, ".webp") ||
		strings.HasSuffix(trimmed, ".gif") ||
		strings.HasSuffix(trimmed, ".bmp") ||
		strings.HasSuffix(trimmed, ".svg") ||
		strings.HasSuffix(trimmed, ".heic") ||
		strings.HasSuffix(trimmed, ".heif")
}

func isUsableImageString(path []string, candidate string) bool {
	trimmed := strings.TrimSpace(candidate)
	if trimmed == "" {
		return false
	}

	lowerCandidate := strings.ToLower(trimmed)
	if strings.HasPrefix(lowerCandidate, "data:image/") {
		return true
	}

	if pathContainsImageBase64Key(path) {
		return true
	}

	if !(strings.HasPrefix(lowerCandidate, "http://") ||
		strings.HasPrefix(lowerCandidate, "https://") ||
		strings.HasPrefix(lowerCandidate, "/")) {
		return false
	}

	return pathContainsImageHint(path) || hasImageExtension(lowerCandidate)
}

func jsonValueHasUsableImageOutput(path []string, value any) bool {
	switch v := value.(type) {
	case map[string]any:
		typeValue := strings.ToLower(jsonStringValue(v["type"]))
		if isImageOutputType(typeValue) {
			imageHintPath := appendJSONPath(path, typeValue)
			for key, child := range v {
				if strings.EqualFold(key, "type") {
					continue
				}
				if jsonValueHasUsableImageOutput(appendJSONPath(imageHintPath, strings.ToLower(key)), child) {
					return true
				}
			}
		}

		mimeType := strings.ToLower(jsonStringValue(v["mime_type"]))
		if mimeType == "" {
			mimeType = strings.ToLower(jsonStringValue(v["mimeType"]))
		}
		if strings.HasPrefix(mimeType, "image/") {
			imageHintPath := appendJSONPath(path, "image_mime")
			for key, child := range v {
				if strings.EqualFold(key, "mime_type") || strings.EqualFold(key, "mimeType") {
					continue
				}
				if jsonValueHasUsableImageOutput(appendJSONPath(imageHintPath, strings.ToLower(key)), child) {
					return true
				}
			}
		}

		for key, child := range v {
			if jsonValueHasUsableImageOutput(appendJSONPath(path, strings.ToLower(key)), child) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if jsonValueHasUsableImageOutput(path, child) {
				return true
			}
		}
	case string:
		return isUsableImageString(path, v)
	}
	return false
}

func hasUsableImageOutputInJSON(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	return jsonValueHasUsableImageOutput(nil, payload)
}

func HasUsableChatCompletionOutput(resp *dto.OpenAITextResponse, raw []byte) bool {
	if resp != nil {
		for _, choice := range resp.Choices {
			if hasUsableAssistantMessage(&choice.Message) {
				return true
			}
		}
	}
	return hasUsableImageOutputInJSON(raw) || service.ExtractVideoMarkdownFromResponsesJSON(raw) != ""
}

func streamChunkHasUsableOutput(streamResponse dto.ChatCompletionsStreamResponse) bool {
	for _, choice := range streamResponse.Choices {
		if strings.TrimSpace(choice.Delta.GetContentString()) != "" {
			return true
		}
		if strings.TrimSpace(choice.Delta.GetReasoningContent()) != "" {
			return true
		}
		if len(choice.Delta.ToolCalls) > 0 {
			return true
		}
	}
	return false
}

func HasUsableChatCompletionStreamOutput(streamItems []string) bool {
	for _, item := range streamItems {
		var streamResponse dto.ChatCompletionsStreamResponse
		if err := json.Unmarshal(common.StringToByteSlice(item), &streamResponse); err == nil && streamChunkHasUsableOutput(streamResponse) {
			return true
		}
		if hasUsableImageOutputInJSON([]byte(item)) {
			return true
		}
		if service.ExtractVideoMarkdownFromResponsesEventJSON([]byte(item)) != "" {
			return true
		}
	}
	return false
}

func responsesStreamReasoningText(streamResponse dto.ResponsesStreamResponse) string {
	switch streamResponse.Type {
	case "response.reasoning_text.delta", "response.reasoning_summary_text.delta":
		return streamResponse.Delta
	case "response.completed":
		if streamResponse.Response != nil && streamResponse.Response.Reasoning != nil {
			return strings.TrimSpace(streamResponse.Response.Reasoning.Summary)
		}
	}
	return ""
}
