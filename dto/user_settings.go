package dto

type UserSetting struct {
	NotifyType                          string   `json:"notify_type,omitempty"`                            // QuotaWarningType 额度预警类型
	QuotaWarningThreshold               float64  `json:"quota_warning_threshold,omitempty"`                // QuotaWarningThreshold 额度预警阈值
	WebhookUrl                          string   `json:"webhook_url,omitempty"`                            // WebhookUrl webhook地址
	WebhookSecret                       string   `json:"webhook_secret,omitempty"`                         // WebhookSecret webhook密钥
	NotificationEmail                   string   `json:"notification_email,omitempty"`                     // NotificationEmail 通知邮箱地址
	BarkUrl                             string   `json:"bark_url,omitempty"`                               // BarkUrl Bark推送URL
	GotifyUrl                           string   `json:"gotify_url,omitempty"`                             // GotifyUrl Gotify服务器地址
	GotifyToken                         string   `json:"gotify_token,omitempty"`                           // GotifyToken Gotify应用令牌
	GotifyPriority                      int      `json:"gotify_priority"`                                  // GotifyPriority Gotify消息优先级
	PriceChangeNotifyEnabled            *bool    `json:"price_change_notify_enabled,omitempty"`            // 是否接收商家价格变动通知，nil=默认开启
	AcceptUnsetRatioModel               bool     `json:"accept_unset_model_ratio_model,omitempty"`         // AcceptUnsetRatioModel 是否接受未设置价格的模型
	RecordIpLog                         bool     `json:"record_ip_log,omitempty"`                          // 是否记录请求和错误日志IP
	SidebarModules                      string   `json:"sidebar_modules,omitempty"`                        // SidebarModules 左侧边栏模块配置
	BillingPreference                   string   `json:"billing_preference,omitempty"`                     // BillingPreference 扣费策略（订阅/钱包）
	Language                            string   `json:"language,omitempty"`                               // Language 用户语言偏好 (zh, zh-TW, en, fr, ja, ru, vi)
	DistributorAnnouncementEmailEnabled *bool    `json:"distributor_announcement_email_enabled,omitempty"` // 是否接收所属分站的公告邮件，nil 默认开启
	UnsubscribedEmailTypes              []string `json:"unsubscribed_email_types,omitempty"`               // 用户主动退订的主站邮件类别
	ShowActivityBubble                  *bool    `json:"show_activity_bubble,omitempty"`                   // ShowActivityBubble 是否显示右下角活动气泡
}

var (
	NotifyTypeEmail   = "email"   // Email 邮件
	NotifyTypeWebhook = "webhook" // Webhook
	NotifyTypeBark    = "bark"    // Bark 推送
	NotifyTypeGotify  = "gotify"  // Gotify 推送
)
