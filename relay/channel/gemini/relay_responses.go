package gemini

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/relay/helper"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

// GeminiResponsesHandler converts a native Gemini generateContent response to
// the OpenAI Responses representation.  This is intentionally kept beside the
// Gemini adaptor so both native Gemini and OpenAI-compatible entry points use
// the same response conversion and billing path.
func GeminiResponsesHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(errors.New("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	var geminiResponse dto.GeminiChatResponse
	if err = common.Unmarshal(body, &geminiResponse); err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	usage := geminiResponsesUsage(c, info, &geminiResponse)
	if len(geminiResponse.Candidates) == 0 {
		if geminiResponse.PromptFeedback != nil && geminiResponse.PromptFeedback.BlockReason != nil {
			common.SetContextKey(c, constant.ContextKeyAdminRejectReason, fmt.Sprintf("gemini_block_reason=%s", *geminiResponse.PromptFeedback.BlockReason))
			return usage, types.NewOpenAIError(
				fmt.Errorf("request blocked by Gemini API: %s", *geminiResponse.PromptFeedback.BlockReason),
				types.ErrorCodePromptBlocked,
				http.StatusBadRequest,
			)
		}
		common.SetContextKey(c, constant.ContextKeyAdminRejectReason, "gemini_empty_candidates")
		return usage, types.NewOpenAIError(errors.New("empty response from Gemini API"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
	}

	chatResponse := responseGeminiChat2OpenAI(c, &geminiResponse)
	chatResponse.Model = info.UpstreamModelName
	chatResponse.Usage = *usage
	responsesResponse, convertedUsage, err := service.ChatCompletionsResponseToResponsesResponse(chatResponse, helper.GetResponseID(c))
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}
	if convertedUsage == nil || convertedUsage.TotalTokens == 0 {
		responsesResponse.Usage = usage
	} else {
		usage = convertedUsage
	}

	responseBody, err := common.Marshal(responsesResponse)
	if err != nil {
		return nil, types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
	}
	service.IOCopyBytesGracefully(c, resp, responseBody)
	return usage, nil
}

func geminiResponsesUsage(c *gin.Context, info *relaycommon.RelayInfo, response *dto.GeminiChatResponse) *dto.Usage {
	if response == nil {
		return service.ResponseText2Usage(c, "", info.UpstreamModelName, info.GetEstimatePromptTokens())
	}
	metadata := response.UsageMetadata
	usage := &dto.Usage{
		PromptTokens:     metadata.PromptTokenCount,
		CompletionTokens: metadata.CandidatesTokenCount + metadata.ThoughtsTokenCount,
		TotalTokens:      metadata.TotalTokenCount,
	}
	applyGeminiUsageMetadataDetails(usage, metadata)
	if usage.TotalTokens > 0 && usage.PromptTokens > 0 {
		usage.CompletionTokens = usage.TotalTokens - usage.PromptTokens
	}
	if usage.PromptTokens == 0 {
		usage.PromptTokens = info.GetEstimatePromptTokens()
	}
	if usage.CompletionTokens <= 0 {
		text := geminiResponsesText(response)
		if text != "" {
			estimated := service.ResponseText2Usage(c, text, info.UpstreamModelName, usage.PromptTokens)
			usage.CompletionTokens = estimated.CompletionTokens
		}
	}
	if usage.TotalTokens < usage.PromptTokens+usage.CompletionTokens {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	usage.InputTokens = usage.PromptTokens
	usage.OutputTokens = usage.CompletionTokens
	return usage
}

func geminiResponsesText(response *dto.GeminiChatResponse) string {
	var text strings.Builder
	if response == nil {
		return ""
	}
	for _, candidate := range response.Candidates {
		for _, part := range candidate.Content.Parts {
			if part.Text != "" {
				text.WriteString(part.Text)
			}
		}
	}
	return text.String()
}

type geminiResponsesStreamEvent struct {
	typeName string
	payload  dto.ResponsesStreamResponse
}

type geminiResponsesStreamTool struct {
	chatIndex   int
	outputIndex int
	id          string
	name        string
	arguments   strings.Builder
	added       bool
	done        bool
}

type geminiResponsesStreamState struct {
	id         string
	model      string
	created    int64
	usage      *dto.Usage
	status     string
	incomplete *dto.IncompleteDetails

	sentCreated      bool
	textStarted      bool
	textDone         bool
	textOutputIndex  int
	reasoningStarted bool
	reasoningDone    bool
	reasoningIndex   int
	nextOutputIndex  int
	finalized        bool
	text             strings.Builder
	reasoning        strings.Builder
	tools            map[int]*geminiResponsesStreamTool
	outputOrder      []string
}

func newGeminiResponsesStreamState(id, model string, created int64) *geminiResponsesStreamState {
	return &geminiResponsesStreamState{
		id:              id,
		model:           model,
		created:         created,
		usage:           &dto.Usage{},
		status:          "completed",
		textOutputIndex: -1,
		reasoningIndex:  -1,
		tools:           make(map[int]*geminiResponsesStreamTool),
	}
}

func (s *geminiResponsesStreamState) createdEvents() []geminiResponsesStreamEvent {
	if s.sentCreated {
		return nil
	}
	s.sentCreated = true
	return []geminiResponsesStreamEvent{geminiResponsesStreamEvent{
		typeName: "response.created",
		payload: dto.ResponsesStreamResponse{
			Type:     "response.created",
			Response: s.baseResponse(nil),
		},
	}}
}

func (s *geminiResponsesStreamState) consume(chunk *dto.ChatCompletionsStreamResponse) []geminiResponsesStreamEvent {
	if chunk == nil {
		return nil
	}
	events := s.createdEvents()
	if chunk.Usage != nil {
		s.usage = chunk.Usage
	}
	for _, choice := range chunk.Choices {
		if reasoning := choice.Delta.GetReasoningContent(); reasoning != "" {
			events = append(events, s.reasoningDelta(reasoning)...)
		}
		if text := choice.Delta.GetContentString(); text != "" {
			events = append(events, s.textDelta(text)...)
		}
		for _, tool := range choice.Delta.ToolCalls {
			events = append(events, s.toolDelta(tool)...)
		}
		if choice.FinishReason != nil && strings.TrimSpace(*choice.FinishReason) != "" {
			s.applyFinishReason(*choice.FinishReason)
			events = append(events, s.doneEvents()...)
		}
	}
	return events
}

func (s *geminiResponsesStreamState) textDelta(delta string) []geminiResponsesStreamEvent {
	if !s.textStarted {
		s.textStarted = true
		s.textOutputIndex = s.nextOutputIndex
		s.nextOutputIndex++
		s.outputOrder = append(s.outputOrder, "message")
	}
	if !s.textStarted {
		return nil
	}
	events := make([]geminiResponsesStreamEvent, 0, 2)
	if s.textOutputIndex >= 0 && s.text.String() == "" {
		events = append(events, geminiResponsesStreamEvent{
			typeName: "response.output_item.added",
			payload: dto.ResponsesStreamResponse{
				Type:        "response.output_item.added",
				OutputIndex: intPtr(s.textOutputIndex),
				Item:        &dto.ResponsesOutput{Type: "message", ID: s.messageID(), Status: "in_progress", Role: "assistant", Content: []dto.ResponsesOutputContent{}},
			},
		})
	}
	s.text.WriteString(delta)
	events = append(events, geminiResponsesStreamEvent{
		typeName: "response.output_text.delta",
		payload: dto.ResponsesStreamResponse{
			Type: "response.output_text.delta", OutputIndex: intPtr(s.textOutputIndex), ContentIndex: intPtr(0), ItemID: s.messageID(), Delta: delta,
		},
	})
	return events
}

func (s *geminiResponsesStreamState) reasoningDelta(delta string) []geminiResponsesStreamEvent {
	if !s.reasoningStarted {
		s.reasoningStarted = true
		s.reasoningIndex = s.nextOutputIndex
		s.nextOutputIndex++
		s.outputOrder = append(s.outputOrder, "reasoning")
	}
	events := make([]geminiResponsesStreamEvent, 0, 2)
	if s.reasoning.String() == "" {
		events = append(events, geminiResponsesStreamEvent{
			typeName: "response.output_item.added",
			payload:  dto.ResponsesStreamResponse{Type: "response.output_item.added", OutputIndex: intPtr(s.reasoningIndex), Item: &dto.ResponsesOutput{Type: "reasoning", ID: s.reasoningID(), Status: "in_progress", Content: []dto.ResponsesOutputContent{}}},
		})
	}
	s.reasoning.WriteString(delta)
	events = append(events, geminiResponsesStreamEvent{
		typeName: "response.reasoning_summary_text.delta",
		payload:  dto.ResponsesStreamResponse{Type: "response.reasoning_summary_text.delta", OutputIndex: intPtr(s.reasoningIndex), SummaryIndex: intPtr(0), ItemID: s.reasoningID(), Delta: delta},
	})
	return events
}

func (s *geminiResponsesStreamState) toolDelta(call dto.ToolCallResponse) []geminiResponsesStreamEvent {
	index := 0
	if call.Index != nil {
		index = *call.Index
	}
	tool := s.tools[index]
	if tool == nil {
		tool = &geminiResponsesStreamTool{chatIndex: index, outputIndex: s.nextOutputIndex, id: call.ID, name: call.Function.Name}
		if tool.id == "" {
			tool.id = fmt.Sprintf("%s_call_%d", s.id, index)
		}
		s.nextOutputIndex++
		s.tools[index] = tool
		s.outputOrder = append(s.outputOrder, fmt.Sprintf("tool:%d", index))
	}
	if call.ID != "" && tool.id == "" {
		tool.id = call.ID
	}
	if call.Function.Name != "" {
		tool.name = call.Function.Name
	}
	if call.Function.Arguments != "" {
		tool.arguments.WriteString(call.Function.Arguments)
	}
	events := make([]geminiResponsesStreamEvent, 0, 2)
	if !tool.added {
		tool.added = true
		events = append(events, geminiResponsesStreamEvent{
			typeName: "response.output_item.added",
			payload:  dto.ResponsesStreamResponse{Type: "response.output_item.added", OutputIndex: intPtr(tool.outputIndex), ItemID: tool.id, Item: &dto.ResponsesOutput{Type: "function_call", ID: tool.id, Status: "in_progress", CallId: tool.id, Name: tool.name}},
		})
	}
	if call.Function.Arguments != "" {
		events = append(events, geminiResponsesStreamEvent{
			typeName: "response.function_call_arguments.delta",
			payload:  dto.ResponsesStreamResponse{Type: "response.function_call_arguments.delta", OutputIndex: intPtr(tool.outputIndex), ItemID: tool.id, Delta: call.Function.Arguments},
		})
	}
	return events
}

func (s *geminiResponsesStreamState) applyFinishReason(reason string) {
	switch strings.TrimSpace(reason) {
	case "length":
		s.status = "incomplete"
		s.incomplete = &dto.IncompleteDetails{Reason: "max_output_tokens"}
	case "content_filter":
		s.status = "incomplete"
		s.incomplete = &dto.IncompleteDetails{Reason: "content_filter"}
	}
}

func (s *geminiResponsesStreamState) doneEvents() []geminiResponsesStreamEvent {
	status := "completed"
	if s.status == "incomplete" {
		status = "incomplete"
	}
	events := make([]geminiResponsesStreamEvent, 0)
	if s.textStarted && !s.textDone {
		s.textDone = true
		events = append(events,
			geminiResponsesStreamEvent{typeName: "response.output_text.done", payload: dto.ResponsesStreamResponse{Type: "response.output_text.done", OutputIndex: intPtr(s.textOutputIndex), ContentIndex: intPtr(0), ItemID: s.messageID()}},
			geminiResponsesStreamEvent{typeName: "response.output_item.done", payload: dto.ResponsesStreamResponse{Type: "response.output_item.done", OutputIndex: intPtr(s.textOutputIndex), Item: s.messageOutput(status)}},
		)
	}
	if s.reasoningStarted && !s.reasoningDone {
		s.reasoningDone = true
		events = append(events,
			geminiResponsesStreamEvent{typeName: "response.reasoning_summary_text.done", payload: dto.ResponsesStreamResponse{Type: "response.reasoning_summary_text.done", OutputIndex: intPtr(s.reasoningIndex), SummaryIndex: intPtr(0), ItemID: s.reasoningID(), Part: &dto.ResponsesReasoningSummaryPart{Type: "summary_text", Text: s.reasoning.String()}}},
			geminiResponsesStreamEvent{typeName: "response.output_item.done", payload: dto.ResponsesStreamResponse{Type: "response.output_item.done", OutputIndex: intPtr(s.reasoningIndex), Item: s.reasoningOutput(status)}},
		)
	}
	for _, tool := range s.sortedTools() {
		if tool.done {
			continue
		}
		tool.done = true
		events = append(events,
			geminiResponsesStreamEvent{typeName: "response.function_call_arguments.done", payload: dto.ResponsesStreamResponse{Type: "response.function_call_arguments.done", OutputIndex: intPtr(tool.outputIndex), ItemID: tool.id, Delta: tool.arguments.String()}},
			geminiResponsesStreamEvent{typeName: "response.output_item.done", payload: dto.ResponsesStreamResponse{Type: "response.output_item.done", OutputIndex: intPtr(tool.outputIndex), Item: s.toolOutput(tool, status)}},
		)
	}
	return events
}

func (s *geminiResponsesStreamState) finalize() []geminiResponsesStreamEvent {
	if s.finalized {
		return nil
	}
	events := s.doneEvents()
	s.finalized = true
	eventType := "response.completed"
	if s.status == "incomplete" {
		eventType = "response.incomplete"
	}
	return append(events, geminiResponsesStreamEvent{typeName: eventType, payload: dto.ResponsesStreamResponse{Type: eventType, Response: s.baseResponse(s.outputs())}})
}

func (s *geminiResponsesStreamState) outputs() []dto.ResponsesOutput {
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
				if tool := s.tools[idx]; tool != nil {
					outputs = append(outputs, *s.toolOutput(tool, s.outputStatus()))
				}
			}
		}
	}
	return outputs
}

