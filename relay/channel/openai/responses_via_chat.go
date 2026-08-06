package openai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/logger"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/helper"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/types"
	"github.com/gin-gonic/gin"
)

type chatToResponsesStreamEvent struct {
	Type    string
	Payload dto.ResponsesStreamResponse
}

type chatToResponsesStreamTool struct {
	Index       int
	OutputIndex int
	ID          string
	Name        string
	Arguments   strings.Builder
	Added       bool
	Done        bool
}

type chatToResponsesStreamState struct {
	ID        string
	Model     string
	CreatedAt int
	Usage     *dto.Usage

	status            string
	incompleteDetails *dto.IncompleteDetails
	sentCreated       bool
	textOutputIndex   int
	textStarted       bool
	textDone          bool
	reasoningIndex    int
	reasoningStarted  bool
	reasoningDone     bool
	finalized         bool
	nextSequence      int
	nextOutputIndex   int
	toolsByIndex      map[int]*chatToResponsesStreamTool
	outputOrder       []string
	text              strings.Builder
	reasoning         strings.Builder
}

func OaiChatToResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var chatResp dto.OpenAITextResponse
	if err := common.Unmarshal(body, &chatResp); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if oaiError := chatResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
		return nil, types.WithOpenAIError(*oaiError, resp.StatusCode)
	}

	responsesResp, usage, err := service.ChatCompletionsResponseToResponsesResponse(&chatResp, helper.GetResponseID(c))
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if !service.ValidUsage(usage) {
		text := service.ExtractOutputTextFromResponses(responsesResp)
		usage = service.ResponseText2Usage(c, text, info.UpstreamModelName, info.GetEstimatePromptTokens())
		responsesResp.Usage = usage
	}

	responseBody, err := common.Marshal(responsesResp)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}

	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

func OaiChatToResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(fmt.Errorf("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	state := newChatToResponsesStreamState(helper.GetResponseID(c), info.UpstreamModelName)
	streamErr := (*types.NewAPIError)(nil)

	sendEvent := func(event chatToResponsesStreamEvent) bool {
		data, err := common.Marshal(event.Payload)
		if err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
			return false
		}
		helper.ResponseChunkData(c, dto.ResponsesStreamResponse{Type: event.Type}, string(data))
		return true
	}

	helper.StreamScannerHandler(c, resp, info, func(data string) bool {
		if streamErr != nil {
			return false
		}

		var errorResp dto.OpenAITextResponse
		if err := common.UnmarshalJsonStr(data, &errorResp); err == nil {
			if oaiError := errorResp.GetOpenAIError(); oaiError != nil && oaiError.Type != "" {
				streamErr = types.WithOpenAIError(*oaiError, resp.StatusCode)
				return false
			}
		}

		var chunk dto.ChatCompletionsStreamResponse
		if err := common.UnmarshalJsonStr(data, &chunk); err != nil {
			logger.LogError(c, "failed to unmarshal chat stream response: "+err.Error())
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
			return false
		}

		for _, event := range state.processChunk(&chunk) {
			if !sendEvent(event) {
				return false
			}
		}
		return true
	})

	if streamErr != nil {
		return nil, streamErr
	}

	usage := state.Usage
	if !service.ValidUsage(usage) {
		usage = service.ResponseText2Usage(c, state.usageText(), info.UpstreamModelName, info.GetEstimatePromptTokens())
		state.Usage = usage
	}
	for _, event := range state.finalize() {
		if !sendEvent(event) {
			return nil, streamErr
		}
	}

	return usage, nil
}

func newChatToResponsesStreamState(id string, model string) *chatToResponsesStreamState {
	return &chatToResponsesStreamState{
		ID:              id,
		Model:           model,
		CreatedAt:       int(time.Now().Unix()),
		Usage:           &dto.Usage{},
		status:          "completed",
		textOutputIndex: -1,
		reasoningIndex:  -1,
		toolsByIndex:    make(map[int]*chatToResponsesStreamTool),
	}
}

