package openai

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/setting/system_setting"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

func newImageStreamTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
	return c, recorder
}

func TestOpenaiImageStreamHandlerForwardsSSEAndUsage(t *testing.T) {
	body := strings.Join([]string{
		`event: image_generation.partial_image`,
		`data: {"type":"image_generation.partial_image","b64_json":"partial"}`,
		``,
		`data: {"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7,"input_tokens_details":{"image_tokens":2,"text_tokens":1}}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	c, recorder := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		IsStream:  true,
		RelayMode: relayconstant.RelayModeImagesGenerations,
	}

	usage, err := OpenaiImageStreamHandler(c, info, resp)
	if err != nil {
		t.Fatalf("image stream handler returned error: %v", err)
	}
	if usage.PromptTokens != 3 || usage.CompletionTokens != 4 || usage.TotalTokens != 7 {
		t.Fatalf("unexpected usage: %#v", usage)
	}
	if usage.PromptTokensDetails.ImageTokens != 2 || usage.PromptTokensDetails.TextTokens != 1 {
		t.Fatalf("unexpected token details: %#v", usage.PromptTokensDetails)
	}
	if !info.StreamSawDone || !info.StreamCompleted || !info.StreamBillableUsage {
		t.Fatalf("expected stream completion and billable usage, got info=%#v", info)
	}
	if got, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); !ok || !got {
		t.Fatalf("expected usable image output context, got %v/%v", got, ok)
	}
	output := recorder.Body.String()
	for _, want := range []string{
		`event: image_generation.partial_image`,
		`data: {"type":"image_generation.partial_image","b64_json":"partial"}`,
		`data: {"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7,"input_tokens_details":{"image_tokens":2,"text_tokens":1}}}`,
		`data: [DONE]`,
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("expected output to contain %q, got %s", want, output)
		}
	}
	if recorder.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("expected event-stream content type, got %q", recorder.Header().Get("Content-Type"))
	}
}

func TestOpenaiImageStreamHandlerWrapsJSONResponse(t *testing.T) {
	body := `{"created":1710000000,"data":[{"b64_json":"final","revised_prompt":"draw a cat"}],"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7,"input_tokens_details":{"image_tokens":2,"text_tokens":1}}}`

	c, recorder := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	info := &relaycommon.RelayInfo{
		IsStream:  true,
		RelayMode: relayconstant.RelayModeImagesGenerations,
	}

	usage, err := OpenaiImageStreamHandler(c, info, resp)
	if err != nil {
		t.Fatalf("image JSON stream fallback returned error: %v", err)
	}
	if usage.PromptTokens != 3 || usage.CompletionTokens != 4 || usage.TotalTokens != 7 {
		t.Fatalf("unexpected usage: %#v", usage)
	}
	if !info.StreamSawDone || !info.StreamCompleted || !info.StreamBillableUsage {
		t.Fatalf("expected JSON fallback to mark stream completion, got info=%#v", info)
	}
	if got, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); !ok || !got {
		t.Fatalf("expected usable image output context, got %v/%v", got, ok)
	}
	output := recorder.Body.String()
	for _, want := range []string{
		`event: image_generation.completed`,
		`"type":"image_generation.completed"`,
		`"b64_json":"final"`,
		`"revised_prompt":"draw a cat"`,
		`data: [DONE]`,
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("expected output to contain %q, got %s", want, output)
		}
	}
}

func TestOpenaiImageStreamHandlerReturnsJSONErrorFallback(t *testing.T) {
	body := `{"error":{"message":"image edit failed","type":"upstream_error","code":"content_moderation_failed","status":502}}`

	c, recorder := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	info := &relaycommon.RelayInfo{
		IsStream:  true,
		RelayMode: relayconstant.RelayModeImagesGenerations,
	}

	usage, err := OpenaiImageStreamHandler(c, info, resp)
	if usage != nil {
		t.Fatalf("expected nil usage for upstream JSON error, got %#v", usage)
	}
	if err == nil || !strings.Contains(err.ToOpenAIError().Message, "image edit failed") {
		t.Fatalf("expected upstream image error, got %v", err)
	}
	if recorder.Body.String() != "" {
		t.Fatalf("expected no response body after JSON error, got %s", recorder.Body.String())
	}
}

func TestOpenaiHandlerWithUsageReturnsImageJSONError(t *testing.T) {
	body := `{"error":{"message":"content moderation failed","type":"upstream_error","code":"content_moderation_failed","status":502}}`

	c, recorder := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	info := &relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeImagesGenerations,
	}

	usage, err := OpenaiHandlerWithUsage(c, info, resp)
	if usage != nil {
		t.Fatalf("expected nil usage for upstream JSON error, got %#v", usage)
	}
	if err == nil || !strings.Contains(err.ToOpenAIError().Message, "content moderation failed") {
		t.Fatalf("expected upstream image error, got %v", err)
	}
	if recorder.Body.String() != "" {
		t.Fatalf("expected no response body after JSON error, got %s", recorder.Body.String())
	}
}

