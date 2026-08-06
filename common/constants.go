package common

import (
	"crypto/tls"
	//"os"
	//"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
)

var StartTime = time.Now().Unix() // unit: second
var Version = "v0.0.0"            // this hard coding will be replaced automatically when building, no need to manually change
var SystemName = "SubRouter"
var Footer = ""
var Logo = ""
var TopUpLink = ""

// var ChatLink = ""
// var ChatLink2 = ""
var QuotaPerUnit = 500 * 1000.0 // $0.002 / 1K tokens
// 保留旧变量以兼容历史逻辑，实际展示由 general_setting.quota_display_type 控制
var DisplayInCurrencyEnabled = true
var DisplayTokenStatEnabled = true
var DrawingEnabled = true
var TaskEnabled = true
var DataExportEnabled = true
var DataExportInterval = 5         // unit: minute
var DataExportDefaultTime = "hour" // unit: minute
var DefaultCollapseSidebar = false // default value of collapse sidebar

// Any options with "Secret", "Token" in its key won't be return by GetOptions

var SessionSecret = uuid.New().String()
var CryptoSecret = uuid.New().String()

var OptionMap map[string]string
var OptionMapRWMutex sync.RWMutex

var ItemsPerPage = 10
var MaxRecentItems = 100

var PasswordLoginEnabled = true
var PasswordRegisterEnabled = true
var EmailVerificationEnabled = false
var GitHubOAuthEnabled = false
var LinuxDOOAuthEnabled = false
var WeChatAuthEnabled = false
var TelegramOAuthEnabled = false
var TurnstileCheckEnabled = false
var RegisterEnabled = true

var EmailDomainRestrictionEnabled = false // 是否启用邮箱域名限制
var EmailAliasRestrictionEnabled = false  // 是否启用邮箱别名限制
var EmailDomainWhitelist = []string{
	"gmail.com",
	"163.com",
	"126.com",
	"qq.com",
	"outlook.com",
	"hotmail.com",
	"icloud.com",
	"yahoo.com",
	"foxmail.com",
}
var EmailLoginAuthServerList = []string{
	"smtp.sendcloud.net",
	"smtp.azurecomm.net",
}

var DebugEnabled bool
var MemoryCacheEnabled bool

var LogConsumeEnabled = true

var TLSInsecureSkipVerify bool
var InsecureTLSConfig = &tls.Config{InsecureSkipVerify: true}

var SMTPServer = ""
var SMTPPort = 587
var SMTPSSLEnabled = false
var SMTPAccount = ""
var SMTPFrom = ""
var SMTPToken = ""

var GitHubClientId = ""
var GitHubClientSecret = ""
var LinuxDOClientId = ""
var LinuxDOClientSecret = ""
var LinuxDOMinimumTrustLevel = 0

var WeChatServerAddress = ""
var WeChatServerToken = ""
var WeChatAccountQRCodeImageURL = ""

var TurnstileSiteKey = ""
var TurnstileSecretKey = ""

var TelegramBotToken = ""
var TelegramBotName = ""

var QuotaForNewUser = 0
var QuotaForInviter = 0
var QuotaForInvitee = 0
var ChannelDisableThreshold = 5.0
var AutomaticDisableChannelEnabled = false
var AutomaticEnableChannelEnabled = false
var QuotaRemindThreshold = 1000
var PreConsumedQuota = 500

var AffCommissionRate = 0.025                // 邀请佣金比例 2.5%
var DefaultDistributorCommissionRate = 0.05  // 分站邀请返佣默认比例 5%
var AffCommissionEnabled = true              // 邀请佣金功能开关
var ProviderCommissionRate float64 = 0.30    // 商家默认抽成比例 30%
var OfficialKeyProviderCommissionRate = 0.10 // 官方 Key 市场商家默认抽成比例 10%
var ProviderGoldDepositUSD float64 = 200     // 金牌商家商户保证金（美元）
var ProviderDiamondDepositUSD float64 = 1000 // 钻石商家最低商户保证金（美元）
var ProviderAutoApproveEnabled = true        // 商家审核超过 1 小时自动通过