func (s *chatToResponsesStreamState) processChunk(chunk *dto.ChatCompletionsStreamResponse) []chatToResponsesStreamEvent {
	if chunk == nil {
		return nil
	}
	if s.ID == "" {
		s.ID = chunk.Id
	}
	if s.Model == "" {
		s.Model = chunk.Model
	}
	if s.CreatedAt == 0 {
		s.CreatedAt = int(chunk.Created)
	}
	if chunk.Usage != nil {
		s.Usage = chatUsageToResponsesUsage(chunk.Usage)
	}

	events := append([]chatToResponsesStreamEvent{}, s.createdEvents()...)
	for _, choice := range chunk.Choices {
		if reasoning := choice.Delta.GetReasoningContent(); reasoning != "" {
			events = append(events, s.reasoningDeltaEvents(reasoning)...)
		}
		if text := choice.Delta.GetContentString(); text != "" {
			events = append(events, s.textDeltaEvents(text)...)
		}
		for _, toolCall := range choice.Delta.ToolCalls {
			events = append(events, s.toolDeltaEvents(toolCall)...)
		}
		if choice.FinishReason != nil && strings.TrimSpace(*choice.FinishReason) != "" {
			s.applyFinishReason(*choice.FinishReason)
			events = append(events, s.doneDeltaEvents()...)
		}
	}
	return events
}

func (s *chatToResponsesStreamState) finalize() []chatToResponsesStreamEvent {
	if s == nil || s.finalized {
		return nil
	}
	events := append([]chatToResponsesStreamEvent{}, s.createdEvents()...)
	events = append(events, s.doneDeltaEvents()...)
	s.finalized = true
	eventType := "response.completed"
	if s.status == "incomplete" {
		eventType = "response.incomplete"
	}
	events = append(events, s.responseStreamEvent(eventType, dto.ResponsesStreamResponse{
		Type:     eventType,
		Response: s.finalResponse(),
	}))
	return events
}

func (s *chatToResponsesStreamState) usageText() string {
	if s == nil {
		return ""
	}
	return s.text.String() + s.reasoning.String()
}

func (s *chatToResponsesStreamState) createdEvents() []chatToResponsesStreamEvent {
	if s.sentCreated {
		return nil
	}
	s.sentCreated = true
	progress := s.inProgressResponse()
	return []chatToResponsesStreamEvent{
		s.responseStreamEvent("response.created", dto.ResponsesStreamResponse{
			Type:     "response.created",
			Response: progress,
		}),
		s.responseStreamEvent("response.in_progress", dto.ResponsesStreamResponse{
			Type:     "response.in_progress",
			Response: s.inProgressResponse(),
		}),
	}
}

func (s *chatToResponsesStreamState) textDeltaEvents(delta string) []chatToResponsesStreamEvent {
	events := make([]chatToResponsesStreamEvent, 0, 2)
	if !s.textStarted {
		s.textStarted = true
		s.textOutputIndex = s.nextOutputIndex
		s.nextOutputIndex++
		s.outputOrder = append(s.outputOrder, "message")
		events = append(events, s.responseStreamEvent("response.output_item.added", dto.ResponsesStreamResponse{
			Type:        "response.output_item.added",
			OutputIndex: intPointer(s.textOutputIndex),
			Item: &dto.ResponsesOutput{
				Type:   "message",
				ID:     fmt.Sprintf("%s_msg_%d", s.ID, s.textOutputIndex),
				Status: "in_progress",
				Role:   "assistant",
			},
		}))
		events = append(events, s.responseStreamEvent("response.content_part.added", dto.ResponsesStreamResponse{
			Type:         "response.content_part.added",
			OutputIndex:  intPointer(s.textOutputIndex),
			ContentIndex: intPointer(0),
			ItemID:       s.messageID(),
			Part:         s.outputTextPart(""),
		}))
	}
	s.text.WriteString(delta)
	emptyLogprobs := []interface{}{}
	events = append(events, s.responseStreamEvent("response.output_text.delta", dto.ResponsesStreamResponse{
		Type:         "response.output_text.delta",
		OutputIndex:  intPointer(s.textOutputIndex),
		ContentIndex: intPointer(0),
		Delta:        delta,
		ItemID:       s.messageID(),
		Logprobs:     &emptyLogprobs,
	}))
	return events
}

