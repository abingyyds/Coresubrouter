package ratio_setting

import "strings"

// Ali Model Studio publishes China-region prices in CNY. Keep the source
// values in that currency and convert them once here so the ratio table cannot
// accidentally mix CNY prices with USD prices.
//
// Source: https://bailian.console.aliyun.com/cn-beijing/?tab=model#/model-market/all
// Verified against the model detail pages on 2026-07-17. Promotional prices
// are intentionally ignored; these are the stable original/list prices.
type aliTokenPriceCNY struct {
	Input       float64
	Output      float64
	CacheRead   float64
	CacheCreate float64
}

type AliOfficialTokenPriceUSD struct {
	Input       float64
	Output      float64
	CacheRead   float64
	CacheCreate float64
}

var aliTokenPriceDefaultsCNY = map[string]aliTokenPriceCNY{}

func registerAliTokenPrice(names []string, input, output, cacheRead, cacheCreate float64) {
	for _, name := range names {
		aliTokenPriceDefaultsCNY[name] = aliTokenPriceCNY{
			Input:       input,
			Output:      output,
			CacheRead:   cacheRead,
			CacheCreate: cacheCreate,
		}
	}
}

// Values are CNY per generated image, or the base CNY/second rate for videos.
// The Ali task adaptor applies duration and resolution multipliers to videos.
var aliFixedPriceDefaultsCNY = map[string]float64{
	"wan2.7-image-pro":                0.5,
	"wan2.7-image":                    0.2,
	"wan2.6-t2i":                      0.2,
	"wan2.6-image":                    0.2,
	"wan2.5-t2i-preview":              0.2,
	"wan2.5-i2i-preview":              0.2,
	"wan2.2-t2i-plus":                 0.2,
	"wan2.2-t2i-flash":                0.14,
	"wanx2.1-imageedit":               0.14,
	"z-image-turbo":                   0.1,
	"qwen-image-2.0-pro":              0.5,
	"qwen-image-2.0-pro-2026-06-22":   0.5,
	"qwen-image-2.0-pro-2026-04-22":   0.5,
	"qwen-image-2.0-pro-2026-03-03":   0.5,
	"qwen-image-2.0":                  0.2,
	"qwen-image-2.0-2026-03-03":       0.2,
	"qwen-image-max":                  0.5,
	"qwen-image-max-2025-12-30":       0.5,
	"qwen-image-plus":                 0.2,
	"qwen-image-plus-2026-01-09":      0.2,
	"qwen-image":                      0.25,
	"qwen-image-edit-max":             0.5,
	"qwen-image-edit-max-2026-01-16":  0.5,
	"qwen-image-edit-plus":            0.2,
	"qwen-image-edit-plus-2025-12-15": 0.2,
	"qwen-image-edit-plus-2025-10-30": 0.2,
	"qwen-image-edit":                 0.3,

	"wan2.7-t2v":                0.6,
	"wan2.7-t2v-2026-06-12":     0.6,
	"wan2.7-t2v-2026-04-25":     0.6,
	"wan2.7-i2v":                0.6,
	"wan2.7-i2v-2026-04-25":     0.6,
	"wan2.7-r2v-2026-06-12":     0.6,
	"wan2.7-videoedit":          0.6,
	"wan2.6-t2v":                0.6,
	"wan2.6-i2v":                0.6,
	"wan2.5-t2v-preview":        0.3,
	"wan2.5-i2v-preview":        0.3,
	"wan2.2-i2v-flash":          0.1,
	"wan2.2-i2v-plus":           0.14,
	"wan2.6-i2v-flash":          0.15,
	"wanx2.1-i2v-plus":          0.7,
	"wanx2.1-i2v-turbo":         0.24,
	"happyhorse-1.1-t2v":        0.9,
	"happyhorse-1.1-i2v":        0.9,
	"happyhorse-1.1-r2v":        0.9,
	"happyhorse-1.0-t2v":        0.9,
	"happyhorse-1.0-i2v":        0.9,
	"happyhorse-1.0-r2v":        0.9,
	"happyhorse-1.0-video-edit": 0.9,
}

func aliModelRatioFromCNY(price float64) float64 {
	return price / (USD2RMB * 2)
}

func aliPriceUSDFromCNY(price float64) float64 {
	return price / USD2RMB
}

