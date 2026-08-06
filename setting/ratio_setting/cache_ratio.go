package ratio_setting

import (
	"encoding/json"
	"strings"
	"sync"

	"github.com/abingyyds/Coresubrouter/common"
)

var defaultCacheRatio = map[string]float64{
	"deepseek-v4-flash":                  0.02,
	"deepseek-v4-pro":                    0.008333,
	"gemini-3.6-flash":                   0.1,
	"gemini-3.5-flash":                   0.1,
	"gemini-3.5-flash-lite":              0.1,
	"gemini-3.5-flash-preview":           0.1,
	"gemini-3-flash-preview":             0.1,
	"gemini-3-pro-preview":               0.1,
	"gemini-3.1-pro-preview":             0.1,
	"gemini-3.1-pro-preview-customtools": 0.1,
	"gemini-3.1-flash-lite":              0.1,
	"gemini-3.1-flash-lite-preview":      0.1,
	"gpt-4":                              0.5,
	"o1":                                 0.5,
	"o1-2024-12-17":                      0.5,
	"o1-preview-2024-09-12":              0.5,
	"o1-preview":                         0.5,
	"o1-mini-2024-09-12":                 0.5,
	"o1-mini":                            0.5,
	"o3-mini":                            0.5,
	"o3-mini-2025-01-31":                 0.5,
	"gpt-4o-2024-11-20":                  0.5,
	"gpt-4o-2024-08-06":                  0.5,
	"gpt-4o":                             0.5,
	"gpt-4o-mini-2024-07-18":             0.5,
	"gpt-4o-mini":                        0.5,
	"gpt-4o-realtime-preview":            0.5,
	"gpt-4o-mini-realtime-preview":       0.5,
	"gpt-4.5-preview":                    0.5,
	"gpt-4.5-preview-2025-02-27":         0.5,
	"gpt-4.1":                            0.25,
	"gpt-4.1-2025-04-14":                 0.25,
	"gpt-4.1-mini":                       0.25,
	"gpt-4.1-mini-2025-04-14":            0.25,
	"gpt-4.1-nano":                       0.25,
	"gpt-4.1-nano-2025-04-14":            0.25,
	"gpt-5":                              0.1,
	"gpt-5-2025-08-07":                   0.1,
	"gpt-5-chat-latest":                  0.1,
	"gpt-5-codex":                        0.1,
	"gpt-5-pro":                          0.1,
	"gpt-5-pro-2025-10-06":               0.1,
	"gpt-5-search-api":                   0.1,
	"gpt-5-search-api-2025-10-14":        0.1,
	"gpt-5.1":                            0.1,
	"gpt-5.1-2025-11-13":                 0.1,
	"gpt-5.1-chat-latest":                0.1,
	"gpt-5.1-codex":                      0.1,
	"gpt-5.1-codex-mini":                 0.1,
	"gpt-5.1-codex-max":                  0.1,
	"gpt-5.2":                            0.1,
	"gpt-5.2-2025-12-11":                 0.1,
	"gpt-5.2-chat-latest":                0.1,
	"gpt-5.2-pro":                        0.1,
	"gpt-5.2-pro-2025-12-11":             0.1,
	"gpt-5.2-codex":                      0.1,
	"gpt-5.3":                            0.1,
	"gpt-5.3-chat-latest":                0.1,
	"gpt-5.3-codex":                      0.1,
	"gpt-5.3-codex-spark":                0.1,
	"gpt-5.4":                            0.1,
	"gpt-5.4-2026-03-05":                 0.1,
	"gpt-5.4-pro":                        0.1,
	"gpt-5.4-pro-2026-03-05":             0.1,
	"gpt-5.5":                            0.1,
	"gpt-5-mini":                         0.1,
	"gpt-5-mini-2025-08-07":              0.1,
	"gpt-5-nano":                         0.1,
	"gpt-5-nano-2025-08-07":              0.1,
	"glm-4.5":                            0.11 / 0.6,
	"glm-4.5-x":                          0.45 / 2.2,
	"glm-4.5-air":                        0.03 / 0.2,
	"glm-4.5-airx":                       0.22 / 1.1,
	"glm-4.5-flash":                      0,
	"glm-4.5v":                           0.11 / 0.6,
	"glm-4.6":                            0.11 / 0.6,
	"glm-4.6v":                           0.05 / 0.3,
	"glm-4.6v-flash":                     0,
	"glm-4.6v-flashx":                    0.004 / 0.04,
	"glm-4.7":                            0.11 / 0.6,
	"glm-4.7-flash":                      0,
	"glm-4.7-flashx":                     0.01 / 0.07,
	"glm-5":                              0.2 / 1.0,
	"glm-5-turbo":                        0.24 / 1.2,
	"glm-5.1":                            0.26 / 1.4,
	// New API base preset: cached input is 25% of regular input for GLM-5.2.
	"glm-5.2":                             0.25,
	"glm-5v-turbo":                        0.24 / 1.2,
	"deepseek-chat":                       0.25,
	"deepseek-reasoner":                   0.25,
	"deepseek-coder":                      0.25,
	"claude-3-sonnet-20240229":            0.1,
	"claude-3-opus-20240229":              0.1,
	"claude-3-haiku-20240307":             0.1,
	"claude-3-5-haiku-20241022":           0.1,
	"claude-haiku-4-5-20251001":           0.1,
	"claude-3-5-sonnet-20240620":          0.1,
	"claude-3-5-sonnet-20241022":          0.1,
	"claude-3-7-sonnet-20250219":          0.1,
	"claude-3-7-sonnet-20250219-thinking": 0.1,
	"claude-sonnet-4-20250514":            0.1,
	"claude-sonnet-4-20250514-thinking":   0.1,
	"claude-opus-4-20250514":              0.1,
	"claude-opus-4-20250514-thinking":     0.1,
	"claude-opus-4-1-20250805":            0.1,
	"claude-opus-4-1-20250805-thinking":   0.1,
	"claude-sonnet-4-5-20250929":          0.1,
	"claude-sonnet-4-5-20250929-thinking": 0.1,
	"claude-opus-4-5-20251101":            0.1,
	"claude-opus-4-5-20251101-thinking":   0.1,
	"claude-opus-4-6":                     0.1,
	"claude-opus-4-6-thinking":            0.1,
	"claude-opus-4-6-max":                 0.1,
	"claude-opus-4-6-high":                0.1,
	"claude-opus-4-6-medium":              0.1,
	"claude-opus-4-6-low":                 0.1,
	"claude-opus-4-7":                     0.1,
	"claude-opus-4-7-thinking":            0.1,
	"claude-opus-4-7-max":                 0.1,
	"claude-opus-4-7-xhigh":               0.1,
	"claude-opus-4-7-high":                0.1,
	"claude-opus-4-7-medium":              0.1,
	"claude-opus-4-7-low":                 0.1,
	"claude-opus-4-8":                     0.1,
	"claude-opus-4-8-thinking":            0.1,
	"claude-opus-4-8-max":                 0.1,
	"claude-opus-4-8-xhigh":               0.1,
	"claude-opus-4-8-high":                0.1,
	"claude-opus-4-8-medium":              0.1,
	"claude-opus-4-8-low":                 0.1,
	"claude-opus-5":                       0.1,
	"claude-opus-5-thinking":              0.1,
	"claude-opus-5-max":                   0.1,
	"claude-opus-5-xhigh":                 0.1,
	"claude-opus-5-high":                  0.1,
	"claude-opus-5-medium":                0.1,
	"claude-opus-5-low":                   0.1,
	"claude-fable-5":                      0.1,
	"claude-fable-5-thinking":             0.1,
	"claude-fable-5-max":                  0.1,
	"claude-fable-5-xhigh":                0.1,
	"claude-fable-5-high":                 0.1,
	"claude-fable-5-medium":               0.1,
	"claude-fable-5-low":                  0.1,
	"claude-sonnet-4-6":                   0.1,
	"claude-sonnet-4-6-thinking":          0.1,
}

