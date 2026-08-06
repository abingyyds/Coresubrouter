package vertex

import (
	"testing"

	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
)

func TestResolveVertexClaudeModelName(t *testing.T) {
	tests := map[string]string{
		"claude-opus-5-max":                   "claude-opus-5",
		"claude-fable-5":                      "claude-fable-5",
		"claude-fable-5-xhigh":                "claude-fable-5",
		"claude-sonnet-5-thinking":            "claude-sonnet-5",
		"claude-opus-4-8-max":                 "claude-opus-4-8",
		"claude-sonnet-4-5-20250929-thinking": "claude-sonnet-4-5@20250929",
	}

	for input, want := range tests {
		if got := resolveVertexClaudeModelName(input); got != want {
			t.Fatalf("resolveVertexClaudeModelName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestAdaptorInitNormalizesGeminiImageAlias(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gemini-banana-2.0"}}
	adaptor := &Adaptor{}
	adaptor.Init(info)
	if adaptor.RequestMode != RequestModeGemini || info.UpstreamModelName != "gemini-3.1-flash-image" {
		t.Fatalf("request mode=%d upstream=%q", adaptor.RequestMode, info.UpstreamModelName)
	}
}
