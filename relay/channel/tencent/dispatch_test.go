package tencent

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/relay/channel/openai"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
)

func TestDispatchAdaptorInit(t *testing.T) {
	tests := []struct {
		name        string
		apiKey      string
		baseURL     string
		wantTC3     bool
		wantBaseURL string
	}{
		{
			name:        "legacy key selects TC3",
			apiKey:      "1300000000|AKIDxxxxxxxx|secretxxxxxxxx",
			baseURL:     constant.ChannelBaseURLs[constant.ChannelTypeTencent],
			wantTC3:     true,
			wantBaseURL: constant.ChannelBaseURLs[constant.ChannelTypeTencent],
		},
		{
			name:        "TokenHub key rewrites default base URL",
			apiKey:      "sk-xxxxxxxxxxxxxxxx",
			baseURL:     constant.ChannelBaseURLs[constant.ChannelTypeTencent],
			wantBaseURL: tokenHubBaseURL,
		},
		{
			name:        "TokenHub key rewrites empty base URL",
			apiKey:      "sk-xxxxxxxxxxxxxxxx",
			wantBaseURL: tokenHubBaseURL,
		},
		{
			name:        "TokenHub key preserves custom base URL",
			apiKey:      "sk-xxxxxxxxxxxxxxxx",
			baseURL:     "https://proxy.example.com",
			wantBaseURL: "https://proxy.example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:    constant.ChannelTypeTencent,
				ApiKey:         tt.apiKey,
				ChannelBaseUrl: tt.baseURL,
			}}

			dispatch := &DispatchAdaptor{}
			dispatch.Init(info)
			if dispatch.Adaptor == nil {
				t.Fatal("expected selected adaptor")
			}
			if tt.wantTC3 {
				if _, ok := dispatch.Adaptor.(*Adaptor); !ok {
					t.Fatalf("selected adaptor = %T, want *tencent.Adaptor", dispatch.Adaptor)
				}
			} else if _, ok := dispatch.Adaptor.(*openai.Adaptor); !ok {
				t.Fatalf("selected adaptor = %T, want *openai.Adaptor", dispatch.Adaptor)
			}
			if info.ChannelBaseUrl != tt.wantBaseURL {
				t.Fatalf("base URL = %q, want %q", info.ChannelBaseUrl, tt.wantBaseURL)
			}
		})
	}
}