var defaultCreateCacheRatio = map[string]float64{
	"gpt-4":                               1.25,
	"gpt-4o":                              1.25,
	"gpt-4o-2024-08-06":                   1.25,
	"gpt-4o-2024-11-20":                   1.25,
	"gpt-4o-mini":                         1.25,
	"gpt-4o-mini-2024-07-18":              1.25,
	"gpt-4o-realtime-preview":             1.25,
	"gpt-4o-mini-realtime-preview":        1.25,
	"gpt-4.5-preview":                     1.25,
	"gpt-4.5-preview-2025-02-27":          1.25,
	"gpt-4.1":                             1.25,
	"gpt-4.1-2025-04-14":                  1.25,
	"gpt-4.1-mini":                        1.25,
	"gpt-4.1-mini-2025-04-14":             1.25,
	"gpt-4.1-nano":                        1.25,
	"gpt-4.1-nano-2025-04-14":             1.25,
	"gpt-5":                               1.25,
	"gpt-5-2025-08-07":                    1.25,
	"gpt-5-chat-latest":                   1.25,
	"gpt-5-codex":                         1.25,
	"gpt-5-pro":                           1.25,
	"gpt-5-pro-2025-10-06":                1.25,
	"gpt-5-search-api":                    1.25,
	"gpt-5-search-api-2025-10-14":         1.25,
	"gpt-5.1":                             1.25,
	"gpt-5.1-2025-11-13":                  1.25,
	"gpt-5.1-chat-latest":                 1.25,
	"gpt-5.1-codex":                       1.25,
	"gpt-5.1-codex-mini":                  1.25,
	"gpt-5.1-codex-max":                   1.25,
	"gpt-5.2":                             1.25,
	"gpt-5.2-2025-12-11":                  1.25,
	"gpt-5.2-chat-latest":                 1.25,
	"gpt-5.2-pro":                         1.25,
	"gpt-5.2-pro-2025-12-11":              1.25,
	"gpt-5.2-codex":                       1.25,
	"gpt-5.3":                             1.25,
	"gpt-5.3-chat-latest":                 1.25,
	"gpt-5.3-codex":                       1.25,
	"gpt-5.3-codex-spark":                 1.25,
	"gpt-5.4":                             1.25,
	"gpt-5.4-2026-03-05":                  1.25,
	"gpt-5.4-pro":                         1.25,
	"gpt-5.4-pro-2026-03-05":              1.25,
	"gpt-5.5":                             1.25,
	"gpt-5-mini":                          1.25,
	"gpt-5-mini-2025-08-07":               1.25,
	"gpt-5-nano":                          1.25,
	"gpt-5-nano-2025-08-07":               1.25,
	"claude-3-sonnet-20240229":            1.25,
	"claude-3-opus-20240229":              1.25,
	"claude-3-haiku-20240307":             1.25,
	"claude-3-5-haiku-20241022":           1.25,
	"claude-haiku-4-5-20251001":           1.25,
	"claude-3-5-sonnet-20240620":          1.25,
	"claude-3-5-sonnet-20241022":          1.25,
	"claude-3-7-sonnet-20250219":          1.25,
	"claude-3-7-sonnet-20250219-thinking": 1.25,
	"claude-sonnet-4-20250514":            1.25,
	"claude-sonnet-4-20250514-thinking":   1.25,
	"claude-opus-4-20250514":              1.25,
	"claude-opus-4-20250514-thinking":     1.25,
	"claude-opus-4-1-20250805":            1.25,
	"claude-opus-4-1-20250805-thinking":   1.25,
	"claude-sonnet-4-5-20250929":          1.25,
	"claude-sonnet-4-5-20250929-thinking": 1.25,
	"claude-opus-4-5-20251101":            1.25,
	"claude-opus-4-5-20251101-thinking":   1.25,
	"claude-opus-4-6":                     1.25,
	"claude-opus-4-6-thinking":            1.25,
	"claude-opus-4-6-max":                 1.25,
	"claude-opus-4-6-high":                1.25,
	"claude-opus-4-6-medium":              1.25,
	"claude-opus-4-6-low":                 1.25,
	"claude-opus-4-7":                     1.25,
	"claude-opus-4-7-thinking":            1.25,
	"claude-opus-4-7-max":                 1.25,
	"claude-opus-4-7-xhigh":               1.25,
	"claude-opus-4-7-high":                1.25,
	"claude-opus-4-7-medium":              1.25,
	"claude-opus-4-7-low":                 1.25,
	"claude-opus-4-8":                     1.25,
	"claude-opus-4-8-thinking":            1.25,
	"claude-opus-4-8-max":                 1.25,
	"claude-opus-4-8-xhigh":               1.25,
	"claude-opus-4-8-high":                1.25,
	"claude-opus-4-8-medium":              1.25,
	"claude-opus-4-8-low":                 1.25,
	"claude-opus-5":                       1.25,
	"claude-opus-5-thinking":              1.25,
	"claude-opus-5-max":                   1.25,
	"claude-opus-5-xhigh":                 1.25,
	"claude-opus-5-high":                  1.25,
	"claude-opus-5-medium":                1.25,
	"claude-opus-5-low":                   1.25,
	"claude-fable-5":                      1.25,
	"claude-fable-5-thinking":             1.25,
	"claude-fable-5-max":                  1.25,
	"claude-fable-5-xhigh":                1.25,
	"claude-fable-5-high":                 1.25,
	"claude-fable-5-medium":               1.25,
	"claude-fable-5-low":                  1.25,
	"claude-sonnet-4-6":                   1.25,
	"claude-sonnet-4-6-thinking":          1.25,
}

