package openai

import (
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

func stringPtr(s string) *string {
	return &s
}

func TestHandleLastResponseKeepsCostOnlyUsage(t *testing.T) {
	data := `{"id":"chatcmpl-cost","created":123,"model":"openrouter/test","choices":[],"usage":{"cost":0.0042}}`
	var responseID string
	var created int64
	var systemFingerprint string
	var modelName string
	usage := &dto.Usage{}
	containStreamUsage := false
	shouldSendLastResponse := true
	info := &relaycommon.RelayInfo{ShouldIncludeUsage: true}

	err := handleLastResponse(data, &responseID, &created, &systemFingerprint, &modelName, &usage, &containStreamUsage, info, &shouldSendLastResponse)
	if err != nil {
		t.Fatal(err)
	}
	if !containStreamUsage {
		t.Fatal("cost-only final streaming usage should be retained")
	}
	cost, ok := usage.Cost.(float64)
	if !ok || math.Abs(cost-0.0042) > 1e-12 {
		t.Fatalf("usage cost = %#v, want 0.0042", usage.Cost)
	}
}

func TestProcessTokensIgnoresDoneMarkers(t *testing.T) {
	streamItems := []string{
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{"content":"hello"}}]}`,
		"[DONE]",
		"data: [DONE]",
	}

	var responseTextBuilder strings.Builder
	var toolCount int
	err := processTokens(relayconstant.RelayModeChatCompletions, streamItems, &responseTextBuilder, &toolCount)
	if err != nil {
		t.Fatalf("expected done markers to be ignored, got error: %v", err)
	}
	if got := responseTextBuilder.String(); got != "hello" {
		t.Fatalf("expected content to be preserved, got %q", got)
	}
}

func TestResolveLastUsableStreamDataFallsBackFromDoneMarker(t *testing.T) {
	streamItems := []string{
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{"content":"hello"}}]}`,
		"[DONE]",
	}

	got := resolveLastUsableStreamData("[DONE]", streamItems)
	if got != streamItems[0] {
		t.Fatalf("expected last usable chunk, got %q", got)
	}
}

func TestOpenaiHandlerOpenRouterEmptyResponseReturnsEmptyResponseError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"id":"resp_1","object":"chat.completion","model":"openai/gpt-4.1","choices":[],"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}`)),
	}

	usage, err := OpenaiHandler(ctx, &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenRouter,
			UpstreamModelName: "openai/gpt-4.1",
		},
		RelayFormat: types.RelayFormatOpenAI,
	}, resp)
	if err == nil {
		t.Fatalf("expected empty upstream response error")
	}
	if got := err.GetErrorCode(); got != types.ErrorCodeEmptyResponse {
		t.Fatalf("expected empty response error code, got %s", got)
	}
	if usage == nil || usage.TotalTokens != 0 {
		t.Fatalf("expected zero usage for empty upstream response, got %#v", usage)
	}
}

func TestOpenaiHandlerOpenRouterEnterpriseEmptyPayloadReturnsEmptyResponseError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"success":true,"data":{"id":"resp_2","object":"chat.completion","model":"openai/gpt-4.1","choices":[],"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}}`)),
	}

	usage, err := OpenaiHandler(ctx, &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenRouter,
			UpstreamModelName: "openai/gpt-4.1",
			ChannelOtherSettings: dto.ChannelOtherSettings{
				OpenRouterEnterprise: func() *bool { v := true; return &v }(),
			},
		},
		RelayFormat: types.RelayFormatOpenAI,
	}, resp)
	if err == nil {
		t.Fatalf("expected empty enterprise upstream response error")
	}
	if got := err.GetErrorCode(); got != types.ErrorCodeEmptyResponse {
		t.Fatalf("expected empty response error code, got %s", got)
	}
	if usage == nil || usage.TotalTokens != 0 {
		t.Fatalf("expected zero usage for enterprise empty upstream response, got %#v", usage)
	}
}

