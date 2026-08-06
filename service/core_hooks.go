package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/types"
	"github.com/gin-gonic/gin"
)

var ErrBillingHookNotConfigured = errors.New("billing hook is not part of Coresubrouter")

// PreWssConsumeQuota is a deliberate integration boundary. The private app
// injects its billing implementation; this repository fails closed.
func PreWssConsumeQuota(_ *gin.Context, _ *relaycommon.RelayInfo, _ *dto.RealtimeUsage) error {
	return ErrBillingHookNotConfigured
}

const streamClosedAfterPartialStatus = 499

func BuildStreamFirstEventTimeoutError(_ *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	if info == nil || !info.StreamFirstEventTimedOut {
		return nil
	}
	return types.WithOpenAIError(types.OpenAIError{
		Message: "upstream first stream event timeout",
		Type:    string(types.ErrorCodeEmptyResponse),
		Code:    types.ErrorCodeEmptyResponse,
	}, 524)
}

func BuildIncompleteStreamError(c *gin.Context, info *relaycommon.RelayInfo, hasUsableOutput bool, message string) *types.NewAPIError {
	if info == nil || !info.IsStream {
		return nil
	}
	if pollutionErr := buildCoreStreamPollutionError(c, info); pollutionErr != nil {
		return pollutionErr
	}
	if info.StreamClientDisconnected || (c != nil && c.Request != nil && c.Request.Context().Err() != nil) {
		return nil
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "upstream stream disconnected before completion"
	}
	if info.StreamUpstreamError != nil {
		message = fmt.Sprintf("%s: %v", message, info.StreamUpstreamError)
	}
	if !hasUsableOutput {
		return types.WithOpenAIError(types.OpenAIError{
			Message: message,
			Type:    string(types.ErrorCodeEmptyResponse),
			Code:    types.ErrorCodeEmptyResponse,
		}, 524)
	}
	return types.WithOpenAIError(types.OpenAIError{
		Message: message,
		Type:    string(types.ErrorCodeIncompleteStream),
		Code:    types.ErrorCodeIncompleteStream,
	}, streamClosedAfterPartialStatus, types.ErrOptionWithSkipRetry())
}

func BuildStreamUpstreamReadError(c *gin.Context, info *relaycommon.RelayInfo, hasUsableOutput bool) *types.NewAPIError {
	if info == nil || info.StreamUpstreamError == nil {
		return nil
	}
	return BuildIncompleteStreamError(c, info, hasUsableOutput, "upstream stream read failed before completion")
}

func BuildStreamResponsePollutionError(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	return buildCoreStreamPollutionError(c, info)
}

func buildCoreStreamPollutionError(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	if !IsResponsePollutionDetected(c) {
		return nil
	}
	statusCode := http.StatusBadGateway
	var options []types.NewAPIErrorOptions
	if info != nil && info.HasSendResponse() {
		statusCode = streamClosedAfterPartialStatus
		options = append(options, types.ErrOptionWithSkipRetry())
	}
	return BuildResponsePollutionError(c, statusCode, options...)
}

func BuildSubrouterResponsesStreamRetryError(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.Usage) *types.NewAPIError {
	if c == nil || info == nil || info.TokenGroup != "subrouter" || !info.IsStream || info.RelayMode != relayconstant.RelayModeResponses {
		return nil
	}
	return buildMissingStreamEvidenceError(c, info, usage, "responses")
}

func BuildSubrouterClaudeStreamRetryError(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.Usage) *types.NewAPIError {
	if c == nil || info == nil || info.TokenGroup != "subrouter" || !info.IsStream || info.RelayFormat != types.RelayFormatClaude {
		return nil
	}
	return buildMissingStreamEvidenceError(c, info, usage, "claude")
}

func buildMissingStreamEvidenceError(c *gin.Context, info *relaycommon.RelayInfo, usage *dto.Usage, protocol string) *types.NewAPIError {
	if info.StreamClientDisconnected {
		return nil
	}
	if hasOutput, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); ok && !hasOutput {
		return types.WithOpenAIError(types.OpenAIError{
			Message: protocol + " stream finished without usable output",
			Type:    string(types.ErrorCodeEmptyResponse),
			Code:    types.ErrorCodeEmptyResponse,
		}, 524)
	}
	if UsageTotalTokens(usage) == 0 {
		return types.WithOpenAIError(types.OpenAIError{
			Message: protocol + " stream finished without usage tokens",
			Type:    string(types.ErrorCodeEmptyResponse),
			Code:    types.ErrorCodeEmptyResponse,
		}, 524)
	}
	return nil
}

func UsageTotalTokens(usage *dto.Usage) int {
	if usage == nil {
		return 0
	}
	if usage.TotalTokens > 0 {
		return usage.TotalTokens
	}
	return usage.PromptTokens + usage.CompletionTokens
}

// ParseUsageCostUSD accepts the scalar representations used by provider
// responses without pulling the private settlement implementation into core.
func ParseUsageCostUSD(value any) (float64, bool) {
	var cost float64
	var err error
	switch typed := value.(type) {
	case float64:
		cost = typed
	case float32:
		cost = float64(typed)
	case int:
		cost = float64(typed)
	case int64:
		cost = float64(typed)
	case uint64:
		cost = float64(typed)
	case json.Number:
		cost, err = typed.Float64()
	case string:
		cost, err = strconv.ParseFloat(strings.TrimSpace(typed), 64)
	case json.RawMessage:
		cost, err = strconv.ParseFloat(strings.Trim(strings.TrimSpace(string(typed)), `"`), 64)
	default:
		return 0, false
	}
	if err != nil || cost <= 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
		return 0, false
	}
	return cost, true
}

func ExtractSubrouterResponsesAssistantText(response *dto.OpenAIResponsesResponse) (string, bool) {
	if response == nil || len(response.Output) == 0 {
		return "", false
	}
	var builder strings.Builder
	for _, output := range response.Output {
		if output.Type != "message" {
			return "", false
		}
		role := strings.TrimSpace(strings.ToLower(output.Role))
		if role != "" && role != "assistant" {
			return "", false
		}
		for _, content := range output.Content {
			if content.Type != "" && content.Type != "output_text" {
				return "", false
			}
			builder.WriteString(content.Text)
		}
	}
	text := builder.String()
	return text, strings.TrimSpace(text) != ""
}

// RecordSubrouterResponsesTextContext belongs to the host application's
// persistence layer. Keeping the hook as a no-op makes protocol adaptors
// testable without publishing provider affinity or customer context data.
func RecordSubrouterResponsesTextContext(_ *gin.Context, _ *relaycommon.RelayInfo, _ string, _ string) {
}
