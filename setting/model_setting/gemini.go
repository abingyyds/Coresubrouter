package model_setting

import (
	"strings"

	"github.com/abingyyds/Coresubrouter/setting/config"
)

// GeminiSettings defines Gemini model configuration. 注意bool要以enabled结尾才可以生效编辑
type GeminiSettings struct {
	SafetySettings                        map[string]string `json:"safety_settings"`
	VersionSettings                       map[string]string `json:"version_settings"`
	SupportedImagineModels                []string          `json:"supported_imagine_models"`
	ThinkingAdapterEnabled                bool              `json:"thinking_adapter_enabled"`
	ThinkingAdapterBudgetTokensPercentage float64           `json:"thinking_adapter_budget_tokens_percentage"`
	FunctionCallThoughtSignatureEnabled   bool              `json:"function_call_thought_signature_enabled"`
	RemoveFunctionResponseIdEnabled       bool              `json:"remove_function_response_id_enabled"`
}

// 默认配置
var defaultGeminiSettings = GeminiSettings{
	SafetySettings: map[string]string{
		"default": "OFF",
	},
	VersionSettings: map[string]string{
		"default":        "v1beta",
		"gemini-1.0-pro": "v1",
	},
	SupportedImagineModels: []string{
		"gemini-2.0-flash-exp-image-generation",
		"gemini-2.0-flash-exp",
		"gemini-2.5-flash-image",
		"gemini-3-pro-image",
		"gemini-3-pro-image-preview",
		"gemini-3.1-flash-image",
		"gemini-3.1-flash-image-preview",
	},
	ThinkingAdapterEnabled:                false,
	ThinkingAdapterBudgetTokensPercentage: 0.6,
	FunctionCallThoughtSignatureEnabled:   true,
	RemoveFunctionResponseIdEnabled:       true,
}

// 全局实例
var geminiSettings = defaultGeminiSettings

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("gemini", &geminiSettings)
}

// GetGeminiSettings 获取Gemini配置
func GetGeminiSettings() *GeminiSettings {
	return &geminiSettings
}

// GetGeminiSafetySetting 获取安全设置
func GetGeminiSafetySetting(key string) string {
	if value, ok := geminiSettings.SafetySettings[key]; ok {
		return value
	}
	return geminiSettings.SafetySettings["default"]
}

// GetGeminiVersionSetting 获取版本设置
func GetGeminiVersionSetting(key string) string {
	if value, ok := geminiSettings.VersionSettings[key]; ok {
		return value
	}
	return geminiSettings.VersionSettings["default"]
}

func IsGeminiModelSupportImagine(model string) bool {
	model = NormalizeGeminiImageModelName(model)
	for _, v := range geminiSettings.SupportedImagineModels {
		if NormalizeGeminiImageModelName(v) == model {
			return true
		}
	}
	return false
}

// NormalizeGeminiImageModelName maps marketplace-facing image aliases and
// resolution variants to the routable Gemini model configured upstream.
func NormalizeGeminiImageModelName(model string) string {
	model = strings.TrimSpace(model)
	switch model {
	case "gemini-3-pro-image-preview", "nano-banana-pro-preview", "gemini-banana-2.0-pro":
		return "gemini-3-pro-image"
	case "gemini-3.1-flash-image-preview", "gemini-3.1-flash-lite-image", "gemini-banana-2.0":
		return "gemini-3.1-flash-image"
	}
	switch {
	case strings.HasPrefix(model, "gemini-3-pro-image-"):
		return "gemini-3-pro-image"
	case strings.HasPrefix(model, "gemini-3.1-flash-image-"):
		return "gemini-3.1-flash-image"
	default:
		return model
	}
}
