package claude

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
)

func TestRequestOpenAI2ClaudeMessageKeepsToolUseBlockOnMalformedArguments(t *testing.T) {
	msg := dto.Message{
		Role:    "assistant",
		Content: nil,
	}
	msg.SetToolCalls([]dto.ToolCallRequest{
		{
			ID:   "call_malformed",
			Type: "function",
			Function: dto.FunctionRequest{
				Name:      "search",
				Arguments: "{not-json",
			},
		},
	})

	req, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{
		Model:    "claude-sonnet-4-5",
		Messages: []dto.Message{msg},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(req.Messages) < 2 {
		t.Fatalf("expected inserted user placeholder plus assistant message, got %d messages", len(req.Messages))
	}

	assistant := req.Messages[len(req.Messages)-1]
	content, err := assistant.ParseContent()
	if err != nil {
		t.Fatalf("parse content failed: %v", err)
	}
	if len(content) != 1 {
		t.Fatalf("expected one tool_use block, got %d", len(content))
	}
	if content[0].Type != "tool_use" {
		t.Fatalf("expected tool_use block, got %s", content[0].Type)
	}
	inputMap, ok := content[0].Input.(map[string]any)
	if !ok {
		t.Fatalf("expected tool_use input map, got %T", content[0].Input)
	}
	if len(inputMap) != 0 {
		t.Fatalf("expected empty object fallback, got %+v", inputMap)
	}
}
