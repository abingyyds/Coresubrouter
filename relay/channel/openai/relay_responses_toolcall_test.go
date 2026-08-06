package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/types"
	"github.com/gin-gonic/gin"
)

func newSubrouterResponsesRelayInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		TokenGroup:  "subrouter",
		RelayMode:   relayconstant.RelayModeResponses,
		RelayFormat: types.RelayFormatOpenAIResponses,
		IsStream:    true,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "gpt-test",
		},
	}
}

// A Codex-style turn whose only output is a custom_tool_call (e.g. apply_patch)
// must count as usable output instead of being converted into a 524
// "responses stream finished without usable output" retry error.
func TestOaiResponsesStreamHandlerAcceptsCustomToolCallOnlyStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`event: response.created`,
			`data: {"type":"response.created","response":{"id":"resp_ct","status":"in_progress","output":[]}}`,
			``,
			`event: response.output_item.added`,
			`data: {"type":"response.output_item.added","output_index":0,"item":{"type":"custom_tool_call","id":"ctc_1","call_id":"call_1","name":"apply_patch","input":""}}`,
			``,
			`event: response.custom_tool_call_input.delta`,
			`data: {"type":"response.custom_tool_call_input.delta","output_index":0,"item_id":"ctc_1","delta":"*** Begin Patch"}`,
			``,
			`event: response.custom_tool_call_input.done`,
			`data: {"type":"response.custom_tool_call_input.done","output_index":0,"item_id":"ctc_1","input":"*** Begin Patch\n*** End Patch"}`,
			``,
			`event: response.output_item.done`,
			`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"custom_tool_call","id":"ctc_1","call_id":"call_1","name":"apply_patch","input":"*** Begin Patch\n*** End Patch","status":"completed"}}`,
			``,
			`event: response.completed`,
			`data: {"type":"response.completed","response":{"id":"resp_ct","status":"completed","output":[{"type":"custom_tool_call","id":"ctc_1","call_id":"call_1","name":"apply_patch","input":"*** Begin Patch\n*** End Patch","status":"completed"}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}`,
			``,
		}, "\n"))),
	}

	usage, err := OaiResponsesStreamHandler(ctx, newSubrouterResponsesRelayInfo(), resp)
	if err != nil {
		t.Fatalf("expected custom_tool_call-only stream to succeed, got %v", err)
	}
	if usage == nil || usage.TotalTokens != 15 {
		t.Fatalf("expected usage from completed response, got %#v", usage)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "response.custom_tool_call_input.delta") {
		t.Fatalf("expected buffered custom tool call events to be flushed downstream, got %q", body)
	}
	if !strings.Contains(body, "event: response.completed") {
		t.Fatalf("expected completed event to be forwarded, got %q", body)
	}
}

// The same turn shape delivered only via response.completed (no per-item
// lifecycle events) is repaired by the stream normalizer and must also count
// as usable output.
func TestOaiResponsesStreamHandlerAcceptsCustomToolCallOnlyCompletedEvent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`event: response.completed`,
			`data: {"type":"response.completed","response":{"id":"resp_ct2","status":"completed","output":[{"type":"custom_tool_call","id":"ctc_2","call_id":"call_2","name":"apply_patch","input":"*** Begin Patch\n*** End Patch","status":"completed"}],"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}}`,
			``,
		}, "\n"))),
	}

	usage, err := OaiResponsesStreamHandler(ctx, newSubrouterResponsesRelayInfo(), resp)
	if err != nil {
		t.Fatalf("expected completed-only custom_tool_call stream to succeed, got %v", err)
	}
	if usage == nil || usage.TotalTokens != 10 {
		t.Fatalf("expected usage from completed response, got %#v", usage)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "event: response.completed") {
		t.Fatalf("expected completed event to be forwarded, got %q", body)
	}
}

// local_shell_call turns (codex-mini style) must count as usable output too.
func TestOaiResponsesStreamHandlerAcceptsLocalShellCallOnlyStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`event: response.output_item.done`,
			`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"local_shell_call","id":"lsc_1","call_id":"call_3","status":"completed"}}`,
			``,
			`event: response.completed`,
			`data: {"type":"response.completed","response":{"id":"resp_ls","status":"completed","output":[{"type":"local_shell_call","id":"lsc_1","call_id":"call_3","status":"completed"}],"usage":{"input_tokens":4,"output_tokens":2,"total_tokens":6}}}`,
			``,
		}, "\n"))),
	}

	usage, err := OaiResponsesStreamHandler(ctx, newSubrouterResponsesRelayInfo(), resp)
	if err != nil {
		t.Fatalf("expected local_shell_call-only stream to succeed, got %v", err)
	}
	if usage == nil || usage.TotalTokens != 6 {
		t.Fatalf("expected usage from completed response, got %#v", usage)
	}
}
