package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
)

type OpenAIError struct {
	Message  string          `json:"message"`
	Type     string          `json:"type"`
	Param    string          `json:"param"`
	Code     any             `json:"code"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
}

type ClaudeError struct {
	Type    string `json:"type,omitempty"`
	Message string `json:"message,omitempty"`
}

type ErrorType string

const (
	ErrorTypeNewAPIError     ErrorType = "api_error"
	ErrorTypeOpenAIError     ErrorType = "openai_error"
	ErrorTypeClaudeError     ErrorType = "claude_error"
	ErrorTypeMidjourneyError ErrorType = "midjourney_error"
	ErrorTypeGeminiError     ErrorType = "gemini_error"
	ErrorTypeRerankError     ErrorType = "rerank_error"
	ErrorTypeUpstreamError   ErrorType = "upstream_error"
)

type ErrorCode string

const (
	ErrorCodeInvalidRequest         ErrorCode = "invalid_request"
	ErrorCodeSensitiveWordsDetected ErrorCode = "sensitive_words_detected"
	ErrorCodeResponsePolluted       ErrorCode = "response_polluted"
	ErrorCodeViolationFeeGrokCSAM   ErrorCode = "violation_fee.grok.csam"

	// subrouter error
	ErrorCodeCountTokenFailed   ErrorCode = "count_token_failed"
	ErrorCodeModelPriceError    ErrorCode = "model_price_error"
	ErrorCodeInvalidApiType     ErrorCode = "invalid_api_type"
	ErrorCodeJsonMarshalFailed  ErrorCode = "json_marshal_failed"
	ErrorCodeDoRequestFailed    ErrorCode = "do_request_failed"
	ErrorCodeGetChannelFailed   ErrorCode = "get_channel_failed"
	ErrorCodeNoChannels         ErrorCode = "no_channels"
	ErrorCodeGenRelayInfoFailed ErrorCode = "gen_relay_info_failed"

	// channel error
	ErrorCodeChannelNoAvailableKey        ErrorCode = "channel:no_available_key"
	ErrorCodeChannelParamOverrideInvalid  ErrorCode = "channel:param_override_invalid"
	ErrorCodeChannelHeaderOverrideInvalid ErrorCode = "channel:header_override_invalid"
	ErrorCodeChannelModelMappedError      ErrorCode = "channel:model_mapped_error"
	ErrorCodeChannelAwsClientError        ErrorCode = "channel:aws_client_error"
	ErrorCodeChannelInvalidKey            ErrorCode = "channel:invalid_key"
	ErrorCodeChannelEmptyBaseUrl          ErrorCode = "channel:empty_base_url"
	ErrorCodeChannelResponseTimeExceeded  ErrorCode = "channel:response_time_exceeded"
	ErrorCodeChannelConcurrencyExceeded   ErrorCode = "channel:concurrency_exceeded"

	// client request error
	ErrorCodeReadRequestBodyFailed ErrorCode = "read_request_body_failed"
	ErrorCodeConvertRequestFailed  ErrorCode = "convert_request_failed"
	ErrorCodeAccessDenied          ErrorCode = "access_denied"

	// request error
	ErrorCodeBadRequestBody ErrorCode = "bad_request_body"

	// response error
	ErrorCodeReadResponseBodyFailed ErrorCode = "read_response_body_failed"
	ErrorCodeBadResponseStatusCode  ErrorCode = "bad_response_status_code"
	ErrorCodeBadResponse            ErrorCode = "bad_response"
	ErrorCodeBadResponseBody        ErrorCode = "bad_response_body"
	ErrorCodeEmptyResponse          ErrorCode = "empty_response"
	ErrorCodeIncompleteStream       ErrorCode = "incomplete_stream"
	ErrorCodeAwsInvokeError         ErrorCode = "aws_invoke_error"
	ErrorCodeModelNotFound          ErrorCode = "model_not_found"
	ErrorCodePromptBlocked          ErrorCode = "prompt_blocked"

	// sql error
	ErrorCodeQueryDataError  ErrorCode = "query_data_error"
	ErrorCodeUpdateDataError ErrorCode = "update_data_error"

	// quota error
	ErrorCodeInsufficientUserQuota      ErrorCode = "insufficient_user_quota"
	ErrorCodePreConsumeTokenQuotaFailed ErrorCode = "pre_consume_token_quota_failed"
)

type NewAPIError struct {
	Err            error
	RelayError     any
	skipRetry      bool
	recordErrorLog *bool
	errorType      ErrorType
	errorCode      ErrorCode
	StatusCode     int
	Metadata       json.RawMessage
}

// Unwrap enables errors.Is / errors.As to work with NewAPIError by exposing the underlying error.
func (e *NewAPIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (e *NewAPIError) GetErrorCode() ErrorCode {
	if e == nil {
		return ""
	}
	return e.errorCode
}

func (e *NewAPIError) GetErrorType() ErrorType {
	if e == nil {
		return ""
	}
	return e.errorType
}

func (e *NewAPIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		// fallback message when underlying error is missing
		return string(e.errorCode)
	}
	return e.Err.Error()
}

func (e *NewAPIError) ErrorWithStatusCode() string {
	if e == nil {
		return ""
	}
	msg := e.Error()
	if e.StatusCode == 0 {
		return msg
	}
	if msg == "" {
		return fmt.Sprintf("status_code=%d", e.StatusCode)
	}
	return fmt.Sprintf("status_code=%d, %s", e.StatusCode, msg)
}

func (e *NewAPIError) MaskSensitiveError() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return string(e.errorCode)
	}
	errStr := e.Err.Error()
	if e.errorCode == ErrorCodeCountTokenFailed {
		return errStr
	}
	return common.StripSensitiveURLs(errStr)
}

func (e *NewAPIError) MaskSensitiveErrorWithStatusCode() string {
	if e == nil {
		return ""
	}
	msg := e.MaskSensitiveError()
	if e.StatusCode == 0 {
		return msg
	}
	if msg == "" {
		return fmt.Sprintf("status_code=%d", e.StatusCode)
	}
	return fmt.Sprintf("status_code=%d, %s", e.StatusCode, msg)
}

func (e *NewAPIError) SetMessage(message string) {
	e.Err = errors.New(message)
}

func (e *NewAPIError) ToOpenAIError() OpenAIError {
	var result OpenAIError
	switch e.errorType {
	case ErrorTypeOpenAIError:
		if openAIError, ok := e.RelayError.(OpenAIError); ok {
			result = openAIError
		}
	case ErrorTypeClaudeError:
		if claudeError, ok := e.RelayError.(ClaudeError); ok {
			result = OpenAIError{
				Message: e.Error(),
				Type:    claudeError.Type,
				Param:   "",
				Code:    e.errorCode,
			}
		}
	default:
		result = OpenAIError{
			Message: e.Error(),
			Type:    string(e.errorType),
			Param:   "",
			Code:    e.errorCode,
		}
	}
	if e.errorCode != ErrorCodeCountTokenFailed {
		result.Message = common.MaskSensitiveInfo(result.Message)
		result.Message = common.StripSensitiveURLs(result.Message)
	}
	if result.Message == "" {
		result.Message = string(e.errorType)
	}
	return result
}

func (e *NewAPIError) ToClaudeError() ClaudeError {
	var result ClaudeError
	switch e.errorType {
	case ErrorTypeOpenAIError:
		if openAIError, ok := e.RelayError.(OpenAIError); ok {
			result = ClaudeError{
				Message: e.Error(),
				Type:    fmt.Sprintf("%v", openAIError.Code),
			}
		}
	case ErrorTypeClaudeError:
		if claudeError, ok := e.RelayError.(ClaudeError); ok {
			result = claudeError
		}
	default:
		result = ClaudeError{
			Message: e.Error(),
			Type:    string(e.errorType),
		}
	}
	if e.errorCode != ErrorCodeCountTokenFailed {
		result.Message = common.MaskSensitiveInfo(result.Message)
		result.Message = common.StripSensitiveURLs(result.Message)
	}
	if result.Message == "" {
		result.Message = string(e.errorType)
	}
	return result
}

type NewAPIErrorOptions func(*NewAPIError)

func NewError(err error, errorCode ErrorCode, ops ...NewAPIErrorOptions) *NewAPIError {
	var newErr *NewAPIError
	// 保留深层传递的 new err
	if errors.As(err, &newErr) {
		for _, op := range ops {
			op(newErr)
		}
		return newErr
	}
	e := &NewAPIError{
		Err:        err,
		RelayError: nil,
		errorType:  ErrorTypeNewAPIError,
		StatusCode: http.StatusInternalServerError,
		errorCode:  errorCode,
	}
	for _, op := range ops {
		op(e)
	}
	return e
}

func NewOpenAIError(err error, errorCode ErrorCode, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	var newErr *NewAPIError
	// 保留深层传递的 new err
	if errors.As(err, &newErr) {
		if newErr.RelayError == nil {
			openaiError := OpenAIError{
				Message: newErr.Error(),
				Type:    string(errorCode),
				Code:    errorCode,
			}
			newErr.RelayError = openaiError
		}
		for _, op := range ops {
			op(newErr)
		}
		return newErr
	}
	openaiError := OpenAIError{
		Message: err.Error(),
		Type:    string(errorCode),
		Code:    errorCode,
	}
	return WithOpenAIError(openaiError, statusCode, ops...)
}

func InitOpenAIError(errorCode ErrorCode, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	openaiError := OpenAIError{
		Type: string(errorCode),
		Code: errorCode,
	}
	return WithOpenAIError(openaiError, statusCode, ops...)
}

func NewErrorWithStatusCode(err error, errorCode ErrorCode, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	e := &NewAPIError{
		Err: err,
		RelayError: OpenAIError{
			Message: err.Error(),
			Type:    string(errorCode),
		},
		errorType:  ErrorTypeNewAPIError,
		StatusCode: statusCode,
		errorCode:  errorCode,
	}
	for _, op := range ops {
		op(e)
	}

	return e
}

func WithOpenAIError(openAIError OpenAIError, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	code, ok := openAIError.Code.(string)
	if !ok {
		if openAIError.Code != nil {
			code = fmt.Sprintf("%v", openAIError.Code)
		} else {
			code = "unknown_error"
		}
	}
	if openAIError.Type == "" {
		openAIError.Type = "upstream_error"
	}
	e := &NewAPIError{
		RelayError: openAIError,
		errorType:  ErrorTypeOpenAIError,
		StatusCode: statusCode,
		Err:        errors.New(openAIError.Message),
		errorCode:  ErrorCode(code),
	}
	// OpenRouter
	if len(openAIError.Metadata) > 0 {
		openAIError.Message = fmt.Sprintf("%s (%s)", openAIError.Message, openAIError.Metadata)
		e.Metadata = openAIError.Metadata
		e.RelayError = openAIError
		e.Err = errors.New(openAIError.Message)
	}
	for _, op := range ops {
		op(e)
	}
	return e
}

func WithClaudeError(claudeError ClaudeError, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	if claudeError.Type == "" {
		claudeError.Type = "upstream_error"
	}
	e := &NewAPIError{
		RelayError: claudeError,
		errorType:  ErrorTypeClaudeError,
		StatusCode: statusCode,
		Err:        errors.New(claudeError.Message),
		errorCode:  ErrorCode(claudeError.Type),
	}
	for _, op := range ops {
		op(e)
	}
	return e
}

func IsChannelError(err *NewAPIError) bool {
	if err == nil {
		return false
	}
	return strings.HasPrefix(string(err.errorCode), "channel:")
}

func IsSkipRetryError(err *NewAPIError) bool {
	if err == nil {
		return false
	}

	return err.skipRetry
}

// upstreamRetryableIdentifiers 包含所有渠道级错误的 type/code 标识。
// 这些错误表示渠道本身有问题（而非用户请求有误），应换渠道重试。
// 使用 map 做 O(1) 查找，统一小写。
var upstreamRetryableIdentifiers = map[string]bool{
	// 模型不存在/不可用
	"model_not_found":  true,
	"not_found_error":  true,
	"model_not_active": true,

	// 额度/计费问题（渠道余额不足）
	"insufficient_quota":         true,
	"billing_not_active":         true,
	"billing_hard_limit_reached": true,
	"quota_exceeded":             true,
	"rate_limit_exceeded":        true,
	"rate_limit_error":           true, // Anthropic 限速错误 type
	"tokens_limit_reached":       true,

	// 账户问题（渠道账户被禁用）
	"account_deactivated": true,
	"account_suspended":   true,
	"account_disabled":    true,

	// 认证/权限问题（渠道 API Key 无效）
	"authentication_error": true,
	"permission_error":     true,
	"forbidden":            true,
	"invalid_api_key":      true,
	"invalid_auth":         true,
	"access_denied":        true,

	// 过载（渠道过载，换一个可能可用）
	"overloaded_error":    true,
	"overloaded":          true,
	"capacity_exceeded":   true,
	"server_error":        true,
	"service_unavailable": true,

	// 请求失败（渠道配置错误导致请求无法发出，如空 URL）
	"do_request_failed": true,

	// 空响应（上游返回 200 但无实际内容，可能是上游超时）
	"empty_response": true,

	// 中国厂商特有
	"arrearage": true, // 欠费
}

// IsUpstreamRetryableError 检查是否为上游渠道级错误，应换渠道重试。
// 覆盖：模型不存在、额度不足、账户禁用、认证失败、过载等所有渠道级错误。
func IsUpstreamRetryableError(err *NewAPIError) bool {
	if err == nil {
		return false
	}
	if err.errorCode == ErrorCodeResponsePolluted {
		return true
	}

	// 0. 状态码级别判定：429（限速）和 5xx（上游服务异常）一律视为可换渠道重试。
	// 某些上游在返回 429/5xx 时不会携带可识别的 error type（或携带厂商自定义 type），
	// 仅依赖 identifier 白名单会漏掉这类错误，导致 subrouter 无法切换到其他商家。
	if err.StatusCode == 429 {
		return true
	}
	if err.StatusCode >= 500 && err.StatusCode < 600 {
		return true
	}

	// 1. 检查 errorCode（来自 OpenAIError.Code 或内部设置）
	if err.errorCode != "" && upstreamRetryableIdentifiers[strings.ToLower(string(err.errorCode))] {
		return true
	}

	// 2. 检查 OpenAI 格式的 RelayError
	if oaiErr, ok := err.RelayError.(OpenAIError); ok {
		t := strings.ToLower(oaiErr.Type)
		if t != "" && upstreamRetryableIdentifiers[t] {
			return true
		}
		// Code 可能是 string 或其他类型
		if oaiErr.Code != nil {
			code := strings.ToLower(fmt.Sprintf("%v", oaiErr.Code))
			if code != "" && upstreamRetryableIdentifiers[code] {
				return true
			}
		}
	}

	// 3. 检查 Claude 格式的 RelayError
	if claudeErr, ok := err.RelayError.(ClaudeError); ok {
		t := strings.ToLower(claudeErr.Type)
		if t != "" && upstreamRetryableIdentifiers[t] {
			return true
		}
	}

	if isCapacityOrOverloadMessage(err.Error()) {
		return true
	}

	return false
}

// transientUpstreamIdentifiers 包含瞬时性上游错误的标识。
// 这些错误表示上游临时不可用（过载、限流等），换渠道或稍后重试可能成功。
// 非瞬时错误（如 permission_error、authentication_error）表示商家本身有配置问题，
// 应跳过整个商家而非仅跳过单个渠道。
var transientUpstreamIdentifiers = map[string]bool{
	"overloaded_error":     true,
	"overloaded":           true,
	"capacity_exceeded":    true,
	"server_error":         true,
	"service_unavailable":  true,
	"rate_limit_exceeded":  true,
	"rate_limit_error":     true,
	"tokens_limit_reached": true,
	"do_request_failed":    true,
	"empty_response":       true,
}

// IsTransientUpstreamError 检查是否为瞬时性上游错误（过载、限流、5xx等）。
// 瞬时错误应换渠道重试，但不应永久跳过整个商家。
// 非瞬时错误（权限、认证、模型不存在等）应跳过整个商家。
func IsTransientUpstreamError(err *NewAPIError) bool {
	if err == nil {
		return false
	}
	if err.errorCode == ErrorCodeResponsePolluted {
		return false
	}

	// 5xx 状态码视为瞬时错误（不含 504/524 超时）
	if err.StatusCode >= 500 && err.StatusCode < 600 {
		return true
	}

	// 429 Too Many Requests 视为瞬时错误
	if err.StatusCode == 429 {
		return true
	}

	// 检查 errorCode
	if err.errorCode != "" && transientUpstreamIdentifiers[strings.ToLower(string(err.errorCode))] {
		return true
	}

	// 检查 OpenAI 格式的 RelayError
	if oaiErr, ok := err.RelayError.(OpenAIError); ok {
		t := strings.ToLower(oaiErr.Type)
		if t != "" && transientUpstreamIdentifiers[t] {
			return true
		}
	}

	// 检查 Claude 格式的 RelayError
	if claudeErr, ok := err.RelayError.(ClaudeError); ok {
		t := strings.ToLower(claudeErr.Type)
		if t != "" && transientUpstreamIdentifiers[t] {
			return true
		}
	}

	if isCapacityOrOverloadMessage(err.Error()) {
		return true
	}

	// 渠道配置错误（channel: 前缀）视为非瞬时
	if IsChannelError(err) {
		return false
	}

	return false
}

// userRequestErrorIdentifiers 包含用户请求本身有问题的错误标识。
// 这些错误表示用户的请求内容有问题（prompt 太长、格式错误、安全策略拒绝等），
// 换任何商家/渠道都不会解决，应立即停止重试。
var userRequestErrorIdentifiers = map[string]bool{
	"invalid_request_error":             true,
	"invalid_request":                   true,
	"context_length_exceeded":           true,
	"content_policy":                    true,
	"content_moderation_failed":         true,
	"content_policy_violation":          true,
	"content_filter":                    true,
	"content_filter_violation":          true,
	"content_filtered":                  true,
	"moderation_blocked":                true,
	"policy_violation":                  true,
	"prompt_blocked":                    true,
	"safety_blocked":                    true,
	"safety_violation":                  true,
	"safety_system_blocked":             true,
	"blocked_by_safety_system":          true,
	"image_generation_user_error":       true,
	"image_generation_policy_violation": true,
	"sensitive_words_detected":          true,
	"violation_fee.grok.csam":           true,
}

// providerAvailabilityFailureIdentifiers 仅包含应计入“模型不通/商家失败率”的上游侧错误。
// 这里故意不包含 model_not_found、empty_response、do_request_failed 等，
// 避免把用户调用方式不兼容、响应异常或本地转发失败算成商家不可用。
var providerAvailabilityFailureIdentifiers = map[string]bool{
	// 额度/计费问题
	"insufficient_quota":         true,
	"billing_not_active":         true,
	"billing_hard_limit_reached": true,
	"quota_exceeded":             true,
	"rate_limit_exceeded":        true,
	"rate_limit_error":           true,
	"tokens_limit_reached":       true,
	"arrearage":                  true,

	// 账户/鉴权问题
	"account_deactivated":  true,
	"account_suspended":    true,
	"account_disabled":     true,
	"authentication_error": true,
	"permission_error":     true,
	"forbidden":            true,
	"invalid_api_key":      true,
	"invalid_auth":         true,

	// 上游服务异常
	"overloaded_error":    true,
	"overloaded":          true,
	"capacity_exceeded":   true,
	"server_error":        true,
	"service_unavailable": true,
}

var providerAvailabilityIgnoredIdentifiers = map[string]bool{
	"invalid_request_error":     true,
	"invalid_request":           true,
	"context_length_exceeded":   true,
	"model_not_found":           true,
	"not_found_error":           true,
	"model_not_active":          true,
	"do_request_failed":         true,
	"empty_response":            true,
	"bad_response":              true,
	"bad_response_body":         true,
	"read_response_body_failed": true,
	"bad_request_body":          true,
	"read_request_body_failed":  true,
	"convert_request_failed":    true,
	"gen_relay_info_failed":     true,
	"get_channel_failed":        true,
}

var providerFailureReviewIgnoredIdentifiers = map[string]bool{
	"context_length_exceeded":           true,
	"content_policy":                    true,
	"content_moderation_failed":         true,
	"content_policy_violation":          true,
	"content_filter":                    true,
	"content_filter_violation":          true,
	"content_filtered":                  true,
	"moderation_blocked":                true,
	"policy_violation":                  true,
	"prompt_blocked":                    true,
	"safety_blocked":                    true,
	"safety_violation":                  true,
	"safety_system_blocked":             true,
	"blocked_by_safety_system":          true,
	"image_generation_user_error":       true,
	"image_generation_policy_violation": true,
	"sensitive_words_detected":          true,
	"violation_fee.grok.csam":           true,
	"bad_request_body":                  true,
	"read_request_body_failed":          true,
	"convert_request_failed":            true,
	"gen_relay_info_failed":             true,
	"get_channel_failed":                true,
	"count_token_failed":                true,
	"model_price_error":                 true,
	"invalid_api_type":                  true,
	"json_marshal_failed":               true,
	"no_channels":                       true,
	"query_data_error":                  true,
	"update_data_error":                 true,
	"insufficient_user_quota":           true,
	"pre_consume_token_quota_failed":    true,
}

func normalizeErrorIdentifier(identifier string) string {
	return strings.ToLower(strings.TrimSpace(identifier))
}

func isProviderAvailabilityFailureIdentifier(identifier string) bool {
	return providerAvailabilityFailureIdentifiers[normalizeErrorIdentifier(identifier)]
}

func isProviderAvailabilityIgnoredIdentifier(identifier string) bool {
	normalized := normalizeErrorIdentifier(identifier)
	return providerAvailabilityIgnoredIdentifiers[normalized] || userRequestErrorIdentifiers[normalized]
}

func isProviderFailureReviewIgnoredIdentifier(identifier string) bool {
	return providerFailureReviewIgnoredIdentifiers[normalizeErrorIdentifier(identifier)]
}

func isDoRequestFailedMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	return strings.Contains(message, "do_request_failed") || strings.Contains(message, "do request failed")
}

func isDoRequestFailedError(err *NewAPIError) bool {
	if err == nil {
		return false
	}
	if normalizeErrorIdentifier(string(err.errorCode)) == string(ErrorCodeDoRequestFailed) || isDoRequestFailedMessage(err.Error()) {
		return true
	}
	if oaiErr, ok := err.RelayError.(OpenAIError); ok {
		if normalizeErrorIdentifier(oaiErr.Type) == string(ErrorCodeDoRequestFailed) || isDoRequestFailedMessage(oaiErr.Message) {
			return true
		}
		if oaiErr.Code != nil && normalizeErrorIdentifier(fmt.Sprintf("%v", oaiErr.Code)) == string(ErrorCodeDoRequestFailed) {
			return true
		}
	}
	if claudeErr, ok := err.RelayError.(ClaudeError); ok {
		return normalizeErrorIdentifier(claudeErr.Type) == string(ErrorCodeDoRequestFailed) || isDoRequestFailedMessage(claudeErr.Message)
	}
	return false
}

func isCapacityOrOverloadMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	if message == "" {
		return false
	}
	return strings.Contains(message, "at capacity") ||
		strings.Contains(message, "capacity exceeded") ||
		strings.Contains(message, "capacity_exceeded") ||
		strings.Contains(message, "too many requests") ||
		strings.Contains(message, "overloaded") ||
		strings.Contains(message, "server is overloaded") ||
		strings.Contains(message, "please try a different model")
}

// IsUserRequestError 检查是否为用户请求本身的错误（非渠道/上游问题）。
// 这类错误换商家也无法解决，subrouter 模式下应立即停止重试。
func IsUserRequestError(err *NewAPIError) bool {
	if err == nil {
		return false
	}

	if isCapacityOrOverloadMessage(err.Error()) {
		return false
	}

	// Image/content safety refusals are deterministic for the submitted user
	// content. Some image providers incorrectly surface these as HTTP 5xx,
	// so classify the response by its policy wording before status-based logic
	// can attribute it to provider availability.
	if isUserContentPolicyMessage(err.Error()) {
		return true
	}

	// 检查 errorCode
	if err.errorCode != "" && userRequestErrorIdentifiers[strings.ToLower(string(err.errorCode))] {
		return true
	}

	// 检查 OpenAI 格式的 RelayError
	if oaiErr, ok := err.RelayError.(OpenAIError); ok {
		if isCapacityOrOverloadMessage(oaiErr.Message) {
			return false
		}
		if isUserContentPolicyMessage(oaiErr.Message) {
			return true
		}
		t := strings.ToLower(oaiErr.Type)
		if t != "" && userRequestErrorIdentifiers[t] {
			return true
		}
		if oaiErr.Code != nil {
			code := strings.ToLower(fmt.Sprintf("%v", oaiErr.Code))
			if code != "" && userRequestErrorIdentifiers[code] {
				return true
			}
		}
	}

	// 检查 Claude 格式的 RelayError
	if claudeErr, ok := err.RelayError.(ClaudeError); ok {
		if isCapacityOrOverloadMessage(claudeErr.Message) {
			return false
		}
		if isUserContentPolicyMessage(claudeErr.Message) {
			return true
		}
		t := strings.ToLower(claudeErr.Type)
		if t != "" && userRequestErrorIdentifiers[t] {
			return true
		}
	}

	return false
}

func isUserContentPolicyMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	if message == "" {
		return false
	}
	policyOutcomeTerms := []string{
		"block",
		"fail",
		"reject",
		"refus",
		"violation",
		"not allowed",
		"prohibited",
	}
	containsPolicyOutcome := func() bool {
		for _, term := range policyOutcomeTerms {
			if strings.Contains(message, term) {
				return true
			}
		}
		return false
	}

	for _, phrase := range []string{"content moderation", "content policy", "safety policy", "safety system", "image generation policy"} {
		if strings.Contains(message, phrase) && containsPolicyOutcome() {
			return true
		}
	}
	for _, phrase := range []string{"moderation blocked", "prompt blocked", "image generation user error"} {
		if strings.Contains(message, phrase) {
			return true
		}
	}
	return false
}

// IsProviderAvailabilityFailure 判断错误是否应计入商家“模型不通/失败率”。
// 仅商家/上游侧故障计入；用户调用方式、模型名不匹配、内容安全策略拒绝、
// 本地转发失败等不计入。
func IsProviderAvailabilityFailure(err *NewAPIError) bool {
	if err == nil {
		return false
	}
	if IsUserRequestError(err) || IsChannelError(err) {
		return false
	}
	// 524 is used for upstream timeouts and for streams that finish without
	// usable output. Both mean the selected provider model was unavailable for
	// this request, so they must contribute to availability and auto-delisting
	// even when the synthetic error identifier is otherwise ignored.
	if err.StatusCode == 524 {
		return true
	}
	if isDoRequestFailedError(err) {
		return false
	}
	if isProviderAvailabilityIgnoredIdentifier(string(err.errorCode)) {
		return false
	}

	if oaiErr, ok := err.RelayError.(OpenAIError); ok {
		if isProviderAvailabilityIgnoredIdentifier(oaiErr.Type) {
			return false
		}
		if oaiErr.Code != nil && isProviderAvailabilityIgnoredIdentifier(fmt.Sprintf("%v", oaiErr.Code)) {
			return false
		}
		if isCapacityOrOverloadMessage(oaiErr.Message) {
			return true
		}
	}

	if claudeErr, ok := err.RelayError.(ClaudeError); ok {
		if isProviderAvailabilityIgnoredIdentifier(claudeErr.Type) {
			return false
		}
		if isCapacityOrOverloadMessage(claudeErr.Message) {
			return true
		}
	}

	switch err.StatusCode {
	case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests:
		return true
	}
	if err.StatusCode >= 500 && err.StatusCode < 600 {
		return true
	}

	if isProviderAvailabilityFailureIdentifier(string(err.errorCode)) {
		return true
	}
	if oaiErr, ok := err.RelayError.(OpenAIError); ok {
		if isProviderAvailabilityFailureIdentifier(oaiErr.Type) {
			return true
		}
		if oaiErr.Code != nil && isProviderAvailabilityFailureIdentifier(fmt.Sprintf("%v", oaiErr.Code)) {
			return true
		}
	}
	if claudeErr, ok := err.RelayError.(ClaudeError); ok {
		if isProviderAvailabilityFailureIdentifier(claudeErr.Type) {
			return true
		}
	}

	return false
}

// IsProviderFailureReviewCandidate is intentionally broader than
// IsProviderAvailabilityFailure. Provider-side errors that are not yet
// classifiable can still be sampled for AI attribution, while user-controlled
// request errors and local request-construction errors stay out of the sample.
func IsProviderFailureReviewCandidate(err *NewAPIError) bool {
	if err == nil || (err.StatusCode >= http.StatusOK && err.StatusCode < http.StatusMultipleChoices) || err.StatusCode == 499 {
		return false
	}
	if IsUserRequestError(err) {
		return false
	}
	// Generic request-execution failures are often caused by a request flood,
	// an edge proxy, or local transport pressure rather than the merchant. Keep
	// them out of merchant attribution, while preserving 524 as an explicit
	// upstream timeout signal.
	if err.StatusCode != 524 && isDoRequestFailedError(err) {
		return false
	}
	if isUserContentPolicyMessage(err.Error()) || isProviderFailureReviewIgnoredIdentifier(string(err.errorCode)) {
		return false
	}
	if oaiErr, ok := err.RelayError.(OpenAIError); ok {
		if isUserContentPolicyMessage(oaiErr.Message) || isProviderFailureReviewIgnoredIdentifier(oaiErr.Type) {
			return false
		}
		if oaiErr.Code != nil && isProviderFailureReviewIgnoredIdentifier(fmt.Sprintf("%v", oaiErr.Code)) {
			return false
		}
	}
	if claudeErr, ok := err.RelayError.(ClaudeError); ok {
		if isUserContentPolicyMessage(claudeErr.Message) || isProviderFailureReviewIgnoredIdentifier(claudeErr.Type) {
			return false
		}
	}
	return true
}

func ErrOptionWithSkipRetry() NewAPIErrorOptions {
	return func(e *NewAPIError) {
		e.skipRetry = true
	}
}

func ErrOptionWithNoRecordErrorLog() NewAPIErrorOptions {
	return func(e *NewAPIError) {
		e.recordErrorLog = common.GetPointer(false)
	}
}

func ErrOptionWithHideErrMsg(replaceStr string) NewAPIErrorOptions {
	return func(e *NewAPIError) {
		if common.DebugEnabled {
			fmt.Printf("ErrOptionWithHideErrMsg: %s, origin error: %s", replaceStr, e.Err)
		}
		e.Err = errors.New(replaceStr)
	}
}

func IsRecordErrorLog(e *NewAPIError) bool {
	if e == nil {
		return false
	}
	if e.recordErrorLog == nil {
		// default to true if not set
		return true
	}
	return *e.recordErrorLog
}