func TestOaiStreamHandlerEmptyStreamDoesNotReturnEmptyResponseError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/chat/completions", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader("")),
	}

	usage, err := OaiStreamHandler(ctx, &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeOpenRouter,
			UpstreamModelName: "openai/gpt-4.1",
		},
		RelayFormat:        types.RelayFormatOpenAI,
		ShouldIncludeUsage: true,
	}, resp)
	if err != nil {
		t.Fatalf("expected no error for empty upstream stream, got %v", err)
	}
	if usage == nil {
		t.Fatalf("expected usage to be returned")
	}
}

func TestOaiResponsesStreamHandlerBuffersSubrouterErrorBeforeUsableOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`event: response.created`,
			`data: {"type":"response.created","response":{"id":"resp_retry","status":"in_progress"}}`,
			``,
			`event: response.failed`,
			`data: {"type":"response.failed","response":{"id":"resp_retry","status":"failed","error":{"message":"exceeded retry limit, last status: 429 Too Many Requests","type":"rate_limit_error","code":"rate_limit_exceeded"}}}`,
			``,
		}, "\n"))),
	}

	usage, err := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		TokenGroup:  "subrouter",
		RelayFormat: types.RelayFormatOpenAIResponses,
		IsStream:    true,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "gpt-test",
		},
	}, resp)
	if err == nil {
		t.Fatalf("expected retryable responses stream error")
	}
	if err.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", err.StatusCode)
	}
	if types.IsSkipRetryError(err) {
		t.Fatalf("expected early stream failure to remain retryable")
	}
	if usage != nil {
		t.Fatalf("expected no usage on failed stream, got %#v", usage)
	}
	if body := recorder.Body.String(); body != "" {
		t.Fatalf("expected buffered error stream not to be written to downstream, got %q", body)
	}
}