func (s *chatToResponsesStreamState) reasoningDeltaEvents(delta string) []chatToResponsesStreamEvent {
	events := make([]chatToResponsesStreamEvent, 0, 2)
	if !s.reasoningStarted {
		s.reasoningStarted = true
		s.reasoningIndex = s.nextOutputIndex
		s.nextOutputIndex++
		s.outputOrder = append(s.outputOrder, "reasoning")
		events = append(events, s.responseStreamEvent("response.output_item.added", dto.ResponsesStreamResponse{
			Type:        "response.output_item.added",
			OutputIndex: intPointer(s.reasoningIndex),
			Item: &dto.ResponsesOutput{
				Type:   "reasoning",
				ID:     fmt.Sprintf("%s_reasoning_%d", s.ID, s.reasoningIndex),
				Status: "in_progress",
			},
		}))
		events = append(events, s.responseStreamEvent("response.reasoning_summary_part.added", dto.ResponsesStreamResponse{
			Type:         "response.reasoning_summary_part.added",
			OutputIndex:  intPointer(s.reasoningIndex),
			SummaryIndex: intPointer(0),
			ItemID:       s.reasoningID(),
			Part: &dto.ResponsesReasoningSummaryPart{
				Type: "summary_text",
			},
		}))
	}
	s.reasoning.WriteString(delta)
	events = append(events, s.responseStreamEvent("response.reasoning_summary_text.delta", dto.ResponsesStreamResponse{
		Type:         "response.reasoning_summary_text.delta",
		OutputIndex:  intPointer(s.reasoningIndex),
		SummaryIndex: intPointer(0),
		Delta:        delta,
		ItemID:       s.reasoningID(),
	}))
	return events
}

func (s *chatToResponsesStreamState) toolDeltaEvents(toolCall dto.ToolCallResponse) []chatToResponsesStreamEvent {
	index := 0
	if toolCall.Index != nil {
		index = *toolCall.Index
	}
	tool := s.toolsByIndex[index]
	if tool == nil {
		tool = &chatToResponsesStreamTool{
			Index:       index,
			OutputIndex: s.nextOutputIndex,
		}
		s.nextOutputIndex++
		s.toolsByIndex[index] = tool
		s.outputOrder = append(s.outputOrder, fmt.Sprintf("tool:%d", index))
	}
	if toolCall.ID != "" {
		tool.ID = toolCall.ID
	}
	if toolCall.Function.Name != "" {
		tool.Name = toolCall.Function.Name
	}
	if toolCall.Function.Arguments != "" {
		tool.Arguments.WriteString(toolCall.Function.Arguments)
	}

	events := make([]chatToResponsesStreamEvent, 0, 2)
	if tool.ID == "" {
		tool.ID = fmt.Sprintf("%s_call_%d", s.ID, tool.Index)
	}
	if !tool.Added {
		tool.Added = true
		events = append(events, s.responseStreamEvent("response.output_item.added", dto.ResponsesStreamResponse{
			Type:        "response.output_item.added",
			OutputIndex: intPointer(tool.OutputIndex),
			Item: &dto.ResponsesOutput{
				Type:      "function_call",
				ID:        fmt.Sprintf("%s_fc_%d", s.ID, tool.OutputIndex),
				Status:    "in_progress",
				CallId:    tool.ID,
				Name:      tool.Name,
				Arguments: jsonStringArgumentsForResponses(""),
			},
		}))
	}
	if toolCall.Function.Arguments != "" {
		events = append(events, s.responseStreamEvent("response.function_call_arguments.delta", dto.ResponsesStreamResponse{
			Type:        "response.function_call_arguments.delta",
			OutputIndex: intPointer(tool.OutputIndex),
			ItemID:      fmt.Sprintf("%s_fc_%d", s.ID, tool.OutputIndex),
			Delta:       toolCall.Function.Arguments,
		}))
	}
	return events
}

