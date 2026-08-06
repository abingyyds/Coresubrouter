package sora

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/gin-gonic/gin"
)

func TestBuildRequestURLNormalizesOpenAIBasePath(t *testing.T) {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeOpenAI,
			ChannelBaseUrl: "https://provider.example/v1",
		},
	}
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	got, err := adaptor.BuildRequestURL(info)
	if err != nil {
		t.Fatalf("BuildRequestURL: %v", err)
	}
	if got != "https://provider.example/v1/videos" {
		t.Fatalf("URL = %q, want https://provider.example/v1/videos", got)
	}
}

func TestBuildRequestURLUsesCloudflareGatewayPath(t *testing.T) {
	base := "https://gateway.ai.cloudflare.com/v1/account/gateway/openai"
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeOpenAI,
			ChannelBaseUrl: base,
		},
	}
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	got, err := adaptor.BuildRequestURL(info)
	if err != nil {
		t.Fatalf("BuildRequestURL: %v", err)
	}
	if got != base+"/videos" {
		t.Fatalf("URL = %q, want %s/videos", got, base)
	}
}

func TestBuildRequestURLPreservesLegacyVideoGenerationPath(t *testing.T) {
	info := &relaycommon.RelayInfo{
		RequestURLPath: "/v1/video/generations?trace=1",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeSora,
			ChannelBaseUrl: "https://provider.example/v1",
		},
	}
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	got, err := adaptor.BuildRequestURL(info)
	if err != nil {
		t.Fatalf("BuildRequestURL: %v", err)
	}
	if got != "https://provider.example/v1/video/generations" {
		t.Fatalf("URL = %q, want https://provider.example/v1/video/generations", got)
	}
}

func TestShouldRetrySeedanceWithLegacyEndpoint(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/videos", nil)
	req.Header.Set("Content-Type", "application/json")
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = req
	info := &relaycommon.RelayInfo{
		OriginModelName: "seedance-2.0-fast-480p",
		RequestURLPath:  "/v1/videos",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "seedance-2.0-fast-480p",
		},
	}
	if !shouldRetrySeedanceWithLegacyEndpoint(ctx, info, http.StatusBadRequest, []byte(`{"error":{"message":"model seedance-2.0-fast-480p not found"}}`)) {
		t.Fatal("expected Seedance model-not-found response to retry the legacy endpoint")
	}
	info.UpstreamModelName = "sora-2"
	if shouldRetrySeedanceWithLegacyEndpoint(ctx, info, http.StatusBadRequest, []byte(`{"error":{"message":"model sora-2 not found"}}`)) {
		t.Fatal("Sora must not use the Seedance legacy fallback")
	}
}

func TestSeedanceResolutionAlias(t *testing.T) {
	tests := []struct {
		model      string
		wantModel  string
		resolution string
	}{
		{"seedance-2.0-fast-480p", "seedance-2.0-fast", "480p"},
		{"seedance-2.0-mini-720p", "seedance-2.0-mini", "720p"},
		{"seedance-2.0-1080p", "seedance-2.0", "1080p"},
		{"seedance-2.0-4k", "seedance-2.0", "4k"},
	}
	for _, tt := range tests {
		gotModel, gotResolution, ok := seedanceResolutionAlias(tt.model)
		if !ok || gotModel != tt.wantModel || gotResolution != tt.resolution {
			t.Fatalf("seedanceResolutionAlias(%q) = (%q, %q, %v), want (%q, %q, true)", tt.model, gotModel, gotResolution, ok, tt.wantModel, tt.resolution)
		}
	}
}

func TestRewriteSeedanceAliasRequest(t *testing.T) {
	got, err := rewriteSeedanceAliasRequest(
		[]byte(`{"model":"seedance-2.0-fast-480p","prompt":"test"}`),
		"seedance-2.0-fast",
		"480p",
	)
	if err != nil {
		t.Fatalf("rewriteSeedanceAliasRequest: %v", err)
	}
	var body map[string]interface{}
	if err := common.Unmarshal(got, &body); err != nil {
		t.Fatalf("unmarshal rewritten body: %v", err)
	}
	if body["model"] != "seedance-2.0-fast" || body["resolution"] != "480p" {
		t.Fatalf("rewritten body = %#v", body)
	}
}
