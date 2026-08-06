package ratio_setting

// xAI prices are USD per 1M tokens. Source reviewed 2026-07-18:
// https://docs.x.ai/docs/models
// Grok 4.3 uses a 2x long-context
// multiplier above 200K input tokens; the relative output and cache ratios
// remain unchanged and the exact tier switch is handled by billing_setting.
var xaiModelRatioDefaults = map[string]float64{
	"grok-4.3":        1.25 / 2,
	"grok-4.3-latest": 1.25 / 2,
	"grok-latest":     1.25 / 2,
}

var xaiCompletionRatioDefaults = map[string]float64{
	"grok-4.3":        2.5 / 1.25,
	"grok-4.3-latest": 2.5 / 1.25,
	"grok-latest":     2.5 / 1.25,
}

var xaiCacheRatioDefaults = map[string]float64{
	"grok-4.3":        0.2 / 1.25,
	"grok-4.3-latest": 0.2 / 1.25,
	"grok-latest":     0.2 / 1.25,
}

func init() {
	mergeMissingRatioDefaults(defaultModelRatio, xaiModelRatioDefaults)
	mergeMissingRatioDefaults(defaultCompletionRatio, xaiCompletionRatioDefaults)
	mergeMissingRatioDefaults(defaultCacheRatio, xaiCacheRatioDefaults)
}
