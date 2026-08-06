package ratio_setting

import "strings"

// domesticModelRatioDefaults contains model entries that are present in the
// current New API pricing presets but are not part of the historical default
// table in this fork.  The maps are merged only when a key is absent: this is
// intentional so existing local/custom ratios always win, except for the
// targeted GLM-5.2 cache correction requested for legacy deployments.
//
// The values use New API's native ratio unit (1 == $0.002 / 1K tokens).  The
// source prices are the public New API/baseLLM presets
// (https://github.com/basellm/llm-metadata/blob/main/dist/api/newapi/ratio_config-v1-base.json),
// expressed as input ratio, output/input ratio, and cached-input/input ratio.
var domesticModelRatioDefaults = map[string]float64{
	// Moonshot / Kimi
	// Kimi K3 official pricing: ¥20/M uncached input, ¥100/M output.
	"kimi-k3": 20 / (2 * USD2RMB),
	// OpenRouter exposes Kimi K3 under a provider-qualified ID and charges
	// $3/M input and $15/M output. Keep this alias separate from Moonshot's
	// native pricing so OpenRouter fallback billing matches its catalog.
	"moonshotai/kimi-k3":       3.0 / 2,
	"kimi-k2-0711-preview":     0.3,
	"kimi-k2-0905-preview":     0.3,
	"kimi-k2-thinking":         0.3,
	"kimi-k2-thinking-turbo":   0.575,
	"kimi-k2-turbo-preview":    1.2,
	"kimi-k2.5":                0.3,
	"kimi-k2.6":                0.475,
	"kimi-k2.7-code":           0.475,
	"kimi-k2.7-code-highspeed": 0.95,

	// MiniMax
	"MiniMax-M2":             0.15,
	"MiniMax-M2.1":           0.15,
	"MiniMax-M2.5":           0.15,
	"MiniMax-M2.5-highspeed": 0.3,
	"MiniMax-M2.7":           0.15,
	"MiniMax-M2.7-highspeed": 0.3,
	"MiniMax-M3":             0.15,

	// DeepSeek
	"deepseek-v3":      0.28,
	"deepseek-v3.1":    0.28,
	"deepseek-v3.2":    0.29,
	"deepseek-r1":      0.2,
	"deepseek-r1-0528": 0.675,

	// Qwen / Alibaba (newer model families)
	"qwen3-coder-plus":               10,
	"qwen3-coder-flash":              2.5,
	"qwen3-max":                      7.5,
	"qwen3-max-preview":              7.5,
	"qwen3-next-80b-a3b-instruct":    0.075,
	"qwen3-next-80b-a3b-thinking":    0.25,
	"qwen3-235b-a22b":                1,
	"qwen3-235b-a22b-instruct-2507":  1,
	"qwen3-235b-a22b-thinking-2507":  1,
	"qwen3-32b":                      1,
	"qwen3-14b":                      0.5,
	"qwen3-8b":                       0.25,
	"qwen3-coder-30b-a3b-instruct":   3.75,
	"qwen3-coder-480b-a35b-instruct": 15,
	"qwen3-vl-235b-a22b":             0.35,
	"qwen3-vl-30b-a3b":               0.1,
	"qwen3-vl-plus":                  1.5,
	"qwen3-omni-flash":               1.905,
	"qwen3.5-397b-a17b":              0.175,
	"qwen3.5-flash":                  0.045,
	"qwen3.5-plus":                   0.2,
	"qwen3.6-flash":                  0.085,
	"qwen3.6-max-preview":            0.65,
	"qwen3.6-plus":                   0.14,
	"qwen3.7-max":                    1.25,
	"qwen3.7-plus":                   0.2,
	"qwen-deep-research":             3.871,
	"qwen-max":                       1.2,
	"qwen-flash":                     0.6,
	"qwen-long":                      0.25,
	"qwen-math-plus":                 0.287,
	"qwen-vl-max":                    0.8,
	"qwen-vl-plus":                   0.4,
	"qwen-vl-ocr":                    0.36,
	"qwen-mt-plus":                   0.9,
	"qwen-mt-turbo":                  0.35,
	"qvq-max":                        0.7,
	"qwen-omni-turbo":                2.22,

	// ByteDance / Baidu / StepFun / Xiaomi / Tencent / LongCat / Baichuan / Yi
	"doubao-seed-2-0-pro":          0.24,
	"doubao-seed-2-0-code-preview": 0.24,
	"doubao-seed-2-0-lite-260428":  0.6345,
	"doubao-seed-2-0-mini-260428":  0.2115,
	// Seedance video generation is billed from the completion/total token
	// count returned by Ark. Values below convert the official online CNY per
	// million-token rates into New API's model-ratio unit. Resolution, video
	// input, audio and flex adjustments are applied by the Doubao task adaptor.
	"doubao-seedance-2-0-260128":          46.0 / (2 * USD2RMB),
	"doubao-seedance-2-0-fast-260128":     37.0 / (2 * USD2RMB),
	"doubao-seedance-2-0-mini-260615":     23.0 / (2 * USD2RMB),
	"doubao-seedance-1-5-pro-251215":      16.0 / (2 * USD2RMB),
	"doubao-seedance-1-0-pro-250528":      15.0 / (2 * USD2RMB),
	"doubao-seedance-1-0-pro-fast-251015": 4.2 / (2 * USD2RMB),
	"ernie-5.1":                           0.375,
	"ernie-5.1:thinking":                  0.375,
	"step-3.7-flash":                      0.0925,
	"step-3.5-flash":                      0.05,
	"step-1-32k":                          1.025,
	"step-2-16k":                          2.605,
	"mimo-v2.5":                           0.07,
	"mimo-v2.5-pro":                       0.2,
	"mimo-v2.5-pro-ultraspeed":            0.6525,
	"mimo-v2-flash":                       0.07,
	"mimo-v2-omni":                        0.07,
	"LongCat-2.0":                         0.375,
	"tencent/Hunyuan-A13B-Instruct":       0.07,
	"baichuan/baichuan-m2-32b":            0.035,
	"Baichuan4-Air":                       0.0785,
	"Baichuan4-Turbo":                     1.21,
	"yi-lightning":                        0.1003,

	// New API GLM-5.2 speed/context variants. The existing model/input/output
	// entry is deliberately left untouched because deployments may have
	// customized it; only its cache ratios are migrated below.
	"glm-5.2-fast":            0.725,
	"glm-5.2-flex":            0.3625,
	"glm-5.2-short":           0.725,
	"glm-5.2-short-fast":      0.725,
	"glm-5.2-short-flex":      0.3625,
	"glm-5.2-short-fast-flex": 0.3625,
}

