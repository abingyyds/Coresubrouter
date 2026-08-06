package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func TestChatToResponsesStreamToolLifecycleIsCodexCompatible(t *testing.T) {
	state := newChatToResponsesStreamState("resp_tool", "gpt-test")
	finishReason := "tool_calls"
	toolIndex := 0
	events := state.processChunk(&dto.ChatCompletionsStreamResponse{
		Usage: &dto.Usage{PromptTokens: 4, CompletionTokens: 2, TotalTokens: 6},
		Choices: []dto.ChatCompletionsStreamResponseChoice{{
			Delta: dto.ChatCompletionsStreamResponseChoiceDelta{
				ToolCalls: []dto.ToolCallResponse{{
					Index: &toolIndex,
					ID:    "call_probe",
					Function: dto.FunctionResponse{
						Name:      "local_probe",
						Arguments: "{\"step\":1}",
					},
				}},
			},
			FinishReason: &finishReason,
		}},
	})
	events = append(events, state.finalize()...)

	wantTypes := []string{
		"response.created",
		"response.in_progress",
		"response.output_item.added",
		"response.function_call_arguments.delta",
		"response.function_call_arguments.done",
		"response.output_item.done",
		"response.completed",
	}
	assertResponsesEventTypesAndSequence(t, events, wantTypes)

	added := events[2].Payload.Item
	if added == nil || common.GetJsonType(added.Arguments) != "string" || added.ArgumentsString() != "" {
		t.Fatalf("function_call added arguments = %s, want empty JSON string", string(added.Arguments))
	}
	argumentsDone := events[4].Payload
	if common.GetJsonType(argumentsDone.Arguments) != "string" ||
		dto.ResponsesArgumentsString(argumentsDone.Arguments) != "{\"step\":1}" {
		t.Fatalf("function_call_arguments.done arguments = %s", string(argumentsDone.Arguments))
	}
	itemDone := events[5].Payload.Item
	if itemDone == nil || itemDone.CallId != "call_probe" || itemDone.Name != "local_probe" {
		t.Fatalf("invalid function_call output_item.done: %#v", itemDone)
	}
	if common.GetJsonType(itemDone.Arguments) != "string" || itemDone.ArgumentsString() != "{\"step\":1}" {
		t.Fatalf("output_item.done arguments = %s", string(itemDone.Arguments))
	}
	finalOutput := events[6].Payload.Response.Output
	if len(finalOutput) != 1 || common.GetJsonType(finalOutput[0].Arguments) != "string" ||
		finalOutput[0].ArgumentsString() != "{\"step\":1}" {
		t.Fatalf("completed output = %#v", finalOutput)
	}
}

func TestSendResponsesStreamDataRecordsDeliveredSequence(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	sequenceNumber := 4
	streamResponse := dto.ResponsesStreamResponse{
		Type:           "response.output_text.delta",
		SequenceNumber: &sequenceNumber,
		Delta:          "hello",
	}
	data := `{"type":"response.output_text.delta","sequence_number":4,"delta":"hello"}`

	if err := sendResponsesStreamData(ctx, streamResponse, data); err != nil {
		t.Fatalf("send responses stream data: %v", err)
	}
	if sequence, ok := common.GetContextKeyType[int](ctx, constant.ContextKeyResponsesLastSequenceNumber); !ok || sequence != 4 {
		t.Fatalf("expected recorded sequence number 4, got %d (present=%t)", sequence, ok)
	}
}

