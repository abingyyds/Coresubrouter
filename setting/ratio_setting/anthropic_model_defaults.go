package ratio_setting

import "strings"

// Sources reviewed 2026-07-25:
// https://platform.claude.com/docs/en/about-claude/pricing
// https://platform.claude.com/docs/en/build-with-claude/claude-on-vertex-ai
// https://www.anthropic.com/news/claude-opus-5
const legacyClaudeFable5ModelRatio = 2.5

var anthropicModelRatioDefaults = map[string]float64{
	"claude-opus-5":            2.5,
	"claude-opus-5-thinking":   2.5,
	"claude-opus-5-max":        2.5,
	"claude-opus-5-xhigh":      2.5,
	"claude-opus-5-high":       2.5,
	"claude-opus-5-medium":     2.5,
	"claude-opus-5-low":        2.5,
	"claude-fable-5":           5,
	"claude-fable-5-thinking":  5,
	"claude-fable-5-max":       5,
	"claude-fable-5-xhigh":     5,
	"claude-fable-5-high":      5,
	"claude-fable-5-medium":    5,
	"claude-fable-5-low":       5,
	"claude-sonnet-5":          1,
	"claude-sonnet-5-thinking": 1,
	"claude-sonnet-5-max":      1,
	"claude-sonnet-5-xhigh":    1,
	"claude-sonnet-5-high":     1,
	"claude-sonnet-5-medium":   1,
	"claude-sonnet-5-low":      1,
}

var anthropicCompletionRatioDefaults = map[string]float64{
	"claude-opus-5":            5,
	"claude-opus-5-thinking":   5,
	"claude-opus-5-max":        5,
	"claude-opus-5-xhigh":      5,
	"claude-opus-5-high":       5,
	"claude-opus-5-medium":     5,
	"claude-opus-5-low":        5,
	"claude-fable-5":           5,
	"claude-fable-5-thinking":  5,
	"claude-fable-5-max":       5,
	"claude-fable-5-xhigh":     5,
	"claude-fable-5-high":      5,
	"claude-fable-5-medium":    5,
	"claude-fable-5-low":       5,
	"claude-sonnet-5":          5,
	"claude-sonnet-5-thinking": 5,
	"claude-sonnet-5-max":      5,
	"claude-sonnet-5-xhigh":    5,
	"claude-sonnet-5-high":     5,
	"claude-sonnet-5-medium":   5,
	"claude-sonnet-5-low":      5,
}

var anthropicCacheRatioDefaults = map[string]float64{
	"claude-opus-5":            0.1,
	"claude-opus-5-thinking":   0.1,
	"claude-opus-5-max":        0.1,
	"claude-opus-5-xhigh":      0.1,
	"claude-opus-5-high":       0.1,
	"claude-opus-5-medium":     0.1,
	"claude-opus-5-low":        0.1,
	"claude-fable-5":           0.1,
	"claude-fable-5-thinking":  0.1,
	"claude-fable-5-max":       0.1,
	"claude-fable-5-xhigh":     0.1,
	"claude-fable-5-high":      0.1,
	"claude-fable-5-medium":    0.1,
	"claude-fable-5-low":       0.1,
	"claude-sonnet-5":          0.1,
	"claude-sonnet-5-thinking": 0.1,
	"claude-sonnet-5-max":      0.1,
	"claude-sonnet-5-xhigh":    0.1,
	"claude-sonnet-5-high":     0.1,
	"claude-sonnet-5-medium":   0.1,
	"claude-sonnet-5-low":      0.1,
}

var anthropicCreateCacheRatioDefaults = map[string]float64{
	"claude-opus-5":            1.25,
	"claude-opus-5-thinking":   1.25,
	"claude-opus-5-max":        1.25,
	"claude-opus-5-xhigh":      1.25,
	"claude-opus-5-high":       1.25,
	"claude-opus-5-medium":     1.25,
	"claude-opus-5-low":        1.25,
	"claude-fable-5":           1.25,
	"claude-fable-5-thinking":  1.25,
	"claude-fable-5-max":       1.25,
	"claude-fable-5-xhigh":     1.25,
	"claude-fable-5-high":      1.25,
	"claude-fable-5-medium":    1.25,
	"claude-fable-5-low":       1.25,
	"claude-sonnet-5":          1.25,
	"claude-sonnet-5-thinking": 1.25,
	"claude-sonnet-5-max":      1.25,
	"claude-sonnet-5-xhigh":    1.25,
	"claude-sonnet-5-high":     1.25,
	"claude-sonnet-5-medium":   1.25,
	"claude-sonnet-5-low":      1.25,
}

func isClaudeFable5Model(modelName string) bool {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	return modelName == "claude-fable-5" || strings.HasPrefix(modelName, "claude-fable-5-")
}

func ensureAnthropicModelRatioDefaults(dst map[string]float64) {
	for modelName, ratio := range dst {
		if isClaudeFable5Model(modelName) && ratio == legacyClaudeFable5ModelRatio {
			dst[modelName] = 5
		}
	}
	mergeMissingRatioDefaults(dst, anthropicModelRatioDefaults)
}

func init() {
	ensureAnthropicModelRatioDefaults(defaultModelRatio)
	mergeMissingRatioDefaults(defaultCompletionRatio, anthropicCompletionRatioDefaults)
	mergeMissingRatioDefaults(defaultCacheRatio, anthropicCacheRatioDefaults)
	mergeMissingRatioDefaults(defaultCreateCacheRatio, anthropicCreateCacheRatioDefaults)
}
