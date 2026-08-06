package gemini

import (
	"strings"

	"github.com/abingyyds/Coresubrouter/dto"
)

func applyGeminiUsageMetadataDetails(usage *dto.Usage, metadata dto.GeminiUsageMetadata) {
	if usage == nil {
		return
	}

	usage.CompletionTokenDetails.ReasoningTokens = metadata.ThoughtsTokenCount
	usage.PromptTokensDetails.CachedTokens = metadata.CachedContentTokenCount
	for _, detail := range metadata.PromptTokensDetails {
		switch strings.ToUpper(strings.TrimSpace(detail.Modality)) {
		case "AUDIO":
			usage.PromptTokensDetails.AudioTokens = detail.TokenCount
		case "IMAGE":
			usage.PromptTokensDetails.ImageTokens = detail.TokenCount
		case "TEXT":
			usage.PromptTokensDetails.TextTokens = detail.TokenCount
		}
	}
	for _, detail := range metadata.CandidatesTokensDetails {
		switch strings.ToUpper(strings.TrimSpace(detail.Modality)) {
		case "AUDIO":
			usage.CompletionTokenDetails.AudioTokens = detail.TokenCount
		case "IMAGE":
			usage.CompletionTokenDetails.ImageTokens = detail.TokenCount
		case "TEXT":
			usage.CompletionTokenDetails.TextTokens = detail.TokenCount
		}
	}
}
