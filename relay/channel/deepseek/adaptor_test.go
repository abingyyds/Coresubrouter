package deepseek

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
)

func TestApplyDeepSeekV4OpenAIThinkingSuffix(t *testing.T) {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "deepseek-v4-pro-max",
		},
	}
	req := &dto.GeneralOpenAIRequest{Model: "deepseek-v4-pro-max"}

	if err := applyDeepSeekV4OpenAIThinkingSuffix(info, req); err != nil {
		t.Fatal(err)
	}
	if req.Model != "deepseek-v4-pro" {
		t.Fatalf("model = %q, want deepseek-v4-pro", req.Model)
	}
	if string(req.THINKING) != `{"type":"enabled"}` {
		t.Fatalf("thinking = %s", string(req.THINKING))
	}
	if req.ReasoningEffort != "max" || info.ReasoningEffort != "max" {
		t.Fatalf("reasoning effort mismatch: req=%q info=%q", req.ReasoningEffort, info.ReasoningEffort)
	}
}

func TestApplyDeepSeekV4ClaudeThinkingSuffixNone(t *testing.T) {
	req := &dto.ClaudeRequest{
		Model:        "deepseek-v4-flash-none",
		OutputConfig: []byte(`{"effort":"max"}`),
	}

	if err := applyDeepSeekV4ClaudeThinkingSuffix(nil, req); err != nil {
		t.Fatal(err)
	}
	if req.Model != "deepseek-v4-flash" {
		t.Fatalf("model = %q, want deepseek-v4-flash", req.Model)
	}
	if req.Thinking == nil || req.Thinking.Type != "disabled" {
		t.Fatalf("thinking = %#v, want disabled", req.Thinking)
	}
	if req.OutputConfig != nil {
		t.Fatalf("expected output_config cleared, got %s", string(req.OutputConfig))
	}
}
