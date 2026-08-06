package newapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

func newTestContext(headers http.Header) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	for name, values := range headers {
		for _, value := range values {
			c.Request.Header.Add(name, value)
		}
	}
	return c
}

func TestAdaptorGetRequestURLPreservesDownstreamPath(t *testing.T) {
	adaptor := &Adaptor{}
	for _, path := range []string{
		"/v1/chat/completions",
		"/v1/responses",
		"/v1/responses/compact",
		"/v1/messages",
		"/v1beta/models/gemini-2.5-flash:generateContent",
	} {
		got, err := adaptor.GetRequestURL(&relaycommon.RelayInfo{
			RequestURLPath: path,
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:    constant.ChannelTypeNewAPI,
				ChannelBaseUrl: "https://new-api.example/",
			},
		})
		if err != nil {
			t.Fatalf("GetRequestURL(%q): %v", path, err)
		}
		want := "https://new-api.example" + path
		if got != want {
			t.Fatalf("GetRequestURL(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestAdaptorSetupRequestHeaderByRelayFormat(t *testing.T) {
	tests := []struct {
		name       string
		format     types.RelayFormat
		incoming   http.Header
		wantHeader map[string]string
	}{
		{
			name:   "OpenAI",
			format: types.RelayFormatOpenAI,
			wantHeader: map[string]string{
				"Authorization": "Bearer downstream-key",
			},
		},
		{
			name:     "Claude default version",
			format:   types.RelayFormatClaude,
			incoming: http.Header{"Content-Type": {"application/json"}},
			wantHeader: map[string]string{
				"Authorization":     "Bearer downstream-key",
				"x-api-key":         "downstream-key",
				"anthropic-version": "2023-06-01",
			},
		},
		{
			name:     "Claude client version",
			format:   types.RelayFormatClaude,
			incoming: http.Header{"anthropic-version": {"2025-06-01"}},
			wantHeader: map[string]string{
				"anthropic-version": "2025-06-01",
			},
		},
		{
			name:   "Gemini",
			format: types.RelayFormatGemini,
			wantHeader: map[string]string{
				"Authorization":  "Bearer downstream-key",
				"x-goog-api-key": "downstream-key",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := make(http.Header)
			err := (&Adaptor{}).SetupRequestHeader(newTestContext(tt.incoming), &header, &relaycommon.RelayInfo{
				RelayFormat: tt.format,
				ChannelMeta: &relaycommon.ChannelMeta{
					ChannelType: constant.ChannelTypeNewAPI,
					ApiKey:      "downstream-key",
				},
			})
			if err != nil {
				t.Fatalf("SetupRequestHeader: %v", err)
			}
			for name, want := range tt.wantHeader {
				if got := header.Get(name); got != want {
					t.Fatalf("header %s = %q, want %q", name, got, want)
				}
			}
		})
	}
}
