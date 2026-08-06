package channel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	appconstant "github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/setting/model_setting"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

func TestSetupApiRequestHeaderImageNonStreamUsesJSONAccept(t *testing.T) {
	c := newHeaderPassthroughTestContext(http.Header{
		"Content-Type": {"application/json"},
		"Accept":       {"text/event-stream"},
	})
	header := make(http.Header)
	SetupApiRequestHeader(&relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeImagesGenerations,
		IsStream:  false,
	}, c, &header)

	if got := header.Get("Accept"); got != "application/json" {
		t.Fatalf("expected non-stream image request to use JSON Accept, got %q", got)
	}
}

func newHeaderPassthroughTestContext(headers http.Header) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	for key, values := range headers {
		for _, value := range values {
			c.Request.Header.Add(key, value)
		}
	}
	return c
}

func TestApplyAutomaticPassthroughHeadersOpenAIKeepsUpstreamAuth(t *testing.T) {
	oldGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled
	model_setting.GetGlobalSettings().PassThroughRequestEnabled = false
	defer func() {
		model_setting.GetGlobalSettings().PassThroughRequestEnabled = oldGlobal
	}()

	c := newHeaderPassthroughTestContext(http.Header{
		"Accept":                {"application/json"},
		"Authorization":         {"Bearer client-token"},
		"Content-Type":          {"application/json"},
		"Cookie":                {"session=client"},
		"OpenAI-Beta":           {"responses=experimental"},
		"User-Agent":            {"codex_cli_rs/0.125.0"},
		"X-Api-Key":             {"client-api-key"},
		"X-Codex-Beta-Features": {"responses_trace"},
		"X-Not-Forwarded":       {"drop-me"},
	})
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/responses", nil)
	req.Header.Set("Authorization", "Bearer upstream-token")
	req.Header.Set("X-Api-Key", "upstream-api-key")

	applyAutomaticPassthroughHeaders(req, c, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{PassThroughBodyEnabled: true},
		},
	})

	if got := req.Header.Get("Authorization"); got != "Bearer upstream-token" {
		t.Fatalf("expected upstream authorization to be preserved, got %q", got)
	}
	if got := req.Header.Get("X-Api-Key"); got != "upstream-api-key" {
		t.Fatalf("expected upstream x-api-key to be preserved, got %q", got)
	}
	if got := req.Header.Get("OpenAI-Beta"); got != "responses=experimental" {
		t.Fatalf("expected OpenAI-Beta to passthrough, got %q", got)
	}
	if got := req.Header.Get("User-Agent"); got != "codex_cli_rs/0.125.0" {
		t.Fatalf("expected User-Agent to passthrough, got %q", got)
	}
	if got := req.Header.Get("X-Codex-Beta-Features"); got != "responses_trace" {
		t.Fatalf("expected X-Codex-Beta-Features to passthrough, got %q", got)
	}
	if got := req.Header.Get("Cookie"); got != "" {
		t.Fatalf("expected Cookie to be filtered, got %q", got)
	}
	if got := req.Header.Get("X-Not-Forwarded"); got != "" {
		t.Fatalf("expected non-whitelisted header to be filtered, got %q", got)
	}
}

func TestProcessHeaderOverrideRejectsClientCredentialPlaceholder(t *testing.T) {
	c := newHeaderPassthroughTestContext(http.Header{"Authorization": {"Bearer client-token"}})
	_, err := processHeaderOverride(&relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ApiKey: "merchant-key",
			HeadersOverride: map[string]interface{}{
				"Authorization": "{client_header:Authorization}",
			},
		},
	}, c)
	if err == nil {
		t.Fatal("expected client authorization placeholder to be rejected")
	}
}

func TestProcessHeaderOverrideRejectsCustomCredentialPlaceholder(t *testing.T) {
	c := newHeaderPassthroughTestContext(http.Header{"X-Merchant-Token": {"client-token"}})
	_, err := processHeaderOverride(&relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ApiKey: "merchant-key",
			HeadersOverride: map[string]interface{}{
				"X-Merchant-Token": "{client_header:X-Merchant-Token}",
			},
		},
	}, c)
	if err == nil {
		t.Fatal("expected custom credential placeholder to be rejected")
	}
}

