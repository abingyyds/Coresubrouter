package codex

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeUpstreamResponsesInputArgumentsUnwrapsNamespacedObjects(t *testing.T) {
	body := []byte(`{
		"model":"gpt-5.6-sol",
		"input":[
			{"type":"function_call","name":"exec","namespace":"functions","arguments":"{\"cmd\":\"pwd\",\"timeout\":0}","call_id":"call_1"},
			{"type":"function_call","name":"legacy","arguments":"{\"q\":\"weather\"}","call_id":"call_2"},
			{"type":"function_call","name":"broken","namespace":"functions","arguments":"not-json","call_id":"call_3"},
			{"type":"function_call","name":"current","namespace":"functions","arguments":{"q":"already-object"},"call_id":"call_4"}
		]
	}`)

	patched, changed, err := normalizeUpstreamResponsesInputArguments(body)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected namespaced string arguments to be normalized for the Codex upstream")
	}

	var payload struct {
		Input []map[string]json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(patched, &payload); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(payload.Input[0]["arguments"])); got != `{"cmd":"pwd","timeout":0}` {
		t.Fatalf("namespaced upstream arguments = %s, want object", got)
	}
	if got := strings.TrimSpace(string(payload.Input[1]["arguments"])); got != `"{\"q\":\"weather\"}"` {
		t.Fatalf("ordinary function arguments changed: %s", got)
	}
	if got := strings.TrimSpace(string(payload.Input[2]["arguments"])); got != `"not-json"` {
		t.Fatalf("malformed arguments changed: %s", got)
	}
	if got := strings.TrimSpace(string(payload.Input[3]["arguments"])); got != `{"q":"already-object"}` {
		t.Fatalf("object arguments changed: %s", got)
	}
}
