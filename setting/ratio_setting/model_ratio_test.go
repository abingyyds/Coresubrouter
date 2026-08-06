package ratio_setting

import (
	"math"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
)

func almostEqualRatio(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestGetModelRatioGPT5Variants(t *testing.T) {
	InitRatioSettings()

	tests := []struct {
		name string
		want float64
	}{
		{name: "gpt-5.1-codex-mini", want: 0.625},
		{name: "gpt-5.2-pro-2025-12-11", want: 0.875},
		{name: "gpt-5.3-codex-spark", want: 0.875},
		{name: "gpt-5.4-pro-2026-03-05", want: 1.25},
		{name: "gpt-5.6-sol", want: 2.5},
		{name: "gpt-5.6-terra", want: 1.25},
		{name: "gpt-5.6-luna", want: 0.5},
	}

	for _, tt := range tests {
		got, ok, _ := GetModelRatio(tt.name)
		if !ok {
			t.Fatalf("%s: expected ratio lookup to succeed", tt.name)
		}
		if got != tt.want {
			t.Fatalf("%s: expected %.3f, got %.3f", tt.name, tt.want, got)
		}
	}
}

func TestGetOfficialModelRatioIgnoresRuntimeOverrides(t *testing.T) {
	InitRatioSettings()
	defer InitRatioSettings()
	SetModelRatio("gpt-5.4", 0.02)

	got, ok, key := GetOfficialModelRatio("gpt-5.4")
	if !ok {
		t.Fatalf("expected official ratio lookup to succeed")
	}
	if key != "gpt-5.4" {
		t.Fatalf("expected official lookup key gpt-5.4, got %s", key)
	}
	if got != 1.25 {
		t.Fatalf("expected official gpt-5.4 ratio 1.25, got %.3f", got)
	}
}

func TestGetOfficialGPT55Pricing(t *testing.T) {
	InitRatioSettings()

	modelRatio, ok, key := GetOfficialModelRatio("gpt-5.5-2026-04-24")
	if !ok {
		t.Fatalf("expected official gpt-5.5 ratio lookup to succeed")
	}
	if key != "gpt-5.5" {
		t.Fatalf("expected official lookup key gpt-5.5, got %s", key)
	}
	inputPrice := modelRatio * 2
	if inputPrice != 5 {
		t.Fatalf("expected official gpt-5.5 input price 5, got %.3f", inputPrice)
	}
	if outputPrice := inputPrice * GetOfficialCompletionRatio("gpt-5.5-2026-04-24"); outputPrice != 30 {
		t.Fatalf("expected official gpt-5.5 output price 30, got %.3f", outputPrice)
	}

	cacheRatio, ok := GetOfficialCacheRatio("gpt-5.5-2026-04-24")
	if !ok || cacheRatio != 0.1 {
		t.Fatalf("expected official gpt-5.5 cache ratio 0.1, got ratio=%.3f ok=%v", cacheRatio, ok)
	}
	createRatio, ok := GetOfficialCreateCacheRatio("gpt-5.5-2026-04-24")
	if !ok || createRatio != 1.25 {
		t.Fatalf("expected official gpt-5.5 create cache ratio 1.25, got ratio=%.3f ok=%v", createRatio, ok)
	}
}

func TestGetOfficialModelRatioDoesNotFallbackForUnknownModels(t *testing.T) {
	InitRatioSettings()

	if got, ok, _ := GetOfficialModelRatio("unknown-model-without-official-price"); ok || got != 0 {
		t.Fatalf("expected unknown official ratio to be absent, got ratio=%.3f ok=%v", got, ok)
	}
}

func TestCurrentGeminiFlashRatiosMatchOfficialPrices(t *testing.T) {
	InitRatioSettings()

	tests := []struct {
		model       string
		inputPrice  float64
		outputPrice float64
		cachePrice  float64
	}{
		{model: "gemini-3.5-flash-lite", inputPrice: 0.3, outputPrice: 2.5, cachePrice: 0.03},
		{model: "gemini-3.6-flash", inputPrice: 1.5, outputPrice: 7.5, cachePrice: 0.15},
	}

	for _, tt := range tests {
		modelRatio, ok, key := GetOfficialModelRatio(tt.model)
		if !ok || key != tt.model {
			t.Fatalf("%s: expected exact official ratio, got ratio=%.6f ok=%v key=%s", tt.model, modelRatio, ok, key)
		}
		inputPrice := modelRatio * 2
		if !almostEqualRatio(inputPrice, tt.inputPrice) {
			t.Fatalf("%s: input price = %.6f, want %.6f", tt.model, inputPrice, tt.inputPrice)
		}
		if outputPrice := inputPrice * GetOfficialCompletionRatio(tt.model); !almostEqualRatio(outputPrice, tt.outputPrice) {
			t.Fatalf("%s: output price = %.6f, want %.6f", tt.model, outputPrice, tt.outputPrice)
		}
		cacheRatio, ok := GetOfficialCacheRatio(tt.model)
		if !ok || !almostEqualRatio(inputPrice*cacheRatio, tt.cachePrice) {
			t.Fatalf("%s: cache price = %.6f (ok=%v), want %.6f", tt.model, inputPrice*cacheRatio, ok, tt.cachePrice)
		}
	}
}

func TestSeedanceOfficialTokenPriceRatios(t *testing.T) {
	InitRatioSettings()

	tests := []struct {
		model    string
		priceCNY float64
	}{
		{model: "doubao-seedance-2-0-260128", priceCNY: 46},
		{model: "doubao-seedance-2-0-fast-260128", priceCNY: 37},
		{model: "doubao-seedance-2-0-mini-260615", priceCNY: 23},
		{model: "doubao-seedance-1-5-pro-251215", priceCNY: 16},
		{model: "doubao-seedance-1-0-pro-250528", priceCNY: 15},
		{model: "doubao-seedance-1-0-pro-fast-251015", priceCNY: 4.2},
	}
	for _, tt := range tests {
		ratio, ok, _ := GetOfficialModelRatio(tt.model)
		want := tt.priceCNY / (2 * USD2RMB)
		if !ok || !almostEqualRatio(ratio, want) {
			t.Fatalf("%s ratio = %.9f, %v, want %.9f", tt.model, ratio, ok, want)
		}
	}
}

func TestGrok43PricingMatchesOfficialXAIPrices(t *testing.T) {
	InitRatioSettings()

	for _, model := range []string{"grok-4.3", "grok-4.3-latest", "grok-latest"} {
		modelRatio, ok, key := GetOfficialModelRatio(model)
		if !ok || key != model {
			t.Fatalf("%s: expected exact official ratio, got ratio=%.6f ok=%v key=%s", model, modelRatio, ok, key)
		}
		inputPrice := modelRatio * 2
		if !almostEqualRatio(inputPrice, 1.25) {
			t.Fatalf("%s: expected input price $1.25/M, got $%.6f/M", model, inputPrice)
		}
		if outputPrice := inputPrice * GetOfficialCompletionRatio(model); !almostEqualRatio(outputPrice, 2.5) {
			t.Fatalf("%s: expected output price $2.50/M, got $%.6f/M", model, outputPrice)
		}
		cacheRatio, ok := GetOfficialCacheRatio(model)
		if !ok || !almostEqualRatio(cacheRatio, 0.16) {
			t.Fatalf("%s: expected cache ratio 0.16, got %.6f (ok=%v)", model, cacheRatio, ok)
		}
		if cachePrice := inputPrice * cacheRatio; !almostEqualRatio(cachePrice, 0.2) {
			t.Fatalf("%s: expected cached input price $0.20/M, got $%.6f/M", model, cachePrice)
		}
	}
}

func TestGetCacheRatioVariantFallbacks(t *testing.T) {
	InitRatioSettings()

	cacheRatio, ok := GetCacheRatio("gpt-5.4-pro-2026-03-05")
	if !ok || cacheRatio != 0.1 {
		t.Fatalf("expected gpt-5.4-pro cache ratio 0.1, got ratio=%.3f ok=%v", cacheRatio, ok)
	}

	createRatio, ok := GetCreateCacheRatio("gpt-5.4-pro-2026-03-05")
	if !ok || createRatio != 1.25 {
		t.Fatalf("expected gpt-5.4-pro create cache ratio 1.25, got ratio=%.3f ok=%v", createRatio, ok)
	}

	claudeCreateRatio, ok := GetCreateCacheRatio("claude-opus-4-7-xhigh")
	if !ok || claudeCreateRatio != 1.25 {
		t.Fatalf("expected claude-opus-4-7-xhigh create cache ratio 1.25, got ratio=%.3f ok=%v", claudeCreateRatio, ok)
	}
}

func TestDeepSeekV4PricingMatchesOfficialCachePricing(t *testing.T) {
	InitRatioSettings()
	defer InitRatioSettings()

	tests := []struct {
		model       string
		cacheRatio  float64
		inputPrice  float64
		outputPrice float64
	}{
		{model: "deepseek-v4-flash", cacheRatio: 0.02, inputPrice: 0.14, outputPrice: 0.28},
		{model: "deepseek-v4-flash-none", cacheRatio: 0.02, inputPrice: 0.14, outputPrice: 0.28},
		{model: "deepseek-v4-flash-max", cacheRatio: 0.02, inputPrice: 0.14, outputPrice: 0.28},
		{model: "deepseek-v4-pro", cacheRatio: 0.008333, inputPrice: 0.435, outputPrice: 0.87},
		{model: "deepseek-v4-pro-none", cacheRatio: 0.008333, inputPrice: 0.435, outputPrice: 0.87},
		{model: "deepseek-v4-pro-max", cacheRatio: 0.008333, inputPrice: 0.435, outputPrice: 0.87},
	}

	for _, tt := range tests {
		modelRatio, ok, _ := GetOfficialModelRatio(tt.model)
		if !ok || !almostEqualRatio(modelRatio*2, tt.inputPrice) {
			t.Fatalf("%s: input price = %.9f (ok=%v), want %.9f", tt.model, modelRatio*2, ok, tt.inputPrice)
		}
		if outputPrice := modelRatio * 2 * GetOfficialCompletionRatio(tt.model); !almostEqualRatio(outputPrice, tt.outputPrice) {
			t.Fatalf("%s: output price = %.9f, want %.9f", tt.model, outputPrice, tt.outputPrice)
		}
		cacheRatio, ok := GetOfficialCacheRatio(tt.model)
		if !ok || !almostEqualRatio(cacheRatio, tt.cacheRatio) {
			t.Fatalf("%s: official cache ratio = %.9f (ok=%v), want %.9f", tt.model, cacheRatio, ok, tt.cacheRatio)
		}
		cacheRatio, ok = GetCacheRatio(tt.model)
		if !ok || !almostEqualRatio(cacheRatio, tt.cacheRatio) {
			t.Fatalf("%s: runtime cache ratio = %.9f (ok=%v), want %.9f", tt.model, cacheRatio, ok, tt.cacheRatio)
		}
		createRatio, supportsCreation := GetCreateCacheRatio(tt.model)
		if supportsCreation || createRatio != 0 {
			t.Fatalf("%s: cache creation ratio = %.9f (supports=%v), want 0/false", tt.model, createRatio, supportsCreation)
		}
	}
}

func TestDeepSeekV4CacheRatioUpgradeAddsMissingDefaults(t *testing.T) {
	InitRatioSettings()
	defer InitRatioSettings()

	if err := UpdateCacheRatioByJSONString(`{"my-custom-model": 0.8}`); err != nil {
		t.Fatalf("failed to load cache ratios: %v", err)
	}
	for _, model := range []string{"deepseek-v4-flash", "deepseek-v4-flash-none", "deepseek-v4-flash-max"} {
		if got, ok := GetCacheRatio(model); !ok || !almostEqualRatio(got, 0.02) {
			t.Fatalf("%s: migrated cache ratio = %.9f (ok=%v), want 0.02", model, got, ok)
		}
	}
	if got, ok := GetCacheRatio("my-custom-model"); !ok || !almostEqualRatio(got, 0.8) {
		t.Fatalf("custom cache ratio changed: %.9f (ok=%v)", got, ok)
	}

	if err := UpdateCreateCacheRatioByJSONString(`{"my-custom-model": 1.7}`); err != nil {
		t.Fatalf("failed to load cache creation ratios: %v", err)
	}
	for _, model := range []string{"deepseek-v4-flash", "deepseek-v4-flash-none", "deepseek-v4-flash-max"} {
		if got, ok := GetCreateCacheRatio(model); ok || got != 0 {
			t.Fatalf("%s: migrated cache creation ratio = %.9f (ok=%v), want 0/false", model, got, ok)
		}
	}
	if got, ok := GetCreateCacheRatio("my-custom-model"); !ok || !almostEqualRatio(got, 1.7) {
		t.Fatalf("custom cache creation ratio changed: %.9f (ok=%v)", got, ok)
	}
}

func TestClaudeCurrentGenerationPricingMatchesOfficialPrices(t *testing.T) {
	InitRatioSettings()

	tests := []struct {
		model      string
		modelRatio float64
	}{
		{model: "claude-opus-5", modelRatio: 2.5},
		{model: "claude-opus-5-thinking", modelRatio: 2.5},
		{model: "claude-opus-5-xhigh", modelRatio: 2.5},
		{model: "claude-fable-5", modelRatio: 5},
		{model: "claude-fable-5-thinking", modelRatio: 5},
		{model: "claude-fable-5-xhigh", modelRatio: 5},
		{model: "claude-sonnet-5", modelRatio: 1},
		{model: "claude-sonnet-5-thinking", modelRatio: 1},
		{model: "claude-sonnet-5-xhigh", modelRatio: 1},
	}

	for _, tt := range tests {
		modelRatio, ok, _ := GetModelRatio(tt.model)
		if !ok || modelRatio != tt.modelRatio {
			t.Fatalf("%s: expected model ratio %.3f, got ratio=%.3f ok=%v", tt.model, tt.modelRatio, modelRatio, ok)
		}

		if completionRatio := GetCompletionRatio(tt.model); completionRatio != 5 {
			t.Fatalf("%s: expected completion ratio 5, got %.3f", tt.model, completionRatio)
		}

		cacheRatio, ok := GetCacheRatio(tt.model)
		if !ok || cacheRatio != 0.1 {
			t.Fatalf("%s: expected cache ratio 0.1, got ratio=%.3f ok=%v", tt.model, cacheRatio, ok)
		}

		createRatio, ok := GetCreateCacheRatio(tt.model)
		if !ok || createRatio != 1.25 {
			t.Fatalf("%s: expected create cache ratio 1.25, got ratio=%.3f ok=%v", tt.model, createRatio, ok)
		}
	}
}

func TestClaudeCurrentPricingUpgradeMigratesLegacyFableAndAddsSonnet(t *testing.T) {
	InitRatioSettings()
	defer InitRatioSettings()

	if err := UpdateModelRatioByJSONString(`{"claude-fable-5": 2.5, "claude-fable-5-high": 3.7, "my-custom-model": 9}`); err != nil {
		t.Fatalf("failed to load legacy Claude model ratios: %v", err)
	}
	if got, ok, _ := GetModelRatio("claude-fable-5"); !ok || got != 5 {
		t.Fatalf("legacy Fable 5 ratio was not migrated, got %.3f (ok=%v)", got, ok)
	}
	if got, ok, _ := GetModelRatio("claude-fable-5-high"); !ok || got != 3.7 {
		t.Fatalf("custom Fable 5 ratio was overwritten, got %.3f (ok=%v)", got, ok)
	}
	if got, ok, _ := GetModelRatio("claude-sonnet-5"); !ok || got != 1 {
		t.Fatalf("Sonnet 5 ratio was not added, got %.3f (ok=%v)", got, ok)
	}
	if got, ok, _ := GetModelRatio("my-custom-model"); !ok || got != 9 {
		t.Fatalf("unrelated custom ratio changed, got %.3f (ok=%v)", got, ok)
	}
}

func TestGetAudioAndImageVariantFallbacks(t *testing.T) {
	InitRatioSettings()

	audioRatio := GetAudioRatio("gpt-4o-audio-preview-2025-06-03")
	if audioRatio != 16 {
		t.Fatalf("expected dated gpt-4o audio ratio 16, got %.2f", audioRatio)
	}

	audioCompletionRatio := GetAudioCompletionRatio("gpt-4o-mini-realtime-preview-2024-12-17")
	if audioCompletionRatio != 2 {
		t.Fatalf("expected dated gpt-4o mini realtime completion ratio 2, got %.2f", audioCompletionRatio)
	}

	imageRatio, ok := GetImageRatio("gpt-image-1.5")
	if !ok || imageRatio != 2 {
		t.Fatalf("expected gpt-image-1.5 image ratio 2, got ratio=%.2f ok=%v", imageRatio, ok)
	}
}

func TestGetCompletionRatioGPT55UsesOfficialOutputMultiplier(t *testing.T) {
	InitRatioSettings()

	got := GetCompletionRatio("gpt-5.5")
	if got != 6 {
		t.Fatalf("gpt-5.5 completion ratio = %.2f, want 6", got)
	}
}

func TestGetCompletionRatioGPT55DatedVariantDoesNotUseGPT5Fallback(t *testing.T) {
	InitRatioSettings()
	SetCompletionRatio("gpt-5", 99)

	got := GetCompletionRatio("gpt-5.5-2026-04-24")
	if got != 6 {
		t.Fatalf("gpt-5.5 dated variant completion ratio = %.2f, want 6", got)
	}
}

func TestAliOfficialPricingCoversNewSnapshotsAndPerCallAliases(t *testing.T) {
	InitRatioSettings()

	if ratio, ok, key := GetOfficialModelRatio("qwen3.7-max-2026-06-08"); !ok || key != "qwen3.7-max-2026-06-08" || !almostEqualRatio(ratio, 12/(USD2RMB*2)) {
		t.Fatalf("unexpected qwen3.7-max snapshot ratio: ratio=%.6f ok=%v key=%s", ratio, ok, key)
	}
	if price, ok := GetAliOfficialTokenPrice("qwen3.7-max-2026-05-20"); !ok || !almostEqualRatio(price.CacheRead, 1.2/USD2RMB) || !almostEqualRatio(price.CacheCreate, 15/USD2RMB) {
		t.Fatalf("unexpected qwen3.7-max 2026-05-20 cache pricing: price=%#v ok=%v", price, ok)
	}
	if ratio, ok, key := GetOfficialModelRatio("qwen3.6-35b-a3b"); !ok || key != "qwen3.6-35b-a3b" || !almostEqualRatio(ratio, 1.8/(USD2RMB*2)) {
		t.Fatalf("unexpected qwen3.6-35b-a3b ratio: ratio=%.6f ok=%v key=%s", ratio, ok, key)
	}
	if price, ok := GetModelPrice("qwen-image-2.0-pro", false); !ok || !almostEqualRatio(price, 0.5/USD2RMB) {
		t.Fatalf("unexpected qwen-image-2.0-pro fixed price: price=%.6f ok=%v", price, ok)
	}
	if price, ok := GetModelPrice("wan2.5-i2v-preview-2026", false); !ok || !almostEqualRatio(price, 0.3/USD2RMB) {
		t.Fatalf("unexpected wan2.5-i2v fixed price: price=%.6f ok=%v", price, ok)
	}
	if ratio, ok, _ := GetOfficialModelRatio("qwen3-vl-plus-2026-01-25"); !ok || !almostEqualRatio(ratio, 1/(USD2RMB*2)) {
		t.Fatalf("unexpected qwen3-vl dated snapshot ratio: ratio=%.6f ok=%v", ratio, ok)
	}
	if ratio, ok, _ := GetOfficialModelRatio("tongyi-embedding-vision-flash-2026-03-06"); !ok || !almostEqualRatio(ratio, 0.15/(USD2RMB*2)) {
		t.Fatalf("unexpected Tongyi embedding flash ratio: ratio=%.6f ok=%v", ratio, ok)
	}
	if price, ok := GetAliOfficialTokenPrice("kimi/kimi-k3"); !ok || !almostEqualRatio(price.Input, 20/USD2RMB) || !almostEqualRatio(price.CacheRead, 2/USD2RMB) || !almostEqualRatio(price.Output, 100/USD2RMB) {
		t.Fatalf("unexpected kimi-k3 pricing: price=%#v ok=%v", price, ok)
	}
	if price, ok := GetAliOfficialModelPrice("wan2.6-i2v-flash"); !ok || !almostEqualRatio(price, 0.15/USD2RMB) {
		t.Fatalf("unexpected wan2.6-i2v-flash silent 720P price: price=%.6f ok=%v", price, ok)
	}
}

func TestAliOfficialCatalogModelsHaveBuiltInPricing(t *testing.T) {
	InitRatioSettings()
	missing := make([]string, 0)
	for _, name := range constant.AliOfficialModelCatalog {
		if _, ok := GetAliOfficialTokenPrice(name); ok {
			continue
		}
		if _, ok := GetAliOfficialModelPrice(name); !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("Ali official catalog models have no built-in price: %s", strings.Join(missing, ", "))
	}
}

func TestAliThirdPartyPricesAreChannelScoped(t *testing.T) {
	InitRatioSettings()

	globalRatio, ok, _ := GetOfficialModelRatio("glm-5.2")
	if !ok || !almostEqualRatio(globalRatio*2, 1.4) {
		t.Fatalf("global glm-5.2 input price changed: %.9f", globalRatio*2)
	}
	aliPrice, ok := GetAliOfficialTokenPrice("glm-5.2")
	if !ok || !almostEqualRatio(aliPrice.Input, 8/USD2RMB) || !almostEqualRatio(aliPrice.Output, 28/USD2RMB) {
		t.Fatalf("unexpected Ali glm-5.2 price: %#v ok=%v", aliPrice, ok)
	}
}

func TestGLM52PricingMatchesNewAPIPricing(t *testing.T) {
	InitRatioSettings()

	modelRatio, ok, key := GetOfficialModelRatio("glm-5.2-preview")
	if !ok || key != "glm-5.2" {
		t.Fatalf("expected glm-5.2 fallback lookup, got ratio=%.6f ok=%v key=%s", modelRatio, ok, key)
	}
	if !almostEqualRatio(modelRatio*2, 1.4) {
		t.Fatalf("expected glm-5.2 input price $1.4/M, got %.6f", modelRatio*2)
	}
	if outputPrice := modelRatio * 2 * GetOfficialCompletionRatio("glm-5.2-preview"); !almostEqualRatio(outputPrice, 4.4) {
		t.Fatalf("expected glm-5.2 output price $4.4/M, got %.6f", outputPrice)
	}
	cacheRatio, ok := GetOfficialCacheRatio("glm-5.2-preview")
	if !ok || !almostEqualRatio(cacheRatio, 0.25) {
		t.Fatalf("expected glm-5.2 cache ratio 0.25, got ratio=%.6f ok=%v", cacheRatio, ok)
	}
	if createRatio, ok := GetOfficialCreateCacheRatio("glm-5.2"); ok || createRatio != 0 {
		t.Fatalf("expected glm-5.2 create cache ratio to be absent, got ratio=%.6f ok=%v", createRatio, ok)
	}
}

func TestNewGLMSeriesPricingVariants(t *testing.T) {
	InitRatioSettings()

	tests := []struct {
		model       string
		inputPrice  float64
		outputPrice float64
		cachePrice  float64
		hasCache    bool
	}{
		{model: "glm-5", inputPrice: 1.0, outputPrice: 3.2, cachePrice: 0.2, hasCache: true},
		{model: "glm-5-turbo", inputPrice: 1.2, outputPrice: 4.0, cachePrice: 0.24, hasCache: true},
		{model: "glm-4.7-flashx", inputPrice: 0.07, outputPrice: 0.4, cachePrice: 0.01, hasCache: true},
		{model: "glm-5v-turbo", inputPrice: 1.2, outputPrice: 4.0, cachePrice: 0.24, hasCache: true},
		{model: "glm-ocr", inputPrice: 0.03, outputPrice: 0.03},
	}

	for _, tt := range tests {
		modelRatio, ok, _ := GetOfficialModelRatio(tt.model)
		if !ok {
			t.Fatalf("%s: expected official model ratio", tt.model)
		}
		if !almostEqualRatio(modelRatio*2, tt.inputPrice) {
			t.Fatalf("%s: expected input price %.6f, got %.6f", tt.model, tt.inputPrice, modelRatio*2)
		}
		if outputPrice := modelRatio * 2 * GetOfficialCompletionRatio(tt.model); !almostEqualRatio(outputPrice, tt.outputPrice) {
			t.Fatalf("%s: expected output price %.6f, got %.6f", tt.model, tt.outputPrice, outputPrice)
		}
		cacheRatio, hasCache := GetOfficialCacheRatio(tt.model)
		if hasCache != tt.hasCache {
			t.Fatalf("%s: expected hasCache=%v, got %v", tt.model, tt.hasCache, hasCache)
		}
		if tt.hasCache && !almostEqualRatio(modelRatio*2*cacheRatio, tt.cachePrice) {
			t.Fatalf("%s: expected cache price %.6f, got %.6f", tt.model, tt.cachePrice, modelRatio*2*cacheRatio)
		}
	}
}

func TestFreeGLMVariantsAreConfigured(t *testing.T) {
	InitRatioSettings()

	for _, model := range []string{"glm-4.7-flash", "glm-4.6v-flash", "glm-4.5-flash"} {
		modelRatio, ok, _ := GetModelRatio(model)
		if !ok || modelRatio != 0 {
			t.Fatalf("%s: expected free model ratio 0, got ratio=%.6f ok=%v", model, modelRatio, ok)
		}
		cacheRatio, ok := GetCacheRatio(model)
		if !ok || cacheRatio != 0 {
			t.Fatalf("%s: expected free cache ratio 0, got ratio=%.6f ok=%v", model, cacheRatio, ok)
		}
	}
}

func TestDomesticPricingDefaultsAreAdditive(t *testing.T) {
	InitRatioSettings()

	// Existing GLM-5.2 input/output defaults are intentionally preserved.  The
	// cache ratio follows the corrected New API base preset.
	if got, ok, _ := GetOfficialModelRatio("glm-5.2"); !ok || !almostEqualRatio(got, 1.4/2) {
		t.Fatalf("expected existing glm-5.2 model ratio to remain %.6f, got %.6f (ok=%v)", 1.4/2, got, ok)
	}
	if got, ok := GetOfficialCacheRatio("glm-5.2"); !ok || !almostEqualRatio(got, 0.25) {
		t.Fatalf("expected glm-5.2 New API cache ratio %.6f, got %.6f (ok=%v)", 0.25, got, ok)
	}

	modelRatio, ok, _ := GetOfficialModelRatio("kimi-k2.7-code")
	if !ok || !almostEqualRatio(modelRatio*2, 0.95) {
		t.Fatalf("expected kimi-k2.7-code input price $0.95/M, got ratio=%.6f ok=%v", modelRatio, ok)
	}
	if outputPrice := modelRatio * 2 * GetOfficialCompletionRatio("kimi-k2.7-code"); !almostEqualRatio(outputPrice, 4) {
		t.Fatalf("expected kimi-k2.7-code output price $4/M, got %.6f", outputPrice)
	}
	if cacheRatio, ok := GetOfficialCacheRatio("kimi-k2.7-code"); !ok || !almostEqualRatio(modelRatio*2*cacheRatio, 0.19) {
		t.Fatalf("expected kimi-k2.7-code cached input price $0.19/M, got ratio=%.6f ok=%v price=%.6f", cacheRatio, ok, modelRatio*2*cacheRatio)
	}

	for _, model := range []string{"MiniMax-M2.7", "qwen3-coder-plus", "step-3.7-flash", "mimo-v2.5"} {
		if ratio, ok, _ := GetOfficialModelRatio(model); !ok || ratio <= 0 {
			t.Fatalf("expected domestic model %s to have an official ratio, got %.6f (ok=%v)", model, ratio, ok)
		}
	}
}

func TestKimiK3PricingMatchesOfficialKimiPricing(t *testing.T) {
	InitRatioSettings()

	modelRatio, ok, key := GetOfficialModelRatio("kimi-k3-preview")
	if !ok || key != "kimi-k3" {
		t.Fatalf("expected kimi-k3 fallback lookup, got ratio=%.9f ok=%v key=%s", modelRatio, ok, key)
	}
	if !almostEqualRatio(modelRatio*2, 20/USD2RMB) {
		t.Fatalf("expected kimi-k3 input price $%.9f/M, got $%.9f/M", 20/USD2RMB, modelRatio*2)
	}
	if outputPrice := modelRatio * 2 * GetOfficialCompletionRatio("kimi-k3"); !almostEqualRatio(outputPrice, 100/USD2RMB) {
		t.Fatalf("expected kimi-k3 output price $%.9f/M, got $%.9f/M", 100/USD2RMB, outputPrice)
	}
	if cacheRatio, ok := GetOfficialCacheRatio("kimi-k3"); !ok || !almostEqualRatio(cacheRatio, 0.1) {
		t.Fatalf("expected kimi-k3 cache ratio 0.1, got ratio=%.9f ok=%v", cacheRatio, ok)
	}
	if createRatio, ok := GetCreateCacheRatio("kimi-k3"); ok || createRatio != 0 {
		t.Fatalf("expected kimi-k3 cache creation to be disabled, got ratio=%.9f ok=%v", createRatio, ok)
	}
}

func TestOpenRouterKimiK3PricingUsesProviderQualifiedID(t *testing.T) {
	InitRatioSettings()

	modelRatio, ok, key := GetOfficialModelRatio("moonshotai/kimi-k3")
	if !ok || key != "moonshotai/kimi-k3" {
		t.Fatalf("expected OpenRouter Kimi K3 lookup, got ratio=%.9f ok=%v key=%s", modelRatio, ok, key)
	}
	if !almostEqualRatio(modelRatio*2, 3) {
		t.Fatalf("expected OpenRouter Kimi K3 input price $3/M, got $%.9f/M", modelRatio*2)
	}
	if outputPrice := modelRatio * 2 * GetOfficialCompletionRatio("moonshotai/kimi-k3"); !almostEqualRatio(outputPrice, 15) {
		t.Fatalf("expected OpenRouter Kimi K3 output price $15/M, got $%.9f/M", outputPrice)
	}
	if cacheRatio, ok := GetOfficialCacheRatio("moonshotai/kimi-k3"); !ok || !almostEqualRatio(cacheRatio, 0.1) {
		t.Fatalf("expected OpenRouter Kimi K3 cache ratio 0.1, got ratio=%.9f ok=%v", cacheRatio, ok)
	}
}

func TestDomesticPricingUpgradePreservesPersistedCustomValues(t *testing.T) {
	InitRatioSettings()
	defer InitRatioSettings()

	if err := UpdateModelRatioByJSONString(`{"kimi-k2.7-code": 9, "my-custom-model": 7}`); err != nil {
		t.Fatalf("failed to load custom model ratios: %v", err)
	}
	if got, ok, _ := GetModelRatio("kimi-k2.7-code"); !ok || got != 9 {
		t.Fatalf("custom kimi-k2.7-code ratio was overwritten, got %.6f (ok=%v)", got, ok)
	}
	if got, ok, _ := GetModelRatio("my-custom-model"); !ok || got != 7 {
		t.Fatalf("custom model ratio was not preserved, got %.6f (ok=%v)", got, ok)
	}
	if got, ok, _ := GetModelRatio("MiniMax-M2.7"); !ok || got != domesticModelRatioDefaults["MiniMax-M2.7"] {
		t.Fatalf("new domestic ratio was not appended during upgrade, got %.6f (ok=%v)", got, ok)
	}

	if err := UpdateCacheRatioByJSONString(`{"kimi-k2.7-code": 0.9, "my-custom-model": 0.8}`); err != nil {
		t.Fatalf("failed to load custom cache ratios: %v", err)
	}
	if got, ok := GetCacheRatio("kimi-k2.7-code"); !ok || got != 0.9 {
		t.Fatalf("custom kimi cache ratio was overwritten, got %.6f (ok=%v)", got, ok)
	}
	if got, ok := GetCacheRatio("MiniMax-M2.7"); !ok || got != domesticCacheRatioDefaults["MiniMax-M2.7"] {
		t.Fatalf("new domestic cache ratio was not appended during upgrade, got %.6f (ok=%v)", got, ok)
	}
}

func TestGrok43PricingUpgradeAddsMissingDefaultsAndPreservesCustomValues(t *testing.T) {
	InitRatioSettings()
	defer InitRatioSettings()

	if err := UpdateModelRatioByJSONString(`{"grok-4.3": 9, "my-custom-model": 7}`); err != nil {
		t.Fatalf("failed to load custom model ratios: %v", err)
	}
	if got, ok, _ := GetModelRatio("grok-4.3"); !ok || got != 9 {
		t.Fatalf("custom grok-4.3 ratio was overwritten, got %.6f (ok=%v)", got, ok)
	}
	if got, ok, _ := GetModelRatio("grok-4.3-latest"); !ok || !almostEqualRatio(got, 0.625) {
		t.Fatalf("missing grok-4.3-latest ratio was not added, got %.6f (ok=%v)", got, ok)
	}

	if err := UpdateCompletionRatioByJSONString(`{"grok-4.3": 7}`); err != nil {
		t.Fatalf("failed to load custom completion ratios: %v", err)
	}
	if got := GetCompletionRatio("grok-4.3"); got != 7 {
		t.Fatalf("custom grok-4.3 completion ratio was overwritten, got %.6f", got)
	}
	if got := GetCompletionRatio("grok-latest"); !almostEqualRatio(got, 2) {
		t.Fatalf("missing grok-latest completion ratio was not added, got %.6f", got)
	}

	if err := UpdateCacheRatioByJSONString(`{"grok-4.3": 0.9}`); err != nil {
		t.Fatalf("failed to load custom cache ratios: %v", err)
	}
	if got, ok := GetCacheRatio("grok-4.3"); !ok || got != 0.9 {
		t.Fatalf("custom grok-4.3 cache ratio was overwritten, got %.6f (ok=%v)", got, ok)
	}
	if got, ok := GetCacheRatio("grok-latest"); !ok || !almostEqualRatio(got, 0.16) {
		t.Fatalf("missing grok-latest cache ratio was not added, got %.6f (ok=%v)", got, ok)
	}
}

func TestGLM52CacheMigrationOnlyReplacesGLM52Family(t *testing.T) {
	InitRatioSettings()
	defer InitRatioSettings()

	if err := UpdateCacheRatioByJSONString(`{"glm-5.2": 1, "glm-5.2-preview": 0.8, "my-custom-model": 0.7}`); err != nil {
		t.Fatalf("failed to load cache ratios: %v", err)
	}
	for _, model := range []string{"glm-5.2", "glm-5.2-preview"} {
		if got, ok := GetCacheRatio(model); !ok || !almostEqualRatio(got, glm52CacheReadRatio) {
			t.Fatalf("%s: expected migrated cache ratio %.6f, got %.6f (ok=%v)", model, glm52CacheReadRatio, got, ok)
		}
	}
	if got, ok := GetCacheRatio("my-custom-model"); !ok || got != 0.7 {
		t.Fatalf("unrelated custom cache ratio changed, got %.6f (ok=%v)", got, ok)
	}

	if err := UpdateCreateCacheRatioByJSONString(`{"glm-5.2": 1.25, "glm-5.2-preview": 2, "my-custom-model": 1.7}`); err != nil {
		t.Fatalf("failed to load cache creation ratios: %v", err)
	}
	for _, model := range []string{"glm-5.2", "glm-5.2-preview"} {
		if got, ok := GetCreateCacheRatio(model); ok || got != 0 {
			t.Fatalf("%s: expected cache creation to be disabled, got %.6f (ok=%v)", model, got, ok)
		}
	}
	if got, ok := GetCreateCacheRatio("my-custom-model"); !ok || got != 1.7 {
		t.Fatalf("unrelated custom cache creation ratio changed, got %.6f (ok=%v)", got, ok)
	}
}