//var defaultCreateCacheRatio = map[string]float64{}

var cacheRatioMap map[string]float64
var cacheRatioMapMutex sync.RWMutex
var createCacheRatioMap map[string]float64
var createCacheRatioMapMutex sync.RWMutex

// GetCacheRatioMap returns the cache ratio map
func GetCacheRatioMap() map[string]float64 {
	cacheRatioMapMutex.RLock()
	defer cacheRatioMapMutex.RUnlock()
	return cacheRatioMap
}

// CacheRatio2JSONString converts the cache ratio map to a JSON string
func CacheRatio2JSONString() string {
	cacheRatioMapMutex.RLock()
	defer cacheRatioMapMutex.RUnlock()
	jsonBytes, err := json.Marshal(cacheRatioMap)
	if err != nil {
		common.SysLog("error marshalling cache ratio: " + err.Error())
	}
	return string(jsonBytes)
}

// CreateCacheRatio2JSONString converts the cache creation ratio map to a JSON string
func CreateCacheRatio2JSONString() string {
	createCacheRatioMapMutex.RLock()
	defer createCacheRatioMapMutex.RUnlock()
	jsonBytes, err := json.Marshal(createCacheRatioMap)
	if err != nil {
		common.SysLog("error marshalling create cache ratio: " + err.Error())
	}
	return string(jsonBytes)
}