var RetryTimes = 0
var DefaultRetryTimesValue = 0
var DefaultStreamRelayResponseHeaderTimeoutValue = DefaultStreamRelayResponseHeaderTimeout
var DefaultNonStreamRelayResponseHeaderTimeoutValue = DefaultNonStreamRelayResponseHeaderTimeout
var DefaultStreamRelayFirstEventTimeoutValue = DefaultStreamRelayFirstEventTimeout
var DefaultStreamSubrouterMaxRetryDurationValue = DefaultStreamSubrouterMaxRetryDuration
var DefaultNonStreamSubrouterMaxRetryDurationValue = DefaultNonStreamSubrouterMaxRetryDuration
var DefaultStreamSubrouterMaxProviderAttemptsValue = DefaultStreamSubrouterMaxProviderAttempts
var DefaultNonStreamSubrouterMaxProviderAttemptsValue = DefaultNonStreamSubrouterMaxProviderAttempts
var DefaultStreamSubrouterExtraProviderRoundsValue = DefaultStreamSubrouterExtraProviderRounds
var DefaultNonStreamSubrouterExtraProviderRoundsValue = DefaultNonStreamSubrouterExtraProviderRounds
var DefaultSubrouterSessionAffinityTTLValue = DefaultSubrouterSessionAffinityTTL
var DefaultSubrouterResponsesReplayFailureThresholdValue = DefaultSubrouterResponsesReplayFailureThreshold
var DefaultSubrouterResponsesReplayRetentionDaysValue = DefaultSubrouterResponsesReplayRetentionDays

const (
	// A stream is kept alive by SSE comments while waiting for an upstream
	// response. Zero disables the local response-header timeout; otherwise the
	// Railway edge could return its own 60 second 504 before the relay gets a
	// chance to emit a keepalive.
	DefaultStreamRelayResponseHeaderTimeout         = 0
	DefaultNonStreamRelayResponseHeaderTimeout      = 240
	DefaultStreamRelayFirstEventTimeout             = 120
	DefaultStreamSubrouterMaxRetryDuration          = 240
	DefaultNonStreamSubrouterMaxRetryDuration       = 600
	DefaultStreamSubrouterMaxProviderAttempts       = 3
	DefaultNonStreamSubrouterMaxProviderAttempts    = 6
	DefaultStreamSubrouterExtraProviderRounds       = 1
	DefaultNonStreamSubrouterExtraProviderRounds    = 1
	DefaultSubrouterSessionAffinityTTL              = 3600
	DefaultSubrouterResponsesReplayFailureThreshold = 2
	DefaultSubrouterResponsesReplayRetentionDays    = 7
)

//var RootUserEmail = ""

var IsMasterNode bool

const (
	NodeNameSourceManual   = "manual"
	NodeNameSourceHostname = "hostname"
)

// NodeName identifies this instance in quota export and async task billing logs.
// In multi-node deployments, set NODE_NAME to a stable unique value.
var NodeName = ""

var NodeNameSource = NodeNameSourceHostname

var NodeNameManuallyConfigured bool

var requestInterval int
var RequestInterval time.Duration

var SyncFrequency int // unit is second

var BatchUpdateEnabled = false
var BatchUpdateInterval int

var RelayTimeout int                        // unit is second
var RelayIdleConnTimeout int                // unit is second
var StreamRelayResponseHeaderTimeout int    // unit is second
var NonStreamRelayResponseHeaderTimeout int // unit is second
var DownloadProxyURL string
var StreamRelayFirstEventTimeout int       // unit is second
var StreamSubrouterMaxRetryDuration int    // unit is second
var NonStreamSubrouterMaxRetryDuration int // unit is second
var StreamSubrouterMaxProviderAttempts int
var NonStreamSubrouterMaxProviderAttempts int
var StreamSubrouterExtraProviderRounds int
var NonStreamSubrouterExtraProviderRounds int
var SubrouterSessionAffinityTTL int // unit is second
var SubrouterResponsesReplayFailureThreshold int
var SubrouterResponsesReplayRetentionDays int

var RelayMaxIdleConns int
var RelayMaxIdleConnsPerHost int

var GeminiSafetySetting string

// https://docs.cohere.com/docs/safety-modes Type; NONE/CONTEXTUAL/STRICT
var CohereSafetySetting string

const (
	RequestIdKey = "X-Oneapi-Request-Id"
)