func TestApplyAutomaticPassthroughHeadersCodexResponsesFallback(t *testing.T) {
	oldGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled
	model_setting.GetGlobalSettings().PassThroughRequestEnabled = false
	defer func() {
		model_setting.GetGlobalSettings().PassThroughRequestEnabled = oldGlobal
	}()

	c := newHeaderPassthroughTestContext(http.Header{
		"Authorization":            {"Bearer client-token"},
		"Content-Type":             {"application/json; charset=utf-8"},
		"Originator":               {"codex_cli_rs"},
		"Session-Id":               {"session-123"},
		"Session_id":               {"legacy-session-123"},
		"Thread-Id":                {"thread-123"},
		"User-Agent":               {"codex_cli_rs/0.125.0"},
		"X-Codex-Beta-Features":    {"responses_trace"},
		"X-Codex-Installation-Id":  {"install-123"},
		"X-Codex-Parent-Thread-Id": {"parent-thread-123"},
		"X-Codex-Turn-Metadata":    {`{"turn_id":"turn-123"}`},
		"X-Codex-Turn-State":       {"turn-state-123"},
		"X-Codex-Window-Id":        {"window-123"},
		"X-Client-Request-Id":      {"request-123"},
		"X-OAI-Attestation":        {"attestation-123"},
		"X-OpenAI-Subagent":        {"compact"},
		"X-Not-Forwarded":          {"drop-me"},
	})
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/responses", nil)
	req.Header.Set("Authorization", "Bearer upstream-token")
	req.Header.Set("Content-Type", "application/json")

	applyAutomaticPassthroughHeaders(req, c, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{PassThroughBodyEnabled: false},
		},
	})

	assertHeader := func(name, want string) {
		t.Helper()
		if got := req.Header.Get(name); got != want {
			t.Fatalf("expected %s to passthrough as %q, got %q", name, want, got)
		}
	}
	if got := req.Header.Get("Authorization"); got != "Bearer upstream-token" {
		t.Fatalf("expected upstream authorization to be preserved, got %q", got)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected upstream content-type to be preserved, got %q", got)
	}
	assertHeader("Originator", "codex_cli_rs")
	assertHeader("Session-Id", "session-123")
	assertHeader("Session_id", "legacy-session-123")
	assertHeader("Thread-Id", "thread-123")
	assertHeader("User-Agent", "codex_cli_rs/0.125.0")
	assertHeader("X-Codex-Beta-Features", "responses_trace")
	assertHeader("X-Codex-Installation-Id", "install-123")
	assertHeader("X-Codex-Parent-Thread-Id", "parent-thread-123")
	assertHeader("X-Codex-Turn-Metadata", `{"turn_id":"turn-123"}`)
	assertHeader("X-Codex-Turn-State", "turn-state-123")
	assertHeader("X-Codex-Window-Id", "window-123")
	assertHeader("X-Client-Request-Id", "request-123")
	assertHeader("X-OAI-Attestation", "attestation-123")
	assertHeader("X-OpenAI-Subagent", "compact")
	if got := req.Header.Get("X-Not-Forwarded"); got != "" {
		t.Fatalf("expected non-whitelisted header to be filtered, got %q", got)
	}
}

func TestApplyAutomaticPassthroughHeadersResponsesFallbackRequiresCodexSignal(t *testing.T) {
	oldGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled
	model_setting.GetGlobalSettings().PassThroughRequestEnabled = false
	defer func() {
		model_setting.GetGlobalSettings().PassThroughRequestEnabled = oldGlobal
	}()

	c := newHeaderPassthroughTestContext(http.Header{
		"Session-Id": {"session-123"},
	})
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/responses", nil)

	applyAutomaticPassthroughHeaders(req, c, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{PassThroughBodyEnabled: false},
		},
	})

	if got := req.Header.Get("Session-Id"); got != "" {
		t.Fatalf("expected non-codex responses request to skip fallback passthrough, got %q", got)
	}
}

func TestApplyAutomaticPassthroughHeadersCodexKeepsStrictContentType(t *testing.T) {
	oldGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled
	model_setting.GetGlobalSettings().PassThroughRequestEnabled = false
	defer func() {
		model_setting.GetGlobalSettings().PassThroughRequestEnabled = oldGlobal
	}()

	c := newHeaderPassthroughTestContext(http.Header{
		"Content-Type":          {"application/json; charset=utf-8"},
		"Originator":            {"codex_cli_rs"},
		"X-Codex-Turn-Metadata": {`{"turn_id":"turn-123"}`},
	})
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/backend-api/codex/responses", nil)
	req.Header.Set("Content-Type", "application/json")

	applyAutomaticPassthroughHeaders(req, c, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		ChannelMeta: &relaycommon.ChannelMeta{
			ApiType: appconstant.APITypeCodex,
			ChannelSetting: dto.ChannelSettings{
				PassThroughBodyEnabled: true,
			},
		},
	})

	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected codex strict content-type to be preserved, got %q", got)
	}
	if got := req.Header.Get("X-Codex-Turn-Metadata"); got != `{"turn_id":"turn-123"}` {
		t.Fatalf("expected codex trace header to passthrough, got %q", got)
	}
}