// UpdateCacheRatioByJSONString updates the cache ratio map from a JSON string
func UpdateCacheRatioByJSONString(jsonStr string) error {
	cacheRatioMapMutex.Lock()
	defer cacheRatioMapMutex.Unlock()
	updated := make(map[string]float64)
	err := json.Unmarshal([]byte(jsonStr), &updated)
	if err == nil {
		mergeMissingRatioDefaults(updated, domesticCacheRatioDefaults)
		mergeMissingRatioDefaults(updated, xaiCacheRatioDefaults)
		mergeMissingRatioDefaults(updated, anthropicCacheRatioDefaults)
		migrateGLM52CacheRatios(updated, nil)
		cacheRatioMap = updated
		InvalidateExposedDataCache()
	}
	return err
}

// UpdateCreateCacheRatioByJSONString updates the cache creation ratio map from a JSON string
func UpdateCreateCacheRatioByJSONString(jsonStr string) error {
	createCacheRatioMapMutex.Lock()
	defer createCacheRatioMapMutex.Unlock()
	updated := make(map[string]float64)
	err := json.Unmarshal([]byte(jsonStr), &updated)
	if err == nil {
		migrateGLM52CacheRatios(nil, updated)
		ensureDomesticCreateCacheRatioDefaults(updated)
		mergeMissingRatioDefaults(updated, anthropicCreateCacheRatioDefaults)
		createCacheRatioMap = updated
		InvalidateExposedDataCache()
	}
	return err
}

