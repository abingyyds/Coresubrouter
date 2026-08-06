package openaicompat

import (
	"encoding/json"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
)

func TestChatCompletionsRequestToResponsesDropsChatOnlyIncludeUsage(t *testing.T) {
	req := &dto.GeneralOpenAIRequest{
		Model:  "gpt-5-nano",
		Stream: true,
		Messages: []dto.Message{{
			Role:    "user",
			Content: "hello",
		}},
		StreamOptions: &dto.StreamOptions{IncludeUsage: true},
	}

	converted, err := ChatCompletionsRequestToResponsesRequest(req)
	if err != nil {
		t.Fatalf("convert request: %v", err)
	}
	if converted.StreamOptions != nil {
		t.Fatalf("expected include_usage-only options to be omitted from Responses request, got %#v", converted.StreamOptions)
	}
}

func TestChatCompletionsResponseToResponsesUsesStringFunctionArguments(t *testing.T) {
	response, _, err := ChatCompletionsResponseToResponsesResponse(&dto.OpenAITextResponse{
		Id:    "chatcmpl-tool",
		Model: "gpt-test",
		Choices: []dto.OpenAITextResponseChoice{{
			Message: dto.Message{
				Role:      "assistant",
				ToolCalls: json.RawMessage("[{\"id\":\"call_probe\",\"type\":\"function\",\"function\":{\"name\":\"local_probe\",\"arguments\":\"{\\\"step\\\":1}\"}}]"),
			},
		}},
	}, "resp_tool")
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Output) != 1 {
		t.Fatalf("output count = %d", len(response.Output))
	}
	if common.GetJsonType(response.Output[0].Arguments) != "string" ||
		response.Output[0].ArgumentsString() != "{\"step\":1}" {
		t.Fatalf("arguments = %s", string(response.Output[0].Arguments))
	}
}
