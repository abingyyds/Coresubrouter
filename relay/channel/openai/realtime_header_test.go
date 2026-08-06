package openai

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"

	"github.com/gin-gonic/gin"
)

func realtimeHeaderContext(secWebSocketProtocol string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/realtime", nil)
	if secWebSocketProtocol != "" {
		c.Request.Header.Set("Sec-WebSocket-Protocol", secWebSocketProtocol)
	}
	return c
}

func TestRealtimeHeadersKeepBetaOnlyForPreviewModels(t *testing.T) {
	tests := []struct {
		name      string
		model     string
		websocket bool
		wantBeta  bool
	}{
		{name: "GA HTTP", model: "gpt-realtime", wantBeta: false},
		{name: "preview HTTP", model: "gpt-4o-realtime-preview", wantBeta: true},
		{name: "GA websocket", model: "gpt-realtime", websocket: true, wantBeta: false},
		{name: "preview websocket", model: "gpt-4o-realtime-preview", websocket: true, wantBeta: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			incomingProtocol := ""
			if tt.websocket {
				incomingProtocol = "realtime"
			}
			header := make(http.Header)
			err := (&Adaptor{}).SetupRequestHeader(realtimeHeaderContext(incomingProtocol), &header, &relaycommon.RelayInfo{
				RelayMode: relayconstant.RelayModeRealtime,
				ChannelMeta: &relaycommon.ChannelMeta{
					ApiKey:            "realtime-key",
					UpstreamModelName: tt.model,
				},
			})
			if err != nil {
				t.Fatalf("SetupRequestHeader: %v", err)
			}

			if tt.websocket {
				hasBeta := strings.Contains(header.Get("Sec-WebSocket-Protocol"), "openai-beta.realtime-v1")
				if hasBeta != tt.wantBeta {
					t.Fatalf("Sec-WebSocket-Protocol = %q, wantBeta=%v", header.Get("Sec-WebSocket-Protocol"), tt.wantBeta)
				}
				return
			}

			hasBeta := header.Get("OpenAI-Beta") == "realtime=v1"
			if hasBeta != tt.wantBeta {
				t.Fatalf("OpenAI-Beta = %q, wantBeta=%v", header.Get("OpenAI-Beta"), tt.wantBeta)
			}
		})
	}
}