func (s *chatToResponsesStreamState) doneDeltaEvents() []chatToResponsesStreamEvent {
	events := make([]chatToResponsesStreamEvent, 0)
	if s.textStarted && !s.textDone {
		s.textDone = true
		emptyLogprobs := []interface{}{}
		events = append(events, s.responseStreamEvent("response.output_text.done", dto.ResponsesStreamResponse{
			Type:         "response.output_text.done",
			OutputIndex:  intPointer(s.textOutputIndex),
			ContentIndex: intPointer(0),
			ItemID:       s.messageID(),
			Text:         s.text.String(),
			Logprobs:     &emptyLogprobs,
		}))
		events = append(events, s.responseStreamEvent("response.content_part.done", dto.ResponsesStreamResponse{
			Type:         "response.content_part.done",
			OutputIndex:  intPointer(s.textOutputIndex),
			ContentIndex: intPointer(0),
			ItemID:       s.messageID(),
			Part:         s.outputTextPart(s.text.String()),
		}))
		events = append(events, s.responseStreamEvent("response.output_item.done", dto.ResponsesStreamResponse{
			Type:        "response.output_item.done",
			OutputIndex: intPointer(s.textOutputIndex),
			Item:        s.messageOutput(s.outputStatus()),
		}))
	}
	if s.reasoningStarted && !s.reasoningDone {
		s.reasoningDone = true
		events = append(events, s.responseStreamEvent("response.reasoning_summary_text.done", dto.ResponsesStreamResponse{
			Type:         "response.reasoning_summary_text.done",
			OutputIndex:  intPointer(s.reasoningIndex),
			SummaryIndex: intPointer(0),
			ItemID:       s.reasoningID(),
			Text:         s.reasoning.String(),
		}))
		events = append(events, s.responseStreamEvent("response.reasoning_summary_part.done", dto.ResponsesStreamResponse{
			Type:         "response.reasoning_summary_part.done",
			OutputIndex:  intPointer(s.reasoningIndex),
			SummaryIndex: intPointer(0),
			ItemID:       s.reasoningID(),
			Part: &dto.ResponsesReasoningSummaryPart{
				Type: "summary_text",
				Text: s.reasoning.String(),
			},
		}))
		events = append(events, s.responseStreamEvent("response.output_item.done", dto.ResponsesStreamResponse{
			Type:        "response.output_item.done",
			OutputIndex: intPointer(s.reasoningIndex),
			Item:        s.reasoningOutput(s.outputStatus()),
		}))
	}
	for _, tool := range s.sortedTools() {
		if tool.Done {
			continue
		}
		tool.Done = true
		events = append(events, s.responseStreamEvent("response.function_call_arguments.done", dto.ResponsesStreamResponse{
			Type:        "response.function_call_arguments.done",
			OutputIndex: intPointer(tool.OutputIndex),
			ItemID:      fmt.Sprintf("%s_fc_%d", s.ID, tool.OutputIndex),
			Arguments:   jsonStringArgumentsForResponses(tool.Arguments.String()),
		}))
		events = append(events, s.responseStreamEvent("response.output_item.done", dto.ResponsesStreamResponse{
			Type:        "response.output_item.done",
			OutputIndex: intPointer(tool.OutputIndex),
			Item:        s.toolOutput(tool, s.outputStatus()),
		}))
	}
	return events
}

func (s *chatToResponsesStreamState) applyFinishReason(finishReason string) {
	switch strings.TrimSpace(finishReason) {
	case "length":
		s.status = "incomplete"
		s.incompleteDetails = &dto.IncompleteDetails{Reason: "max_output_tokens"}
	case "content_filter":
		s.status = "incomplete"
		s.incompleteDetails = &dto.IncompleteDetails{Reason: "content_filter"}
	default:
		if s.status == "" {
			s.status = "completed"
		}
	}
}

func (s *chatToResponsesStreamState) finalResponse() *dto.OpenAIResponsesResponse {
	outputs := make([]dto.ResponsesOutput, 0, len(s.outputOrder))
	for _, ref := range s.outputOrder {
		switch {
		case ref == "message" && s.textStarted:
			outputs = append(outputs, *s.messageOutput(s.outputStatus()))
		case ref == "reasoning" && s.reasoningStarted:
			outputs = append(outputs, *s.reasoningOutput(s.outputStatus()))
		case strings.HasPrefix(ref, "tool:"):
			var idx int
			if _, err := fmt.Sscanf(ref, "tool:%d", &idx); err == nil {
				if tool := s.toolsByIndex[idx]; tool != nil {
					outputs = append(outputs, *s.toolOutput(tool, s.outputStatus()))
				}
			}
		}
	}
	return s.baseResponse(outputs)
}

func (s *chatToResponsesStreamState) baseResponse(outputs []dto.ResponsesOutput) *dto.OpenAIResponsesResponse {
	status := s.status
	if status == "" {
		status = "completed"
	}
	return &dto.OpenAIResponsesResponse{
		ID:                s.ID,
		Object:            "response",
		CreatedAt:         s.CreatedAt,
		Status:            status,
		IncompleteDetails: s.incompleteDetails,
		Model:             s.Model,
		Output:            outputs,
		ParallelToolCalls: true,
		ToolChoice:        "auto",
		Usage:             s.Usage,
	}
}

func (s *chatToResponsesStreamState) inProgressResponse() *dto.OpenAIResponsesResponse {
	response := s.baseResponse([]dto.ResponsesOutput{})
	response.Status = "in_progress"
	response.IncompleteDetails = nil
	response.Usage = nil
	return response
}

func (s *chatToResponsesStreamState) outputStatus() string {
	if s.status == "incomplete" {
		return "incomplete"
	}
	return "completed"
}

func (s *chatToResponsesStreamState) messageID() string {
	return fmt.Sprintf("%s_msg_%d", s.ID, s.textOutputIndex)
}

func (s *chatToResponsesStreamState) reasoningID() string {
	return fmt.Sprintf("%s_reasoning_%d", s.ID, s.reasoningIndex)
}

