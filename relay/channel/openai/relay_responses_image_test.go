package openai

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

type responseFailureWriter struct {
	header http.Header
}

func (w *responseFailureWriter) Header() http.Header { return w.header }
func (w *responseFailureWriter) WriteHeader(int)     {}
func (w *responseFailureWriter) Write([]byte) (int, error) {
	return 0, errors.New("client disconnected")
}

const responsesTestPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func newResponsesImageTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	return ctx, recorder
}

func TestOaiResponsesHandlerRejectsMetadataOnlyImage(t *testing.T) {
	ctx, recorder := newResponsesImageTestContext()
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{
			"id":"resp_image",
			"status":"completed",
			"output":[{"type":"image_generation_call","status":"completed","quality":"high","size":"1024x1024"}],
			"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}
		}`)),
	}

	usage, err := OaiResponsesHandler(ctx, &relaycommon.RelayInfo{}, resp)
	if err == nil || err.GetErrorCode() != types.ErrorCodeEmptyResponse {
		t.Fatalf("expected empty image response error, got usage=%#v err=%v", usage, err)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("invalid image response must not be forwarded, got %q", recorder.Body.String())
	}
	if usable, ok := common.GetContextKeyType[bool](ctx, constant.ContextKeyResponseHasUsableOutput); !ok || usable {
		t.Fatalf("metadata-only image must be marked unusable, got %v/%v", usable, ok)
	}
}

func TestOaiResponsesHandlerForwardsAndBillsValidImage(t *testing.T) {
	ctx, recorder := newResponsesImageTestContext()
	body := `{
		"id":"resp_image",
		"status":"completed",
		"output":[{"type":"image_generation_call","status":"completed","quality":"high","size":"1024x1024","result":"` + responsesTestPNGBase64 + `"}],
		"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}
	}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	usage, err := OaiResponsesHandler(ctx, &relaycommon.RelayInfo{}, resp)
	if err != nil {
		t.Fatalf("expected valid image response, got %v", err)
	}
	if usage == nil || usage.TotalTokens != 2 {
		t.Fatalf("expected image response usage, got %#v", usage)
	}
	if !ctx.GetBool("image_generation_call") {
		t.Fatal("valid image result must enable image generation billing")
	}
	if usable, ok := common.GetContextKeyType[bool](ctx, constant.ContextKeyResponseHasUsableOutput); !ok || !usable {
		t.Fatalf("valid image result must be marked usable, got %v/%v", usable, ok)
	}
	if recorder.Body.String() != body {
		t.Fatal("valid image response was not forwarded byte-for-byte")
	}
}

func TestOaiResponsesHandlerRejectsDownstreamWriteFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	writer := &responseFailureWriter{header: make(http.Header)}
	ctx, _ := gin.CreateTestContext(writer)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	body := `{"id":"resp_image","status":"completed","output":[{"type":"image_generation_call","result":"` + responsesTestPNGBase64 + `"}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	usage, err := OaiResponsesHandler(ctx, &relaycommon.RelayInfo{}, resp)
	if usage != nil {
		t.Fatalf("expected nil usage after downstream write failure, got %#v", usage)
	}
	if err == nil || err.GetErrorCode() != types.ErrorCodeBadResponse {
		t.Fatalf("expected downstream write error, got %v", err)
	}
	if usable, ok := common.GetContextKeyType[bool](ctx, constant.ContextKeyResponseHasUsableOutput); !ok || usable {
		t.Fatalf("downstream write failure must mark image unusable, got %v/%v", usable, ok)
	}
}

func TestOaiResponsesStreamHandlerRejectsMetadataOnlyImage(t *testing.T) {
	ctx, recorder := newResponsesImageTestContext()
	stream := strings.Join([]string{
		`event: response.completed`,
		`data: {"type":"response.completed","response":{"id":"resp_image","status":"completed","output":[{"type":"image_generation_call","status":"completed","quality":"high","size":"1024x1024"}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
		``,
	}, "\n")
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(stream)),
	}

	usage, err := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		IsStream:    true,
	}, resp)
	if err == nil || err.GetErrorCode() != types.ErrorCodeEmptyResponse {
		t.Fatalf("expected metadata-only stream error, got usage=%#v err=%v", usage, err)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("invalid completed event must not be forwarded, got %q", recorder.Body.String())
	}
}

func TestOaiResponsesStreamHandlerAcceptsImageResultItem(t *testing.T) {
	ctx, recorder := newResponsesImageTestContext()
	stream := strings.Join([]string{
		`event: response.output_item.done`,
		`data: {"type":"response.output_item.done","item":{"type":"image_generation_call","status":"completed","quality":"high","size":"1024x1024","result":"` + responsesTestPNGBase64 + `"}}`,
		``,
		`event: response.completed`,
		`data: {"type":"response.completed","response":{"id":"resp_image","status":"completed","output":[{"type":"image_generation_call","status":"completed","quality":"high","size":"1024x1024","result":"` + responsesTestPNGBase64 + `"}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
		``,
	}, "\n")
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(stream)),
	}

	usage, err := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		IsStream:    true,
	}, resp)
	if err != nil {
		t.Fatalf("expected valid image stream, got %v", err)
	}
	if usage == nil || usage.TotalTokens != 2 {
		t.Fatalf("expected completed stream usage, got %#v", usage)
	}
	if !ctx.GetBool("image_generation_call") {
		t.Fatal("valid streamed image must enable image generation billing")
	}
	if !strings.Contains(recorder.Body.String(), responsesTestPNGBase64) {
		t.Fatal("valid image result was not forwarded")
	}
}
