package dto

import "testing"

func TestChannelSettingsValidateHTTPTransport(t *testing.T) {
	tests := []struct {
		name    string
		setting ChannelSettings
		wantErr bool
	}{
		{name: "default"},
		{name: "auto shards", setting: ChannelSettings{HTTPProtocol: HTTPProtocolAuto, HTTP2ConnectionShards: 4}},
		{name: "http1", setting: ChannelSettings{HTTPProtocol: HTTPProtocolHTTP1, HTTP2ConnectionShards: 1}},
		{name: "bad protocol", setting: ChannelSettings{HTTPProtocol: "h3"}, wantErr: true},
		{name: "too many shards", setting: ChannelSettings{HTTP2ConnectionShards: MaxHTTP2ConnectionShards + 1}, wantErr: true},
		{name: "http1 shards", setting: ChannelSettings{HTTPProtocol: HTTPProtocolHTTP1, HTTP2ConnectionShards: 2}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.setting.ValidateHTTPTransport()
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateHTTPTransport() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
