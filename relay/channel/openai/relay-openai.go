package openai

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/logger"
	"github.com/abingyyds/Coresubrouter/relay/channel/openrouter"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/common_handler"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/relay/helper"
	"github.com/abingyyds/Coresubrouter/service"

	"github.com/abingyyds/Coresubrouter/types"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func sendStreamData(c *gin.Context, info *relaycommon.RelayInfo, data string, forceFormat bool, thinkToContent bool) error {
	return common_handler.SendOpenAIStreamData(c, info, data, forceFormat, thinkToContent)
}

func OaiStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid response or response body")
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	model := info.UpstreamModelName
	var responseId string
	var createAt int64 = 0
	var systemFingerprint string
	var containStreamUsage bool
	var responseTextBuilder strings.Builder
	var toolCount int
	var usage = &dto.Usage{}
	var streamItems []string // store stream items
	var lastStreamData string
	var secondLastStreamData string // 存储倒数第二个stream data，用于音频模型

	// 检查是否为音频模型
	isAudioModel := strings.Contains(strings.ToLower(model), "audio")

	helper.StreamScannerHandler(c, resp, info, func(data string) bool {
		if lastStreamData != "" {
			err := common_handler.HandleStreamFormat(c, info, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent)
			if err != nil {
				common.SysLog("error handling stream format: " + err.Error())
			}
		}
		if len(data) > 0 {
			// 对音频模型，保存倒数第二个stream data
			if isAudioModel && lastStreamData != "" {
				secondLastStreamData = lastStreamData
			}

			lastStreamData = data
			streamItems = append(streamItems, data)
		}
		return true
	})
	if streamErr := service.BuildStreamFirstEventTimeoutError(c, info); streamErr != nil {
		return nil, streamErr
	}

	streamItems = filterUsableStreamItems(streamItems)
	hasUsableOutput := HasUsableChatCompletionStreamOutput(streamItems)
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, hasUsableOutput)
	lastStreamData = resolveLastUsableStreamData(lastStreamData, streamItems)
	streamFinished := false
	if lastStreamData != "" {
		var streamResponse dto.ChatCompletionsStreamResponse
		if err := common.Unmarshal(common.StringToByteSlice(lastStreamData), &streamResponse); err == nil {
			streamFinished = streamResponse.IsFinished()
		}
	}
	if streamFinished {
		info.StreamCompleted = true
	}
	if !streamFinished && !info.StreamSawDone {
		if streamErr := service.BuildStreamUpstreamReadError(c, info, hasUsableOutput); streamErr != nil {
			return nil, streamErr
		}
		if streamErr := service.BuildIncompleteStreamError(c, info, hasUsableOutput, "chat completions stream ended before finish_reason"); streamErr != nil {
			return nil, streamErr
		}
	}

	// 对音频模型，从倒数第二个stream data中提取usage信息
	if isAudioModel && secondLastStreamData != "" {
		var streamResp struct {
			Usage *dto.Usage `json:"usage"`
		}
		err := common.Unmarshal([]byte(secondLastStreamData), &streamResp)
		if err == nil && streamResp.Usage != nil && service.ValidUsage(streamResp.Usage) {
			usage = streamResp.Usage
			containStreamUsage = true

			if common.DebugEnabled {
				logger.LogDebug(c, fmt.Sprintf("Audio model usage extracted from second last SSE: PromptTokens=%d, CompletionTokens=%d, TotalTokens=%d, InputTokens=%d, OutputTokens=%d",
					usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens,
					usage.InputTokens, usage.OutputTokens))
			}
		}
	}

	// 处理最后的响应
	shouldSendLastResp := true
	if lastStreamData == "" {
		shouldSendLastResp = false
	} else if err := handleLastResponse(lastStreamData, &responseId, &createAt, &systemFingerprint, &model, &usage,
		&containStreamUsage, info, &shouldSendLastResp); err != nil {
		logger.LogError(c, fmt.Sprintf("error handling last response: %s, lastStreamData: [%s]", err.Error(), lastStreamData))
	}

	if info.RelayFormat == types.RelayFormatOpenAI {
		if shouldSendLastResp {
			_ = sendStreamData(c, info, lastStreamData, info.ChannelSetting.ForceFormat, info.ChannelSetting.ThinkingToContent)
		}
	}

	// 处理token计算
	if err := processTokens(info.RelayMode, streamItems, &responseTextBuilder, &toolCount); err != nil {
		logger.LogError(c, "error processing tokens: "+err.Error())
	}

	if !containStreamUsage {
		usage = service.ResponseText2Usage(c, responseTextBuilder.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		usage.CompletionTokens += toolCount * 7
	}

	applyUsagePostProcessing(info, usage, common.StringToByteSlice(lastStreamData))
	if service.UsageTotalTokens(usage) > 0 {
		info.StreamBillableUsage = true
	}

	common_handler.HandleFinalResponse(c, info, lastStreamData, responseId, createAt, model, systemFingerprint, usage, containStreamUsage)

	return usage, nil
}

func OpenaiHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	var simpleResponse dto.OpenAITextResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}
	if common.DebugEnabled {
		println("upstream response body:", common.LocalLogPreview(string(responseBody)))
	}
	// Unmarshal to simpleResponse
	if info.ChannelType == constant.ChannelTypeOpenRouter && info.ChannelOtherSettings.IsOpenRouterEnterprise() {
		// 尝试解析为 openrouter enterprise
		var enterpriseResponse openrouter.OpenRouterEnterpriseResponse
		err = common.Unmarshal(responseBody, &enterpriseResponse)
		if err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
		if enterpriseResponse.Success {
			responseBody = enterpriseResponse.Data
		} else {
			logger.LogError(c, fmt.Sprintf("openrouter enterprise response success=false, data: %s", enterpriseResponse.Data))
			return nil, types.NewOpenAIError(fmt.Errorf("openrouter response success=false"), types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
	}

	err = common.Unmarshal(responseBody, &simpleResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if oaiError := simpleResponse.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}
	hasUsableOutput := HasUsableChatCompletionOutput(&simpleResponse, responseBody)
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, hasUsableOutput)

	if !hasUsableOutput && simpleResponse.Usage.CompletionTokens == 0 {
		return &simpleResponse.Usage, types.NewOpenAIError(fmt.Errorf("empty response from upstream (no usable output)"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
	}

	for _, choice := range simpleResponse.Choices {
		if choice.FinishReason == constant.FinishReasonContentFilter {
			common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "openai_finish_reason=content_filter")
			break
		}
	}

	forceFormat := false
	if info.ChannelSetting.ForceFormat {
		forceFormat = true
	}

	usageModified := false
	if simpleResponse.Usage.PromptTokens == 0 {
		upstreamCost := simpleResponse.Usage.Cost
		completionTokens := simpleResponse.Usage.CompletionTokens
		if completionTokens == 0 {
			for _, choice := range simpleResponse.Choices {
				textContent := choice.Message.StringContent() + choice.Message.GetReasoningContent()
				for _, tool := range choice.Message.ParseToolCalls() {
					textContent += tool.Function.Name + tool.Function.Arguments
				}
				ctkm := service.CountTextToken(textContent, info.UpstreamModelName)
				completionTokens += ctkm
			}
		}
		simpleResponse.Usage = dto.Usage{
			PromptTokens:     info.GetEstimatePromptTokens(),
			CompletionTokens: completionTokens,
			TotalTokens:      info.GetEstimatePromptTokens() + completionTokens,
			Cost:             upstreamCost,
		}
		usageModified = true
	}

	applyUsagePostProcessing(info, &simpleResponse.Usage, responseBody)

	switch info.RelayFormat {
	case types.RelayFormatOpenAI:
		if usageModified {
			var bodyMap map[string]interface{}
			err = common.Unmarshal(responseBody, &bodyMap)
			if err != nil {
				return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			}
			bodyMap["usage"] = simpleResponse.Usage
			responseBody, _ = common.Marshal(bodyMap)
		}
		if forceFormat {
			responseBody, err = common.Marshal(simpleResponse)
			if err != nil {
				return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
			}
		} else {
			break
		}
	case types.RelayFormatClaude:
		claudeResp := service.ResponseOpenAI2Claude(&simpleResponse, info)
		claudeRespStr, err := common.Marshal(claudeResp)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = claudeRespStr
	case types.RelayFormatGemini:
		geminiResp := service.ResponseOpenAI2Gemini(&simpleResponse, info)
		geminiRespStr, err := common.Marshal(geminiResp)
		if err != nil {
			return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
		}
		responseBody = geminiRespStr
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)

	return &simpleResponse.Usage, nil
}

func streamTTSResponse(c *gin.Context, resp *http.Response) {
	c.Writer.WriteHeaderNow()

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		logger.LogWarn(c, "streaming not supported")
		_, err := io.Copy(c.Writer, resp.Body)
		if err != nil {
			logger.LogWarn(c, err.Error())
		}
		return
	}

	buffer := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buffer)
		//logger.LogInfo(c, fmt.Sprintf("streamTTSResponse read %d bytes", n))
		if n > 0 {
			if _, writeErr := c.Writer.Write(buffer[:n]); writeErr != nil {
				logger.LogError(c, writeErr.Error())
				break
			}
			flusher.Flush()
		}
		if err != nil {
			if err != io.EOF {
				logger.LogError(c, err.Error())
			}
			break
		}
	}
}

