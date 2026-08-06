package common

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
)

func TestNewAPIChannelMappingAndEndpoints(t *testing.T) {
	apiType, ok := ChannelType2APIType(constant.ChannelTypeNewAPI)
	if !ok || apiType != constant.APITypeNewAPI {
		t.Fatalf("ChannelType2APIType(New API) = (%d, %v), want (%d, true)", apiType, ok, constant.APITypeNewAPI)
	}

	want := []constant.EndpointType{
		constant.EndpointTypeOpenAI,
		constant.EndpointTypeOpenAIResponse,
		constant.EndpointTypeOpenAIResponseCompact,
		constant.EndpointTypeAnthropic,
		constant.EndpointTypeGemini,
	}
	got := GetEndpointTypesByChannelType(constant.ChannelTypeNewAPI, "gpt-5-codex")
	if len(got) != len(want) {
		t.Fatalf("New API endpoint types = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("New API endpoint types = %#v, want %#v", got, want)
		}
	}
}

func TestResponsesCompactAPITypeSupport(t *testing.T) {
	tests := []struct {
		name    string
		apiType int
		want    bool
	}{
		{name: "OpenAI", apiType: constant.APITypeOpenAI, want: true},
		{name: "Codex", apiType: constant.APITypeCodex, want: true},
		{name: "Advanced Custom", apiType: constant.APITypeAdvancedCustom, want: true},
		{name: "New API", apiType: constant.APITypeNewAPI, want: true},
		{name: "Anthropic", apiType: constant.APITypeAnthropic, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsResponsesCompactAPIType(tt.apiType); got != tt.want {
				t.Fatalf("IsResponsesCompactAPIType(%d) = %v, want %v", tt.apiType, got, tt.want)
			}
		})
	}
}