func TestApplyAutomaticPassthroughHeadersClaudeWhitelist(t *testing.T) {
	oldGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled
	model_setting.GetGlobalSettings().PassThroughRequestEnabled = false
	defer func() {
		model_setting.GetGlobalSettings().PassThroughRequestEnabled = oldGlobal
	}()

	c := newHeaderPassthroughTestContext(http.Header{
		"Anthropic-Version":        {"2023-06-01"},
		"OpenAI-Beta":              {"responses=experimental"},
		"X-Claude-Code-Session-Id": {"sid-123"},
		"X-Stainless-Timeout":      {"60"},
	})
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/messages", nil)
	req.Header.Set("X-Api-Key", "upstream-api-key")

	applyAutomaticPassthroughHeaders(req, c, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatClaude,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{PassThroughBodyEnabled: true},
		},
	})

	if got := req.Header.Get("X-Api-Key"); got != "upstream-api-key" {
		t.Fatalf("expected upstream x-api-key to be preserved, got %q", got)
	}
	if got := req.Header.Get("Anthropic-Version"); got != "2023-06-01" {
		t.Fatalf("expected Anthropic-Version to passthrough, got %q", got)
	}
	if got := req.Header.Get("X-Claude-Code-Session-Id"); got != "sid-123" {
		t.Fatalf("expected X-Claude-Code-Session-Id to passthrough, got %q", got)
	}
	if got := req.Header.Get("X-Stainless-Timeout"); got != "60" {
		t.Fatalf("expected X-Stainless-Timeout to passthrough, got %q", got)
	}
	if got := req.Header.Get("OpenAI-Beta"); got != "" {
		t.Fatalf("expected OpenAI-Beta to be filtered for Claude, got %q", got)
	}
}

func TestApplyAutomaticPassthroughHeadersDisabled(t *testing.T) {
	oldGlobal := model_setting.GetGlobalSettings().PassThroughRequestEnabled
	model_setting.GetGlobalSettings().PassThroughRequestEnabled = false
	defer func() {
		model_setting.GetGlobalSettings().PassThroughRequestEnabled = oldGlobal
	}()

	c := newHeaderPassthroughTestContext(http.Header{
		"Accept": {"application/json"},
	})
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/responses", nil)

	applyAutomaticPassthroughHeaders(req, c, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelSetting: dto.ChannelSettings{PassThroughBodyEnabled: false},
		},
	})

	if got := req.Header.Get("Accept"); got != "" {
		t.Fatalf("expected disabled automatic passthrough to leave headers untouched, got %q", got)
	}
}

func TestRemoveContradictoryResponsesLiteHeaderForImageGeneration(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/responses", nil)
	req.Header.Set(codexResponsesLiteHeader, "true")
	info := &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		Request: &dto.OpenAIResponsesRequest{
			Tools: json.RawMessage("[{\"type\":\"image_generation\"},{\"type\":\"function\",\"name\":\"probe\"}]"),
		},
	}

	removeContradictoryResponsesLiteHeader(req, info)

	if got := req.Header.Get(codexResponsesLiteHeader); got != "" {
		t.Fatalf("Responses Lite header should be removed for top-level image_generation, got %q", got)
	}
}

func TestKeepResponsesLiteHeaderForLiteCompatibleTools(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/responses", nil)
	req.Header.Set(codexResponsesLiteHeader, "true")
	info := &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		Request: &dto.OpenAIResponsesRequest{
			Tools: json.RawMessage("[{\"type\":\"function\",\"name\":\"probe\"}]"),
		},
	}

	removeContradictoryResponsesLiteHeader(req, info)

	if got := req.Header.Get(codexResponsesLiteHeader); got != "true" {
		t.Fatalf("Responses Lite header should be preserved for compatible tools, got %q", got)
	}
}
