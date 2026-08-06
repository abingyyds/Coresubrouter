package common

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
)

func TestGetFullRequestURLAvoidsDuplicateV1(t *testing.T) {
	got := GetFullRequestURL("https://provider.example/v1", "/v1/videos", constant.ChannelTypeOpenAI)
	if got != "https://provider.example/v1/videos" {
		t.Fatalf("URL = %q, want https://provider.example/v1/videos", got)
	}
}

func TestGetFullRequestURLKeepsCloudflareGatewayRouting(t *testing.T) {
	base := "https://gateway.ai.cloudflare.com/v1/account/gateway/openai"
	got := GetFullRequestURL(base, "/v1/videos", constant.ChannelTypeOpenAI)
	want := base + "/videos"
	if got != want {
		t.Fatalf("URL = %q, want %q", got, want)
	}
}