func OpenaiRealtimeHandler(c *gin.Context, info *relaycommon.RelayInfo) (*types.NewAPIError, *dto.RealtimeUsage) {
	if info == nil || info.ClientWs == nil || info.TargetWs == nil {
		return types.NewError(fmt.Errorf("invalid websocket connection"), types.ErrorCodeBadResponse), nil
	}

	info.IsStream = true
	info.BillingSettlementFailed = false
	common.SetContextKey(c, constant.ContextKeyRequestIsStream, true)
	clientConn := info.ClientWs
	targetConn := info.TargetWs

	clientClosed := make(chan struct{})
	targetClosed := make(chan struct{})
	sendChan := make(chan []byte, 100)
	receiveChan := make(chan []byte, 100)
	errChan := make(chan error, 2)

	usage := &dto.RealtimeUsage{}
	localUsage := &dto.RealtimeUsage{}
	sumUsage := &dto.RealtimeUsage{}

	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				errChan <- fmt.Errorf("panic in client reader: %v", r)
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := clientConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						errChan <- fmt.Errorf("error reading from client: %v", err)
					}
					close(clientClosed)
					return
				}

				realtimeEvent := &dto.RealtimeEvent{}
				err = common.Unmarshal(message, realtimeEvent)
				if err != nil {
					errChan <- fmt.Errorf("error unmarshalling message: %v", err)
					return
				}

				if realtimeEvent.Type == dto.RealtimeEventTypeSessionUpdate {
					if realtimeEvent.Session != nil {
						if realtimeEvent.Session.Tools != nil {
							info.RealtimeTools = realtimeEvent.Session.Tools
						}
					}
				}

				textToken, audioToken, err := service.CountTokenRealtime(info, *realtimeEvent, info.UpstreamModelName)
				if err != nil {
					errChan <- fmt.Errorf("error counting text token: %v", err)
					return
				}
				logger.LogInfo(c, fmt.Sprintf("type: %s, textToken: %d, audioToken: %d", realtimeEvent.Type, textToken, audioToken))
				localUsage.TotalTokens += textToken + audioToken
				localUsage.InputTokens += textToken + audioToken
				localUsage.InputTokenDetails.TextTokens += textToken
				localUsage.InputTokenDetails.AudioTokens += audioToken

				err = helper.WssString(c, targetConn, string(message))
				if err != nil {
					errChan <- fmt.Errorf("error writing to target: %v", err)
					return
				}

				select {
				case sendChan <- message:
				default:
				}
			}
		}
	})

	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				errChan <- fmt.Errorf("panic in target reader: %v", r)
			}
		}()
		for {
			select {
			case <-c.Done():
				return
			default:
				_, message, err := targetConn.ReadMessage()
				if err != nil {
					if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
						errChan <- fmt.Errorf("error reading from target: %v", err)
					}
					close(targetClosed)
					return
				}
				info.SetFirstResponseTime()
				realtimeEvent := &dto.RealtimeEvent{}
				err = common.Unmarshal(message, realtimeEvent)
				if err != nil {
					errChan <- fmt.Errorf("error unmarshalling message: %v", err)
					return
				}

				if realtimeEvent.Type == dto.RealtimeEventTypeResponseDone {
					realtimeUsage := realtimeEvent.Response.Usage
					if realtimeUsage != nil {
						usage.TotalTokens += realtimeUsage.TotalTokens
						usage.InputTokens += realtimeUsage.InputTokens
						usage.OutputTokens += realtimeUsage.OutputTokens
						usage.InputTokenDetails.AudioTokens += realtimeUsage.InputTokenDetails.AudioTokens
						usage.InputTokenDetails.CachedTokens += realtimeUsage.InputTokenDetails.CachedTokens
						usage.InputTokenDetails.TextTokens += realtimeUsage.InputTokenDetails.TextTokens
						usage.OutputTokenDetails.AudioTokens += realtimeUsage.OutputTokenDetails.AudioTokens
						usage.OutputTokenDetails.TextTokens += realtimeUsage.OutputTokenDetails.TextTokens
						err := preConsumeUsage(c, info, usage, sumUsage)
						if err != nil {
							errChan <- fmt.Errorf("error consume usage: %v", err)
							return
						}
						// 本次计费完成，清除
						usage = &dto.RealtimeUsage{}

						localUsage = &dto.RealtimeUsage{}
					} else {
						textToken, audioToken, err := service.CountTokenRealtime(info, *realtimeEvent, info.UpstreamModelName)
						if err != nil {
							errChan <- fmt.Errorf("error counting text token: %v", err)
							return
						}
						logger.LogInfo(c, fmt.Sprintf("type: %s, textToken: %d, audioToken: %d", realtimeEvent.Type, textToken, audioToken))
						localUsage.TotalTokens += textToken + audioToken
						info.IsFirstRequest = false
						localUsage.InputTokens += textToken + audioToken
						localUsage.InputTokenDetails.TextTokens += textToken
						localUsage.InputTokenDetails.AudioTokens += audioToken
						err = preConsumeUsage(c, info, localUsage, sumUsage)
						if err != nil {
							errChan <- fmt.Errorf("error consume usage: %v", err)
							return
						}
						// 本次计费完成，清除
						localUsage = &dto.RealtimeUsage{}
						// print now usage
					}
					logger.LogInfo(c, fmt.Sprintf("realtime streaming sumUsage: %v", sumUsage))
					logger.LogInfo(c, fmt.Sprintf("realtime streaming localUsage: %v", localUsage))
					logger.LogInfo(c, fmt.Sprintf("realtime streaming localUsage: %v", localUsage))

				} else if realtimeEvent.Type == dto.RealtimeEventTypeSessionUpdated || realtimeEvent.Type == dto.RealtimeEventTypeSessionCreated {
					realtimeSession := realtimeEvent.Session
					if realtimeSession != nil {
						// update audio format
						info.InputAudioFormat = common.GetStringIfEmpty(realtimeSession.InputAudioFormat, info.InputAudioFormat)
						info.OutputAudioFormat = common.GetStringIfEmpty(realtimeSession.OutputAudioFormat, info.OutputAudioFormat)
					}
				} else {
					textToken, audioToken, err := service.CountTokenRealtime(info, *realtimeEvent, info.UpstreamModelName)
					if err != nil {
						errChan <- fmt.Errorf("error counting text token: %v", err)
						return
					}
					logger.LogInfo(c, fmt.Sprintf("type: %s, textToken: %d, audioToken: %d", realtimeEvent.Type, textToken, audioToken))
					localUsage.TotalTokens += textToken + audioToken
					localUsage.OutputTokens += textToken + audioToken
					localUsage.OutputTokenDetails.TextTokens += textToken
					localUsage.OutputTokenDetails.AudioTokens += audioToken
				}

				err = helper.WssString(c, clientConn, string(message))
				if err != nil {
					errChan <- fmt.Errorf("error writing to client: %v", err)
					return
				}

				select {
				case receiveChan <- message:
				default:
				}
			}
		}
	})

	select {
	case <-clientClosed:
	case <-targetClosed:
	case err := <-errChan:
		//return service.OpenAIErrorWrapper(err, "realtime_error", http.StatusInternalServerError), nil
		logger.LogError(c, "realtime error: "+err.Error())
	case <-c.Done():
	}

	if usage.TotalTokens != 0 {
		if err := preConsumeUsage(c, info, usage, sumUsage); err != nil {
			info.BillingSettlementFailed = true
			return types.NewErrorWithStatusCode(err, types.ErrorCodeUpdateDataError, http.StatusInternalServerError, types.ErrOptionWithSkipRetry()), sumUsage
		}
	}

	if localUsage.TotalTokens != 0 {
		if err := preConsumeUsage(c, info, localUsage, sumUsage); err != nil {
			info.BillingSettlementFailed = true
			return types.NewErrorWithStatusCode(err, types.ErrorCodeUpdateDataError, http.StatusInternalServerError, types.ErrOptionWithSkipRetry()), sumUsage
		}
	}

	// check usage total tokens, if 0, use local usage

	return nil, sumUsage
}

