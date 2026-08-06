package openai

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/logger"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/helper"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

func responsesStreamIndexKey(itemID string, idx *int) string {
	if itemID == "" {
		return ""
	}
	if idx == nil {
		return itemID
	}
	return fmt.Sprintf("%s:%d", itemID, *idx)
}

func stringDeltaFromPrefix(prev string, next string) string {
	if next == "" {
		return ""
	}
	if prev != "" && strings.HasPrefix(next, prev) {
		return next[len(prev):]
	}
	return next
}

func OaiResponsesToChatHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	var responsesResp dto.OpenAIResponsesResponse
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	if err := common.Unmarshal(body, &responsesResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	if oaiError := responsesResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	chatId := helper.GetResponseID(c)
	chatResp, usage, err := service.ResponsesResponseToChatCompletionsResponse(&responsesResp, chatId)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if videoMarkdown := service.ExtractVideoMarkdownFromResponsesJSON(body); videoMarkdown != "" && len(chatResp.Choices) > 0 {
		content := chatResp.Choices[0].Message.StringContent()
		if content != "" {
			content += "\n\n" + videoMarkdown
		} else {
			content = videoMarkdown
		}
		chatResp.Choices[0].Message.SetStringContent(content)
	}

	if !service.ValidUsage(usage) {
		text := service.ExtractOutputTextFromResponses(&responsesResp)
		usage = service.ResponseText2Usage(c, text, info.UpstreamModelName, info.GetEstimatePromptTokens())
		chatResp.Usage = *usage
	}

	chatBody, err := common.Marshal(chatResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}

	service.IOCopyBytesGracefully(c, resp, chatBody)
	return usage, nil
}

// OaiResponsesToChatBufferedStreamHandler handles an upstream Responses SSE
// stream for a non-streaming client. Some providers always stream Responses
// events even when stream=false; buffering here keeps the client contract
// correct instead of leaking SSE frames to a JSON endpoint.
func OaiResponsesToChatBufferedStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	state := newBufferedResponsesState(helper.GetResponseID(c), info.UpstreamModelName)
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 64*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}
		var event dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &event); err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
		}
		state.apply(event)
		if event.Response != nil && (event.Type == "response.completed" || event.Type == "response.incomplete" || event.Type == "response.failed") {
			state.response = event.Response
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}

	responsesResponse := state.finalize()
	chatResp, usage, err := service.ResponsesResponseToChatCompletionsResponse(responsesResponse, helper.GetResponseID(c))
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if !service.ValidUsage(usage) {
		usage = service.ResponseText2Usage(c, service.ExtractOutputTextFromResponses(responsesResponse), info.UpstreamModelName, info.GetEstimatePromptTokens())
		chatResp.Usage = *usage
	}
	body, err := common.Marshal(chatResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}
	service.IOCopyBytesGracefully(c, resp, body)
	return usage, nil
}

type bufferedResponsesState struct {
	response  *dto.OpenAIResponsesResponse
	model     string
	outputs   map[int]*dto.ResponsesOutput
	text      map[int]string
	reasoning map[int]string
	arguments map[int]string
}

func newBufferedResponsesState(id, model string) *bufferedResponsesState {
	return &bufferedResponsesState{
		response:  &dto.OpenAIResponsesResponse{ID: id, Object: "response", CreatedAt: int(time.Now().Unix()), Status: "completed", Model: model, Output: []dto.ResponsesOutput{}},
		model:     model,
		outputs:   make(map[int]*dto.ResponsesOutput),
		text:      make(map[int]string),
		reasoning: make(map[int]string),
		arguments: make(map[int]string),
	}
}