var domesticCompletionRatioDefaults = map[string]float64{
	"kimi-k3":                        5,
	"moonshotai/kimi-k3":             5,
	"kimi-k2-0711-preview":           4.166666666666667,
	"kimi-k2-0905-preview":           4.166666666666667,
	"kimi-k2-thinking":               4.166666666666667,
	"kimi-k2-thinking-turbo":         6.9565217391304355,
	"kimi-k2-turbo-preview":          4.166666666666667,
	"kimi-k2.5":                      5,
	"kimi-k2.6":                      4.2105263157894735,
	"kimi-k2.7-code":                 4.2105263157894735,
	"kimi-k2.7-code-highspeed":       4.2105263157894735,
	"MiniMax-M2":                     4,
	"MiniMax-M2.1":                   4,
	"MiniMax-M2.5":                   4,
	"MiniMax-M2.5-highspeed":         4,
	"MiniMax-M2.7":                   4,
	"MiniMax-M2.7-highspeed":         4,
	"MiniMax-M3":                     4,
	"deepseek-v3":                    3,
	"deepseek-v3.1":                  3,
	"deepseek-v3.2":                  2.896551724137931,
	"deepseek-r1":                    4.25,
	"deepseek-r1-0528":               4,
	"qwen3-coder-plus":               10,
	"qwen3-coder-flash":              5,
	"qwen3-max":                      4,
	"qwen3-max-preview":              4,
	"qwen3-next-80b-a3b-instruct":    8,
	"qwen3-next-80b-a3b-thinking":    12,
	"qwen3-235b-a22b":                10,
	"qwen3-235b-a22b-instruct-2507":  4,
	"qwen3-235b-a22b-thinking-2507":  10,
	"qwen3-32b":                      10,
	"qwen3-14b":                      10,
	"qwen3-8b":                       10,
	"qwen3-coder-30b-a3b-instruct":   5,
	"qwen3-coder-480b-a35b-instruct": 10,
	"qwen3-vl-235b-a22b":             4,
	"qwen3-vl-30b-a3b":               4,
	"qwen3-vl-plus":                  10,
	"qwen3-omni-flash":               3.9658792650918633,
	"qwen3.5-397b-a17b":              5,
	"qwen3.5-flash":                  4,
	"qwen3.5-plus":                   6,
	"qwen3.6-flash":                  5.941176470588235,
	"qwen3.6-max-preview":            6,
	"qwen3.6-plus":                   6.035714285714285,
	"qwen3.7-max":                    3,
	"qwen3.7-plus":                   4,
	"qwen-deep-research":             3.0182123482304317,
	"qwen-max":                       4,
	"qwen-flash":                     10,
	"qwen-long":                      4,
	"qwen-math-plus":                 3,
	"qwen-vl-max":                    2.5,
	"qwen-vl-plus":                   2.5,
	"qwen-vl-ocr":                    1,
	"qwen-mt-plus":                   3,
	"qwen-mt-turbo":                  2.785714285714286,
	"qvq-max":                        3.785714285714286,
	"qwen-omni-turbo":                2.0022522522522523,
	"doubao-seed-2-0-pro":            5.020833333333334,
	"doubao-seed-2-0-code-preview":   5.020833333333334,
	"doubao-seed-2-0-lite-260428":    0.40189125295508277,
	"doubao-seed-2-0-mini-260428":    0.6619385342789599,
	"ernie-5.1":                      4,
	"ernie-5.1:thinking":             4,
	"step-3.7-flash":                 6,
	"step-3.5-flash":                 3,
	"step-1-32k":                     4.6780487804878055,
	"step-2-16k":                     3.1554702495201536,
	"mimo-v2.5":                      2,
	"mimo-v2.5-pro":                  2,
	"mimo-v2.5-pro-ultraspeed":       2,
	"mimo-v2-flash":                  2,
	"mimo-v2-omni":                   2,
	"LongCat-2.0":                    3.9333333333333336,
	"tencent/Hunyuan-A13B-Instruct":  4.07142857142857,
	"baichuan/baichuan-m2-32b":       1,
	"Baichuan4-Air":                  1,
	"Baichuan4-Turbo":                1,
	"yi-lightning":                   1,
	"glm-5.2-fast":                   3.103448275862069,
	"glm-5.2-flex":                   3.103448275862069,
	"glm-5.2-short":                  3.103448275862069,
	"glm-5.2-short-fast":             3.103448275862069,
	"glm-5.2-short-flex":             3.103448275862069,
	"glm-5.2-short-fast-flex":        3.103448275862069,
}

