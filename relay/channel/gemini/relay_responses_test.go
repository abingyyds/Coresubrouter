package gemini

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/types"
	"github.com/gin-gonic/gin"
)

func TestGeminiResponsesHandlerConvertsNativeResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set(common.RequestIdKey, "gemini-responses-test")

	info := testGeminiResponsesRelayInfo(false)
	payload := dto.GeminiChatResponse{
		Candidates:    []dto.GeminiChatCandidate{{Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{Text: "hello"}}}}},
		UsageMetadata: dto.GeminiUsageMetadata{PromptTokenCount: 2, CandidatesTokenCount: 3, TotalTokenCount: 5},
	}
	body, err := common.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	usage, apiErr := GeminiResponsesHandler(c, info, &http.Response{Body: io.NopCloser(bytes.NewReader(body))})
	if apiErr != nil {
		t.Fatalf("unexpected API error: %v", apiErr)
	}
	if usage == nil || usage.PromptTokens != 2 || usage.CompletionTokens != 3 {
		t.Fatalf("unexpected usage: %#v", usage)
	}
	got := recorder.Body.String()
	for _, expected := range []string{`"object":"response"`, `"status":"completed"`, `"type":"output_text"`, `"text":"hello"`, `"input_tokens":2`, `"output_tokens":3`} {
		if !strings.Contains(got, expected) {
			t.Fatalf("response missing %q: %s", expected, got)
		}
	}
}

func TestGeminiResponsesStreamHandlerConvertsSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set(common.RequestIdKey, "gemini-responses-stream-test")

	stop := "STOP"
	first := dto.GeminiChatResponse{
		Candidates:    []dto.GeminiChatCandidate{{Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{{Text: "hello"}}}}},
		UsageMetadata: dto.GeminiUsageMetadata{PromptTokenCount: 2, CandidatesTokenCount: 3, TotalTokenCount: 5},
	}
	final := dto.GeminiChatResponse{
		Candidates:    []dto.GeminiChatCandidate{{FinishReason: &stop, Content: dto.GeminiChatContent{Role: "model"}}},
		UsageMetadata: dto.GeminiUsageMetadata{PromptTokenCount: 2, CandidatesTokenCount: 3, TotalTokenCount: 5},
	}
	firstBody, _ := common.Marshal(first)
	finalBody, _ := common.Marshal(final)
	stream := "data: " + string(firstBody) + "\n\n" + "data: " + string(finalBody) + "\n\n" + "data: [DONE]\n\n"
	usage, apiErr := GeminiResponsesStreamHandler(c, testGeminiResponsesRelayInfo(true), &http.Response{Body: io.NopCloser(strings.NewReader(stream))})
	if apiErr != nil {
		t.Fatalf("unexpected API error: %v", apiErr)
	}
	if usage == nil || usage.TotalTokens != 5 {
		t.Fatalf("unexpected usage: %#v", usage)
	}
	got := recorder.Body.String()
	for _, expected := range []string{"event: response.created", "event: response.output_text.delta", `"delta":"hello"`, "event: response.completed", `"input_tokens":2`, `"output_tokens":3`} {
		if !strings.Contains(got, expected) {
			t.Fatalf("stream missing %q: %s", expected, got)
		}
	}
}

func TestFilterGeminiResponsesRequestDropsCustomToolsButKeepsVideo(t *testing.T) {
	request := &dto.OpenAIResponsesRequest{
		Tools: mustGeminiJSON(t, []map[string]any{
			{"type": "function", "name": "lookup"},
			{"type": "custom", "name": "apply_patch"},
		}),
		Input: mustGeminiJSON(t, []map[string]any{
			{"type": "custom_tool_call", "call_id": "custom_1", "name": "apply_patch", "input": "x"},
			{"type": "function_call_output", "call_id": "custom_1", "output": "ignored"},
			{"role": "user", "content": []map[string]any{{"type": "input_video", "video_url": "https://example.com/video.mp4"}}},
		}),
	}

	filterGeminiResponsesRequest(request)
	var tools []map[string]any
	if err := common.Unmarshal(request.Tools, &tools); err != nil || len(tools) != 1 || tools[0]["name"] != "lookup" {
		t.Fatalf("unexpected filtered tools: %s", request.Tools)
	}
	var input []map[string]any
	if err := common.Unmarshal(request.Input, &input); err != nil || len(input) != 1 {
		t.Fatalf("unexpected filtered input: %s", request.Input)
	}
	content, ok := input[0]["content"].([]any)
	if !ok || len(content) != 1 || content[0].(map[string]any)["type"] != "input_video" {
		t.Fatalf("video input was not preserved: %#v", input)
	}
}

func TestConvertOpenAI2GeminiPreservesVideoInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	info := &relaycommon.RelayInfo{
		OriginModelName: "gemini-2.5-pro",
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gemini-2.5-pro"},
	}
	request := dto.GeneralOpenAIRequest{
		Messages: []dto.Message{{
			Role: "user",
			Content: []dto.MediaContent{{
				Type:     dto.ContentTypeVideoUrl,
				VideoUrl: &dto.MessageVideoUrl{Url: "data:video/mp4;base64,AAAA"},
			}},
		}},
	}

	converted, err := CovertOpenAI2Gemini(c, request, info)
	if err != nil {
		t.Fatalf("unexpected conversion error: %v", err)
	}
	if len(converted.Contents) != 1 || len(converted.Contents[0].Parts) != 1 {
		t.Fatalf("unexpected Gemini contents: %#v", converted.Contents)
	}
	part := converted.Contents[0].Parts[0]
	if part.InlineData == nil || part.InlineData.MimeType != "video/mp4" || part.InlineData.Data != "AAAA" {
		t.Fatalf("video input was not converted to inline data: %#v", part)
	}
}

func mustGeminiJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := common.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func testGeminiResponsesRelayInfo(stream bool) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		IsStream:        stream,
		RelayMode:       relayconstant.RelayModeResponses,
		RelayFormat:     types.RelayFormatOpenAIResponses,
		RequestURLPath:  "/v1/responses",
		DisablePing:     true,
		OriginModelName: "gemini-test",
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "gemini-test"},
	}
}