func isAliNativeModel(name string) bool {
	return strings.HasPrefix(name, "qwen") ||
		strings.HasPrefix(name, "qwq") ||
		strings.HasPrefix(name, "qvq") ||
		strings.HasPrefix(name, "tongyi-") ||
		strings.HasPrefix(name, "text-embedding-") ||
		strings.HasPrefix(name, "gte-")
}

func GetAliOfficialTokenPrice(modelName string) (AliOfficialTokenPriceUSD, bool) {
	modelName = FormatMatchingModelName(modelName)
	for _, key := range getVariantLookupKeys(modelName) {
		if price, ok := aliTokenPriceDefaultsCNY[key]; ok {
			return AliOfficialTokenPriceUSD{
				Input:       aliPriceUSDFromCNY(price.Input),
				Output:      aliPriceUSDFromCNY(price.Output),
				CacheRead:   aliPriceUSDFromCNY(price.CacheRead),
				CacheCreate: aliPriceUSDFromCNY(price.CacheCreate),
			}, true
		}
	}
	return AliOfficialTokenPriceUSD{}, false
}

func GetAliOfficialModelPrice(modelName string) (float64, bool) {
	modelName = FormatMatchingModelName(modelName)
	for _, key := range getVariantLookupKeys(modelName) {
		if price, ok := aliFixedPriceDefaultsCNY[key]; ok {
			return aliPriceUSDFromCNY(price), true
		}
	}
	return 0, false
}

