package operation_setting

import (
	"strings"

	"github.com/abingyyds/Coresubrouter/setting/config"
)

const (
	ClientDisconnectBillingModeOff     = "off"
	ClientDisconnectBillingModePenalty = "penalty"
	ClientDisconnectBillingModeFull    = "full"

	// Client cancellation annotations stay in stored/admin logs for billing
	// audit, while user-facing log responses remove them.
	ClientDisconnectFullChargeLogMessage = "客户端已中断请求，按完整费用结算"
	ClientCancelledPrepayLogMessage      = "客户端取消调用，按预扣额度完成结算"
)

type QuotaSetting struct {
	EnableFreeModelPreConsume     bool   `json:"enable_free_model_pre_consume"`     // 是否对免费模型启用预消耗
	ClientDisconnectBillingMode   string `json:"client_disconnect_billing_mode"`    // 客户端中断流式请求时的计费策略
	ClientDisconnectPenaltyQuota  int    `json:"client_disconnect_penalty_quota"`   // 客户端中断流式请求时固定惩罚额度
	ClientDisconnectFullUsePrepay bool   `json:"client_disconnect_full_use_prepay"` // 缺少 usage 时，完整计费策略是否按预扣额度结算
}

// 默认配置
var quotaSetting = QuotaSetting{
	EnableFreeModelPreConsume:     true,
	ClientDisconnectBillingMode:   ClientDisconnectBillingModeFull,
	ClientDisconnectPenaltyQuota:  100,
	ClientDisconnectFullUsePrepay: true,
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("quota_setting", &quotaSetting)
}

func GetQuotaSetting() *QuotaSetting {
	return &quotaSetting
}

func NormalizeClientDisconnectBillingMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case ClientDisconnectBillingModeOff, ClientDisconnectBillingModeFull, ClientDisconnectBillingModePenalty:
		return strings.TrimSpace(mode)
	default:
		return ClientDisconnectBillingModePenalty
	}
}
