package claude

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/tidwall/gjson"
)

func TestPatchClaudeMessageDeltaUsageDataKeepsExistingFields(t *testing.T) {
	originalData := `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":53},"vendor_meta":{"trace_id":"trace_001"}}`
	usage := &dto.ClaudeUsage{
		InputTokens:              100,
		OutputTokens:             53,
		CacheReadInputTokens:     30,
		CacheCreationInputTokens: 50,
		CacheCreation: &dto.ClaudeCacheCreationUsage{
			Ephemeral5mInputTokens: 50,
		},
	}

	patchedData := patchClaudeMessageDeltaUsageData(originalData, usage)

	if got := gjson.Get(patchedData, "type").String(); got != "message_delta" {
		t.Fatalf("unexpected type: %s", got)
	}
	if got := gjson.Get(patchedData, "delta.stop_reason").String(); got != "end_turn" {
		t.Fatalf("unexpected stop reason: %s", got)
	}
	if got := gjson.Get(patchedData, "vendor_meta.trace_id").String(); got != "trace_001" {
		t.Fatalf("unexpected trace id: %s", got)
	}
	if got := gjson.Get(patchedData, "usage.output_tokens").Int(); got != 53 {
		t.Fatalf("unexpected output tokens: %d", got)
	}
	if got := gjson.Get(patchedData, "usage.input_tokens").Int(); got != 100 {
		t.Fatalf("unexpected input tokens: %d", got)
	}
	if got := gjson.Get(patchedData, "usage.cache_read_input_tokens").Int(); got != 30 {
		t.Fatalf("unexpected cache read tokens: %d", got)
	}
	if got := gjson.Get(patchedData, "usage.cache_creation_input_tokens").Int(); got != 50 {
		t.Fatalf("unexpected cache creation tokens: %d", got)
	}
}