func (s *chatToResponsesStreamState) outputTextPart(text string) *dto.ResponsesReasoningSummaryPart {
	return &dto.ResponsesReasoningSummaryPart{
		Type:        "output_text",
		Text:        text,
		Annotations: []interface{}{},
		Logprobs:    []interface{}{},
	}
}

func (s *chatToResponsesStreamState) messageOutput(status string) *dto.ResponsesOutput {
	return &dto.ResponsesOutput{
		Type:   "message",
		ID:     fmt.Sprintf("%s_msg_%d", s.ID, s.textOutputIndex),
		Status: status,
		Role:   "assistant",
		Content: []dto.ResponsesOutputContent{
			{
				Type:        "output_text",
				Text:        s.text.String(),
				Annotations: []interface{}{},
				Logprobs:    []interface{}{},
			},
		},
	}
}

func (s *chatToResponsesStreamState) reasoningOutput(status string) *dto.ResponsesOutput {
	return &dto.ResponsesOutput{
		Type:   "reasoning",
		ID:     fmt.Sprintf("%s_reasoning_%d", s.ID, s.reasoningIndex),
		Status: status,
		Content: []dto.ResponsesOutputContent{
			{
				Type: "summary_text",
				Text: s.reasoning.String(),
			},
		},
	}
}

func (s *chatToResponsesStreamState) toolOutput(tool *chatToResponsesStreamTool, status string) *dto.ResponsesOutput {
	return &dto.ResponsesOutput{
		Type:      "function_call",
		ID:        fmt.Sprintf("%s_fc_%d", s.ID, tool.OutputIndex),
		Status:    status,
		CallId:    tool.ID,
		Name:      tool.Name,
		Arguments: jsonStringArgumentsForResponses(tool.Arguments.String()),
	}
}

func (s *chatToResponsesStreamState) sortedTools() []*chatToResponsesStreamTool {
	tools := make([]*chatToResponsesStreamTool, 0, len(s.toolsByIndex))
	for _, tool := range s.toolsByIndex {
		tools = append(tools, tool)
	}
	for i := 0; i < len(tools)-1; i++ {
		for j := i + 1; j < len(tools); j++ {
			if tools[j].OutputIndex < tools[i].OutputIndex {
				tools[i], tools[j] = tools[j], tools[i]
			}
		}
	}
	return tools
}

func (s *chatToResponsesStreamState) responseStreamEvent(eventType string, payload dto.ResponsesStreamResponse) chatToResponsesStreamEvent {
	sequenceNumber := s.nextSequence
	s.nextSequence++
	payload.Type = eventType
	payload.SequenceNumber = &sequenceNumber
	return chatToResponsesStreamEvent{
		Type:    eventType,
		Payload: payload,
	}
}

func chatUsageToResponsesUsage(src *dto.Usage) *dto.Usage {
	usage := &dto.Usage{}
	if src == nil {
		return usage
	}
	usage.Cost = src.Cost
	if src.PromptTokens != 0 {
		usage.PromptTokens = src.PromptTokens
		usage.InputTokens = src.PromptTokens
	}
	if src.CompletionTokens != 0 {
		usage.CompletionTokens = src.CompletionTokens
		usage.OutputTokens = src.CompletionTokens
	}
	if src.TotalTokens != 0 {
		usage.TotalTokens = src.TotalTokens
	} else {
		usage.TotalTokens = usage.InputTokens + usage.OutputTokens
	}
	if src.PromptTokensDetails.CachedTokens != 0 ||
		src.PromptTokensDetails.ImageTokens != 0 ||
		src.PromptTokensDetails.AudioTokens != 0 ||
		src.PromptTokensDetails.CachedCreationTokens != 0 ||
		src.PromptTokensDetails.CacheWriteTokens != 0 ||
		src.PromptTokensDetails.TextTokens != 0 {
		details := src.PromptTokensDetails
		usage.InputTokensDetails = &details
	}
	if src.CompletionTokenDetails.ReasoningTokens != 0 ||
		src.CompletionTokenDetails.TextTokens != 0 ||
		src.CompletionTokenDetails.AudioTokens != 0 ||
		src.CompletionTokenDetails.ImageTokens != 0 {
		usage.CompletionTokenDetails = src.CompletionTokenDetails
	}
	return usage
}

func intPointer(v int) *int {
	return &v
}

func jsonStringArgumentsForResponses(args string) json.RawMessage {
	body, err := common.Marshal(strings.TrimSpace(args))
	if err != nil {
		return json.RawMessage(`""`)
	}
	return body
}