var domesticCacheRatioDefaults = map[string]float64{
	// DeepSeek V4 cache-hit pricing is 2% (Flash) and 0.8333% (Pro) of
	// uncached input. Keep these in the upgrade merge so older persisted
	// CacheRatio settings receive the new official models.
	"deepseek-v4-flash":            0.02,
	"deepseek-v4-pro":              0.008333,
	"kimi-k3":                      0.1,
	"moonshotai/kimi-k3":           0.1,
	"kimi-k2-0711-preview":         0.25,
	"kimi-k2-0905-preview":         0.25,
	"kimi-k2-thinking":             0.25,
	"kimi-k2-thinking-turbo":       0.13043478260869565,
	"kimi-k2-turbo-preview":        0.25,
	"kimi-k2.5":                    0.16666666666666669,
	"kimi-k2.6":                    0.16842105263157897,
	"kimi-k2.7-code":               0.2,
	"kimi-k2.7-code-highspeed":     0.2,
	"MiniMax-M2.5":                 0.1,
	"MiniMax-M2.5-highspeed":       0.1,
	"MiniMax-M2.7":                 0.2,
	"MiniMax-M2.7-highspeed":       0.1,
	"MiniMax-M3":                   0.2,
	"deepseek-v3":                  0.125,
	"deepseek-v3.1":                0.2,
	"deepseek-v3.2":                0.22222222222222224,
	"qwen3-coder-plus":             0.1,
	"qwen3-coder-flash":            0.1,
	"qwen3-max":                    0.1,
	"qwen3-max-preview":            0.2,
	"qwen3-vl-235b-a22b":           0.4761904761904762,
	"qwen3-vl-plus":                0.2,
	"qwen3.5-397b-a17b":            0.2,
	"qwen3.5-plus":                 0.1,
	"qwen3.6-flash":                0.09941176470588234,
	"qwen3.6-max-preview":          0.09984251968503936,
	"qwen3.6-plus":                 0.1007142857142857,
	"qwen3.7-max":                  0.1,
	"qwen3.7-plus":                 0.1,
	"qwen-max":                     0.2,
	"qwen-flash":                   0.1,
	"qwen-vl-max":                  0.2,
	"qwen-vl-plus":                 0.2,
	"doubao-seed-2-0-pro":          0.20091666666666666,
	"doubao-seed-2-0-code-preview": 0.20091666666666666,
	"doubao-seed-2-0-lite-260428":  0.013333333333333334,
	"doubao-seed-2-0-mini-260428":  0.013333333333333334,
	"ernie-5.1":                    1,
	"step-3.7-flash":               0.2,
	"step-3.5-flash":               0.2,
	"step-1-32k":                   0.2,
	"step-2-16k":                   0.199616122840691,
	"mimo-v2.5":                    0.02,
	"mimo-v2.5-pro":                0.0075,
	"mimo-v2.5-pro-ultraspeed":     0.008275862068965517,
	"mimo-v2-flash":                0.02,
	"mimo-v2-omni":                 0.02,
	"LongCat-2.0":                  0.02,
	"glm-5.2-fast":                 0.25,
	"glm-5.2-flex":                 0.25,
	"glm-5.2-short":                0.25,
	"glm-5.2-short-fast":           0.25,
	"glm-5.2-short-flex":           0.25,
	"glm-5.2-short-fast-flex":      0.25,
}