func getCacheRatioLookupKeys(name string) []string {
	name = FormatMatchingModelName(name)
	keys := []string{name}
	switch {
	case strings.HasPrefix(name, "gpt-4.5-preview"):
		keys = append(keys, "gpt-4.5-preview")
	case strings.HasPrefix(name, "gpt-4.1-mini"):
		keys = append(keys, "gpt-4.1-mini")
	case strings.HasPrefix(name, "gpt-4.1-nano"):
		keys = append(keys, "gpt-4.1-nano")
	case strings.HasPrefix(name, "gpt-4.1"):
		keys = append(keys, "gpt-4.1")
	case strings.HasPrefix(name, "gpt-5.5"):
		keys = append(keys, "gpt-5.5")
	case strings.HasPrefix(name, "gpt-5.4"):
		keys = append(keys, "gpt-5.4")
	case strings.HasPrefix(name, "gpt-5.3"):
		keys = append(keys, "gpt-5.3")
	case strings.HasPrefix(name, "gpt-5.2-pro"):
		keys = append(keys, "gpt-5.2-pro", "gpt-5.2")
	case strings.HasPrefix(name, "gpt-5.2"):
		keys = append(keys, "gpt-5.2")
	case strings.HasPrefix(name, "gpt-5.1"):
		keys = append(keys, "gpt-5.1")
	case strings.HasPrefix(name, "gpt-5-pro"):
		keys = append(keys, "gpt-5-pro", "gpt-5")
	case strings.HasPrefix(name, "gpt-5-search-api"):
		keys = append(keys, "gpt-5-search-api", "gpt-5")
	case strings.HasPrefix(name, "gpt-5-codex"):
		keys = append(keys, "gpt-5-codex", "gpt-5")
	case strings.HasPrefix(name, "gpt-5"):
		keys = append(keys, "gpt-5")
	case strings.HasPrefix(name, "deepseek-v4-flash"):
		keys = append(keys, "deepseek-v4-flash")
	case strings.HasPrefix(name, "deepseek-v4-pro"):
		keys = append(keys, "deepseek-v4-pro")
	case strings.HasPrefix(name, "glm-5v-turbo"):
		keys = append(keys, "glm-5v-turbo")
	case strings.HasPrefix(name, "glm-5.2"):
		keys = append(keys, "glm-5.2")
	case strings.HasPrefix(name, "glm-5.1"):
		keys = append(keys, "glm-5.1")
	case strings.HasPrefix(name, "glm-5-turbo"):
		keys = append(keys, "glm-5-turbo")
	case strings.HasPrefix(name, "glm-5"):
		keys = append(keys, "glm-5")
	case strings.HasPrefix(name, "glm-4.7-flashx"):
		keys = append(keys, "glm-4.7-flashx")
	case strings.HasPrefix(name, "glm-4.7-flash"):
		keys = append(keys, "glm-4.7-flash")
	case strings.HasPrefix(name, "glm-4.7"):
		keys = append(keys, "glm-4.7")
	case strings.HasPrefix(name, "glm-4.6v-flashx"):
		keys = append(keys, "glm-4.6v-flashx")
	case strings.HasPrefix(name, "glm-4.6v-flash"):
		keys = append(keys, "glm-4.6v-flash")
	case strings.HasPrefix(name, "glm-4.6v"):
		keys = append(keys, "glm-4.6v")
	case strings.HasPrefix(name, "glm-4.6"):
		keys = append(keys, "glm-4.6")
	case strings.HasPrefix(name, "glm-4.5-airx"):
		keys = append(keys, "glm-4.5-airx")
	case strings.HasPrefix(name, "glm-4.5-air"):
		keys = append(keys, "glm-4.5-air")
	case strings.HasPrefix(name, "glm-4.5-x"):
		keys = append(keys, "glm-4.5-x")
	case strings.HasPrefix(name, "glm-4.5v"):
		keys = append(keys, "glm-4.5v")
	case strings.HasPrefix(name, "glm-4.5-flash"):
		keys = append(keys, "glm-4.5-flash")
	case strings.HasPrefix(name, "glm-4.5"):
		keys = append(keys, "glm-4.5")
	case strings.HasPrefix(name, "kimi-k3"):
		keys = append(keys, "kimi-k3")
	case strings.HasPrefix(name, "moonshotai/kimi-k3"):
		keys = append(keys, "moonshotai/kimi-k3")
	case strings.HasPrefix(name, "kimi-k2.7-code-highspeed"):
		keys = append(keys, "kimi-k2.7-code-highspeed")
	case strings.HasPrefix(name, "kimi-k2.7-code"):
		keys = append(keys, "kimi-k2.7-code")
	case strings.HasPrefix(name, "kimi-k2.6"):
		keys = append(keys, "kimi-k2.6")
	case strings.HasPrefix(name, "kimi-k2.5"):
		keys = append(keys, "kimi-k2.5")
	case strings.HasPrefix(name, "kimi-k2-thinking-turbo"):
		keys = append(keys, "kimi-k2-thinking-turbo")
	case strings.HasPrefix(name, "kimi-k2-thinking"):
		keys = append(keys, "kimi-k2-thinking")
	case strings.HasPrefix(name, "kimi-k2-turbo-preview"):
		keys = append(keys, "kimi-k2-turbo-preview")
	case strings.HasPrefix(name, "kimi-k2-0905"):
		keys = append(keys, "kimi-k2-0905-preview")
	case strings.HasPrefix(name, "kimi-k2-0711"):
		keys = append(keys, "kimi-k2-0711-preview")
	}
	return keys
}

