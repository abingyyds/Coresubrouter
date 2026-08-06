package claude

import (
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
)

func TestFormatClaudeResponseInfoThinkingCountsAsUsable(t *testing.T) {
	thinking := "thinking only"
	claudeInfo := &ClaudeResponseInfo{
		ResponseText: strings.Builder{},
		Usage:        &dto.Usage{},
	}

	ok := FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "content_block_delta",
		Delta: &dto.ClaudeMediaMessage{
			Type:     "thinking_delta",
			Thinking: &thinking,
		},
	}, nil, claudeInfo)

	if !ok {
		t.Fatal("expected thinking delta to be handled")
	}
	if !claudeInfo.HasUsableOutput {
		t.Fatal("expected thinking delta to count as usable output")
	}
	if got := claudeInfo.ReasoningText.String(); got != thinking {
		t.Fatalf("expected thinking content in reasoning text, got %q", got)
	}
}

func TestStreamResponseClaude2OpenAIMapsSparseToolUseBlockIndexesToContiguousToolCallIndexes(t *testing.T) {
	claudeInfo := &ClaudeResponseInfo{}

	firstBlockIndex := 2
	first := StreamResponseClaude2OpenAI(&dto.ClaudeResponse{
		Type:  "content_block_start",
		Index: &firstBlockIndex,
		ContentBlock: &dto.ClaudeMediaMessage{
			Type: "tool_use",
			Id:   "toolu_first",
			Name: "first_tool",
		},
	}, claudeInfo)
	if first == nil || len(first.Choices) != 1 || len(first.Choices[0].Delta.ToolCalls) != 1 {
		t.Fatalf("expected first tool call chunk, got %+v", first)
	}
	if got := first.Choices[0].Delta.ToolCalls[0].Index; got == nil || *got != 0 {
		t.Fatalf("expected sparse Claude block index %d to map to OpenAI tool index 0, got %+v", firstBlockIndex, got)
	}

	secondBlockIndex := 5
	second := StreamResponseClaude2OpenAI(&dto.ClaudeResponse{
		Type:  "content_block_start",
		Index: &secondBlockIndex,
		ContentBlock: &dto.ClaudeMediaMessage{
			Type: "tool_use",
			Id:   "toolu_second",
			Name: "second_tool",
		},
	}, claudeInfo)
	if second == nil || len(second.Choices) != 1 || len(second.Choices[0].Delta.ToolCalls) != 1 {
		t.Fatalf("expected second tool call chunk, got %+v", second)
	}
	if got := second.Choices[0].Delta.ToolCalls[0].Index; got == nil || *got != 1 {
		t.Fatalf("expected sparse Claude block index %d to map to OpenAI tool index 1, got %+v", secondBlockIndex, got)
	}

	partialJson := `{"ok":true}`
	delta := StreamResponseClaude2OpenAI(&dto.ClaudeResponse{
		Type:  "content_block_delta",
		Index: &firstBlockIndex,
		Delta: &dto.ClaudeMediaMessage{
			Type:        "input_json_delta",
			PartialJson: &partialJson,
		},
	}, claudeInfo)
	if delta == nil || len(delta.Choices) != 1 || len(delta.Choices[0].Delta.ToolCalls) != 1 {
		t.Fatalf("expected tool call delta chunk, got %+v", delta)
	}
	if got := delta.Choices[0].Delta.ToolCalls[0].Index; got == nil || *got != 0 {
		t.Fatalf("expected later delta for Claude block %d to keep OpenAI tool index 0, got %+v", firstBlockIndex, got)
	}
}
