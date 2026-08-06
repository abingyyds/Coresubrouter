package service

import (
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/service/openaicompat"
)

func ChatCompletionsRequestToResponsesRequest(req *dto.GeneralOpenAIRequest) (*dto.OpenAIResponsesRequest, error) {
	return openaicompat.ChatCompletionsRequestToResponsesRequest(req)
}

func ResponsesRequestToChatCompletionsRequest(req *dto.OpenAIResponsesRequest) (*dto.GeneralOpenAIRequest, error) {
	return openaicompat.ResponsesRequestToChatCompletionsRequest(req)
}

func ResponsesResponseToChatCompletionsResponse(resp *dto.OpenAIResponsesResponse, id string) (*dto.OpenAITextResponse, *dto.Usage, error) {
	return openaicompat.ResponsesResponseToChatCompletionsResponse(resp, id)
}

func ChatCompletionsResponseToResponsesResponse(resp *dto.OpenAITextResponse, id ...string) (*dto.OpenAIResponsesResponse, *dto.Usage, error) {
	responseID := ""
	if len(id) > 0 {
		responseID = id[0]
	}
	return openaicompat.ChatCompletionsResponseToResponsesResponse(resp, responseID)
}

func ExtractOutputTextFromResponses(resp *dto.OpenAIResponsesResponse) string {
	return openaicompat.ExtractOutputTextFromResponses(resp)
}

func ExtractVideoMarkdownFromResponsesJSON(raw []byte) string {
	return openaicompat.ExtractVideoMarkdownFromResponsesJSON(raw)
}

func ExtractVideoMarkdownFromResponsesEventJSON(raw []byte) string {
	return openaicompat.ExtractVideoMarkdownFromResponsesEventJSON(raw)
}