func TestOaiResponsesStreamHandlerPassesCodexTurnStateHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":       []string{"text/event-stream"},
			"X-Codex-Turn-State": []string{"turn-state-123"},
			"X-Request-Id":       []string{"req-123"},
		},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`event: response.completed`,
			`data: {"type":"response.completed","response":{"id":"resp_123","status":"completed","usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
			``,
		}, "\n"))),
	}

	usage, err := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		IsStream:    true,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "gpt-test",
		},
	}, resp)
	if err != nil {
		t.Fatalf("expected no stream error, got %v", err)
	}
	if usage == nil || usage.TotalTokens != 2 {
		t.Fatalf("expected usage from completed response, got %#v", usage)
	}
	if got := recorder.Header().Get("X-Codex-Turn-State"); got != "turn-state-123" {
		t.Fatalf("expected X-Codex-Turn-State to passthrough, got %q", got)
	}
	if got := recorder.Header().Get("X-Request-Id"); got != "req-123" {
		t.Fatalf("expected X-Request-Id to passthrough, got %q", got)
	}
}

func TestInferResponsesStreamErrorStatusCodeFromRetryLimit429Message(t *testing.T) {
	got := inferResponsesStreamErrorStatusCode(&types.OpenAIError{
		Message: "exceeded retry limit, last status: 429 Too Many Requests",
		Type:    "upstream_error",
		Code:    "upstream_error",
	})
	if got != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", got)
	}
}

func TestResponsesStreamErrorToAPIErrorSkipsRetryAfterDownstreamWrite(t *testing.T) {
	err := responsesStreamErrorToAPIError(dto.ResponsesStreamResponse{
		Type: "response.failed",
		Response: &dto.OpenAIResponsesResponse{
			Error: map[string]interface{}{
				"message": "exceeded retry limit, last status: 429 Too Many Requests",
				"type":    "rate_limit_error",
				"code":    "rate_limit_exceeded",
			},
		},
	}, true)

	if err.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", err.StatusCode)
	}
	if !types.IsSkipRetryError(err) {
		t.Fatalf("expected stream error after downstream write to skip retry")
	}
}

func TestExtractLlamaCachedTokensFromBody(t *testing.T) {
	cachedTokens, ok := extractLlamaCachedTokensFromBody([]byte(`{"timings":{"cache_n":321}}`))
	if !ok {
		t.Fatalf("expected cached tokens to be extracted")
	}
	if cachedTokens != 321 {
		t.Fatalf("expected cached tokens 321, got %d", cachedTokens)
	}
}

func TestHasUsableChatCompletionOutputReasoningOnlyTrue(t *testing.T) {
	resp := &dto.OpenAITextResponse{
		Choices: []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					ReasoningContent: stringPtr("thinking only"),
				},
			},
		},
	}

	if !HasUsableChatCompletionOutput(resp, nil) {
		t.Fatalf("expected reasoning-only response to be treated as usable output")
	}
}

func TestHasUsableChatCompletionOutputVideoURLTrue(t *testing.T) {
	resp := &dto.OpenAITextResponse{
		Choices: []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					Content: []any{
						map[string]any{
							"type": "video_url",
							"video_url": map[string]any{
								"url": "https://example.com/demo.mp4",
							},
						},
					},
				},
			},
		},
	}

	if !HasUsableChatCompletionOutput(resp, nil) {
		t.Fatalf("expected video output to be treated as usable output")
	}
}

func TestHasUsableChatCompletionOutputRawImageBase64True(t *testing.T) {
	resp := &dto.OpenAITextResponse{
		Choices: []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{
					ReasoningContent: stringPtr("thinking only"),
				},
			},
		},
	}
	raw := []byte(`{
		"choices":[{"message":{"role":"assistant","content":""}}],
		"images":[{"b64_json":"Zm9v"}]
	}`)

	if !HasUsableChatCompletionOutput(resp, raw) {
		t.Fatalf("expected raw image base64 payload to be treated as usable output")
	}
}

func TestHasUsableChatCompletionOutputImageMetadataOnlyFalse(t *testing.T) {
	resp := &dto.OpenAITextResponse{
		Choices: []dto.OpenAITextResponseChoice{
			{
				Message: dto.Message{Content: ""},
			},
		},
	}
	raw := []byte(`{
		"choices":[{"message":{"role":"assistant","content":""}}],
		"output":[{"type":"image_generation_call","quality":"high","size":"1024x1024"}]
	}`)

	if HasUsableChatCompletionOutput(resp, raw) {
		t.Fatalf("expected metadata-only image payload to remain unusable")
	}
}

func TestHasUsableChatCompletionStreamOutputReasoningOnlyTrue(t *testing.T) {
	streamItems := []string{
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{"reasoning_content":"thinking only"}}]}`,
		`{"id":"chatcmpl-1","object":"chat.completion.chunk","created":1,"model":"test","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
	}

	if !HasUsableChatCompletionStreamOutput(streamItems) {
		t.Fatalf("expected reasoning-only stream to be treated as usable output")
	}
}

func TestHasUsableChatCompletionStreamOutputRawImageEventTrue(t *testing.T) {
	streamItems := []string{
		`{"type":"response.output_item.done","item":{"type":"output_image","bytes_base64_encoded":"Zm9v"}}`,
	}

	if !HasUsableChatCompletionStreamOutput(streamItems) {
		t.Fatalf("expected image event stream to be treated as usable output")
	}
}

func TestResponsesStreamReasoningTextDelta(t *testing.T) {
	got := responsesStreamReasoningText(dto.ResponsesStreamResponse{
		Type:  "response.reasoning_text.delta",
		Delta: "thinking only",
	})
	if got != "thinking only" {
		t.Fatalf("expected reasoning text delta, got %q", got)
	}
}

func TestResponsesStreamReasoningTextCompletedSummary(t *testing.T) {
	got := responsesStreamReasoningText(dto.ResponsesStreamResponse{
		Type: "response.completed",
		Response: &dto.OpenAIResponsesResponse{
			Reasoning: &dto.Reasoning{Summary: " thinking only "},
		},
	})
	if got != "thinking only" {
		t.Fatalf("expected completed reasoning summary, got %q", got)
	}
}