func preConsumeUsage(ctx *gin.Context, info *relaycommon.RelayInfo, usage *dto.RealtimeUsage, totalUsage *dto.RealtimeUsage) error {
	if usage == nil || totalUsage == nil {
		return fmt.Errorf("invalid usage pointer")
	}

	totalUsage.TotalTokens += usage.TotalTokens
	totalUsage.InputTokens += usage.InputTokens
	totalUsage.OutputTokens += usage.OutputTokens
	totalUsage.InputTokenDetails.CachedTokens += usage.InputTokenDetails.CachedTokens
	totalUsage.InputTokenDetails.TextTokens += usage.InputTokenDetails.TextTokens
	totalUsage.InputTokenDetails.AudioTokens += usage.InputTokenDetails.AudioTokens
	totalUsage.OutputTokenDetails.TextTokens += usage.OutputTokenDetails.TextTokens
	totalUsage.OutputTokenDetails.AudioTokens += usage.OutputTokenDetails.AudioTokens
	// clear usage
	err := service.PreWssConsumeQuota(ctx, info, usage)
	return err
}

func OpenaiHandlerWithUsage(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var usageResp dto.SimpleResponse
	err = common.Unmarshal(responseBody, &usageResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if oaiError := usageResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	if info != nil && (info.RelayMode == relayconstant.RelayModeImagesGenerations || info.RelayMode == relayconstant.RelayModeImagesEdits) {
		var imageResponse dto.ImageResponse
		if err := common.Unmarshal(responseBody, &imageResponse); err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
		}
		if !imageResponse.HasUsableOutput() {
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
			return nil, types.NewOpenAIError(fmt.Errorf("empty image response from upstream (no usable image output)"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
		}
		if requiresInlineGPTImageResult(info) && !imageResponse.HasUsableBase64Output() {
			// Some merchants return url-only or data-URI results for gpt-image
			// models. Repair the payload into inline b64_json before failing.
			if repairErr := service.EnsureInlineBase64ImageResults(&imageResponse); repairErr != nil {
				logger.LogError(c, fmt.Sprintf("failed to repair gpt-image result into inline b64_json: %s", repairErr.Error()))
				common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
				return nil, types.NewOpenAIError(
					fmt.Errorf("GPT Image response did not contain a valid b64_json result: %w", repairErr),
					types.ErrorCodeEmptyResponse,
					http.StatusBadGateway,
					types.ErrOptionWithSkipRetry(),
				)
			}
			rewritten, rewriteErr := rewriteImageResponseData(responseBody, imageResponse.Data)
			if rewriteErr != nil {
				common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
				return nil, types.NewOpenAIError(rewriteErr, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			}
			responseBody = rewritten
		}
		if isGPTImage24KRelayInfo(info) {
			if err := service.ValidateGPTImage24KResult(&imageResponse); err != nil {
				common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
				return nil, types.NewOpenAIError(fmt.Errorf("invalid gpt-image-2-4k result: %w", err), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
			}
		}
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, true)
		updateOpenAIImageCount(info, int64(len(imageResponse.Data)))
	}

	// 写入新的 response body
	if writeErr := service.IOCopyBytesGracefullyWithError(c, resp, responseBody); writeErr != nil {
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, writeErr
	}

	normalizeOpenAIUsage(&usageResp.Usage)
	applyUsagePostProcessing(info, &usageResp.Usage, responseBody)
	return &usageResp.Usage, nil
}

func updateOpenAIImageCount(info *relaycommon.RelayInfo, count int64) {
	if info == nil || !info.PriceData.UsePrice || count <= 0 || count > int64(dto.MaxImageN) {
		return
	}
	info.PriceData.AddOtherRatio("n", float64(count))
}

func normalizeOpenAIUsage(usage *dto.Usage) {
	if usage == nil {
		return
	}
	if usage.InputTokens != 0 {
		usage.PromptTokens = usage.InputTokens
	}
	if usage.OutputTokens != 0 {
		usage.CompletionTokens = usage.OutputTokens
	}
	if usage.InputTokensDetails != nil {
		usage.PromptTokensDetails.CachedTokens = usage.InputTokensDetails.CachedTokens
		usage.PromptTokensDetails.CachedCreationTokens = usage.InputTokensDetails.CachedCreationTokens
		usage.PromptTokensDetails.CacheWriteTokens = usage.InputTokensDetails.CacheWriteTokens
		usage.PromptTokensDetails.ImageTokens = usage.InputTokensDetails.ImageTokens
		usage.PromptTokensDetails.TextTokens = usage.InputTokensDetails.TextTokens
		usage.PromptTokensDetails.AudioTokens = usage.InputTokensDetails.AudioTokens
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
}

func OpenaiImageStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		logger.LogError(c, "invalid image stream response")
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return OpenaiHandlerWithUsage(c, info, resp)
	}
	if !strings.Contains(contentType, "text/event-stream") {
		return OpenaiImageJSONAsStreamHandler(c, info, resp)
	}
	defer service.CloseResponseBodyGracefully(resp)

	usage := &dto.Usage{}
	var lastStreamData []byte
	hasUsableOutput := false
	completedImageEvents := 0
	validCompletedImageEvents := 0
	var completedImages int64
	currentEvent := ""
	var readErr error

	helper.SetEventStreamHeaders(c)
	reader := bufio.NewReader(resp.Body)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			readErr = err
			if len(line) == 0 {
				break
			}
		}

		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "[DONE]" {
				if info != nil {
					info.StreamSawDone = true
					info.StreamCompleted = true
				}
			} else if data != "" {
				if info != nil {
					info.SetFirstResponseTime()
					info.ReceivedResponseCount++
				}
				lastStreamData = common.StringToByteSlice(data)
				var eventPayload struct {
					Type string `json:"type"`
				}
				_ = common.Unmarshal(lastStreamData, &eventPayload)
				completedImageEvent := eventPayload.Type == "image_generation.completed" || eventPayload.Type == "image_edit.completed"
				if completedImageEvent {
					completedImages++
					completedImageEvents++
				}
				if imageStreamDataHasUsableOutput(lastStreamData) {
					hasUsableOutput = true
				}
				if completedImageEvent && imageStreamDataHasUsableBase64Output(lastStreamData) {
					validCompletedImageEvents++
				}
				if isOpenAIImageStreamErrorEvent(currentEvent, lastStreamData) && info != nil {
					info.StreamUpstreamError = fmt.Errorf("%s", extractOpenAIImageStreamErrorMessage(lastStreamData))
				}
				var usageResp dto.SimpleResponse
				if err := common.Unmarshal(lastStreamData, &usageResp); err == nil {
					normalizeOpenAIUsage(&usageResp.Usage)
					if service.ValidUsage(&usageResp.Usage) {
						usage = &usageResp.Usage
					}
				}
			}
		}

		if _, err := c.Writer.Write(append([]byte(line), '\n')); err != nil {
			if info != nil {
				info.StreamClientDisconnected = true
			}
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
			return nil, imageDeliveryError(err)
		}
		if line == "" {
			if err := helper.FlushWriter(c); err != nil {
				if info != nil {
					info.StreamClientDisconnected = true
				}
				common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
				return nil, imageDeliveryError(err)
			}
			currentEvent = ""
		}
		if readErr != nil {
			break
		}
	}

	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, hasUsableOutput)
	if readErr != nil && readErr != io.EOF && info != nil {
		info.StreamUpstreamError = readErr
	}
	if info != nil && !info.StreamSawDone {
		if streamErr := service.BuildStreamUpstreamReadError(c, info, hasUsableOutput); streamErr != nil {
			return nil, streamErr
		}
		if streamErr := service.BuildIncompleteStreamError(c, info, hasUsableOutput, "image stream ended before [DONE]"); streamErr != nil {
			return nil, streamErr
		}
	}
	if requiresInlineGPTImageResult(info) && (completedImageEvents == 0 || validCompletedImageEvents != completedImageEvents) {
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, types.NewOpenAIError(
			fmt.Errorf("GPT Image stream did not contain a valid b64_json result"),
			types.ErrorCodeEmptyResponse,
			http.StatusBadGateway,
			types.ErrOptionWithSkipRetry(),
		)
	}
	if info != nil {
		upstreamFinished := info.StreamSawDone || (readErr == io.EOF && !info.StreamClientDisconnected)
		requestedN := 1.0
		if n, ok := info.PriceData.OtherRatios["n"]; ok {
			requestedN = n
		}
		if upstreamFinished || float64(completedImages) > requestedN {
			updateOpenAIImageCount(info, completedImages)
		}
	}

	if err := helper.FlushWriter(c); err != nil {
		if info != nil {
			info.StreamClientDisconnected = true
		}
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, imageDeliveryError(err)
	}
	applyUsagePostProcessing(info, usage, lastStreamData)
	if service.UsageTotalTokens(usage) > 0 && info != nil {
		info.StreamBillableUsage = true
	}
	return usage, nil
}

