package operation_setting

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/setting/config"
)

// 额度展示类型
const (
	QuotaDisplayTypeUSD    = "USD"
	QuotaDisplayTypeCNY    = "CNY"
	QuotaDisplayTypeTokens = "TOKENS"
	QuotaDisplayTypeCustom = "CUSTOM"
)

type GeneralSetting struct {
	DocsLink                  string `json:"docs_link"`
	PingIntervalEnabled       bool   `json:"ping_interval_enabled"`
	PingIntervalSeconds       int    `json:"ping_interval_seconds"`
	StreamWriteTimeoutSeconds int    `json:"stream_write_timeout_seconds"`
	// 当前站点额度展示类型：USD / CNY / TOKENS
	QuotaDisplayType string `json:"quota_display_type"`
	// 自定义货币符号，用于 CUSTOM 展示类型
	CustomCurrencySymbol string `json:"custom_currency_symbol"`
	// 自定义货币与美元汇率（1 USD = X Custom）
	CustomCurrencyExchangeRate float64 `json:"custom_currency_exchange_rate"`
}

const (
	// DefaultStreamPingIntervalSeconds is deliberately below the 60 second
	// idle timeout used by common reverse proxies such as Railway's edge.
	DefaultStreamPingIntervalSeconds = 15
	MaxStreamPingIntervalSeconds     = 30
)

// 默认配置
var generalSetting = GeneralSetting{
	DocsLink:                   "https://docs.subrouter.ai",
	PingIntervalEnabled:        true,
	PingIntervalSeconds:        DefaultStreamPingIntervalSeconds,
	StreamWriteTimeoutSeconds:  30,
	QuotaDisplayType:           QuotaDisplayTypeUSD,
	CustomCurrencySymbol:       "¤",
	CustomCurrencyExchangeRate: 1.0,
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("general_setting", &generalSetting)
}

func GetGeneralSetting() *GeneralSetting {
	return &generalSetting
}

// IsStreamKeepAliveEnabled reports whether an SSE relay should emit comments
// while waiting for upstream data. STREAM_KEEPALIVE_ENABLED is an explicit
// override. Railway deployments enable it automatically because Railway's
// public proxy closes idle HTTP requests after roughly 60 seconds.
func IsStreamKeepAliveEnabled(disabledByRequest bool) bool {
	if disabledByRequest {
		return false
	}
	if raw := strings.TrimSpace(os.Getenv("STREAM_KEEPALIVE_ENABLED")); raw != "" {
		if enabled, err := strconv.ParseBool(raw); err == nil {
			return enabled
		}
	}
	if os.Getenv("RAILWAY_PROJECT_ID") != "" ||
		os.Getenv("RAILWAY_SERVICE_ID") != "" ||
		os.Getenv("RAILWAY_ENVIRONMENT_ID") != "" ||
		os.Getenv("RAILWAY_ENVIRONMENT_NAME") != "" {
		return true
	}
	return generalSetting.PingIntervalEnabled
}

// NormalizeStreamPingIntervalSeconds keeps the persisted admin setting
// within the proxy-safe range used by stream relays.
func NormalizeStreamPingIntervalSeconds(seconds int) int {
	if seconds <= 0 {
		return DefaultStreamPingIntervalSeconds
	}
	if seconds > MaxStreamPingIntervalSeconds {
		return MaxStreamPingIntervalSeconds
	}
	return seconds
}

// GetStreamPingInterval returns a proxy-safe SSE keepalive interval. The
// optional environment override is clamped so an accidental value of 60s or
// more cannot recreate the Railway idle timeout.
func GetStreamPingInterval() time.Duration {
	seconds := generalSetting.PingIntervalSeconds
	if raw := strings.TrimSpace(os.Getenv("STREAM_KEEPALIVE_INTERVAL_SECONDS")); raw != "" {
		if configured, err := strconv.Atoi(raw); err == nil {
			seconds = configured
		}
	}
	seconds = NormalizeStreamPingIntervalSeconds(seconds)
	return time.Duration(seconds) * time.Second
}

func GetStreamWriteTimeoutSeconds() int {
	if generalSetting.StreamWriteTimeoutSeconds <= 0 {
		return 30
	}
	return generalSetting.StreamWriteTimeoutSeconds
}

// IsCurrencyDisplay 是否以货币形式展示（美元或人民币）
func IsCurrencyDisplay() bool {
	return generalSetting.QuotaDisplayType != QuotaDisplayTypeTokens
}

// IsCNYDisplay 是否以人民币展示
func IsCNYDisplay() bool {
	return generalSetting.QuotaDisplayType == QuotaDisplayTypeCNY
}

// GetQuotaDisplayType 返回额度展示类型
func GetQuotaDisplayType() string {
	return generalSetting.QuotaDisplayType
}

// GetCurrencySymbol 返回当前展示类型对应符号
func GetCurrencySymbol() string {
	switch generalSetting.QuotaDisplayType {
	case QuotaDisplayTypeUSD:
		return "$"
	case QuotaDisplayTypeCNY:
		return "¥"
	case QuotaDisplayTypeCustom:
		if generalSetting.CustomCurrencySymbol != "" {
			return generalSetting.CustomCurrencySymbol
		}
		return "¤"
	default:
		return ""
	}
}

// GetUsdToCurrencyRate 返回 1 USD = X <currency> 的 X（TOKENS 不适用）
func GetUsdToCurrencyRate(usdToCny float64) float64 {
	switch generalSetting.QuotaDisplayType {
	case QuotaDisplayTypeUSD:
		return 1
	case QuotaDisplayTypeCNY:
		return usdToCny
	case QuotaDisplayTypeCustom:
		if generalSetting.CustomCurrencyExchangeRate > 0 {
			return generalSetting.CustomCurrencyExchangeRate
		}
		return 1
	default:
		return 1
	}
}