func TestOaiResponsesHandlerNormalizesFunctionArgumentObjects(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	body := `{"id":"resp_tool","object":"response","status":"completed","output":[{"type":"function_call","id":"fc_probe","status":"completed","call_id":"call_probe","name":"exec","namespace":"functions","arguments":{"cmd":"pwd"},"provider_extra":"kept"}],"usage":{"input_tokens":5,"output_tokens":2,"total_tokens":7}}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	usage, apiErr := OaiResponsesHandler(ctx, &relaycommon.RelayInfo{}, resp)
	if apiErr != nil {
		t.Fatalf("unexpected response error: %v", apiErr)
	}
	if usage == nil || usage.TotalTokens != 7 {
		t.Fatalf("usage = %#v", usage)
	}
	arguments := gjson.Get(recorder.Body.String(), "output.0.arguments")
	if arguments.Type != gjson.String || arguments.String() != `{"cmd":"pwd"}` {
		t.Fatalf("function arguments = %s, want JSON string", arguments.Raw)
	}
	if got := gjson.Get(recorder.Body.String(), "output.0.provider_extra").String(); got != "kept" {
		t.Fatalf("provider-specific response field was lost: %q", got)
	}
}

func TestChatToResponsesStreamTextLifecycleIsComplete(t *testing.T) {
	state := newChatToResponsesStreamState("resp_text", "gpt-test")
	text := "hello"
	finishReason := "stop"
	events := state.processChunk(&dto.ChatCompletionsStreamResponse{
		Choices: []dto.ChatCompletionsStreamResponseChoice{{
			Delta:        dto.ChatCompletionsStreamResponseChoiceDelta{Content: &text},
			FinishReason: &finishReason,
		}},
	})
	events = append(events, state.finalize()...)

	wantTypes := []string{
		"response.created",
		"response.in_progress",
		"response.output_item.added",
		"response.content_part.added",
		"response.output_text.delta",
		"response.output_text.done",
		"response.content_part.done",
		"response.output_item.done",
		"response.completed",
	}
	assertResponsesEventTypesAndSequence(t, events, wantTypes)
	if events[5].Payload.Text != "hello" {
		t.Fatalf("output_text.done text = %q", events[5].Payload.Text)
	}
	if events[6].Payload.Part == nil || events[6].Payload.Part.Text != "hello" {
		t.Fatalf("content_part.done = %#v", events[6].Payload.Part)
	}
}

func TestResponsesStreamNormalizerSynthesizesCompletedOnlyFunctionCall(t *testing.T) {
	data := "{\"type\":\"response.completed\",\"response\":{\"id\":\"resp_only\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"gpt-test\",\"output\":[{\"type\":\"function_call\",\"id\":\"fc_probe\",\"status\":\"completed\",\"call_id\":\"call_probe\",\"name\":\"local_probe\",\"arguments\":{\"step\":1}}],\"usage\":{\"input_tokens\":5,\"output_tokens\":2,\"total_tokens\":7}},\"provider_extension\":\"kept\"}"
	var streamResponse dto.ResponsesStreamResponse
	if err := common.UnmarshalJsonStr(data, &streamResponse); err != nil {
		t.Fatal(err)
	}
	events, err := newResponsesStreamNormalizer().normalize(streamResponse, data)
	if err != nil {
		t.Fatal(err)
	}
	wantTypes := []string{
		"response.created",
		"response.in_progress",
		"response.output_item.added",
		"response.function_call_arguments.done",
		"response.output_item.done",
		"response.completed",
	}
	if len(events) != len(wantTypes) {
		t.Fatalf("event count = %d, want %d: %#v", len(events), len(wantTypes), events)
	}
	for i, event := range events {
		if event.Response.Type != wantTypes[i] {
			t.Fatalf("event %d type = %s, want %s", i, event.Response.Type, wantTypes[i])
		}
		if event.Response.SequenceNumber == nil || *event.Response.SequenceNumber != i {
			t.Fatalf("event %d sequence = %#v", i, event.Response.SequenceNumber)
		}
		if got := gjson.Get(event.Data, "sequence_number").Int(); got != int64(i) {
			t.Fatalf("event %d JSON sequence = %d", i, got)
		}
	}
	if got := gjson.Get(events[3].Data, "arguments"); got.Type != gjson.String || got.String() != "{\"step\":1}" {
		t.Fatalf("arguments.done arguments = %s (%v)", got.Raw, got.Type)
	}
	if got := gjson.Get(events[4].Data, "item.arguments"); got.Type != gjson.String || got.String() != "{\"step\":1}" {
		t.Fatalf("output_item.done arguments = %s (%v)", got.Raw, got.Type)
	}
	if got := gjson.Get(events[5].Data, "response.output.0.arguments"); got.Type != gjson.String || got.String() != "{\"step\":1}" {
		t.Fatalf("completed arguments = %s (%v)", got.Raw, got.Type)
	}
	if got := gjson.Get(events[5].Data, "provider_extension").String(); got != "kept" {
		t.Fatalf("provider extension lost: %q", got)
	}
}

func TestResponsesStreamNormalizerDoesNotDuplicateMessageWhenItemIDsChange(t *testing.T) {
	events := normalizeResponsesTestEvents(t,
		`{"type":"response.created","response":{"id":"resp_message","object":"response","status":"in_progress","model":"gpt-test","output":[]}}`,
		`{"type":"response.output_item.added","output_index":0,"item":{"type":"message","id":"msg_added","status":"in_progress","role":"assistant","content":[]}}`,
		`{"type":"response.output_text.delta","output_index":0,"content_index":0,"item_id":"msg_delta","delta":"hello"}`,
		`{"type":"response.output_text.done","output_index":0,"content_index":0,"item_id":"msg_text_done","text":"hello"}`,
		`{"type":"response.content_part.done","output_index":0,"content_index":0,"item_id":"msg_part_done","part":{"type":"output_text","text":"hello","annotations":[],"logprobs":[]}}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"message","id":"msg_item_done","status":"completed","role":"assistant","content":[{"type":"output_text","text":"hello","annotations":[],"logprobs":[]}]}}`,
		`{"type":"response.completed","response":{"id":"resp_message","object":"response","status":"completed","model":"gpt-test","output":[{"type":"message","id":"msg_completed","status":"completed","role":"assistant","content":[{"type":"output_text","text":"hello","annotations":[],"logprobs":[]}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
	)

	assertNormalizedResponsesEventCount(t, events, dto.ResponsesOutputTypeItemAdded, 1)
	assertNormalizedResponsesEventCount(t, events, "response.output_text.done", 1)
	assertNormalizedResponsesEventCount(t, events, "response.content_part.done", 1)
	assertNormalizedResponsesEventCount(t, events, dto.ResponsesOutputTypeItemDone, 1)
}

func TestResponsesStreamNormalizerDoesNotDuplicateFunctionCallWhenItemIDsChange(t *testing.T) {
	events := normalizeResponsesTestEvents(t,
		`{"type":"response.created","response":{"id":"resp_tool","object":"response","status":"in_progress","model":"gpt-test","output":[]}}`,
		`{"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","id":"fc_added","status":"in_progress","call_id":"call_probe","name":"local_probe","arguments":""}}`,
		`{"type":"response.function_call_arguments.delta","output_index":0,"item_id":"fc_delta","delta":"{\"step\":1}"}`,
		`{"type":"response.function_call_arguments.done","output_index":0,"item_id":"fc_arguments_done","arguments":"{\"step\":1}"}`,
		`{"type":"response.output_item.done","output_index":0,"item":{"type":"function_call","id":"fc_item_done","status":"completed","call_id":"call_probe","name":"local_probe","arguments":"{\"step\":1}"}}`,
		`{"type":"response.completed","response":{"id":"resp_tool","object":"response","status":"completed","model":"gpt-test","output":[{"type":"function_call","id":"fc_completed","status":"completed","call_id":"call_probe","name":"local_probe","arguments":"{\"step\":1}"}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
	)

	assertNormalizedResponsesEventCount(t, events, dto.ResponsesOutputTypeItemAdded, 1)
	assertNormalizedResponsesEventCount(t, events, "response.function_call_arguments.done", 1)
	assertNormalizedResponsesEventCount(t, events, dto.ResponsesOutputTypeItemDone, 1)
}

func TestOaiResponsesStreamHandlerRetriesEmptyCompletedForSubrouter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			"event: response.in_progress",
			"data: {\"type\":\"response.in_progress\",\"response\":{\"id\":\"resp_empty\",\"object\":\"response\",\"status\":\"in_progress\",\"output\":[]}}",
			"",
			"event: response.completed",
			"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_empty\",\"object\":\"response\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":0,\"output_tokens\":0,\"total_tokens\":0}}}",
			"",
		}, "\n"))),
	}

	usage, apiErr := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		TokenGroup:     "subrouter",
		RelayFormat:    types.RelayFormatOpenAIResponses,
		IsStream:       true,
		RelayMode:      relayconstant.RelayModeResponses,
		RequestURLPath: "/v1/responses",
		ChannelMeta:    &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
	}, resp)
	if apiErr == nil || apiErr.GetErrorCode() != types.ErrorCodeEmptyResponse {
		t.Fatalf("expected retryable empty response error, got usage=%#v err=%#v", usage, apiErr)
	}
	if types.IsSkipRetryError(apiErr) {
		t.Fatal("empty completed response must remain retryable")
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("empty stream must stay buffered, got %q", recorder.Body.String())
	}
}

func TestOaiResponsesStreamHandlerAcceptsCompletedOnlyMessageForSubrouter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			"event: response.completed",
			"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_completed_only\",\"object\":\"response\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"id\":\"msg_completed_only\",\"status\":\"completed\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"completed-only answer\",\"annotations\":[],\"logprobs\":[]}]}],\"usage\":{\"input_tokens\":1,\"output_tokens\":1,\"total_tokens\":2}}}",
			"",
		}, "\n"))),
	}

	info := &relaycommon.RelayInfo{
		TokenGroup:     "subrouter",
		RelayFormat:    types.RelayFormatOpenAIResponses,
		IsStream:       true,
		RelayMode:      relayconstant.RelayModeResponses,
		RequestURLPath: "/v1/responses",
		ChannelMeta:    &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
	}
	usage, apiErr := OaiResponsesStreamHandler(ctx, info, resp)
	if apiErr != nil {
		t.Fatalf("completed-only message must not be treated as an empty stream: %v", apiErr)
	}
	if usage == nil || usage.CompletionTokens != 1 || usage.TotalTokens != 2 {
		t.Fatalf("expected completed response usage, got %#v", usage)
	}
	if usable, ok := common.GetContextKeyType[bool](ctx, constant.ContextKeyResponseHasUsableOutput); !ok || !usable {
		t.Fatalf("expected completed-only message to be marked as usable output")
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "completed-only answer") {
		t.Fatalf("expected completed-only text to reach downstream, got %q", body)
	}
	if !strings.Contains(body, "event: response.output_text.done") || !strings.Contains(body, "event: response.completed") {
		t.Fatalf("expected normalized done and completed events, got %q", body)
	}
}

func TestOaiResponsesStreamHandlerEmitsFunctionDoneBeforeCompleted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			"event: response.completed",
			"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_tool\",\"object\":\"response\",\"status\":\"completed\",\"output\":[{\"type\":\"function_call\",\"id\":\"fc_probe\",\"status\":\"completed\",\"call_id\":\"call_probe\",\"name\":\"local_probe\",\"arguments\":{\"step\":1}}],\"usage\":{\"input_tokens\":5,\"output_tokens\":2,\"total_tokens\":7}}}",
			"",
		}, "\n"))),
	}

	usage, apiErr := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		TokenGroup:     "subrouter",
		RelayFormat:    types.RelayFormatOpenAIResponses,
		IsStream:       true,
		RelayMode:      relayconstant.RelayModeResponses,
		RequestURLPath: "/v1/responses",
		ChannelMeta:    &relaycommon.ChannelMeta{UpstreamModelName: "gpt-test"},
	}, resp)
	if apiErr != nil {
		t.Fatalf("unexpected stream error: %v", apiErr)
	}
	if usage == nil || usage.TotalTokens != 7 {
		t.Fatalf("usage = %#v", usage)
	}
	body := recorder.Body.String()
	itemDoneIndex := strings.Index(body, "event: response.output_item.done")
	completedIndex := strings.Index(body, "event: response.completed")
	if itemDoneIndex < 0 || completedIndex < 0 || itemDoneIndex >= completedIndex {
		t.Fatalf("function output_item.done must precede completed: %q", body)
	}
	if !strings.Contains(body, "\"arguments\":\"{\\\"step\\\":1}\"") {
		t.Fatalf("function arguments must be a JSON string: %q", body)
	}
}

func TestOaiResponsesStreamHandlerNormalizesCodexFunctionArgumentObjects(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	completed := `{"type":"response.completed","sequence_number":9,"response":{"id":"resp_tool","object":"response","status":"completed","output":[{"type":"function_call","id":"fc_probe","status":"completed","call_id":"call_probe","name":"exec","namespace":"functions","arguments":{"cmd":"pwd"}}],"usage":{"input_tokens":5,"output_tokens":2,"total_tokens":7}}}`
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(strings.Join([]string{
			"event: response.completed",
			"data: " + completed,
			"",
		}, "\n"))),
	}

	usage, apiErr := OaiResponsesStreamHandler(ctx, &relaycommon.RelayInfo{
		RelayFormat:    types.RelayFormatOpenAIResponses,
		IsStream:       true,
		RelayMode:      relayconstant.RelayModeResponses,
		RequestURLPath: "/v1/responses",
		ChannelMeta: &relaycommon.ChannelMeta{
			ApiType:           constant.APITypeCodex,
			UpstreamModelName: "gpt-test",
		},
	}, resp)
	if apiErr != nil {
		t.Fatalf("unexpected stream error: %v", apiErr)
	}
	if usage == nil || usage.TotalTokens != 7 {
		t.Fatalf("usage = %#v", usage)
	}
	body := recorder.Body.String()
	if strings.Contains(body, `"arguments":{"cmd":"pwd"}`) {
		t.Fatalf("Codex arguments object leaked to the downstream response: %q", body)
	}
	if !strings.Contains(body, `"arguments":"{\"cmd\":\"pwd\"}"`) {
		t.Fatalf("Codex arguments were not normalized to a JSON string: %q", body)
	}
	if !strings.Contains(body, "event: response.output_item.done") {
		t.Fatalf("Codex stream should include the normalized function-call lifecycle: %q", body)
	}
}

func assertResponsesEventTypesAndSequence(t *testing.T, events []chatToResponsesStreamEvent, wantTypes []string) {
	t.Helper()
	if len(events) != len(wantTypes) {
		t.Fatalf("event count = %d, want %d: %#v", len(events), len(wantTypes), events)
	}
	for i, event := range events {
		if event.Type != wantTypes[i] {
			t.Fatalf("event %d type = %s, want %s", i, event.Type, wantTypes[i])
		}
		if event.Payload.SequenceNumber == nil || *event.Payload.SequenceNumber != i {
			t.Fatalf("event %d sequence = %#v", i, event.Payload.SequenceNumber)
		}
	}
}

func normalizeResponsesTestEvents(t *testing.T, data ...string) []normalizedResponsesStreamEvent {
	t.Helper()
	normalizer := newResponsesStreamNormalizer()
	events := make([]normalizedResponsesStreamEvent, 0)
	for _, eventData := range data {
		var streamResponse dto.ResponsesStreamResponse
		if err := common.UnmarshalJsonStr(eventData, &streamResponse); err != nil {
			t.Fatal(err)
		}
		normalized, err := normalizer.normalize(streamResponse, eventData)
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, normalized...)
	}
	return events
}

func assertNormalizedResponsesEventCount(t *testing.T, events []normalizedResponsesStreamEvent, eventType string, want int) {
	t.Helper()
	got := 0
	for _, event := range events {
		if event.Response.Type == eventType {
			got++
		}
	}
	if got != want {
		t.Fatalf("%s count = %d, want %d: %#v", eventType, got, want, events)
	}
}