func (s *geminiResponsesStreamState) baseResponse(outputs []dto.ResponsesOutput) *dto.OpenAIResponsesResponse {
	return &dto.OpenAIResponsesResponse{ID: s.id, Object: "response", CreatedAt: int(s.created), Status: s.status, IncompleteDetails: s.incomplete, Model: s.model, Output: outputs, ParallelToolCalls: true, ToolChoice: "auto", Usage: s.usage}
}

func (s *geminiResponsesStreamState) outputStatus() string {
	if s.status == "incomplete" {
		return "incomplete"
	}
	return "completed"
}

func (s *geminiResponsesStreamState) messageID() string {
	return fmt.Sprintf("%s_msg_%d", s.id, s.textOutputIndex)
}
func (s *geminiResponsesStreamState) reasoningID() string {
	return fmt.Sprintf("%s_reasoning_%d", s.id, s.reasoningIndex)
}

func (s *geminiResponsesStreamState) messageOutput(status string) *dto.ResponsesOutput {
	return &dto.ResponsesOutput{Type: "message", ID: s.messageID(), Status: status, Role: "assistant", Content: []dto.ResponsesOutputContent{{Type: "output_text", Text: s.text.String(), Annotations: []interface{}{}}}}
}

func (s *geminiResponsesStreamState) reasoningOutput(status string) *dto.ResponsesOutput {
	return &dto.ResponsesOutput{Type: "reasoning", ID: s.reasoningID(), Status: status, Content: []dto.ResponsesOutputContent{{Type: "summary_text", Text: s.reasoning.String()}}}
}