const (
	RoleGuestUser       = 0
	RoleCommonUser      = 1
	RoleProviderUser    = 5 // 商家/模型供应商角色
	RoleDistributorUser = 7 // 分销商角色
	RoleAdminUser       = 10
	RoleRootUser        = 100
)

func IsValidateRole(role int) bool {
	return role == RoleGuestUser || role == RoleCommonUser || role == RoleProviderUser || role == RoleDistributorUser || role == RoleAdminUser || role == RoleRootUser
}

var (
	FileUploadPermission    = RoleGuestUser
	FileDownloadPermission  = RoleGuestUser
	ImageUploadPermission   = RoleGuestUser
	ImageDownloadPermission = RoleGuestUser
)

// All duration's unit is seconds
// Shouldn't larger then RateLimitKeyExpirationDuration
var (
	GlobalApiRateLimitEnable   bool
	GlobalApiRateLimitNum      int
	GlobalApiRateLimitDuration int64

	GlobalWebRateLimitEnable   bool
	GlobalWebRateLimitNum      int
	GlobalWebRateLimitDuration int64

	CriticalRateLimitEnable   bool
	CriticalRateLimitNum            = 20
	CriticalRateLimitDuration int64 = 20 * 60

	UploadRateLimitNum            = 10
	UploadRateLimitDuration int64 = 60

	DownloadRateLimitNum            = 10
	DownloadRateLimitDuration int64 = 60
)

var RateLimitKeyExpirationDuration = 20 * time.Minute

const (
	UserStatusEnabled  = 1 // don't use 0, 0 is the default value!
	UserStatusDisabled = 2 // also don't use 0
)

const (
	TokenStatusEnabled   = 1 // don't use 0, 0 is the default value!
	TokenStatusDisabled  = 2 // also don't use 0
	TokenStatusExpired   = 3
	TokenStatusExhausted = 4
)

const (
	RedemptionCodeStatusEnabled  = 1 // don't use 0, 0 is the default value!
	RedemptionCodeStatusDisabled = 2 // also don't use 0
	RedemptionCodeStatusUsed     = 3 // also don't use 0
)

const (
	ChannelStatusUnknown          = 0
	ChannelStatusEnabled          = 1 // don't use 0, 0 is the default value!
	ChannelStatusManuallyDisabled = 2 // also don't use 0
	ChannelStatusAutoDisabled     = 3
)

const (
	TopUpStatusPending = "pending"
	TopUpStatusSuccess = "success"
	TopUpStatusExpired = "expired"
	TopUpStatusFailed  = "failed"
)

// Provider (商家) 状态
const (
	ProviderStatusPending  = 0 // 待审核
	ProviderStatusEnabled  = 1 // 已上架
	ProviderStatusDisabled = 2 // 已下架
	ProviderStatusBanned   = 3 // 已封禁
)

// Provider guarantee levels: level 1 is reviewed only; gold/diamond are paid guarantee certifications.
const (
	ProviderGuaranteeCertified = 1 // 已审核
	ProviderGuaranteeGold      = 2 // 金牌
	ProviderGuaranteeDiamond   = 3 // 钻石
)

// ProviderModel (商家模型) 状态
const (
	ProviderModelStatusPending  = 0 // 待审核
	ProviderModelStatusEnabled  = 1 // 已上架
	ProviderModelStatusDisabled = 2 // 已下架
	ProviderModelStatusRejected = 3 // 审核拒绝
)

// Distributor (分销商) 状态
const (
	DistributorStatusPending  = 0 // 待审核
	DistributorStatusEnabled  = 1 // 已启用
	DistributorStatusDisabled = 2 // 已禁用
)

const (
	DistributorCommissionApplicationPending  = 0 // 待审核
	DistributorCommissionApplicationApproved = 1 // 已通过
	DistributorCommissionApplicationRejected = 2 // 已拒绝
)

// ProviderPayout (商家提现) 状态
const (
	PayoutStatusPending    = 0 // 待处理
	PayoutStatusProcessing = 1 // 处理中
	PayoutStatusCompleted  = 2 // 已完成
	PayoutStatusFailed     = 3 // 失败
)

// ProviderProfileUpdate (商家资料更新) 状态
const (
	ProfileUpdateStatusPending  = 0 // 待审核
	ProfileUpdateStatusApproved = 1 // 已通过
	ProfileUpdateStatusRejected = 2 // 已拒绝
)