// Kimi K3 exposes cache-hit input pricing but no separate cache-creation
// price. Add a zero runtime ratio so it does not inherit the generic fallback;
// explicitly persisted custom values remain untouched.
var domesticCreateCacheRatioDefaults = map[string]float64{
	// DeepSeek V4 publishes cache-hit pricing only; there is no cache-creation
	// price. An explicit zero prevents the generic 1.25 creation fallback.
	"deepseek-v4-flash": 0,
	"deepseek-v4-pro":   0,
	"kimi-k3":           0,
}

func mergeMissingRatioDefaults(dst, additions map[string]float64) {
	for name, ratio := range additions {
		if _, exists := dst[name]; !exists {
			dst[name] = ratio
		}
	}
}

const glm52CacheReadRatio = 0.25

func isGLM52Model(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == "glm-5.2" || strings.HasPrefix(name, "glm-5.2-")
}

// Legacy deployments may already persist the old generic cache fallbacks for
// GLM-5.2. Replace only this model family and leave every other custom entry
// unchanged. A zero creation ratio prevents the generic 1.25 fallback because
// New API does not define cache creation pricing for GLM-5.2.
func migrateGLM52CacheRatios(cacheRatios, createCacheRatios map[string]float64) {
	if cacheRatios != nil {
		for name := range cacheRatios {
			if isGLM52Model(name) {
				cacheRatios[name] = glm52CacheReadRatio
			}
		}
		cacheRatios["glm-5.2"] = glm52CacheReadRatio
	}
	if createCacheRatios != nil {
		for name := range createCacheRatios {
			if isGLM52Model(name) {
				createCacheRatios[name] = 0
			}
		}
		createCacheRatios["glm-5.2"] = 0
	}
}

func init() {
	// Do not assign blindly here.  A key already present in the historical
	// table is treated as an intentional/custom value and remains unchanged.
	mergeMissingRatioDefaults(defaultModelRatio, domesticModelRatioDefaults)
	mergeMissingRatioDefaults(defaultCompletionRatio, domesticCompletionRatioDefaults)
	mergeMissingRatioDefaults(defaultCacheRatio, domesticCacheRatioDefaults)
	migrateGLM52CacheRatios(defaultCacheRatio, nil)
}

func ensureDomesticCreateCacheRatioDefaults(dst map[string]float64) {
	mergeMissingRatioDefaults(dst, domesticCreateCacheRatioDefaults)
}
