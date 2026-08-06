package openai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/relay/channel/openrouter"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

func TestConvertOpenAIRequestOpenRouterAnthropicThinkingIncludesEnabledReasoning(t *testing.T) {
	adaptor := &Adaptor{}
	request := &dto.GeneralOpenAIRequest{
		Model:    "anthropic/claude-sonnet-4",
		THINKING: json.RawMessage(`{"type":"enabled","budget_tokens":1536}`),
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenRouter,
			UpstreamModelName: "anthropic/claude-sonnet-4",
		},
		OriginModelName: "anthropic/claude-sonnet-4",
	}

	gotAny, err := adaptor.ConvertOpenAIRequest(nil, info, request)
	if err != nil {
		t.Fatalf("ConvertOpenAIRequest returned error: %v", err)
	}

	got, ok := gotAny.(*dto.GeneralOpenAIRequest)
	if !ok {
		t.Fatalf("expected *dto.GeneralOpenAIRequest, got %T", gotAny)
	}

	var reasoning openrouter.RequestReasoning
	if err := json.Unmarshal(got.Reasoning, &reasoning); err != nil {
		t.Fatalf("failed to unmarshal reasoning: %v", err)
	}
	if !reasoning.Enabled {
		t.Fatalf("expected reasoning.enabled=true, got %+v", reasoning)
	}
	if reasoning.MaxTokens != 1536 {
		t.Fatalf("expected reasoning.max_tokens=1536, got %+v", reasoning)
	}
	if got.THINKING != nil {
		t.Fatalf("expected THINKING to be cleared, got %s", string(got.THINKING))
	}
}

func TestGetRequestURLOpenRouterResponsesKeepsResponsesPathForClaudeFormat(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeOpenRouter,
			ChannelBaseUrl: "https://openrouter.ai/api",
		},
		RequestURLPath: "/v1/responses",
		RelayFormat:    types.RelayFormatClaude,
		RelayMode:      relayconstant.RelayModeResponses,
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	if got != "https://openrouter.ai/api/v1/responses" {
		t.Fatalf("expected responses path, got %q", got)
	}
}

func TestGetRequestURLAzureResponsesCompactUsesCompactPath(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeResponsesCompact,
		RelayFormat:    types.RelayFormatOpenAIResponsesCompaction,
		RequestURLPath: "/v1/responses/compact",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.openai.azure.com",
			ApiVersion:        "2025-04-01-preview",
			UpstreamModelName: "gpt-5",
			ChannelOtherSettings: dto.ChannelOtherSettings{
				AzureResponsesVersion: "2025-04-01-preview",
			},
		},
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	want := "https://example.openai.azure.com/openai/v1/responses/compact?api-version=2025-04-01-preview"
	if got != want {
		t.Fatalf("GetRequestURL = %q, want %q", got, want)
	}
}

func TestGetRequestURLAzureResponsesDefaultsToPreview(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeResponses,
		RelayFormat:    types.RelayFormatOpenAIResponses,
		RequestURLPath: "/v1/responses",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.openai.azure.com",
			ApiVersion:        "2025-04-01-preview",
			UpstreamModelName: "gpt-5",
		},
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	want := "https://example.openai.azure.com/openai/v1/responses?api-version=preview"
	if got != want {
		t.Fatalf("GetRequestURL = %q, want %q", got, want)
	}
}

func TestGetRequestURLAzureCognitiveResponsesCompactUsesCompactPath(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeResponsesCompact,
		RelayFormat:    types.RelayFormatOpenAIResponsesCompaction,
		RequestURLPath: "/v1/responses/compact",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.cognitiveservices.azure.com",
			ApiVersion:        "2025-04-01-preview",
			UpstreamModelName: "gpt-5",
		},
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	want := "https://example.cognitiveservices.azure.com/openai/responses/compact?api-version=2025-04-01-preview"
	if got != want {
		t.Fatalf("GetRequestURL = %q, want %q", got, want)
	}
}

func TestGetRequestURLAzureFoundryAnthropicUsesMessagesPath(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeChatCompletions,
		RelayFormat:    types.RelayFormatOpenAI,
		RequestURLPath: "/v1/chat/completions",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.services.ai.azure.com/anthropic",
			UpstreamModelName: "claude-sonnet-4-20250514",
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

func TestGetRequestURLAzureFoundryRootInfersAnthropicFromModel(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeChatCompletions,
		RelayFormat:    types.RelayFormatOpenAI,
		RequestURLPath: "/v1/chat/completions",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.services.ai.azure.com",
			UpstreamModelName: "claude-sonnet-4-20250514",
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

func TestGetRequestURLAzureFoundryRootInfersGeminiFromModel(t *testing.T) {
	adaptor := &Adaptor{}
	info := &relaycommon.RelayInfo{
		RelayMode:      relayconstant.RelayModeChatCompletions,
		RelayFormat:    types.RelayFormatOpenAI,
		RequestURLPath: "/v1/chat/completions",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.services.ai.azure.com",
			UpstreamModelName: "gemini-2.5-flash",
		},
	}

	got, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL returned error: %v", err)
	}
	want := "https://example.services.ai.azure.com/gemini/v1beta/models/gemini-2.5-flash:generateContent"
	if got != want {
		t.Fatalf("GetRequestURL = %q, want %q", got, want)
	}
}

