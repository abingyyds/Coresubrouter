package openai

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/gin-gonic/gin"
)

func TestRememberResponsesOutputIdentityCollectsResponseAndItemIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)

	rememberResponsesOutputIdentity(c, &dto.OpenAIResponsesResponse{
		ID: "resp_turn",
		Output: []dto.ResponsesOutput{
			{Type: "message", ID: "msg_answer"},
			{Type: "custom_tool_call", ID: "ctc_patch"},
		},
	})
	rememberResponsesOutputItemID(c, "ctc_patch")

	if got := common.GetContextKeyString(c, constant.ContextKeyOpenAIResponseId); got != "resp_turn" {
		t.Fatalf("response id = %q, want resp_turn", got)
	}
	itemIDs, ok := common.GetContextKeyType[[]string](c, constant.ContextKeyOpenAIResponseItemIds)
	if !ok {
		t.Fatal("expected output item IDs in context")
	}
	if len(itemIDs) != 2 || itemIDs[0] != "msg_answer" || itemIDs[1] != "ctc_patch" {
		t.Fatalf("unexpected output item IDs: %#v", itemIDs)
	}
}