func imageStreamDataHasUsableOutput(data []byte) bool {
	if len(data) == 0 || !json.Valid(data) {
		return false
	}
	var payload struct {
		Type    string          `json:"type"`
		URL     string          `json:"url"`
		B64Json string          `json:"b64_json"`
		Data    []dto.ImageData `json:"data"`
		Image   json.RawMessage `json:"image"`
	}
	if err := common.Unmarshal(data, &payload); err != nil {
		return false
	}
	if strings.TrimSpace(payload.URL) != "" || strings.TrimSpace(payload.B64Json) != "" {
		return true
	}
	for _, image := range payload.Data {
		if strings.TrimSpace(image.Url) != "" || strings.TrimSpace(image.B64Json) != "" {
			return true
		}
	}
	return len(payload.Image) > 0 && strings.ToLower(strings.TrimSpace(payload.Type)) != "error"
}

func imageStreamDataHasUsableBase64Output(data []byte) bool {
	if len(data) == 0 || !json.Valid(data) {
		return false
	}
	var payload struct {
		Type    string          `json:"type"`
		B64Json string          `json:"b64_json"`
		Data    []dto.ImageData `json:"data"`
	}
	if err := common.Unmarshal(data, &payload); err != nil {
		return false
	}
	payloadType := strings.ToLower(strings.TrimSpace(payload.Type))
	if payloadType != "" && payloadType != "image_generation.completed" && payloadType != "image_edit.completed" {
		return false
	}
	if dto.IsUsableBase64Image(payload.B64Json) {
		return true
	}
	if len(payload.Data) == 0 {
		return false
	}
	for _, image := range payload.Data {
		if !dto.IsUsableBase64Image(image.B64Json) {
			return false
		}
	}
	return true
}

