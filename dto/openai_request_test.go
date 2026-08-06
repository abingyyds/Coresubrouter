package dto

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
)

func TestMessageReasoningContentPreservesExplicitEmptyString(t *testing.T) {
	reasoning := ""
	msg := Message{
		Role:             "assistant",
		Content:          "",
		ReasoningContent: &reasoning,
	}

	data, err := common.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal message: %v", err)
	}
	if !strings.Contains(string(data), `"reasoning_content":""`) {
		t.Fatalf("expected explicit empty reasoning_content to be preserved, got %s", data)
	}
}

func TestMessageReasoningContentOmittedWhenNil(t *testing.T) {
	msg := Message{
		Role:    "assistant",
		Content: "",
	}

	data, err := common.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal message: %v", err)
	}
	if strings.Contains(string(data), "reasoning_content") || strings.Contains(string(data), `"reasoning"`) {
		t.Fatalf("expected nil reasoning fields to be omitted, got %s", data)
	}
}

func TestChatCompletionsRequestPreservesIncludeUsage(t *testing.T) {
	raw := []byte(`{"model":"gpt-5-nano","stream":true,"stream_options":{"include_usage":true}}`)

	var req GeneralOpenAIRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("unmarshal Chat Completions request: %v", err)
	}
	if req.StreamOptions == nil || !req.StreamOptions.IncludeUsage {
		t.Fatalf("expected include_usage to be recognized, got %#v", req.StreamOptions)
	}

	out, err := json.Marshal(&req)
	if err != nil {
		t.Fatalf("marshal Chat Completions request: %v", err)
	}
	if !strings.Contains(string(out), `"include_usage":true`) {
		t.Fatalf("expected include_usage to be preserved, got %s", out)
	}
}

func TestMessageParseContentAcceptsMediaContentSlice(t *testing.T) {
	msg := Message{
		Role: "user",
		Content: []MediaContent{
			{Type: ContentTypeText, Text: "hello"},
			{
				Type: ContentTypeImageURL,
				ImageUrl: map[string]any{
					"url":    "https://example.com/a.png",
					"detail": "low",
				},
			},
		},
	}

	parts := msg.ParseContent()
	if len(parts) != 2 {
		t.Fatalf("expected 2 content parts, got %d", len(parts))
	}
	if parts[0].Type != ContentTypeText || parts[0].Text != "hello" {
		t.Fatalf("unexpected text part: %+v", parts[0])
	}
	if image := parts[1].GetImageMedia(); image == nil || image.Url != "https://example.com/a.png" || image.Detail != "low" {
		t.Fatalf("unexpected image part: %+v", parts[1])
	}
}

func TestIsOpenAIReasoningOModelOnlyMatchesKnownReasoningFamilies(t *testing.T) {
	trueCases := []string{
		"o1",
		"o1-mini",
		"o3",
		"o3-mini",
		"o4-mini",
	}
	for _, model := range trueCases {
		if !IsOpenAIReasoningOModel(model) {
			t.Fatalf("expected %s to be recognized as OpenAI reasoning o-series", model)
		}
	}

	falseCases := []string{
		"o1preview",
		"o3mini",
		"opus",
		"openrouter/auto",
		"ollama",
		"omni-moderation-latest",
		"claude-opus-4-8",
	}
	for _, model := range falseCases {
		if IsOpenAIReasoningOModel(model) {
			t.Fatalf("did not expect %s to be recognized as OpenAI reasoning o-series", model)
		}
	}
}

func TestOpenAIResponsesRequestPreservesCodexParameters(t *testing.T) {
	raw := []byte(`{
		"model":"gpt-5-codex",
		"input":[
			{"role":"user","content":[{"type":"input_text","text":"continue"}]},
			{"type":"function_call_output","call_id":"call_1","output":"ok"}
		],
		"stream":true,
		"stream_options":{"include_usage":true,"include_obfuscation":true},
		"tools":[{"type":"function","name":"shell","parameters":{"type":"object"}}],
		"tool_choice":{"type":"function","name":"shell"},
		"parallel_tool_calls":false,
		"previous_response_id":"resp_prev",
		"conversation":"auto",
		"context_management":{"truncation":"auto"},
		"truncation":"auto",
		"max_tool_calls":8,
		"top_logprobs":2,
		"safety_identifier":"user_123",
		"user":{"id":"codex-user"}
	}`)

	var req OpenAIResponsesRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatalf("unmarshal responses request: %v", err)
	}
	if !req.IsStream(nil) {
		t.Fatal("expected stream=true to be detected")
	}
	if req.StreamOptions == nil || !req.StreamOptions.IncludeObfuscation {
		t.Fatalf("expected responses include_obfuscation flag to be true, got %#v", req.StreamOptions)
	}
	if req.PreviousResponseID != "resp_prev" {
		t.Fatalf("previous_response_id = %q", req.PreviousResponseID)
	}
	if req.MaxToolCalls == nil || *req.MaxToolCalls != 8 {
		t.Fatalf("max_tool_calls = %#v, want 8", req.MaxToolCalls)
	}
	if req.TopLogProbs == nil || *req.TopLogProbs != 2 {
		t.Fatalf("top_logprobs = %#v, want 2", req.TopLogProbs)
	}

	out, err := json.Marshal(&req)
	if err != nil {
		t.Fatalf("marshal responses request: %v", err)
	}
	var roundTrip map[string]any
	if err := json.Unmarshal(out, &roundTrip); err != nil {
		t.Fatalf("unmarshal marshalled responses request: %v", err)
	}
	streamOptions, ok := roundTrip["stream_options"].(map[string]any)
	if !ok || streamOptions["include_obfuscation"] != true {
		t.Fatalf("expected Responses stream options to preserve include_obfuscation: %s", out)
	}
	if _, exists := streamOptions["include_usage"]; exists {
		t.Fatalf("expected Responses stream options to ignore include_usage: %s", out)
	}
	for _, key := range []string{
		"stream",
		"stream_options",
		"tools",
		"tool_choice",
		"parallel_tool_calls",
		"previous_response_id",
		"conversation",
		"context_management",
		"truncation",
		"max_tool_calls",
		"top_logprobs",
		"safety_identifier",
		"user",
	} {
		if _, ok := roundTrip[key]; !ok {
			t.Fatalf("expected %q to be preserved in marshalled request: %s", key, out)
		}
	}
}