func initAliTokenPrices() {
	registerAliTokenPrice([]string{"qwen3.7-max", "qwen3.7-max-2026-06-08"}, 12, 36, 2.4, 15)
	registerAliTokenPrice([]string{"qwen3.7-max-preview", "qwen3.7-max-2026-05-17"}, 12, 36, 0, 0)
	registerAliTokenPrice([]string{"qwen3.7-max-2026-05-20"}, 12, 36, 1.2, 15)
	registerAliTokenPrice([]string{"qwen3.7-plus", "qwen3.7-plus-2026-05-26"}, 2, 8, 0.4, 2.5)

	registerAliTokenPrice([]string{"qwen3.6-flash", "qwen3.6-flash-2026-04-16"}, 1.2, 7.2, 0.12, 1.5)
	registerAliTokenPrice([]string{"qwen3.6-max-preview"}, 9, 54, 0.9, 11.25)
	registerAliTokenPrice([]string{"qwen3.6-plus", "qwen3.6-plus-2026-04-02"}, 2, 12, 0.2, 2.5)
	registerAliTokenPrice([]string{"qwen3.6-35b-a3b"}, 1.8, 10.8, 0, 0)
	registerAliTokenPrice([]string{"qwen3.6-27b"}, 3, 18, 0, 0)

	registerAliTokenPrice([]string{"qwen3.5-plus", "qwen3.5-plus-2026-02-15", "qwen3.5-plus-2026-04-20"}, 0.8, 4.8, 0.08, 1)
	registerAliTokenPrice([]string{"qwen3.5-flash", "qwen3.5-flash-2026-02-23"}, 0.2, 2, 0.02, 0.25)
	registerAliTokenPrice([]string{"qwen3.5-397b-a17b"}, 1.2, 7.2, 0, 0)
	registerAliTokenPrice([]string{"qwen3.5-122b-a10b"}, 0.8, 6.4, 0, 0)
	registerAliTokenPrice([]string{"qwen3.5-27b"}, 0.6, 4.8, 0, 0)
	registerAliTokenPrice([]string{"qwen3.5-35b-a3b"}, 0.4, 3.2, 0, 0)

	registerAliTokenPrice([]string{"qwen3-max", "qwen3-max-2026-01-23"}, 2.5, 10, 0.5, 3.125)
	registerAliTokenPrice([]string{"qwen3-max-preview", "qwen3-max-2025-09-23"}, 6, 24, 1.2, 0)
	registerAliTokenPrice([]string{"qwen3-235b-a22b", "qwen3-235b-a22b-instruct-2507"}, 2, 8, 0, 0)
	registerAliTokenPrice([]string{"qwen3-235b-a22b-thinking-2507"}, 2, 20, 0, 0)
	registerAliTokenPrice([]string{"qwen3-next-80b-a3b-thinking"}, 1, 10, 0, 0)
	registerAliTokenPrice([]string{"qwen3-next-80b-a3b-instruct"}, 1, 4, 0, 0)
	registerAliTokenPrice([]string{"qwen3-32b"}, 2, 8, 0, 0)
	registerAliTokenPrice([]string{"qwen3-30b-a3b", "qwen3-30b-a3b-instruct-2507"}, 0.75, 3, 0, 0)
	registerAliTokenPrice([]string{"qwen3-30b-a3b-thinking-2507"}, 0.75, 7.5, 0, 0)
	registerAliTokenPrice([]string{"qwen3-14b"}, 1, 4, 0, 0)
	registerAliTokenPrice([]string{"qwen3-8b"}, 0.5, 2, 0, 0)

	registerAliTokenPrice([]string{"qwen3-coder-plus", "qwen3-coder-plus-2025-09-23", "qwen3-coder-plus-2025-07-22"}, 4, 16, 0.8, 5)
	registerAliTokenPrice([]string{"qwen3-coder-flash", "qwen3-coder-flash-2025-07-28"}, 1, 4, 0.2, 1.25)
	registerAliTokenPrice([]string{"qwen3-coder-next"}, 1, 4, 0, 0)
	registerAliTokenPrice([]string{"qwen3-coder-480b-a35b-instruct"}, 6, 24, 0, 0)
	registerAliTokenPrice([]string{"qwen3-coder-30b-a3b-instruct"}, 1.5, 6, 0, 0)

	registerAliTokenPrice([]string{"qwen3-vl-plus", "qwen3-vl-plus-2026-01-25"}, 1, 10, 0.2, 1.25)
	registerAliTokenPrice([]string{"qwen3-vl-flash", "qwen3-vl-flash-2026-01-25"}, 0.15, 1.5, 0.03, 0.1875)
	registerAliTokenPrice([]string{"qwen3.5-ocr"}, 0.5, 2, 0, 0)
	registerAliTokenPrice([]string{"qwen-vl-ocr", "qwen-vl-ocr-latest", "qwen-vl-ocr-2025-07-14"}, 0.3, 0.5, 0, 0)
	registerAliTokenPrice([]string{"qwen-vl-max"}, 1.6, 4, 0.32, 0)
	registerAliTokenPrice([]string{"qwen-vl-plus"}, 0.8, 2, 0.16, 0)

	registerAliTokenPrice([]string{"qwen-mt-plus"}, 1.8, 5.4, 0, 0)
	registerAliTokenPrice([]string{"qwen-mt-turbo", "qwen-mt-flash"}, 0.7, 1.95, 0, 0)
	registerAliTokenPrice([]string{"qwen-mt-lite"}, 0.6, 1.6, 0, 0)
	registerAliTokenPrice([]string{"qwen-long", "qwen-long-latest", "qwen-long-2025-01-25"}, 0.5, 2, 0, 0)
	registerAliTokenPrice([]string{"qwen-plus-character"}, 0.8, 2, 0.16, 0)
	registerAliTokenPrice([]string{"qwen-flash-character"}, 0.25, 1.5, 0.05, 0)

	registerAliTokenPrice([]string{"qwen2.5-omni-7b"}, 0.6, 2.4, 0, 0)
	registerAliTokenPrice([]string{"qwen-plus"}, 0.8, 2, 0.16, 1)
	registerAliTokenPrice([]string{"qwen-max"}, 2.4, 9.6, 0.48, 0)
	registerAliTokenPrice([]string{"qwen-flash"}, 0.15, 1.5, 0.03, 0.188)
	registerAliTokenPrice([]string{"qwen-turbo"}, 0.3, 0.6, 0.06, 0)
	registerAliTokenPrice([]string{"qwq-plus"}, 1.6, 4, 0, 0)
	registerAliTokenPrice([]string{"qvq-max"}, 8, 32, 0, 0)
	registerAliTokenPrice([]string{"qwen-omni-turbo", "qwen-omni-turbo-latest", "qwen-omni-turbo-2025-03-26"}, 0.4, 1.6, 0.08, 0)

	registerAliTokenPrice([]string{"qwen3.5-omni-plus", "qwen3.5-omni-plus-2026-03-15"}, 7, 40, 0, 0)
	registerAliTokenPrice([]string{"qwen3.5-omni-flash", "qwen3.5-omni-flash-2026-03-15"}, 2.2, 13.3, 0, 0)
	registerAliTokenPrice([]string{"qwen3-omni-flash", "qwen3-omni-flash-2025-10-22"}, 1.8, 6.9, 0, 0)
	registerAliTokenPrice([]string{"qwen3-livetranslate-flash", "qwen3-livetranslate-flash-2025-12-01"}, 4, 10, 0, 0)
	registerAliTokenPrice([]string{"qwen3.5-omni-plus-realtime", "qwen3.5-omni-plus-realtime-2026-03-15"}, 10, 60, 0, 0)
	registerAliTokenPrice([]string{"qwen3.5-omni-flash-realtime", "qwen3.5-omni-flash-realtime-2026-03-15"}, 3.3, 20, 0, 0)
	registerAliTokenPrice([]string{"qwen3-omni-flash-realtime", "qwen3-omni-flash-realtime-2025-12-01", "qwen3-omni-flash-realtime-2025-09-15"}, 2.2, 8.3, 0, 0)
	registerAliTokenPrice([]string{"qwen3.5-livetranslate-flash-realtime", "qwen3.5-livetranslate-flash-realtime-2026-05-19"}, 3.3, 100, 0, 0)
	registerAliTokenPrice([]string{"qwen3-livetranslate-flash-realtime", "qwen3-livetranslate-flash-realtime-2025-09-22"}, 8, 64, 0, 0)

	registerAliTokenPrice([]string{"deepseek-v4-pro"}, 12, 24, 1, 0)
	registerAliTokenPrice([]string{"deepseek-v4-flash"}, 1, 2, 0.2, 0)
	registerAliTokenPrice([]string{"deepseek-v3.2", "deepseek-v3.2-exp"}, 2, 3, 0.4, 2.5)
	registerAliTokenPrice([]string{"deepseek-v3.1"}, 4, 12, 0.8, 0)
	registerAliTokenPrice([]string{"deepseek-v3"}, 2, 8, 0.4, 0)
	registerAliTokenPrice([]string{"deepseek-r1", "deepseek-r1-0528"}, 4, 16, 0.8, 0)
	registerAliTokenPrice([]string{"deepseek-r1-distill-qwen-32b"}, 2, 6, 0, 0)
	registerAliTokenPrice([]string{"deepseek-r1-distill-qwen-14b"}, 1, 3, 0, 0)
	registerAliTokenPrice([]string{"deepseek-r1-distill-qwen-7b"}, 0.5, 1, 0, 0)

	registerAliTokenPrice([]string{"glm-5.2"}, 8, 28, 2, 0)
	registerAliTokenPrice([]string{"glm-5.1"}, 6, 24, 1.2, 7.5)
	registerAliTokenPrice([]string{"glm-5"}, 4, 18, 0.8, 0)
	registerAliTokenPrice([]string{"glm-4.7", "glm-4.6"}, 3, 14, 0.6, 0)
	registerAliTokenPrice([]string{"glm-4.5"}, 3, 14, 0, 0)
	registerAliTokenPrice([]string{"glm-4.5-air"}, 0.8, 6, 0, 0)

	registerAliTokenPrice([]string{"MiniMax/MiniMax-M3"}, 4.2, 16.8, 0.84, 0)
	registerAliTokenPrice([]string{"MiniMax-M2.5", "MiniMax-M2.1"}, 2.1, 8.4, 0.42, 0)
	registerAliTokenPrice([]string{"kimi-k2.7-code"}, 6.5, 27, 1.3, 8.125)
	registerAliTokenPrice([]string{"kimi-k2.5"}, 4, 21, 0.8, 5)
	registerAliTokenPrice([]string{"kimi-k2-thinking", "Moonshot-Kimi-K2-Instruct"}, 4, 16, 0.8, 0)
	registerAliTokenPrice([]string{"xiaomi/mimo-v2.5-pro"}, 7, 21, 1.4, 0)
	registerAliTokenPrice([]string{"kimi/kimi-k3"}, 20, 100, 2, 0)

	registerAliTokenPrice([]string{"text-embedding-v4", "text-embedding-v3"}, 0.5, 0.5, 0, 0)
	registerAliTokenPrice([]string{"text-embedding-v1"}, 0.7, 0.7, 0, 0)
	registerAliTokenPrice([]string{"qwen3-vl-embedding", "qwen2.5-vl-embedding"}, 0.7, 0.7, 0, 0)
	registerAliTokenPrice([]string{"tongyi-embedding-vision-plus", "tongyi-embedding-vision-plus-2026-03-06"}, 0.5, 0.5, 0, 0)
	registerAliTokenPrice([]string{"tongyi-embedding-vision-flash", "tongyi-embedding-vision-flash-2026-03-06"}, 0.15, 0.15, 0, 0)
	registerAliTokenPrice([]string{"qwen3-rerank"}, 0.5, 0.5, 0, 0)
	registerAliTokenPrice([]string{"qwen3-vl-rerank"}, 0.7, 0.7, 0, 0)
	registerAliTokenPrice([]string{"gte-rerank-v2"}, 0.8, 0.8, 0, 0)
}

