package constant

import (
	"slices"
	"testing"
)

func TestVertexCatalogIncludesCompleteAnthropicCatalog(t *testing.T) {
	vertexModels := GetOfficialChannelModelList(ChannelTypeVertexAi)
	for _, model := range GetOfficialChannelModelList(ChannelTypeAnthropic) {
		if !slices.Contains(vertexModels, model) {
			t.Fatalf("Vertex AI catalog is missing Anthropic model %s", model)
		}
	}
	for _, model := range []string{"claude-opus-5", "claude-fable-5", "claude-sonnet-5"} {
		if !slices.Contains(vertexModels, model) {
			t.Fatalf("Vertex AI catalog is missing current model %s", model)
		}
	}
}

func TestGeminiAndVertexCatalogsIncludeCurrentFlashModels(t *testing.T) {
	for _, channelType := range []int{ChannelTypeGemini, ChannelTypeVertexAi} {
		models := GetOfficialChannelModelList(channelType)
		for _, model := range []string{"gemini-3.5-flash-lite", "gemini-3.6-flash"} {
			if !slices.Contains(models, model) {
				t.Fatalf("channel type %d is missing current Gemini model %s", channelType, model)
			}
		}
	}
}

func TestGeminiAndVertexCatalogsExcludeRetiredAQA(t *testing.T) {
	for _, channelType := range []int{ChannelTypeGemini, ChannelTypeVertexAi} {
		if slices.Contains(GetOfficialChannelModelList(channelType), "aqa") {
			t.Fatalf("channel type %d still contains retired Gemini model aqa", channelType)
		}
	}
}

func TestVolcengineAndDoubaoVideoCatalogsCoverCurrentSeedanceModels(t *testing.T) {
	want := []string{
		"doubao-seedance-2-0-260128",
		"doubao-seedance-2-0-fast-260128",
		"doubao-seedance-2-0-mini-260615",
		"doubao-seedance-1-5-pro-251215",
		"doubao-seedance-1-0-pro-250528",
		"doubao-seedance-1-0-pro-fast-251015",
	}
	for _, channelType := range []int{ChannelTypeVolcEngine, ChannelTypeDoubaoVideo} {
		models := GetOfficialChannelModelList(channelType)
		for _, model := range want {
			if !slices.Contains(models, model) {
				t.Fatalf("channel type %d is missing current Seedance model %s", channelType, model)
			}
		}
		if slices.Contains(models, "doubao-seedance-2-5") {
			t.Fatalf("channel type %d exposes Seedance 2.5 before its API is callable", channelType)
		}
	}
}
