package claude

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
)

func TestRequestOpenAI2ClaudeMessageMapsClaudeOpus47EffortSuffixToAdaptiveThinking(t *testing.T) {
	req, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{
		Model: "claude-opus-4-7-max",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if req.Model != "claude-opus-4-7" {
		t.Fatalf("expected base model claude-opus-4-7, got %s", req.Model)
	}
	if req.Thinking == nil {
		t.Fatalf("expected adaptive thinking to be enabled")
	}
	if req.Thinking.Type != "adaptive" {
		t.Fatalf("expected adaptive thinking type, got %s", req.Thinking.Type)
	}
	if string(req.OutputConfig) != `{"effort":"max"}` {
		t.Fatalf("expected output_config to encode max effort, got %s", string(req.OutputConfig))
	}
	if req.TopP != 0 {
		t.Fatalf("expected top_p to be cleared, got %v", req.TopP)
	}
	if req.Temperature != nil {
		t.Fatalf("expected temperature to be cleared, got %+v", req.Temperature)
	}
	if req.TopK != 0 {
		t.Fatalf("expected top_k to be cleared, got %v", req.TopK)
	}
}

func TestRequestOpenAI2ClaudeMessageMapsClaudeOpus48EffortSuffixToAdaptiveThinking(t *testing.T) {
	req, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{
		Model: "claude-opus-4-8-xhigh",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if req.Model != "claude-opus-4-8" {
		t.Fatalf("expected base model claude-opus-4-8, got %s", req.Model)
	}
	if req.Thinking == nil {
		t.Fatalf("expected adaptive thinking to be enabled")
	}
	if req.Thinking.Type != "adaptive" {
		t.Fatalf("expected adaptive thinking type, got %s", req.Thinking.Type)
	}
	if req.Thinking.Display != "summarized" {
		t.Fatalf("expected summarized adaptive thinking display, got %s", req.Thinking.Display)
	}
	if string(req.OutputConfig) != `{"effort":"xhigh"}` {
		t.Fatalf("expected output_config to encode xhigh effort, got %s", string(req.OutputConfig))
	}
	if req.TopP != 0 {
		t.Fatalf("expected top_p to be cleared, got %v", req.TopP)
	}
	if req.Temperature != nil {
		t.Fatalf("expected temperature to be cleared, got %+v", req.Temperature)
	}
	if req.TopK != 0 {
		t.Fatalf("expected top_k to be cleared, got %v", req.TopK)
	}
}

func TestRequestOpenAI2ClaudeMessageMapsClaudeOpus5MaxEffortToAdaptiveThinking(t *testing.T) {
	req, err := RequestOpenAI2ClaudeMessage(nil, dto.GeneralOpenAIRequest{
		Model: "claude-opus-5-max",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if req.Model != "claude-opus-5" {
		t.Fatalf("expected base model claude-opus-5, got %s", req.Model)
	}
	if req.Thinking == nil || req.Thinking.Type != "adaptive" {
		t.Fatalf("expected adaptive thinking, got %+v", req.Thinking)
	}
	if req.Thinking.Display != "summarized" {
		t.Fatalf("expected summarized adaptive thinking display, got %s", req.Thinking.Display)
	}
	if string(req.OutputConfig) != `{"effort":"max"}` {
		t.Fatalf("expected output_config to encode max effort, got %s", string(req.OutputConfig))
	}
	if req.Temperature != nil || req.TopP != 0 || req.TopK != 0 {
		t.Fatalf("expected sampling parameters to be cleared, got temperature=%v top_p=%v top_k=%v", req.Temperature, req.TopP, req.TopK)
	}
}