func TestOpenaiHandlerWithUsageRepairsURLOnlyGPTImageResponse(t *testing.T) {
	fetchSetting := system_setting.GetFetchSetting()
	oldFetchSetting := *fetchSetting
	fetchSetting.EnableSSRFProtection = false
	t.Cleanup(func() { *fetchSetting = oldFetchSetting })
	if constant.MaxFileDownloadMB == 0 {
		constant.MaxFileDownloadMB = 64
		t.Cleanup(func() { constant.MaxFileDownloadMB = 0 })
	}
	if service.GetHttpClient() == nil {
		service.InitHttpClient()
	}

	const onePixelPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	pngBytes, decodeErr := base64.StdEncoding.DecodeString(onePixelPNGBase64)
	if decodeErr != nil {
		t.Fatal(decodeErr)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	t.Cleanup(server.Close)

	body := `{"created":1710000000,"data":[{"url":"` + server.URL + `/image.png"}],"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7}}`

	c, recorder := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	info := &relaycommon.RelayInfo{
		RelayMode:       relayconstant.RelayModeImagesGenerations,
		OriginModelName: "gpt-image-2",
	}

	usage, err := OpenaiHandlerWithUsage(c, info, resp)
	if err != nil {
		t.Fatalf("url-only GPT Image response should be repaired, got error: %v", err)
	}
	if usage == nil || usage.TotalTokens != 7 {
		t.Fatalf("unexpected usage: %#v", usage)
	}
	if !strings.Contains(recorder.Body.String(), `"b64_json":"`+onePixelPNGBase64+`"`) {
		t.Fatalf("repaired response must contain inline b64_json, got %q", recorder.Body.String())
	}
	if usable, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); !ok || !usable {
		t.Fatalf("repaired GPT Image response must be marked usable, got %v/%v", usable, ok)
	}
}

func TestOpenaiHandlerWithUsageRejectsUnrepairableGPTImageResponse(t *testing.T) {
	fetchSetting := system_setting.GetFetchSetting()
	oldFetchSetting := *fetchSetting
	fetchSetting.EnableSSRFProtection = false
	t.Cleanup(func() { *fetchSetting = oldFetchSetting })
	if service.GetHttpClient() == nil {
		service.InitHttpClient()
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	body := `{"created":1710000000,"data":[{"url":"` + server.URL + `/gone.png"}],"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7}}`

	c, recorder := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
	info := &relaycommon.RelayInfo{
		RelayMode:       relayconstant.RelayModeImagesGenerations,
		OriginModelName: "gpt-image-2",
	}

	usage, err := OpenaiHandlerWithUsage(c, info, resp)
	if usage != nil {
		t.Fatalf("expected nil usage for unrepairable GPT Image response, got %#v", usage)
	}
	if err == nil || err.GetErrorCode() != types.ErrorCodeEmptyResponse {
		t.Fatalf("expected empty response error, got %v", err)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("unrepairable GPT Image response must not be forwarded, got %q", recorder.Body.String())
	}
	if usable, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); !ok || usable {
		t.Fatalf("unrepairable GPT Image response must be marked unusable, got %v/%v", usable, ok)
	}
}

func TestOpenaiImageStreamHandlerRejectsURLOnlyGPTImageResponse(t *testing.T) {
	body := strings.Join([]string{
		`event: image_generation.completed`,
		`data: {"type":"image_generation.completed","url":"https://example.com/image.png"}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	c, _ := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		IsStream:        true,
		RelayMode:       relayconstant.RelayModeImagesGenerations,
		OriginModelName: "gpt-image-2",
	}

	usage, err := OpenaiImageStreamHandler(c, info, resp)
	if usage != nil {
		t.Fatalf("expected nil usage for URL-only GPT Image stream, got %#v", usage)
	}
	if err == nil || err.GetErrorCode() != types.ErrorCodeEmptyResponse {
		t.Fatalf("expected empty response error, got %v", err)
	}
	if usable, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); !ok || usable {
		t.Fatalf("URL-only GPT Image stream must be marked unusable, got %v/%v", usable, ok)
	}
}

func TestOpenaiImageStreamHandlerRecordsUpstreamErrorEvent(t *testing.T) {
	body := strings.Join([]string{
		`event: error`,
		`data: {"type":"upstream_error","error":{"message":"stream ID 77; INTERNAL_ERROR; received from peer"}}`,
		``,
	}, "\n")

	c, recorder := newImageStreamTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
	}
	info := &relaycommon.RelayInfo{
		IsStream:  true,
		RelayMode: relayconstant.RelayModeImagesGenerations,
	}

	usage, err := OpenaiImageStreamHandler(c, info, resp)
	if usage != nil {
		t.Fatalf("expected nil usage when stream has no usable output, got %#v", usage)
	}
	if err == nil || !strings.Contains(err.Error(), "INTERNAL_ERROR") {
		t.Fatalf("expected incomplete stream error with upstream message, got %v", err)
	}
	if info.StreamUpstreamError == nil || !strings.Contains(info.StreamUpstreamError.Error(), "INTERNAL_ERROR") {
		t.Fatalf("expected upstream stream error to be recorded, got %v", info.StreamUpstreamError)
	}
	if got, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); !ok || got {
		t.Fatalf("expected unusable image output context, got %v/%v", got, ok)
	}
	if !strings.Contains(recorder.Body.String(), `event: error`) {
		t.Fatalf("expected error event to be forwarded, got %s", recorder.Body.String())
	}
}

func TestNormalizeOpenAIUsageMapsImageTokenDetailsWithoutDoubleCounting(t *testing.T) {
	usage := &dto.Usage{
		InputTokens:  5000,
		OutputTokens: 4000,
		InputTokensDetails: &dto.InputTokenDetails{
			CachedCreationTokens: 200,
			ImageTokens:          1000,
			TextTokens:           4000,
		},
	}

	normalizeOpenAIUsage(usage)

	if usage.PromptTokens != 5000 || usage.CompletionTokens != 4000 || usage.TotalTokens != 9000 {
		t.Fatalf("unexpected normalized usage: %#v", usage)
	}
	if usage.PromptTokensDetails.CachedCreationTokens != 200 ||
		usage.PromptTokensDetails.ImageTokens != 1000 ||
		usage.PromptTokensDetails.TextTokens != 4000 {
		t.Fatalf("unexpected normalized token details: %#v", usage.PromptTokensDetails)
	}
}