func (s *geminiResponsesStreamState) toolOutput(tool *geminiResponsesStreamTool, status string) *dto.ResponsesOutput {
	args := strings.TrimSpace(tool.arguments.String())
	if args == "" || !json.Valid([]byte(args)) {
		args = "{}"
	}
	return &dto.ResponsesOutput{Type: "function_call", ID: tool.id, Status: status, CallId: tool.id, Name: tool.name, Arguments: json.RawMessage(args)}
}

func (s *geminiResponsesStreamState) sortedTools() []*geminiResponsesStreamTool {
	tools := make([]*geminiResponsesStreamTool, 0, len(s.tools))
	for _, tool := range s.tools {
		tools = append(tools, tool)
	}
	sort.Slice(tools, func(i, j int) bool { return tools[i].outputIndex < tools[j].outputIndex })
	return tools
}

func intPtr(value int) *int { return &value }

// GeminiResponsesStreamHandler converts Gemini SSE chunks into OpenAI
// Responses SSE events while preserving text, reasoning, tool calls and usage.
func GeminiResponsesStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(errors.New("invalid response"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
	}
	defer service.CloseResponseBodyGracefully(resp)

	helper.SetEventStreamHeaders(c)
	state := newGeminiResponsesStreamState(helper.GetResponseID(c), info.UpstreamModelName, time.Now().Unix())
	if err := geminiResponsesSendEvents(c, state.createdEvents()); err != nil {
		return nil, err
	}

	var lastUsage *dto.Usage
	var responseText strings.Builder
	sawEvent := false
	var streamErr *types.NewAPIError
	helper.StreamScannerHandler(c, resp, info, func(line string) bool {
		var geminiResponse dto.GeminiChatResponse
		if err := common.UnmarshalJsonStr(line, &geminiResponse); err != nil {
			streamErr = types.NewOpenAIError(err, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
			return false
		}
		sawEvent = true
		if usage := geminiResponsesUsage(c, info, &geminiResponse); usage != nil && usage.TotalTokens > 0 {
			lastUsage = usage
		}
		responseText.WriteString(geminiResponsesText(&geminiResponse))
		chatChunk, isStop := streamResponseGeminiChat2OpenAI(&geminiResponse)
		chatChunk.Id = state.id
		chatChunk.Created = state.created
		chatChunk.Model = state.model
		for _, event := range state.consume(chatChunk) {
			if err := geminiResponsesSendEvents(c, []geminiResponsesStreamEvent{event}); err != nil {
				streamErr = err
				return false
			}
		}
		if isStop {
			state.applyFinishReason("stop")
		}
		return true
	})
	if streamErr != nil {
		return nil, streamErr
	}
	if timeoutErr := service.BuildStreamFirstEventTimeoutError(c, info); timeoutErr != nil {
		return nil, timeoutErr
	}
	if info.StreamUpstreamError != nil && !sawEvent {
		return nil, types.NewOpenAIError(info.StreamUpstreamError, types.ErrorCodeBadResponseBody, http.StatusBadGateway)
	}
	if !sawEvent {
		return nil, types.NewOpenAIError(errors.New("empty stream response from upstream"), types.ErrorCodeEmptyResponse, http.StatusBadGateway)
	}
	if lastUsage == nil || lastUsage.TotalTokens == 0 {
		lastUsage = service.ResponseText2Usage(c, responseText.String(), info.UpstreamModelName, info.GetEstimatePromptTokens())
	}
	state.usage = lastUsage
	for _, event := range state.finalize() {
		if err := geminiResponsesSendEvents(c, []geminiResponsesStreamEvent{event}); err != nil {
			return nil, err
		}
	}
	return lastUsage, nil
}

func geminiResponsesSendEvents(c *gin.Context, events []geminiResponsesStreamEvent) *types.NewAPIError {
	for _, event := range events {
		data, err := common.Marshal(event.payload)
		if err != nil {
			return types.NewOpenAIError(err, types.ErrorCodeJsonMarshalFailed, http.StatusInternalServerError)
		}
		helper.ResponseChunkData(c, dto.ResponsesStreamResponse{Type: event.typeName}, string(data))
	}
	return nil
}