// GetCacheRatio returns the cache ratio for a model
func GetCacheRatio(name string) (float64, bool) {
	cacheRatioMapMutex.RLock()
	defer cacheRatioMapMutex.RUnlock()
	for _, key := range getCacheRatioLookupKeys(name) {
		if ratio, ok := cacheRatioMap[key]; ok {
			return ratio, true
		}
	}
	return 1, false // Default to 1 if not found
}

func GetOfficialCacheRatio(name string) (float64, bool) {
	for _, key := range getCacheRatioLookupKeys(name) {
		if ratio, ok := defaultCacheRatio[key]; ok {
			return ratio, true
		}
	}
	return 0, false
}

func GetCreateCacheRatio(name string) (float64, bool) {
	createCacheRatioMapMutex.RLock()
	defer createCacheRatioMapMutex.RUnlock()
	for _, key := range getCacheRatioLookupKeys(name) {
		if ratio, ok := createCacheRatioMap[key]; ok {
			return ratio, ratio > 0
		}
	}
	return 1.25, false // Default to 1.25 if not found
}

func GetOfficialCreateCacheRatio(name string) (float64, bool) {
	for _, key := range getCacheRatioLookupKeys(name) {
		if ratio, ok := defaultCreateCacheRatio[key]; ok {
			return ratio, true
		}
	}
	return 0, false
}

func GetCacheRatioCopy() map[string]float64 {
	cacheRatioMapMutex.RLock()
	defer cacheRatioMapMutex.RUnlock()
	copyMap := make(map[string]float64, len(cacheRatioMap))
	for k, v := range cacheRatioMap {
		copyMap[k] = v
	}
	return copyMap
}

func GetCreateCacheRatioCopy() map[string]float64 {
	createCacheRatioMapMutex.RLock()
	defer createCacheRatioMapMutex.RUnlock()
	copyMap := make(map[string]float64, len(createCacheRatioMap))
	for k, v := range createCacheRatioMap {
		copyMap[k] = v
	}
	return copyMap
}
