package gemini

import (
	"bytes"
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
	"github.com/gin-gonic/gin"
)

func TestGeminiContentImageHandlerConvertsInlineImageToOpenAIResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)

	payload := dto.GeminiChatResponse{
		Candidates: []dto.GeminiChatCandidate{{
			Content: dto.GeminiChatContent{Role: "model", Parts: []dto.GeminiPart{
				{Text: "refined prompt"},
				{InlineData: &dto.GeminiInlineData{MimeType: "image/png", Data: "aW1hZ2U="}},
			}},
		}},
		UsageMetadata: dto.GeminiUsageMetadata{PromptTokenCount: 2, CandidatesTokenCount: 3, TotalTokenCount: 5},
	}
	body, err := common.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	info := &relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeImagesGenerations,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "gemini-3.1-flash-image",
		},
	}
	usage, apiErr := GeminiContentImageHandler(c, info, &http.Response{Body: io.NopCloser(bytes.NewReader(body))})
	if apiErr != nil {
		t.Fatalf("unexpected API error: %v", apiErr)
	}
	if usage == nil || usage.TotalTokens != 5 {
		t.Fatalf("usage = %#v", usage)
	}
	got := recorder.Body.String()
	for _, expected := range []string{`"b64_json":"aW1hZ2U="`, `"revised_prompt":"refined prompt"`} {
		if !strings.Contains(got, expected) {
			t.Fatalf("response missing %s: %s", expected, got)
		}
	}
	if usable, ok := common.GetContextKeyType[bool](c, constant.ContextKeyResponseHasUsableOutput); !ok || !usable {
		t.Fatalf("usable output = %v, present=%t", usable, ok)
	}
}
