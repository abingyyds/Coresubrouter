package openaicompat

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
)

func ChatCompletionsResponseToResponsesResponse(resp *dto.OpenAITextResponse, id string) (*dto.OpenAIResponsesResponse, *dto.Usage, error) {
	if resp == nil {
		return nil, nil, errors.New("response is nil")
	}

	responseID := strings.TrimSpace(id)
	if responseID == "" {
		responseID = resp.Id
	}

	usage := chatUsageToResponsesUsage(resp.Usage)
	status := "completed"
	var incompleteDetails *dto.IncompleteDetails
	if len(resp.Choices) > 0 {
		status, incompleteDetails = responsesStatusFromChatFinishReason(resp.Choices[0].FinishReason)
	}
	out := &dto.OpenAIResponsesResponse{
		ID:                responseID,
		Object:            "response",
		CreatedAt:         chatResponseCreatedAt(resp.Created),
		Status:            status,
		IncompleteDetails: incompleteDetails,
		Model:             resp.Model,
		Output:            chatChoicesToResponsesOutput(resp.Choices, responseID, status),
		ParallelToolCalls: true,
		ToolChoice:        "auto",
		Usage:             usage,
	}

	if reasoning := chatChoicesReasoningSummary(resp.Choices); reasoning != "" {
		out.Reasoning = &dto.Reasoning{Summary: reasoning}
	}

	return out, usage, nil
}

func responsesStatusFromChatFinishReason(finishReason string) (string, *dto.IncompleteDetails) {
	switch strings.TrimSpace(finishReason) {
	case "length":
		return "incomplete", &dto.IncompleteDetails{Reason: "max_output_tokens"}
	case "content_filter":
		return "incomplete", &dto.IncompleteDetails{Reason: "content_filter"}
	default:
		return "completed", nil
	}
}

func chatResponseCreatedAt(created any) int {
	createdAt := 0
	switch v := created.(type) {
	case int:
		createdAt = v
	case int64:
		createdAt = int(v)
	case float64:
		createdAt = int(v)
	case json.Number:
		i, _ := v.Int64()
		createdAt = int(i)
	case string:
		i, _ := strconv.ParseInt(v, 10, 64)
		createdAt = int(i)
	}
	if createdAt == 0 {
		createdAt = int(common.GetTimestamp())
	}
	return createdAt
}

func chatUsageToResponsesUsage(usage dto.Usage) *dto.Usage {
	out := usage
	if out.InputTokens == 0 {
		out.InputTokens = usage.PromptTokens
	}
	if out.OutputTokens == 0 {
		out.OutputTokens = usage.CompletionTokens
	}
	if out.TotalTokens == 0 {
		if out.InputTokens != 0 || out.OutputTokens != 0 {
			out.TotalTokens = out.InputTokens + out.OutputTokens
		} else {
			out.TotalTokens = usage.PromptTokens + usage.CompletionTokens
		}
	}
	if out.InputTokensDetails == nil {
		details := usage.PromptTokensDetails
		out.InputTokensDetails = &details
	}
	return &out
}

func chatChoicesToResponsesOutput(choices []dto.OpenAITextResponseChoice, responseID, status string) []dto.ResponsesOutput {
	outputs := make([]dto.ResponsesOutput, 0, len(choices))
	for _, choice := range choices {
		text := chatMessageText(choice.Message)
		if text != "" {
			outputs = append(outputs, dto.ResponsesOutput{
				Type:   "message",
				ID:     responseOutputID("msg", responseID, len(outputs)),
				Status: status,
				Role:   "assistant",
				Content: []dto.ResponsesOutputContent{
					{
						Type:        "output_text",
						Text:        text,
						Annotations: []interface{}{},
					},
				},
			})
		}
		if reasoning := strings.TrimSpace(choice.Message.GetReasoningContent()); reasoning != "" {
			outputs = append(outputs, dto.ResponsesOutput{
				Type:   "reasoning",
				ID:     responseOutputID("reasoning", responseID, len(outputs)),
				Status: status,
				Content: []dto.ResponsesOutputContent{{
					Type: "summary_text",
					Text: reasoning,
				}},
			})
		}
		for _, tool := range choice.Message.ParseToolCalls() {
			callID := strings.TrimSpace(tool.ID)
			if callID == "" {
				callID = responseOutputID("call", responseID, len(outputs))
			}
			if tool.Type == "" || tool.Type == "function" {
				name := strings.TrimSpace(tool.Function.Name)
				if name == "" {
					continue
				}
				outputs = append(outputs, dto.ResponsesOutput{
					Type:      "function_call",
					ID:        responseOutputID("fc", callID, len(outputs)),
					Status:    status,
					CallId:    callID,
					Name:      name,
					Arguments: jsonStringArguments(tool.Function.Arguments),
				})
				continue
			}
			outputs = append(outputs, dto.ResponsesOutput{
				Type:      tool.Type,
				ID:        callID,
				Status:    status,
				CallId:    callID,
				Arguments: tool.Custom,
			})
		}
	}
	return outputs
}

func chatMessageText(msg dto.Message) string {
	if msg.IsStringContent() {
		return msg.StringContent()
	}
	var sb strings.Builder
	for _, part := range msg.ParseContent() {
		if part.Type == dto.ContentTypeText && part.Text != "" {
			sb.WriteString(part.Text)
		}
	}
	return sb.String()
}

func chatChoicesReasoningSummary(choices []dto.OpenAITextResponseChoice) string {
	var sb strings.Builder
	for _, choice := range choices {
		if reasoning := strings.TrimSpace(choice.Message.GetReasoningContent()); reasoning != "" {
			if sb.Len() > 0 {
				sb.WriteString("\n")
			}
			sb.WriteString(reasoning)
		}
	}
	return sb.String()
}

func responseOutputID(prefix string, base string, idx int) string {
	base = strings.TrimSpace(base)
	if base == "" {
		return prefix + "_" + strconv.Itoa(idx)
	}
	base = strings.TrimPrefix(base, "chatcmpl-")
	base = strings.TrimPrefix(base, "resp_")
	base = strings.ReplaceAll(base, " ", "_")
	return prefix + "_" + base + "_" + strconv.Itoa(idx)
}

func jsonStringArguments(args string) json.RawMessage {
	body, err := common.Marshal(strings.TrimSpace(args))
	if err != nil {
		return json.RawMessage(`""`)
	}
	return body
}
