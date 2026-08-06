package dto

import (
	"encoding/json"
	"testing"
)

func TestResponsesOutputPreservesNamespace(t *testing.T) {
	var output ResponsesOutput
	if err := json.Unmarshal([]byte(`{"type":"function_call","name":"image","namespace":"mcp__images","arguments":"{}","call_id":"call_1"}`), &output); err != nil {
		t.Fatal(err)
	}
	if output.Namespace != "mcp__images" {
		t.Fatalf("namespace = %q", output.Namespace)
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(encoded) || !containsJSONField(encoded, "namespace", "mcp__images") {
		t.Fatalf("namespace was not preserved: %s", string(encoded))
	}
}

func containsJSONField(data []byte, key, want string) bool {
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return false
	}
	got, _ := payload[key].(string)
	return got == want
}
