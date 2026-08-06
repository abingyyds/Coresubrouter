package codex

import (
	"encoding/json"
	"strings"
)

// normalizeUpstreamResponsesInputArguments adapts public Responses wire items
// to the private ChatGPT Codex upstream. Public function_call arguments remain
// JSON strings everywhere else; only namespaced calls sent to this upstream
// are unwrapped into JSON objects.
func normalizeUpstreamResponsesInputArguments(body []byte) ([]byte, bool, error) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return body, false, nil
	}

	inputRaw, ok := payload["input"]
	if !ok || len(inputRaw) == 0 {
		return body, false, nil
	}

	var items []json.RawMessage
	if err := json.Unmarshal(inputRaw, &items); err != nil {
		return body, false, nil
	}

	changed := false
	for i, itemRaw := range items {
		var item map[string]json.RawMessage
		if err := json.Unmarshal(itemRaw, &item); err != nil {
			continue
		}

		var itemType string
		if err := json.Unmarshal(item["type"], &itemType); err != nil || itemType != "function_call" {
			continue
		}
		var namespace string
		if err := json.Unmarshal(item["namespace"], &namespace); err != nil || strings.TrimSpace(namespace) == "" {
			continue
		}

		argumentsRaw, exists := item["arguments"]
		if !exists {
			continue
		}
		var argumentsString string
		if err := json.Unmarshal(argumentsRaw, &argumentsString); err != nil {
			continue
		}
		var argumentsObject map[string]json.RawMessage
		if err := json.Unmarshal([]byte(argumentsString), &argumentsObject); err != nil || argumentsObject == nil {
			continue
		}
		argumentsObjectRaw, err := json.Marshal(argumentsObject)
		if err != nil {
			return nil, false, err
		}
		item["arguments"] = argumentsObjectRaw

		patchedItem, err := json.Marshal(item)
		if err != nil {
			return nil, false, err
		}
		items[i] = patchedItem
		changed = true
	}

	if !changed {
		return body, false, nil
	}

	patchedInput, err := json.Marshal(items)
	if err != nil {
		return nil, false, err
	}
	payload["input"] = patchedInput
	patchedBody, err := json.Marshal(payload)
	if err != nil {
		return nil, false, err
	}
	return patchedBody, true, nil
}
