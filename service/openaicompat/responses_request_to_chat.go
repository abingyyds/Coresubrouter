package openaicompat

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
)

func ResponsesRequestToChatCompletionsRequest(req *dto.OpenAIResponsesRequest) (*dto.GeneralOpenAIRequest, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if strings.TrimSpace(req.Model) == "" {
		return nil, errors.New("model is required")
	}
	unsupported := make([]string, 0, 4)
	if len(req.Conversation) > 0 {
		unsupported = append(unsupported, "conversation")
	}
	if strings.TrimSpace(req.PreviousResponseID) != "" {
		unsupported = append(unsupported, "previous_response_id")
	}
	if len(req.Prompt) > 0 {
		unsupported = append(unsupported, "prompt")
	}
	if len(req.ContextManagement) > 0 {
		unsupported = append(unsupported, "context_management")
	}
	if len(unsupported) > 0 {
		return nil, fmt.Errorf("responses to chat conversion does not support stateful fields: %s", strings.Join(unsupported, ", "))
	}

	messages, err := responsesInputToChatMessages(req.Input)
	if err != nil {
		return nil, err
	}
	if len(req.Instructions) > 0 {
		instructions, ok := rawJSONString(req.Instructions)
		if !ok {
			instructions = string(req.Instructions)
		}
		if strings.TrimSpace(instructions) != "" {
			messages = append([]dto.Message{{
				Role:    "system",
				Content: instructions,
			}}, messages...)
		}
	}
	if len(messages) == 0 {
		messages = append(messages, dto.Message{Role: "user", Content: ""})
	}

	out := &dto.GeneralOpenAIRequest{
		Model:                req.Model,
		Messages:             messages,
		Stream:               req.Stream != nil && *req.Stream,
		StreamOptions:        responsesStreamOptionsToChat(req.Stream != nil && *req.Stream),
		Temperature:          req.Temperature,
		Metadata:             req.Metadata,
		Store:                req.Store,
		ServiceTier:          req.ServiceTier,
		User:                 responsesUserToChatUser(req.User),
		PromptCacheRetention: req.PromptCacheRetention,
		EnableThinking:       req.EnableThinking,
		SafetyIdentifier:     responsesUserToChatUser(req.SafetyIdentifier),
	}
	if req.MaxOutputTokens != nil {
		out.MaxCompletionTokens = *req.MaxOutputTokens
	}
	if req.TopP != nil {
		out.TopP = *req.TopP
	}
	if req.TopLogProbs != nil {
		out.TopLogProbs = *req.TopLogProbs
	}
	if len(req.PromptCacheKey) > 0 && common.GetJsonType(req.PromptCacheKey) == "string" {
		out.PromptCacheKey = responsesUserToChatUser(req.PromptCacheKey)
	}
	if len(req.Text) > 0 {
		if responseFormat := responsesTextToResponseFormat(req.Text); responseFormat != nil {
			out.ResponseFormat = responseFormat
		}
	}
	if req.Reasoning != nil {
		out.ReasoningEffort = req.Reasoning.Effort
	}
	if len(req.Tools) > 0 {
		out.Tools = responsesToolsToChatTools(req.Tools)
	}
	if len(req.ToolChoice) > 0 {
		out.ToolChoice = responsesToolChoiceToChatToolChoice(req.ToolChoice)
	}
	if len(req.ParallelToolCalls) > 0 {
		var parallel bool
		if err := common.Unmarshal(req.ParallelToolCalls, &parallel); err == nil {
			out.ParallelTooCalls = &parallel
		}
	}
	return out, nil
}

func responsesStreamOptionsToChat(stream bool) *dto.StreamOptions {
	if !stream {
		return nil
	}
	return &dto.StreamOptions{IncludeUsage: true}
}

func responsesInputToChatMessages(raw json.RawMessage) ([]dto.Message, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if s, ok := rawJSONString(raw); ok {
		return []dto.Message{{Role: "user", Content: s}}, nil
	}

	var items []map[string]any
	if err := common.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("unsupported responses input: %w", err)
	}

	messages := make([]dto.Message, 0, len(items))
	for _, item := range items {
		itemType := strings.TrimSpace(common.Interface2String(item["type"]))
		switch itemType {
		case "function_call":
			callID := strings.TrimSpace(common.Interface2String(item["call_id"]))
			if callID == "" {
				callID = strings.TrimSpace(common.Interface2String(item["id"]))
			}
			name := strings.TrimSpace(common.Interface2String(item["name"]))
			if callID == "" || name == "" {
				continue
			}
			toolCall := dto.ToolCallRequest{ID: callID, Type: "function", Function: dto.FunctionRequest{
				Name:      name,
				Arguments: responsesArgumentsString(item["arguments"]),
			}}
			if len(messages) > 0 && messages[len(messages)-1].Role == "assistant" {
				calls := messages[len(messages)-1].ParseToolCalls()
				calls = append(calls, toolCall)
				messages[len(messages)-1].SetToolCalls(calls)
				continue
			}
			msg := dto.Message{Role: "assistant"}
			msg.SetToolCalls([]dto.ToolCallRequest{toolCall})
			messages = append(messages, msg)
		case "custom_tool_call":
			callID := strings.TrimSpace(common.Interface2String(item["call_id"]))
			if callID == "" {
				callID = strings.TrimSpace(common.Interface2String(item["id"]))
			}
			if callID == "" {
				continue
			}
			name := strings.TrimSpace(common.Interface2String(item["name"]))
			if name == "" {
				continue
			}
			raw, _ := common.Marshal(item)
			toolCall := dto.ToolCallRequest{
				ID:     callID,
				Type:   dto.CustomType,
				Custom: raw,
				Function: dto.FunctionRequest{
					Name:      name,
					Arguments: responsesArgumentsString(item["input"]),
				},
			}
			if len(messages) > 0 && messages[len(messages)-1].Role == "assistant" {
				calls := messages[len(messages)-1].ParseToolCalls()
				calls = append(calls, toolCall)
				messages[len(messages)-1].SetToolCalls(calls)
				continue
			}
			msg := dto.Message{Role: "assistant"}
			msg.SetToolCalls([]dto.ToolCallRequest{toolCall})
			messages = append(messages, msg)
		case "custom_tool_call_output":
			callID := strings.TrimSpace(common.Interface2String(item["call_id"]))
			if callID == "" {
				continue
			}
			messages = append(messages, dto.Message{Role: "tool", ToolCallId: callID, Content: common.Interface2String(item["output"])})
		case "function_call_output":
			callID := strings.TrimSpace(common.Interface2String(item["call_id"]))
			if callID == "" {
				continue
			}
			messages = append(messages, dto.Message{
				Role:       "tool",
				ToolCallId: callID,
				Content:    common.Interface2String(item["output"]),
			})
		default:
			role := strings.TrimSpace(common.Interface2String(item["role"]))
			if role == "" {
				if itemType == "" {
					role = "user"
				} else {
					continue
				}
			}
			messages = append(messages, dto.Message{
				Role:    normalizeResponsesInputRole(role),
				Content: responsesInputContentToChatContent(item["content"]),
			})
		}
	}
	return messages, nil
}

