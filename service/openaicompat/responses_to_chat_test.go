package openaicompat

import (
	"encoding/json"
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
)

func TestResponsesResponseToChatCompletionsResponseRawToolArguments(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:        "resp_1",
		CreatedAt: 123,
		Model:     "gpt-test",
		Output: []dto.ResponsesOutput{
			{
				Type:      "function_call",
				ID:        "item_1",
				CallId:    "call_1",
				Name:      "get_weather",
				Arguments: json.RawMessage(`{"city":"Paris","days":0}`),
			},
		},
	}

	chatResp, _, err := ResponsesResponseToChatCompletionsResponse(resp, "chat_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(chatResp.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(chatResp.Choices))
	}
	var toolCalls []dto.ToolCallResponse
	if err := json.Unmarshal(chatResp.Choices[0].Message.ToolCalls, &toolCalls); err != nil {
		t.Fatal(err)
	}
	if len(toolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(toolCalls))
	}
	got := toolCalls[0].Function.Arguments
	want := `{"city":"Paris","days":0}`
	if got != want {
		t.Fatalf("arguments = %q, want %q", got, want)
	}
}

func TestExtractOutputTextFromResponsesIgnoresReasoningOnly(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		Output: []dto.ResponsesOutput{
			{
				Type: "message",
				Role: "assistant",
				Content: []dto.ResponsesOutputContent{
					{Type: "reasoning_text", Text: "thinking only"},
				},
			},
		},
	}

	if got := ExtractOutputTextFromResponses(resp); got != "" {
		t.Fatalf("expected reasoning-only responses text extraction to stay empty, got %q", got)
	}
}

func TestChatCompletionsResponseToResponsesResponseUsesResponseIDAndIncompleteReason(t *testing.T) {
	resp := &dto.OpenAITextResponse{
		Id:      "chatcmpl_1",
		Created: 123,
		Model:   "gpt-test",
		Choices: []dto.OpenAITextResponseChoice{
			{
				FinishReason: "length",
				Message: dto.Message{
					Role:    "assistant",
					Content: "partial",
				},
			},
		},
		Usage: dto.Usage{
			PromptTokens:     3,
			CompletionTokens: 2,
			TotalTokens:      5,
			Cost:             "0.0123",
		},
	}

	responsesResp, usage, err := ChatCompletionsResponseToResponsesResponse(resp, "resp_1")
	if err != nil {
		t.Fatal(err)
	}
	if responsesResp.ID != "resp_1" {
		t.Fatalf("id = %q, want resp_1", responsesResp.ID)
	}
	if responsesResp.Status != "incomplete" {
		t.Fatalf("status = %q, want incomplete", responsesResp.Status)
	}
	if responsesResp.IncompleteDetails == nil || responsesResp.IncompleteDetails.Reason != "max_output_tokens" {
		t.Fatalf("incomplete_details = %+v, want reason max_output_tokens", responsesResp.IncompleteDetails)
	}
	if usage.TotalTokens != 5 || responsesResp.Usage.TotalTokens != 5 {
		t.Fatalf("usage = %+v, response usage = %+v, want total 5", usage, responsesResp.Usage)
	}
	if usage.Cost != "0.0123" || responsesResp.Usage.Cost != "0.0123" {
		t.Fatalf("usage cost was not preserved: usage=%v response=%v", usage.Cost, responsesResp.Usage.Cost)
	}
	if got := ExtractOutputTextFromResponses(responsesResp); got != "partial" {
		t.Fatalf("output text = %q, want partial", got)
	}
}

func TestResponsesResponseToChatCompletionsResponsePreservesUsageCost(t *testing.T) {
	resp := &dto.OpenAIResponsesResponse{
		ID:    "resp_cost",
		Model: "gpt-test",
		Usage: &dto.Usage{InputTokens: 2, OutputTokens: 1, TotalTokens: 3, Cost: json.Number("0.0042")},
	}

	chatResp, usage, err := ResponsesResponseToChatCompletionsResponse(resp, "chat_cost")
	if err != nil {
		t.Fatal(err)
	}
	if usage.Cost != json.Number("0.0042") || chatResp.Usage.Cost != json.Number("0.0042") {
		t.Fatalf("usage cost was not preserved: usage=%v response=%v", usage.Cost, chatResp.Usage.Cost)
	}
}
