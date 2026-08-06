package openaicompat

import (
	"encoding/json"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
)

func TestResponsesRequestToChatCompletionsRequestMapsCoreFields(t *testing.T) {
	maxOutputTokens := uint(321)
	temperature := 0.2
	parallel := true
	req := &dto.OpenAIResponsesRequest{
		Model:           "claude-opus-4-8",
		Instructions:    mustRawJSONForResponsesToChatTest(t, `"be concise"`),
		Input:           mustRawJSONForResponsesToChatTest(t, `[{"role":"user","content":[{"type":"input_text","text":"hello"},{"type":"input_image","image_url":"https://example.com/a.png","detail":"low"}]}]`),
		MaxOutputTokens: &maxOutputTokens,
		Stream:          common.GetPointer(true),
		Temperature:     &temperature,
		TopP:            common.GetPointer(0.7),
		Reasoning:       &dto.Reasoning{Effort: "xhigh"},
		Tools:           mustRawJSONForResponsesToChatTest(t, `[{"type":"function","name":"lookup","description":"Lookup things","parameters":{"type":"object"}}]`),
		ToolChoice:      mustRawJSONForResponsesToChatTest(t, `{"type":"function","name":"lookup"}`),
		User:            mustRawJSONForResponsesToChatTest(t, `"user_123"`),
	}
	req.ParallelToolCalls, _ = common.Marshal(parallel)

	chatReq, err := ResponsesRequestToChatCompletionsRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if chatReq.Model != req.Model {
		t.Fatalf("model = %s, want %s", chatReq.Model, req.Model)
	}
	if !chatReq.Stream {
		t.Fatal("expected stream to be preserved")
	}
	if chatReq.StreamOptions == nil || !chatReq.StreamOptions.IncludeUsage {
		t.Fatalf("expected converted streaming Chat request to include usage, got %#v", chatReq.StreamOptions)
	}
	if chatReq.MaxCompletionTokens != maxOutputTokens {
		t.Fatalf("max_completion_tokens = %d, want %d", chatReq.MaxCompletionTokens, maxOutputTokens)
	}
	if chatReq.Temperature == nil || *chatReq.Temperature != temperature {
		t.Fatalf("temperature = %+v, want %v", chatReq.Temperature, temperature)
	}
	if chatReq.TopP != 0.7 {
		t.Fatalf("top_p = %v, want 0.7", chatReq.TopP)
	}
	if chatReq.ReasoningEffort != "xhigh" {
		t.Fatalf("reasoning_effort = %q, want xhigh", chatReq.ReasoningEffort)
	}
	if chatReq.User != "user_123" {
		t.Fatalf("user = %q, want user_123", chatReq.User)
	}
	if chatReq.ParallelTooCalls == nil || !*chatReq.ParallelTooCalls {
		t.Fatalf("parallel_tool_calls = %+v, want true", chatReq.ParallelTooCalls)
	}
	if len(chatReq.Messages) != 2 {
		t.Fatalf("expected system + user messages, got %d", len(chatReq.Messages))
	}
	if chatReq.Messages[0].Role != "system" || chatReq.Messages[0].StringContent() != "be concise" {
		t.Fatalf("unexpected system message: %+v", chatReq.Messages[0])
	}
	parts := chatReq.Messages[1].ParseContent()
	if len(parts) != 2 {
		t.Fatalf("expected 2 user content parts, got %d", len(parts))
	}
	if parts[0].Type != dto.ContentTypeText || parts[0].Text != "hello" {
		t.Fatalf("unexpected text part: %+v", parts[0])
	}
	if parts[1].Type != dto.ContentTypeImageURL {
		t.Fatalf("unexpected image part: %+v", parts[1])
	}
	if len(chatReq.Tools) != 1 || chatReq.Tools[0].Function.Name != "lookup" {
		t.Fatalf("unexpected tools: %+v", chatReq.Tools)
	}
	toolChoice, ok := chatReq.ToolChoice.(map[string]any)
	if !ok || toolChoice["type"] != "function" {
		t.Fatalf("unexpected tool_choice: %+v", chatReq.ToolChoice)
	}
}

func TestResponsesRequestToChatCompletionsRequestMapsFunctionCallConversation(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model: "claude-opus-4-8",
		Input: mustRawJSONForResponsesToChatTest(t, `[
			{"type":"function_call","call_id":"call_1","name":"lookup","arguments":{"q":"weather"}},
			{"type":"function_call_output","call_id":"call_1","output":"sunny"}
		]`),
	}

	chatReq, err := ResponsesRequestToChatCompletionsRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(chatReq.Messages) != 2 {
		t.Fatalf("expected assistant tool call and tool output, got %d", len(chatReq.Messages))
	}
	toolCalls := chatReq.Messages[0].ParseToolCalls()
	if len(toolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(toolCalls))
	}
	if toolCalls[0].ID != "call_1" || toolCalls[0].Function.Name != "lookup" || toolCalls[0].Function.Arguments != `{"q":"weather"}` {
		t.Fatalf("unexpected tool call: %+v", toolCalls[0])
	}
	if chatReq.Messages[1].Role != "tool" || chatReq.Messages[1].ToolCallId != "call_1" || chatReq.Messages[1].StringContent() != "sunny" {
		t.Fatalf("unexpected tool output message: %+v", chatReq.Messages[1])
	}
}

func TestResponsesRequestToChatCompletionsRequestOmitsStreamOptionsWhenNotStreaming(t *testing.T) {
	req := &dto.OpenAIResponsesRequest{
		Model:         "gpt-5-nano",
		Input:         mustRawJSONForResponsesToChatTest(t, `"hello"`),
		StreamOptions: &dto.ResponsesStreamOptions{IncludeObfuscation: true},
	}

	chatReq, err := ResponsesRequestToChatCompletionsRequest(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if chatReq.StreamOptions != nil {
		t.Fatalf("expected non-streaming Chat request to omit stream_options, got %#v", chatReq.StreamOptions)
	}
}

func mustRawJSONForResponsesToChatTest(t *testing.T, s string) json.RawMessage {
	t.Helper()
	var raw json.RawMessage
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		t.Fatal(err)
	}
	return raw
}
