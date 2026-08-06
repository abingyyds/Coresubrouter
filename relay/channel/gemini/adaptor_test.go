package gemini

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
)

func TestModelListIncludesCurrentGeminiFlashModels(t *testing.T) {
	for _, modelName := range []string{"gemini-3.5-flash-lite", "gemini-3.6-flash"} {
		if !slices.Contains(ModelList, modelName) {
			t.Fatalf("Gemini channel model list is missing %s", modelName)
		}
	}
}

func TestModelListExcludesRetiredAQA(t *testing.T) {
	if slices.Contains(ModelList, "aqa") {
		t.Fatal("Gemini channel model list still contains retired model aqa")
	}
}

func TestGetRequestURLForCurrentGeminiFlashModels(t *testing.T) {
	for _, modelName := range []string{"gemini-3.5-flash-lite", "gemini-3.6-flash"} {
		info := &relaycommon.RelayInfo{
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelBaseUrl:    "https://generativelanguage.googleapis.com",
				UpstreamModelName: modelName,
			},
		}
		got, err := (&Adaptor{}).GetRequestURL(info)
		if err != nil {
			t.Fatalf("%s GetRequestURL: %v", modelName, err)
		}
		want := "https://generativelanguage.googleapis.com/v1beta/models/" + modelName + ":generateContent"
		if got != want {
			t.Fatalf("%s request URL = %q, want %q", modelName, got, want)
		}
	}
}

func TestGetRequestURLForGemini35GA(t *testing.T) {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl:    "https://generativelanguage.googleapis.com",
			UpstreamModelName: "gemini-3.5-flash",
		},
	}
	got, err := (&Adaptor{}).GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL: %v", err)
	}
	want := "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.5-flash:generateContent"
	if got != want {
		t.Fatalf("request URL = %q, want %q", got, want)
	}
}

func TestGetRequestURLNormalizesGeminiPreviewAlias(t *testing.T) {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl:    "https://generativelanguage.googleapis.com",
			UpstreamModelName: "gemini-3.5-flash-preview",
		},
	}
	got, err := (&Adaptor{}).GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL: %v", err)
	}
	want := "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.5-flash:generateContent"
	if got != want {
		t.Fatalf("request URL = %q, want %q", got, want)
	}
	if info.UpstreamModelName != "gemini-3.5-flash" {
		t.Fatalf("upstream model = %q, want gemini-3.5-flash", info.UpstreamModelName)
	}
}

func TestNormalizeGeminiUpstreamModelAliases(t *testing.T) {
	tests := map[string]string{
		"gemini-3.1-flash-lite-preview":  "gemini-3.1-flash-lite",
		"gemini-3-pro-image-preview":     "gemini-3-pro-image",
		"nano-banana-pro-preview":        "gemini-3-pro-image",
		"gemini-banana-2.0-pro":          "gemini-3-pro-image",
		"gemini-3.1-flash-image-preview": "gemini-3.1-flash-image",
		"gemini-3.1-flash-image-2k":      "gemini-3.1-flash-image",
		"gemini-3.1-flash-lite-image":    "gemini-3.1-flash-image",
		"gemini-banana-2.0":              "gemini-3.1-flash-image",
		"gemini-embedding-2-preview":     "gemini-embedding-2",
	}
	for alias, want := range tests {
		if got := normalizeGeminiUpstreamModelName(alias); got != want {
			t.Errorf("normalize %q = %q, want %q", alias, got, want)
		}
	}
}

func TestConvertImageRequestUsesGenerateContentForGeminiImageModels(t *testing.T) {
	info := &relaycommon.RelayInfo{
		OriginModelName: "gemini-3.1-flash-image-2k",
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl:    "https://generativelanguage.googleapis.com",
			UpstreamModelName: "gemini-3.1-flash-image-2k",
		},
	}
	adaptor := &Adaptor{}
	adaptor.Init(info)
	converted, err := adaptor.ConvertImageRequest(nil, info, dto.ImageRequest{
		Model:       "gemini-3.1-flash-image-2k",
		Prompt:      "draw a cat",
		AspectRatio: "16:9",
		N:           1,
	})
	if err != nil {
		t.Fatalf("ConvertImageRequest: %v", err)
	}
	request, ok := converted.(*dto.GeminiChatRequest)
	if !ok {
		t.Fatalf("converted request type = %T, want *dto.GeminiChatRequest", converted)
	}
	if len(request.Contents) != 1 || len(request.Contents[0].Parts) != 1 || request.Contents[0].Parts[0].Text != "draw a cat" {
		t.Fatalf("unexpected Gemini contents: %#v", request.Contents)
	}
	if len(request.GenerationConfig.ResponseModalities) != 2 {
		t.Fatalf("response modalities = %#v", request.GenerationConfig.ResponseModalities)
	}
	var imageConfig map[string]string
	if err := json.Unmarshal(request.GenerationConfig.ImageConfig, &imageConfig); err != nil {
		t.Fatalf("unmarshal image config: %v", err)
	}
	if imageConfig["aspectRatio"] != "16:9" || imageConfig["imageSize"] != "2K" {
		t.Fatalf("image config = %#v", imageConfig)
	}
	url, err := adaptor.GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL: %v", err)
	}
	if want := "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.1-flash-image:generateContent"; url != want {
		t.Fatalf("request URL = %q, want %q", url, want)
	}
}

func TestAdaptorInitNormalizesGeminiEmbeddingAlias(t *testing.T) {
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "gemini-embedding-2-preview",
		},
	}
	(&Adaptor{}).Init(info)
	if info.UpstreamModelName != "gemini-embedding-2" {
		t.Fatalf("upstream model = %q, want gemini-embedding-2", info.UpstreamModelName)
	}
}
