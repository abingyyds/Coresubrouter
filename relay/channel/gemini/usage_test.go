package gemini

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
)

func TestApplyGeminiUsageMetadataDetails(t *testing.T) {
	usage := &dto.Usage{}
	applyGeminiUsageMetadataDetails(usage, dto.GeminiUsageMetadata{
		ThoughtsTokenCount:      11,
		CachedContentTokenCount: 13,
		PromptTokensDetails: []dto.GeminiPromptTokensDetails{
			{Modality: "text", TokenCount: 17},
			{Modality: "AUDIO", TokenCount: 19},
			{Modality: "IMAGE", TokenCount: 23},
		},
		CandidatesTokensDetails: []dto.GeminiPromptTokensDetails{
			{Modality: "TEXT", TokenCount: 29},
			{Modality: "audio", TokenCount: 31},
			{Modality: "image", TokenCount: 37},
		},
	})

	if usage.CompletionTokenDetails.ReasoningTokens != 11 || usage.PromptTokensDetails.CachedTokens != 13 {
		t.Fatalf("unexpected reasoning/cache details: %#v", usage)
	}
	if usage.PromptTokensDetails.TextTokens != 17 || usage.PromptTokensDetails.AudioTokens != 19 || usage.PromptTokensDetails.ImageTokens != 23 {
		t.Fatalf("unexpected prompt modality details: %#v", usage.PromptTokensDetails)
	}
	if usage.CompletionTokenDetails.TextTokens != 29 || usage.CompletionTokenDetails.AudioTokens != 31 || usage.CompletionTokenDetails.ImageTokens != 37 {
		t.Fatalf("unexpected completion modality details: %#v", usage.CompletionTokenDetails)
	}
}