func normalizeResponsesInputRole(role string) string {
	if role == "developer" {
		return "system"
	}
	return role
}

func responsesInputContentToChatContent(content any) any {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		parts := make([]dto.MediaContent, 0, len(v))
		for _, item := range v {
			partMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch strings.TrimSpace(common.Interface2String(partMap["type"])) {
			case "input_text":
				parts = append(parts, dto.MediaContent{
					Type: dto.ContentTypeText,
					Text: common.Interface2String(partMap["text"]),
				})
			case "input_image":
				parts = append(parts, dto.MediaContent{
					Type: dto.ContentTypeImageURL,
					ImageUrl: map[string]any{
						"url":    responsesURLValue(partMap["image_url"]),
						"detail": common.Interface2String(partMap["detail"]),
					},
				})
			case "input_file":
				fileURL := responsesURLValue(partMap["file_url"])
				if fileURL == "" {
					fileURL = responsesURLValue(partMap["file"])
				}
				parts = append(parts, dto.MediaContent{
					Type: dto.ContentTypeFile,
					File: map[string]any{
						"file_data": fileURL,
						"filename":  common.Interface2String(partMap["filename"]),
					},
				})
			case "input_audio":
				parts = append(parts, dto.MediaContent{Type: dto.ContentTypeInputAudio, InputAudio: partMap["input_audio"]})
			case "input_video":
				videoURL := responsesURLValue(partMap["video_url"])
				parts = append(parts, dto.MediaContent{Type: dto.ContentTypeVideoUrl, VideoUrl: map[string]any{"url": videoURL}})
			case "output_text", "text":
				parts = append(parts, dto.MediaContent{Type: dto.ContentTypeText, Text: common.Interface2String(partMap["text"])})
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	return ""
}

func rawJSONString(raw json.RawMessage) (string, bool) {
	var s string
	if err := common.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func responsesURLValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case map[string]any:
		return common.Interface2String(value["url"])
	default:
		return ""
	}
}

func responsesArgumentsString(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case json.RawMessage:
		return dto.ResponsesArgumentsString(value)
	case []byte:
		return string(value)
	default:
		body, err := common.Marshal(value)
		if err != nil {
			return "{}"
		}
		return string(body)
	}
}

func responsesToolsToChatTools(raw json.RawMessage) []dto.ToolCallRequest {
	var tools []map[string]any
	if err := common.Unmarshal(raw, &tools); err != nil {
		return nil
	}
	out := make([]dto.ToolCallRequest, 0, len(tools))
	for _, tool := range tools {
		if common.Interface2String(tool["type"]) != "function" {
			continue
		}
		name := strings.TrimSpace(common.Interface2String(tool["name"]))
		if name == "" {
			continue
		}
		out = append(out, dto.ToolCallRequest{
			Type: "function",
			Function: dto.FunctionRequest{
				Name:        name,
				Description: common.Interface2String(tool["description"]),
				Parameters:  tool["parameters"],
			},
		})
	}
	return out
}

func responsesToolChoiceToChatToolChoice(raw json.RawMessage) any {
	if s, ok := rawJSONString(raw); ok {
		return s
	}
	var m map[string]any
	if err := common.Unmarshal(raw, &m); err != nil {
		return raw
	}
	if common.Interface2String(m["type"]) == "function" && common.Interface2String(m["name"]) != "" {
		return map[string]any{
			"type": "function",
			"function": map[string]any{
				"name": common.Interface2String(m["name"]),
			},
		}
	}
	return m
}

func responsesTextToResponseFormat(raw json.RawMessage) *dto.ResponseFormat {
	var text map[string]any
	if err := common.Unmarshal(raw, &text); err != nil {
		return nil
	}
	format, ok := text["format"]
	if !ok {
		return nil
	}
	body, err := common.Marshal(format)
	if err != nil {
		return nil
	}
	var responseFormat dto.ResponseFormat
	if err := common.Unmarshal(body, &responseFormat); err != nil {
		return nil
	}
	if responseFormat.Type == "" {
		return nil
	}
	return &responseFormat
}

func responsesUserToChatUser(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if s, ok := rawJSONString(raw); ok {
		return s
	}
	return strings.TrimSpace(string(raw))
}
