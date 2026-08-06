package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func TestOaiResponsesCompactionHandlerPassesCodexTurnStateHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/responses/compact", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type":       []string{"application/json"},
			"X-Codex-Turn-State": []string{"compact-state-123"},
		},
		Body: io.NopCloser(strings.NewReader(`{"id":"comp_123","object":"response","created_at":1,"output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`)),
	}

	usage, err := OaiResponsesCompactionHandler(ctx, resp)
	if err != nil {
		t.Fatalf("expected no compaction error, got %v", err)
	}
	if usage == nil || usage.TotalTokens != 2 {
		t.Fatalf("expected usage from compaction response, got %#v", usage)
	}
	if got := recorder.Header().Get("X-Codex-Turn-State"); got != "compact-state-123" {
		t.Fatalf("expected X-Codex-Turn-State to passthrough, got %q", got)
	}
}

func TestOaiResponsesCompactionHandlerNormalizesFunctionArgumentObjects(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "http://localhost/v1/responses/compact", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{
			"id":"comp_tool",
			"object":"response.compaction",
			"created_at":1,
			"output":[{"type":"function_call","name":"exec","call_id":"call_1","arguments":{"cmd":"pwd"}}],
			"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}
		}`)),
	}

	usage, apiErr := OaiResponsesCompactionHandler(ctx, resp)
	if apiErr != nil {
		t.Fatalf("unexpected compaction error: %v", apiErr)
	}
	if usage == nil || usage.TotalTokens != 2 {
		t.Fatalf("usage = %#v", usage)
	}
	arguments := gjson.Get(recorder.Body.String(), "output.0.arguments")
	if arguments.Type != gjson.String || arguments.String() != `{"cmd":"pwd"}` {
		t.Fatalf("compaction function arguments = %s, want JSON string", arguments.Raw)
	}
}