func isOpenAIImageStreamErrorEvent(eventName string, data []byte) bool {
	if strings.EqualFold(strings.TrimSpace(eventName), "error") {
		return true
	}
	if !json.Valid(data) {
		return false
	}
	var payload struct {
		Type  string          `json:"type"`
		Error json.RawMessage `json:"error"`
	}
	if err := common.Unmarshal(data, &payload); err != nil {
		return false
	}
	payloadType := strings.ToLower(strings.TrimSpace(payload.Type))
	return payloadType == "error" || payloadType == "upstream_error" || len(payload.Error) > 0
}

func extractOpenAIImageStreamErrorMessage(data []byte) string {
	if len(data) == 0 || !json.Valid(data) {
		return "upstream image stream returned error event"
	}
	var payload struct {
		Message string          `json:"message"`
		Error   json.RawMessage `json:"error"`
	}
	if err := common.Unmarshal(data, &payload); err != nil {
		return "upstream image stream returned error event"
	}
	if msg := strings.TrimSpace(payload.Message); msg != "" {
		return msg
	}
	if len(payload.Error) > 0 {
		var nested struct {
			Message string `json:"message"`
		}
		if err := common.Unmarshal(payload.Error, &nested); err == nil {
			if msg := strings.TrimSpace(nested.Message); msg != "" {
				return msg
			}
		}
		if msg := strings.TrimSpace(common.JsonRawMessageToString(payload.Error)); msg != "" {
			return msg
		}
	}
	return "upstream image stream returned error event"
}

func OpenaiImageJSONAsStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	defer service.CloseResponseBodyGracefully(resp)

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var usageResp dto.SimpleResponse
	if err := common.Unmarshal(responseBody, &usageResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := usageResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	var imageResp dto.ImageResponse
	if err := common.Unmarshal(responseBody, &imageResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if !imageResp.HasUsableOutput() {
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, types.NewOpenAIError(fmt.Errorf("empty image response from upstream (no usable image output)"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
	}
	if isGPTImage24KRelayInfo(info) {
		if err := service.ValidateGPTImage24KResult(&imageResp); err != nil {
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
			return nil, types.NewOpenAIError(fmt.Errorf("invalid gpt-image-2-4k result: %w", err), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
		}
	}
	if requiresInlineGPTImageResult(info) && !imageResp.HasUsableBase64Output() {
		// Some merchants return url-only or data-URI results for gpt-image
		// models. Repair the payload into inline b64_json before failing.
		if repairErr := service.EnsureInlineBase64ImageResults(&imageResp); repairErr != nil {
			logger.LogError(c, fmt.Sprintf("failed to repair gpt-image result into inline b64_json: %s", repairErr.Error()))
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
			return nil, types.NewOpenAIError(
				fmt.Errorf("GPT Image response did not contain a valid b64_json result: %w", repairErr),
				types.ErrorCodeEmptyResponse,
				http.StatusBadGateway,
				types.ErrOptionWithSkipRetry(),
			)
		}
	}
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, true)

	normalizeOpenAIUsage(&usageResp.Usage)
	applyUsagePostProcessing(info, &usageResp.Usage, responseBody)

	helper.SetEventStreamHeaders(c)
	c.Status(http.StatusOK)

	created := imageResp.Created
	if created == 0 {
		created = time.Now().Unix()
	}
	if info != nil {
		info.SetFirstResponseTime()
	}
	for _, image := range imageResp.Data {
		payload := map[string]any{
			"type":       "image_generation.completed",
			"created_at": created,
		}
		if image.Url != "" {
			payload["url"] = image.Url
		}
		if image.B64Json != "" {
			payload["b64_json"] = image.B64Json
		}
		if image.RevisedPrompt != "" {
			payload["revised_prompt"] = image.RevisedPrompt
		}
		if service.ValidUsage(&usageResp.Usage) {
			payload["usage"] = usageResp.Usage
		}
		if err := writeOpenaiImageStreamPayload(c, "image_generation.completed", payload); err != nil {
			if info != nil {
				info.StreamClientDisconnected = true
			}
			common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
			return nil, imageDeliveryError(err)
		}
	}
	updateOpenAIImageCount(info, int64(len(imageResp.Data)))
	if err := writeOpenaiImageStreamDone(c); err != nil {
		if info != nil {
			info.StreamClientDisconnected = true
		}
		common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, false)
		return nil, imageDeliveryError(err)
	}
	if info != nil {
		info.ReceivedResponseCount += len(imageResp.Data)
		info.StreamSawDone = true
		info.StreamCompleted = true
		if service.UsageTotalTokens(&usageResp.Usage) > 0 {
			info.StreamBillableUsage = true
		}
	}
	return &usageResp.Usage, nil
}

func isGPTImage24KRelayInfo(info *relaycommon.RelayInfo) bool {
	if info == nil {
		return false
	}
	if common.IsGPTImage24KModel(info.OriginModelName) {
		return true
	}
	return info.ChannelMeta != nil && common.IsGPTImage24KModel(info.ChannelMeta.UpstreamModelName)
}

func requiresInlineGPTImageResult(info *relaycommon.RelayInfo) bool {
	if info == nil {
		return false
	}
	modelNames := []string{info.OriginModelName}
	if info.ChannelMeta != nil {
		modelNames = append(modelNames, info.ChannelMeta.UpstreamModelName)
	}
	for _, modelName := range modelNames {
		modelName = strings.ToLower(strings.TrimSpace(modelName))
		// gpt-image-2-4k intentionally returns a signed PNG URL and is
		// validated separately by ValidateGPTImage24KResult.
		if common.IsGPTImage24KModel(modelName) {
			continue
		}
		if strings.HasPrefix(modelName, "gpt-image-") || modelName == "chatgpt-image-latest" {
			return true
		}
	}
	return false
}

// rewriteImageResponseData replaces the data array in the raw upstream JSON
// with repaired entries so the client receives the normalized b64_json fields.
func rewriteImageResponseData(responseBody []byte, data []dto.ImageData) ([]byte, error) {
	var payload map[string]json.RawMessage
	if err := common.Unmarshal(responseBody, &payload); err != nil {
		return nil, err
	}
	encodedData, err := common.Marshal(data)
	if err != nil {
		return nil, err
	}
	payload["data"] = encodedData
	return common.Marshal(payload)
}

func imageDeliveryError(err error) *types.NewAPIError {
	return types.NewErrorWithStatusCode(
		fmt.Errorf("failed to deliver image result to client: %w", err),
		types.ErrorCodeBadResponse,
		http.StatusInternalServerError,
		types.ErrOptionWithSkipRetry(),
	)
}

func writeOpenaiImageStreamPayload(c *gin.Context, eventName string, payload any) error {
	data, err := common.Marshal(payload)
	if err != nil {
		return err
	}
	if eventName != "" {
		if _, err := fmt.Fprintf(c.Writer, "event: %s\n", eventName); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", data); err != nil {
		return err
	}
	return helper.FlushWriter(c)
}

func writeOpenaiImageStreamDone(c *gin.Context) error {
	if _, err := fmt.Fprint(c.Writer, "data: [DONE]\n\n"); err != nil {
		return err
	}
	return helper.FlushWriter(c)
}

func applyUsagePostProcessing(info *relaycommon.RelayInfo, usage *dto.Usage, responseBody []byte) {
	if info == nil || usage == nil || info.ChannelMeta == nil {
		return
	}

	switch info.ChannelType {
	case constant.ChannelTypeDeepSeek:
		if usage.PromptTokensDetails.CachedTokens == 0 && usage.PromptCacheHitTokens != 0 {
			usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
		}
	case constant.ChannelTypeZhipu_v4:
		// 智普的cached_tokens在标准位置: usage.prompt_tokens_details.cached_tokens
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if usage.InputTokensDetails != nil && usage.InputTokensDetails.CachedTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.InputTokensDetails.CachedTokens
			} else if cachedTokens, ok := extractCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if usage.PromptCacheHitTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
			}
		}
	case constant.ChannelTypeMoonshot:
		// Moonshot的cached_tokens在非标准位置: choices[].usage.cached_tokens
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if usage.InputTokensDetails != nil && usage.InputTokensDetails.CachedTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.InputTokensDetails.CachedTokens
			} else if cachedTokens, ok := extractMoonshotCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if cachedTokens, ok := extractCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			} else if usage.PromptCacheHitTokens > 0 {
				usage.PromptTokensDetails.CachedTokens = usage.PromptCacheHitTokens
			}
		}
	case constant.ChannelTypeOpenAI:
		if usage.PromptTokensDetails.CachedTokens == 0 {
			if cachedTokens, ok := extractLlamaCachedTokensFromBody(responseBody); ok {
				usage.PromptTokensDetails.CachedTokens = cachedTokens
			}
		}
	}
}

func extractCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Usage struct {
			PromptTokensDetails struct {
				CachedTokens *int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			CachedTokens         *int `json:"cached_tokens"`
			PromptCacheHitTokens *int `json:"prompt_cache_hit_tokens"`
		} `json:"usage"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	if payload.Usage.PromptTokensDetails.CachedTokens != nil {
		return *payload.Usage.PromptTokensDetails.CachedTokens, true
	}
	if payload.Usage.CachedTokens != nil {
		return *payload.Usage.CachedTokens, true
	}
	if payload.Usage.PromptCacheHitTokens != nil {
		return *payload.Usage.PromptCacheHitTokens, true
	}
	return 0, false
}

// extractMoonshotCachedTokensFromBody 从Moonshot的非标准位置提取cached_tokens
// Moonshot的流式响应格式: {"choices":[{"usage":{"cached_tokens":111}}]}
func extractMoonshotCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Choices []struct {
			Usage struct {
				CachedTokens *int `json:"cached_tokens"`
			} `json:"usage"`
		} `json:"choices"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	// 遍历choices查找cached_tokens
	for _, choice := range payload.Choices {
		if choice.Usage.CachedTokens != nil && *choice.Usage.CachedTokens > 0 {
			return *choice.Usage.CachedTokens, true
		}
	}

	return 0, false
}

// extractLlamaCachedTokensFromBody extracts cache_n from llama.cpp-style non-standard timing metadata.
func extractLlamaCachedTokensFromBody(body []byte) (int, bool) {
	if len(body) == 0 {
		return 0, false
	}

	var payload struct {
		Timings struct {
			CachedTokens *int `json:"cache_n"`
		} `json:"timings"`
	}

	if err := common.Unmarshal(body, &payload); err != nil {
		return 0, false
	}

	if payload.Timings.CachedTokens == nil {
		return 0, false
	}
	return *payload.Timings.CachedTokens, true
}