func applyAliModalityDefaults() {
	defaultImageRatio["qwen2.5-omni-7b"] = 2 / 0.6
	defaultAudioRatio["qwen2.5-omni-7b"] = 38 / 0.6
	defaultAudioCompletionRatio["qwen2.5-omni-7b"] = 76 / 38.0

	for _, name := range []string{"qwen-omni-turbo", "qwen-omni-turbo-latest", "qwen-omni-turbo-2025-03-26"} {
		defaultImageRatio[name] = 1.5 / 0.4
		defaultAudioRatio[name] = 25 / 0.4
		defaultAudioCompletionRatio[name] = 50 / 25.0
	}
	for _, name := range []string{"qwen3.5-omni-plus", "qwen3.5-omni-plus-2026-03-15"} {
		defaultAudioRatio[name] = 53 / 7.0
		defaultAudioCompletionRatio[name] = 213 / 53.0
	}
	for _, name := range []string{"qwen3.5-omni-flash", "qwen3.5-omni-flash-2026-03-15"} {
		defaultAudioRatio[name] = 18 / 2.2
		defaultAudioCompletionRatio[name] = 72 / 18.0
	}
	for _, name := range []string{"qwen3-omni-flash", "qwen3-omni-flash-2025-10-22"} {
		defaultImageRatio[name] = 3.3 / 1.8
		defaultAudioRatio[name] = 15.8 / 1.8
		defaultAudioCompletionRatio[name] = 62.6 / 15.8
	}
	for _, name := range []string{"qwen3.5-omni-plus-realtime", "qwen3.5-omni-plus-realtime-2026-03-15"} {
		defaultAudioRatio[name] = 80 / 10.0
		defaultAudioCompletionRatio[name] = 300 / 80.0
	}
	for _, name := range []string{"qwen3.5-omni-flash-realtime", "qwen3.5-omni-flash-realtime-2026-03-15"} {
		defaultAudioRatio[name] = 27 / 3.3
		defaultAudioCompletionRatio[name] = 107 / 27.0
	}
	for _, name := range []string{"qwen3-omni-flash-realtime", "qwen3-omni-flash-realtime-2025-12-01", "qwen3-omni-flash-realtime-2025-09-15"} {
		defaultImageRatio[name] = 3.9 / 2.2
		defaultAudioRatio[name] = 18.9 / 2.2
		defaultAudioCompletionRatio[name] = 75.1 / 18.9
	}
	for _, name := range []string{"qwen3-livetranslate-flash", "qwen3-livetranslate-flash-2025-12-01"} {
		defaultAudioRatio[name] = 10 / 4.0
		defaultAudioCompletionRatio[name] = 40 / 10.0
	}
	for _, name := range []string{"qwen3.5-livetranslate-flash-realtime", "qwen3.5-livetranslate-flash-realtime-2026-05-19"} {
		defaultAudioRatio[name] = 40 / 3.3
		defaultAudioCompletionRatio[name] = 160 / 40.0
	}
	for _, name := range []string{"qwen3-livetranslate-flash-realtime", "qwen3-livetranslate-flash-realtime-2025-09-22"} {
		defaultAudioRatio[name] = 64 / 8.0
		defaultAudioCompletionRatio[name] = 240 / 64.0
	}

	for _, name := range []string{"qwen3-vl-embedding", "qwen2.5-vl-embedding", "qwen3-vl-rerank"} {
		defaultImageRatio[name] = 1.8 / 0.7
	}
}

func init() {
	initAliTokenPrices()
	for name, price := range aliTokenPriceDefaultsCNY {
		if !isAliNativeModel(name) {
			continue
		}
		defaultModelRatio[name] = aliModelRatioFromCNY(price.Input)
		defaultCompletionRatio[name] = price.Output / price.Input
		delete(defaultCacheRatio, name)
		delete(defaultCreateCacheRatio, name)
		if price.CacheRead > 0 {
			defaultCacheRatio[name] = price.CacheRead / price.Input
		}
		if price.CacheCreate > 0 {
			defaultCreateCacheRatio[name] = price.CacheCreate / price.Input
		}
	}
	for name, price := range aliFixedPriceDefaultsCNY {
		defaultModelPrice[name] = aliPriceUSDFromCNY(price)
	}
	applyAliModalityDefaults()
}
