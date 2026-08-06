package dto

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGeminiChatRequestIsStreamDetectsPathAction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1beta/models/gemini-2.0-flash:streamGenerateContent", nil)

	req := &GeminiChatRequest{}
	if !req.IsStream(c) {
		t.Fatalf("expected stream request to be detected from URL path")
	}
}