func TestConvertOpenAIRequestAzureFoundryAnthropicUsesClaudePayload(t *testing.T) {
	adaptor := &Adaptor{}
	request := &dto.GeneralOpenAIRequest{
		Model: "claude-sonnet-4-20250514",
		Messages: []dto.Message{
			{Role: "user", Content: "hello"},
		},
		MaxTokens: 64,
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.services.ai.azure.com/anthropic",
			UpstreamModelName: "claude-sonnet-4-20250514",
		},
		OriginModelName: "claude-sonnet-4-20250514",
		RelayFormat:     types.RelayFormatOpenAI,
	}

	gotAny, err := adaptor.ConvertOpenAIRequest(nil, info, request)
	if err != nil {
		t.Fatalf("ConvertOpenAIRequest returned error: %v", err)
	}
	got, ok := gotAny.(*dto.ClaudeRequest)
	if !ok {
		t.Fatalf("expected *dto.ClaudeRequest, got %T", gotAny)
	}
	if got.Model != request.Model {
		t.Fatalf("converted model = %q, want %q", got.Model, request.Model)
	}
	if len(got.Messages) != 1 || got.Messages[0].Role != "user" {
		t.Fatalf("unexpected converted messages: %#v", got.Messages)
	}
}

func TestSetupRequestHeaderAzureFoundryAnthropicSetsAzureAndClaudeHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", nil)

	adaptor := &Adaptor{}
	header := http.Header{}

	err := adaptor.SetupRequestHeader(ctx, &header, &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.services.ai.azure.com/anthropic",
			ApiKey:            "azure-key",
			UpstreamModelName: "claude-sonnet-4-20250514",
		},
		OriginModelName: "claude-sonnet-4-20250514",
	})
	if err != nil {
		t.Fatalf("SetupRequestHeader returned error: %v", err)
	}

	if got := header.Get("api-key"); got != "azure-key" {
		t.Fatalf("api-key = %q, want azure-key", got)
	}
	if got := header.Get("x-api-key"); got != "azure-key" {
		t.Fatalf("x-api-key = %q, want azure-key", got)
	}
	if got := header.Get("anthropic-version"); got != "2023-06-01" {
		t.Fatalf("anthropic-version = %q, want 2023-06-01", got)
	}
}

func TestSetupRequestHeaderAzureFoundryGeminiSetsAzureAndGoogleHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", nil)

	adaptor := &Adaptor{}
	header := http.Header{}

	err := adaptor.SetupRequestHeader(ctx, &header, &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAzure,
			ChannelBaseUrl:    "https://example.services.ai.azure.com/gemini",
			ApiKey:            "azure-key",
			UpstreamModelName: "gemini-2.5-flash",
		},
		OriginModelName: "gemini-2.5-flash",
	})
	if err != nil {
		t.Fatalf("SetupRequestHeader returned error: %v", err)
	}

	if got := header.Get("api-key"); got != "azure-key" {
		t.Fatalf("api-key = %q, want azure-key", got)
	}
	if got := header.Get("x-goog-api-key"); got != "azure-key" {
		t.Fatalf("x-goog-api-key = %q, want azure-key", got)
	}
}

func TestSetupRequestHeaderOpenRouterSetsConditionalDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", nil)

	adaptor := &Adaptor{}
	header := http.Header{}

	err := adaptor.SetupRequestHeader(ctx, &header, &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: constant.ChannelTypeOpenRouter,
			ApiKey:      "test-key",
		},
	})
	if err != nil {
		t.Fatalf("SetupRequestHeader returned error: %v", err)
	}

	if got := header.Get("HTTP-Referer"); got != "https://subrouter.ai" {
		t.Fatalf("expected default HTTP-Referer, got %q", got)
	}
	if got := header.Get("X-OpenRouter-Title"); got != "SubRouter" {
		t.Fatalf("expected default X-OpenRouter-Title, got %q", got)
	}
}

func TestSetupRequestHeaderOpenRouterPreservesExistingTitleHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", nil)

	adaptor := &Adaptor{}
	header := http.Header{}
	header.Set("HTTP-Referer", "https://custom.example")
	header.Set("X-Title", "LegacyTitle")

	err := adaptor.SetupRequestHeader(ctx, &header, &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType: constant.ChannelTypeOpenRouter,
			ApiKey:      "test-key",
		},
	})
	if err != nil {
		t.Fatalf("SetupRequestHeader returned error: %v", err)
	}

	if got := header.Get("HTTP-Referer"); got != "https://custom.example" {
		t.Fatalf("expected existing HTTP-Referer preserved, got %q", got)
	}
	if got := header.Get("X-Title"); got != "LegacyTitle" {
		t.Fatalf("expected existing X-Title preserved, got %q", got)
	}
	if got := header.Get("X-OpenRouter-Title"); got != "" {
		t.Fatalf("expected no new X-OpenRouter-Title when legacy title exists, got %q", got)
	}
}
