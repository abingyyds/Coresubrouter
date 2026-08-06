package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appcommon "github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/types"
	"github.com/gin-gonic/gin"
)

func TestOaiResponsesStreamHandlerAcceptsIncompleteTerminalEvent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			`event: response.incomplete`,
			`data: {"type":"response.incomplete","response":{"id":"resp_incomplete","status":"incomplete","output":[]}}`,
			``,
		}, "\n"))),
	}

	usage, apiErr := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		RelayFormat: types.RelayFormatOpenAIResponses,
		IsStream:    true,
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
	}, resp)
	if apiErr != nil {
		t.Fatalf("expected response.incomplete to terminate the stream, got %v", apiErr)
	}
	if usage == nil {
		t.Fatal("expected usage object")
	}
	if !strings.Contains(recorder.Body.String(), "event: response.incomplete") {
		t.Fatalf("expected incomplete event to be forwarded, got %q", recorder.Body.String())
	}
	if terminal, ok := appcommon.GetContextKeyType[bool](ctx, constant.ContextKeyResponsesTerminalEventSent); !ok || !terminal {
		t.Fatal("expected delivered terminal event marker")
	}
}
