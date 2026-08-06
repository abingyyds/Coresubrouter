package claude

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/types"
)

func TestAzureClaudeRequestURLKeepsProxyBaseURL(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeChatCompletions,
		RelayFormat:    types.RelayFormatClaude,
		RequestURLPath: "/v1/messages",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzureClaude,
			ChannelBaseUrl:    "https://new-api-production-c1a0.up.railway.app",
			UpstreamModelName: "claude-opus-4-8",
		},
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	want := "https://new-api-production-c1a0.up.railway.app/v1/messages"
	if got != want {
		t.Fatalf("GetRequestURL = %q, want %q", got, want)
	}
}

func TestAzureClaudeRequestURLAddsAnthropicForFoundryRoot(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeChatCompletions,
		RelayFormat:    types.RelayFormatClaude,
		RequestURLPath: "/v1/messages",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzureClaude,
			ChannelBaseUrl:    "https://example.services.ai.azure.com",
			UpstreamModelName: "claude-opus-4-8",
		},
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	want := "https://example.services.ai.azure.com/anthropic/v1/messages"
	if got != want {
		t.Fatalf("GetRequestURL = %q, want %q", got, want)
	}
}
