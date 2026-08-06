package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/setting"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

const (
	maxResponsePollutionScanTextBytes = 256 * 1024
	maxResponsePollutionWindowBytes   = 4096
)

var responsePollutionGroupNumberRe = regexp.MustCompile(`(?i)(通知群|qq群|q群|群号|加群|进群|交流群|联系群|官方群)[^\d]{0,16}\d{6,12}`)

func CheckResponsePollutionPayload(data []byte) (bool, []string) {
	if len(data) == 0 {
		return false, nil
	}
	return CheckResponsePollutionText(ResponsePollutionScanText(data))
}

func CheckResponsePollutionText(text string) (bool, []string) {
	if !setting.ShouldCheckResponsePollution() || strings.TrimSpace(text) == "" {
		return false, nil
	}

	normalized := normalizeResponsePollutionText(text)
	matches := make([]string, 0, 2)
	hasPublicTokenTerm := strings.Contains(normalized, "公益token") ||
		strings.Contains(normalized, "公益key") ||
		strings.Contains(normalized, "公益apikey") ||
		strings.Contains(normalized, "公益令牌") ||
		strings.Contains(normalized, "免费token") ||
		strings.Contains(normalized, "免费key") ||
		strings.Contains(normalized, "共享token") ||
		strings.Contains(normalized, "共享key")
	hasGroupInvite := responsePollutionGroupNumberRe.MatchString(text) ||
		strings.Contains(normalized, "通知群") ||
		strings.Contains(normalized, "qq群") ||
		strings.Contains(normalized, "群号")

	if hasPublicTokenTerm && hasGroupInvite {
		matches = append(matches, "public_token_group_ad")
	}
	if strings.Contains(normalized, "服务器有点卡") && (hasPublicTokenTerm || hasGroupInvite) {
		matches = append(matches, "known_ad_injection_phrase")
	}
	if len(matches) == 0 {
		return false, nil
	}
	return true, uniqueStrings(matches)
}

func ResponsePollutionScanText(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	var value any
	if err := json.Unmarshal(data, &value); err == nil {
		var builder strings.Builder
		remaining := maxResponsePollutionScanTextBytes
		appendJSONStringsForPollutionScan(value, &builder, &remaining)
		if builder.Len() > 0 {
			return builder.String()
		}
	}

	if len(data) > maxResponsePollutionScanTextBytes {
		data = data[:maxResponsePollutionScanTextBytes]
	}
	return string(data)
}

func AppendResponsePollutionScanWindow(window string, text string) string {
	if text == "" {
		return window
	}
	if window != "" {
		window += " "
	}
	window += text
	if len(window) <= maxResponsePollutionWindowBytes {
		return window
	}
	return window[len(window)-maxResponsePollutionWindowBytes:]
}

func MarkResponsePollutionDetected(c *gin.Context, matches []string) {
	if c == nil {
		return
	}
	common.SetContextKey(c, constant.ContextKeyResponsePollutionDetected, true)
	common.SetContextKey(c, constant.ContextKeyResponsePollutionMatches, uniqueStrings(matches))
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
}

func IsResponsePollutionDetected(c *gin.Context) bool {
	if c == nil {
		return false
	}
	return common.GetContextKeyBool(c, constant.ContextKeyResponsePollutionDetected)
}

func ResponsePollutionMatches(c *gin.Context) []string {
	if c == nil {
		return nil
	}
	matches, _ := common.GetContextKeyType[[]string](c, constant.ContextKeyResponsePollutionMatches)
	return matches
}

func NewResponsePollutionError(matches []string, statusCode int, ops ...types.NewAPIErrorOptions) *types.NewAPIError {
	message := "upstream response blocked because it contained suspected injection or advertising content"
	matches = uniqueStrings(matches)
	if len(matches) > 0 {
		message += ": " + strings.Join(matches, ", ")
	}
	return types.NewOpenAIError(errors.New(message), types.ErrorCodeResponsePolluted, statusCode, ops...)
}

func BuildResponsePollutionError(c *gin.Context, statusCode int, ops ...types.NewAPIErrorOptions) *types.NewAPIError {
	if !IsResponsePollutionDetected(c) {
		return nil
	}
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
	if statusCode <= 0 {
		statusCode = http.StatusBadGateway
	}
	return NewResponsePollutionError(ResponsePollutionMatches(c), statusCode, ops...)
}

func CheckResponsePollutionStreamChunk(c *gin.Context, window *string, data string) *types.NewAPIError {
	if window == nil {
		return nil
	}
	*window = AppendResponsePollutionScanWindow(
		*window,
		ResponsePollutionScanText(common.StringToByteSlice(data)),
	)
	if ok, matches := CheckResponsePollutionText(*window); ok {
		MarkResponsePollutionDetected(c, matches)
		return NewResponsePollutionError(matches, http.StatusBadGateway)
	}
	return nil
}

func normalizeResponsePollutionText(text string) string {
	text = strings.ToLower(text)
	replacer := strings.NewReplacer(
		" ", "",
		"\n", "",
		"\r", "",
		"\t", "",
		"　", "",
		"-", "",
		"_", "",
	)
	return replacer.Replace(text)
}

func appendJSONStringsForPollutionScan(value any, builder *strings.Builder, remaining *int) {
	if remaining == nil || *remaining <= 0 || builder == nil {
		return
	}
	switch v := value.(type) {
	case string:
		if v == "" {
			return
		}
		if builder.Len() > 0 && *remaining > 0 {
			builder.WriteByte(' ')
			*remaining -= 1
		}
		if len(v) > *remaining {
			v = v[:*remaining]
		}
		builder.WriteString(v)
		*remaining -= len(v)
	case []any:
		for _, item := range v {
			appendJSONStringsForPollutionScan(item, builder, remaining)
			if *remaining <= 0 {
				return
			}
		}
	case map[string]any:
		for _, item := range v {
			appendJSONStringsForPollutionScan(item, builder, remaining)
			if *remaining <= 0 {
				return
			}
		}
	}
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