func (s *bufferedResponsesState) apply(event dto.ResponsesStreamResponse) {
	if event.Response != nil {
		s.response = event.Response
		if s.response.Model == "" {
			s.response.Model = s.model
		}
	}
	idx := 0
	if event.OutputIndex != nil {
		idx = *event.OutputIndex
	}
	switch event.Type {
	case "response.output_item.added":
		if event.Item != nil {
			item := *event.Item
			s.outputs[idx] = &item
		}
	case "response.output_item.done":
		if event.Item != nil {
			item := *event.Item
			s.outputs[idx] = &item
		}
	case "response.output_text.delta":
		s.text[idx] += event.Delta
	case "response.reasoning_summary_text.delta":
		s.reasoning[idx] += event.Delta
	case "response.function_call_arguments.delta":
		s.arguments[idx] += event.Delta
	case "response.function_call_arguments.done":
		if event.Delta != "" {
			s.arguments[idx] = event.Delta
		}
	}
}

func (s *bufferedResponsesState) finalize() *dto.OpenAIResponsesResponse {
	if s.response == nil {
		s.response = &dto.OpenAIResponsesResponse{ID: "", Object: "response", Status: "completed", Model: s.model}
	}
	if s.response.Model == "" {
		s.response.Model = s.model
	}
	for idx, text := range s.text {
		item := s.outputs[idx]
		if item == nil {
			item = &dto.ResponsesOutput{Type: "message", ID: fmt.Sprintf("%s_msg_%d", s.response.ID, idx), Status: "completed", Role: "assistant"}
			s.outputs[idx] = item
		}
		item.Content = []dto.ResponsesOutputContent{{Type: "output_text", Text: text, Annotations: []interface{}{}}}
	}
	for idx, reasoning := range s.reasoning {
		item := s.outputs[idx]
		if item == nil {
			item = &dto.ResponsesOutput{Type: "reasoning", ID: fmt.Sprintf("%s_reasoning_%d", s.response.ID, idx), Status: "completed"}
			s.outputs[idx] = item
		}
		item.Content = []dto.ResponsesOutputContent{{Type: "summary_text", Text: reasoning}}
	}
	for idx, args := range s.arguments {
		if item := s.outputs[idx]; item != nil && args != "" {
			item.Arguments = json.RawMessage(args)
		}
	}
	if len(s.response.Output) == 0 && len(s.outputs) > 0 {
		indexes := make([]int, 0, len(s.outputs))
		for idx := range s.outputs {
			indexes = append(indexes, idx)
		}
		sort.Ints(indexes)
		for _, idx := range indexes {
			s.response.Output = append(s.response.Output, *s.outputs[idx])
		}
	}
	return s.response
}

func OaiResponsesToChatStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}

	defer service.CloseResponseBodyGracefully(resp)

	responseId := helper.GetResponseID(c)
	createAt := time.Now().Unix()
	model := info.UpstreamModelName

	var (
		usage                   = &dto.Usage{}
		outputText              strings.Builder
		usageText               strings.Builder
		sentStart               bool
		sentStop                bool
		sawToolCall             bool
		sentVideo               bool
		hasReasoningOutput      bool
		hasSentReasoningSummary bool
		streamErr               *types.NewAPIError
	)

	toolCallIndexByID := make(map[string]int)
	toolCallNameByID := make(map[string]string)
	toolCallArgsByID := make(map[string]string)
	toolCallNameSent := make(map[string]bool)
	toolCallCanonicalIDByItemID := make(map[string]string)
	reasoningSummaryTextByKey := make(map[string]string)

	sendStartIfNeeded := func() bool {
		if sentStart {
			return true
		}
		if err := helper.ObjectData(c, helper.GenerateStartEmptyResponse(responseId, createAt, model, nil)); err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
			return false
		}
		sentStart = true
		return true
	}

	sendReasoningDelta := func(delta string) bool {
		if delta == "" {
			return true
		}
		hasReasoningOutput = true
		usageText.WriteString(delta)
		return true
	}

	sendReasoningSummaryDelta := func(delta string) bool {
		if delta == "" {
			return true
		}
		if !sendStartIfNeeded() {
			return false
		}

		usageText.WriteString(delta)
		chunk := &dto.ChatCompletionsStreamResponse{
			Id:      responseId,
			Object:  "chat.completion.chunk",
			Created: createAt,
			Model:   model,
			Choices: []dto.ChatCompletionsStreamResponseChoice{
				{
					Index: 0,
					Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
						ReasoningContent: &delta,
					},
				},
			},
		}
		if err := helper.ObjectData(c, chunk); err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
			return false
		}
		hasReasoningOutput = true
		hasSentReasoningSummary = true
		return true
	}

	sendToolCallDelta := func(callID string, name string, argsDelta string) bool {
		if callID == "" {
			return true
		}
		if outputText.Len() > 0 {
			// Prefer streaming assistant text over tool calls to match non-stream behavior.
			return true
		}
		if !sendStartIfNeeded() {
			return false
		}

		idx, ok := toolCallIndexByID[callID]
		if !ok {
			idx = len(toolCallIndexByID)
			toolCallIndexByID[callID] = idx
		}
		if name != "" {
			toolCallNameByID[callID] = name
		}
		if toolCallNameByID[callID] != "" {
			name = toolCallNameByID[callID]
		}

		tool := dto.ToolCallResponse{
			ID:   callID,
			Type: "function",
			Function: dto.FunctionResponse{
				Arguments: argsDelta,
			},
		}
		tool.SetIndex(idx)
		if name != "" && !toolCallNameSent[callID] {
			tool.Function.Name = name
			toolCallNameSent[callID] = true
		}

		chunk := &dto.ChatCompletionsStreamResponse{
			Id:      responseId,
			Object:  "chat.completion.chunk",
			Created: createAt,
			Model:   model,
			Choices: []dto.ChatCompletionsStreamResponseChoice{
				{
					Index: 0,
					Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
						ToolCalls: []dto.ToolCallResponse{tool},
					},
				},
			},
		}
		if err := helper.ObjectData(c, chunk); err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
			return false
		}
		sawToolCall = true

		// Include tool call data in the local builder for fallback token estimation.
		if tool.Function.Name != "" {
			usageText.WriteString(tool.Function.Name)
		}
		if argsDelta != "" {
			usageText.WriteString(argsDelta)
		}
		return true
	}

	helper.StreamScannerHandler(c, resp, info, func(data string) bool {
		if streamErr != nil {
			return false
		}

		var streamResp dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(data, &streamResp); err != nil {
			logger.LogError(c, "failed to unmarshal responses stream event: "+err.Error())
			return true
		}

		switch streamResp.Type {
		case "response.created":
			if streamResp.Response != nil {
				if streamResp.Response.Model != "" {
					model = streamResp.Response.Model
				}
				if streamResp.Response.CreatedAt != 0 {
					createAt = int64(streamResp.Response.CreatedAt)
				}
			}

		case "response.reasoning_text.delta":
			if !sendReasoningDelta(streamResp.Delta) {
				return false
			}

		//case "response.reasoning_text.done":

		case "response.reasoning_summary_text.delta":
			if !sendReasoningSummaryDelta(streamResp.Delta) {
				return false
			}

		case "response.reasoning_summary_text.done":

		case "response.reasoning_summary_part.added", "response.reasoning_summary_part.done":
			key := responsesStreamIndexKey(strings.TrimSpace(streamResp.ItemID), streamResp.SummaryIndex)
			if key == "" || streamResp.Part == nil {
				break
			}
			if streamResp.Part.Type != "" && streamResp.Part.Type != "summary_text" {
				break
			}
			prev := reasoningSummaryTextByKey[key]
			next := streamResp.Part.Text
			delta := stringDeltaFromPrefix(prev, next)
			reasoningSummaryTextByKey[key] = next
			if !sendReasoningSummaryDelta(delta) {
				return false
			}

		case "response.output_text.delta":
			if !sendStartIfNeeded() {
				return false
			}

			if streamResp.Delta != "" {
				outputText.WriteString(streamResp.Delta)
				usageText.WriteString(streamResp.Delta)
				delta := streamResp.Delta
				chunk := &dto.ChatCompletionsStreamResponse{
					Id:      responseId,
					Object:  "chat.completion.chunk",
					Created: createAt,
					Model:   model,
					Choices: []dto.ChatCompletionsStreamResponseChoice{
						{
							Index: 0,
							Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
								Content: &delta,
							},
						},
					},
				}
				if err := helper.ObjectData(c, chunk); err != nil {
					streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
					return false
				}
			}

		case "response.output_item.added", "response.output_item.done":
			if streamResp.Item == nil {
				break
			}
			if streamResp.Item.Type != "function_call" {
				break
			}

			itemID := strings.TrimSpace(streamResp.Item.ID)
			callID := strings.TrimSpace(streamResp.Item.CallId)
			if callID == "" {
				callID = itemID
			}
			if itemID != "" && callID != "" {
				toolCallCanonicalIDByItemID[itemID] = callID
			}
			name := strings.TrimSpace(streamResp.Item.Name)
			if name != "" {
				toolCallNameByID[callID] = name
			}

			newArgs := streamResp.Item.ArgumentsString()
			prevArgs := toolCallArgsByID[callID]
			argsDelta := ""
			if newArgs != "" {
				if strings.HasPrefix(newArgs, prevArgs) {
					argsDelta = newArgs[len(prevArgs):]
				} else {
					argsDelta = newArgs
				}
				toolCallArgsByID[callID] = newArgs
			}

			if !sendToolCallDelta(callID, name, argsDelta) {
				return false
			}

		case "response.function_call_arguments.delta":
			itemID := strings.TrimSpace(streamResp.ItemID)
			callID := toolCallCanonicalIDByItemID[itemID]
			if callID == "" {
				callID = itemID
			}
			if callID == "" {
				break
			}
			toolCallArgsByID[callID] += streamResp.Delta
			if !sendToolCallDelta(callID, "", streamResp.Delta) {
				return false
			}

		case "response.function_call_arguments.done":

		case "response.completed":
			if info != nil {
				info.StreamCompleted = true
			}
			if streamResp.Response != nil {
				if streamResp.Response.Model != "" {
					model = streamResp.Response.Model
				}
				if streamResp.Response.CreatedAt != 0 {
					createAt = int64(streamResp.Response.CreatedAt)
				}
				if streamResp.Response.Usage != nil {
					usage.Cost = streamResp.Response.Usage.Cost
					if streamResp.Response.Usage.InputTokens != 0 {
						usage.PromptTokens = streamResp.Response.Usage.InputTokens
						usage.InputTokens = streamResp.Response.Usage.InputTokens
					}
					if streamResp.Response.Usage.OutputTokens != 0 {
						usage.CompletionTokens = streamResp.Response.Usage.OutputTokens
						usage.OutputTokens = streamResp.Response.Usage.OutputTokens
					}
					if streamResp.Response.Usage.TotalTokens != 0 {
						usage.TotalTokens = streamResp.Response.Usage.TotalTokens
					} else {
						usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
					}
					if streamResp.Response.Usage.InputTokensDetails != nil {
						usage.PromptTokensDetails.CachedTokens = streamResp.Response.Usage.InputTokensDetails.CachedTokens
						usage.PromptTokensDetails.ImageTokens = streamResp.Response.Usage.InputTokensDetails.ImageTokens
						usage.PromptTokensDetails.AudioTokens = streamResp.Response.Usage.InputTokensDetails.AudioTokens
					}
					if streamResp.Response.Usage.CompletionTokenDetails.ReasoningTokens != 0 {
						usage.CompletionTokenDetails.ReasoningTokens = streamResp.Response.Usage.CompletionTokenDetails.ReasoningTokens
					}
				}
				if streamResp.Response.Reasoning != nil {
					if summary := strings.TrimSpace(streamResp.Response.Reasoning.Summary); summary != "" {
						hasReasoningOutput = true
						if !hasSentReasoningSummary {
							usageText.WriteString(summary)
							hasSentReasoningSummary = true
						}
					}
				}
			}

			if !sendStartIfNeeded() {
				return false
			}
			if !sentVideo {
				if videoMarkdown := service.ExtractVideoMarkdownFromResponsesEventJSON([]byte(data)); videoMarkdown != "" {
					outputText.WriteString(videoMarkdown)
					usageText.WriteString(videoMarkdown)
					delta := "\n\n" + videoMarkdown
					chunk := &dto.ChatCompletionsStreamResponse{
						Id:      responseId,
						Object:  "chat.completion.chunk",
						Created: createAt,
						Model:   model,
						Choices: []dto.ChatCompletionsStreamResponseChoice{
							{
								Index: 0,
								Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
									Content: &delta,
								},
							},
						},
					}
					if err := helper.ObjectData(c, chunk); err != nil {
						streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
						return false
					}
					sentVideo = true
				}
			}
			if !sentStop {
				finishReason := "stop"
				if sawToolCall && outputText.Len() == 0 {
					finishReason = "tool_calls"
				}
				stop := helper.GenerateStopResponse(responseId, createAt, model, finishReason)
				if err := helper.ObjectData(c, stop); err != nil {
					streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
					return false
				}
				sentStop = true
			}

		case "response.error", "response.failed":
			if streamResp.Response != nil {
				if oaiErr := streamResp.Response.GetOpenAIError(); oaiErr != nil && oaiErr.Type != "" {
					downstreamStarted := sentStart || outputText.Len() > 0 || sawToolCall || sentVideo || hasReasoningOutput
					streamErr = responsesStreamErrorToAPIError(streamResp, downstreamStarted)
					return false
				}
			}
			streamErr = types.NewOpenAIError(fmt.Errorf("responses stream error: %s", streamResp.Type), types.ErrorCodeBadResponse, http.StatusInternalServerError)
			return false

		default:
		}

		return true
	})
	if timeoutErr := service.BuildStreamFirstEventTimeoutError(c, info); timeoutErr != nil {
		return nil, timeoutErr
	}
	hasUsableOutput := outputText.Len() > 0 || sawToolCall || sentVideo || hasReasoningOutput
	common.SetContextKey(c, constant.ContextKeyResponseHasUsableOutput, hasUsableOutput)

	if streamErr != nil {
		return nil, streamErr
	}
	if !sentStop {
		if readErr := service.BuildStreamUpstreamReadError(c, info, hasUsableOutput); readErr != nil {
			return nil, readErr
		}
		if incompleteErr := service.BuildIncompleteStreamError(c, info, hasUsableOutput, "responses stream ended before response.completed"); incompleteErr != nil {
			return nil, incompleteErr
		}
	}

	if !service.ValidUsage(usage) {
		usage = service.ResponseText2Usage(c, usageText.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
	}
	if service.UsageTotalTokens(usage) > 0 {
		info.StreamBillableUsage = true
	}

	if !sentStart {
		if err := helper.ObjectData(c, helper.GenerateStartEmptyResponse(responseId, createAt, model, nil)); err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
		}
	}
	if !sentStop {
		finishReason := "stop"
		if sawToolCall && outputText.Len() == 0 {
			finishReason = "tool_calls"
		}
		stop := helper.GenerateStopResponse(responseId, createAt, model, finishReason)
		if err := helper.ObjectData(c, stop); err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
		}
	}
	if info.ShouldIncludeUsage && usage != nil {
		if err := helper.ObjectData(c, helper.GenerateFinalUsageResponse(responseId, createAt, model, *usage)); err != nil {
			return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError)
		}
	}

	helper.Done(c)
	return usage, nil
}
