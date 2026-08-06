package openai

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type normalizedResponsesStreamEvent struct {
	Response dto.ResponsesStreamResponse
	Data     string
}

// responsesStreamNormalizer repairs incomplete Responses streams without
// discarding provider-specific fields. Upstream payloads are patched in place,
// while missing lifecycle events are synthesized from complete output items.
type responsesStreamNormalizer struct {
	nextSequence  int
	created       bool
	inProgress    bool
	added         map[string]bool
	done          map[string]bool
	argumentsDone map[string]bool
	contentAdded  map[string]bool
	textDone      map[string]bool
	contentDone   map[string]bool
}

func newResponsesStreamNormalizer() *responsesStreamNormalizer {
	return &responsesStreamNormalizer{
		added:         make(map[string]bool),
		done:          make(map[string]bool),
		argumentsDone: make(map[string]bool),
		contentAdded:  make(map[string]bool),
		textDone:      make(map[string]bool),
		contentDone:   make(map[string]bool),
	}
}

func (n *responsesStreamNormalizer) normalize(streamResponse dto.ResponsesStreamResponse, data string) ([]normalizedResponsesStreamEvent, error) {
	if n == nil {
		return nil, fmt.Errorf("responses stream normalizer is nil")
	}

	switch streamResponse.Type {
	case "response.created":
		if n.created {
			return nil, nil
		}
		n.created = true
		events, err := n.originalEvent(streamResponse, data)
		if err != nil {
			return nil, err
		}
		if !n.inProgress && streamResponse.Response != nil {
			n.inProgress = true
			progress, err := n.syntheticEvent("response.in_progress", dto.ResponsesStreamResponse{
				Response: responsesInProgressSnapshot(streamResponse.Response),
			})
			if err != nil {
				return nil, err
			}
			events = append(events, progress)
		}
		return events, nil

	case "response.in_progress":
		events, err := n.ensureStarted(streamResponse.Response)
		if err != nil {
			return nil, err
		}
		if n.inProgress {
			return events, nil
		}
		n.inProgress = true
		original, err := n.originalEvent(streamResponse, data)
		if err != nil {
			return nil, err
		}
		return append(events, original...), nil
	}

	events, err := n.ensureStarted(streamResponse.Response)
	if err != nil {
		return nil, err
	}

	switch streamResponse.Type {
	case dto.ResponsesOutputTypeItemAdded:
		itemEvents, err := n.outputItemAdded(streamResponse, data)
		return append(events, itemEvents...), err
	case "response.content_part.added":
		partEvents, err := n.contentPartAdded(streamResponse, data)
		return append(events, partEvents...), err
	case "response.output_text.done":
		textEvents, err := n.outputTextDone(streamResponse, data)
		return append(events, textEvents...), err
	case "response.content_part.done":
		partEvents, err := n.contentPartDone(streamResponse, data)
		return append(events, partEvents...), err
	case "response.function_call_arguments.done":
		key := responsesStreamItemKey(streamResponse.Item, streamResponse.ItemID, streamResponse.OutputIndex)
		if strings.TrimSpace(dto.ResponsesArgumentsString(streamResponse.Arguments)) == "" {
			return events, nil
		}
		if key != "" && n.argumentsDone[key] {
			return events, nil
		}
		if key != "" {
			n.argumentsDone[key] = true
		}
		original, err := n.originalEvent(streamResponse, data)
		return append(events, original...), err
	case dto.ResponsesOutputTypeItemDone:
		itemEvents, err := n.outputItemDone(streamResponse, data)
		return append(events, itemEvents...), err
	case "response.completed":
		if streamResponse.Response != nil {
			for outputIndex := range streamResponse.Response.Output {
				itemEvents, itemErr := n.ensureCompleteOutputItem(streamResponse.Response.Output[outputIndex], outputIndex)
				if itemErr != nil {
					return nil, itemErr
				}
				events = append(events, itemEvents...)
			}
		}
	}

	original, err := n.originalEvent(streamResponse, data)
	return append(events, original...), err
}

func (n *responsesStreamNormalizer) ensureStarted(response *dto.OpenAIResponsesResponse) ([]normalizedResponsesStreamEvent, error) {
	if response == nil {
		return nil, nil
	}
	events := make([]normalizedResponsesStreamEvent, 0, 2)
	if !n.created {
		n.created = true
		created, err := n.syntheticEvent("response.created", dto.ResponsesStreamResponse{
			Response: responsesInProgressSnapshot(response),
		})
		if err != nil {
			return nil, err
		}
		events = append(events, created)
	}
	if !n.inProgress {
		n.inProgress = true
		progress, err := n.syntheticEvent("response.in_progress", dto.ResponsesStreamResponse{
			Response: responsesInProgressSnapshot(response),
		})
		if err != nil {
			return nil, err
		}
		events = append(events, progress)
	}
	return events, nil
}

func responsesInProgressSnapshot(response *dto.OpenAIResponsesResponse) *dto.OpenAIResponsesResponse {
	if response == nil {
		return nil
	}
	progress := *response
	if progress.Object == "" {
		progress.Object = "response"
	}
	progress.Status = "in_progress"
	progress.Error = nil
	progress.IncompleteDetails = nil
	progress.Output = []dto.ResponsesOutput{}
	progress.Usage = nil
	return &progress
}

func (n *responsesStreamNormalizer) outputItemAdded(streamResponse dto.ResponsesStreamResponse, data string) ([]normalizedResponsesStreamEvent, error) {
	key := responsesStreamItemKey(streamResponse.Item, streamResponse.ItemID, streamResponse.OutputIndex)
	if key != "" && n.added[key] {
		return nil, nil
	}
	if key != "" {
		n.added[key] = true
	}
	events, err := n.originalEvent(streamResponse, data)
	if err != nil {
		return nil, err
	}
	if streamResponse.Item != nil && streamResponse.Item.Type == "message" {
		contentEvents, contentErr := n.ensureContentAdded(streamResponse.Item.ID, streamResponse.OutputIndex, 0)
		if contentErr != nil {
			return nil, contentErr
		}
		events = append(events, contentEvents...)
	}
	return events, nil
}

func (n *responsesStreamNormalizer) contentPartAdded(streamResponse dto.ResponsesStreamResponse, data string) ([]normalizedResponsesStreamEvent, error) {
	key := responsesStreamContentKey(streamResponse.ItemID, streamResponse.OutputIndex, streamResponse.ContentIndex)
	if key != "" && n.contentAdded[key] {
		return nil, nil
	}
	if key != "" {
		n.contentAdded[key] = true
	}
	return n.originalEvent(streamResponse, data)
}

func (n *responsesStreamNormalizer) outputTextDone(streamResponse dto.ResponsesStreamResponse, data string) ([]normalizedResponsesStreamEvent, error) {
	contentIndex := intValue(streamResponse.ContentIndex)
	events, err := n.ensureContentAdded(streamResponse.ItemID, streamResponse.OutputIndex, contentIndex)
	if err != nil {
		return nil, err
	}
	key := responsesStreamContentKey(streamResponse.ItemID, streamResponse.OutputIndex, streamResponse.ContentIndex)
	if strings.TrimSpace(streamResponse.Text) != "" && (key == "" || !n.textDone[key]) {
		if key != "" {
			n.textDone[key] = true
		}
		original, originalErr := n.originalEvent(streamResponse, data)
		if originalErr != nil {
			return nil, originalErr
		}
		events = append(events, original...)
	}
	return events, nil
}

func (n *responsesStreamNormalizer) contentPartDone(streamResponse dto.ResponsesStreamResponse, data string) ([]normalizedResponsesStreamEvent, error) {
	contentIndex := intValue(streamResponse.ContentIndex)
	events, err := n.ensureContentAdded(streamResponse.ItemID, streamResponse.OutputIndex, contentIndex)
	if err != nil {
		return nil, err
	}
	key := responsesStreamContentKey(streamResponse.ItemID, streamResponse.OutputIndex, streamResponse.ContentIndex)
	if streamResponse.Part != nil && streamResponse.Part.Type == "output_text" && (key == "" || !n.textDone[key]) {
		if key != "" {
			n.textDone[key] = true
		}
		textDone, textErr := n.syntheticOutputTextDone(streamResponse.ItemID, streamResponse.OutputIndex, contentIndex, streamResponse.Part.Text)
		if textErr != nil {
			return nil, textErr
		}
		events = append(events, textDone)
	}
	if key != "" && n.contentDone[key] {
		return events, nil
	}
	if key != "" {
		n.contentDone[key] = true
	}
	original, originalErr := n.originalEvent(streamResponse, data)
	return append(events, original...), originalErr
}

func (n *responsesStreamNormalizer) outputItemDone(streamResponse dto.ResponsesStreamResponse, data string) ([]normalizedResponsesStreamEvent, error) {
	if streamResponse.Item == nil {
		return n.originalEvent(streamResponse, data)
	}
	key := responsesStreamItemKey(streamResponse.Item, streamResponse.ItemID, streamResponse.OutputIndex)
	events, err := n.ensureItemAdded(*streamResponse.Item, intValue(streamResponse.OutputIndex))
	if err != nil {
		return nil, err
	}
	completionEvents, err := n.ensureItemPartsDone(*streamResponse.Item, intValue(streamResponse.OutputIndex))
	if err != nil {
		return nil, err
	}
	events = append(events, completionEvents...)
	if key != "" && n.done[key] {
		return events, nil
	}
	if key != "" {
		n.done[key] = true
	}
	original, originalErr := n.originalEvent(streamResponse, data)
	return append(events, original...), originalErr
}

func (n *responsesStreamNormalizer) ensureCompleteOutputItem(item dto.ResponsesOutput, outputIndex int) ([]normalizedResponsesStreamEvent, error) {
	events, err := n.ensureItemAdded(item, outputIndex)
	if err != nil {
		return nil, err
	}
	partEvents, err := n.ensureItemPartsDone(item, outputIndex)
	if err != nil {
		return nil, err
	}
	events = append(events, partEvents...)
	key := responsesStreamItemKey(&item, "", intPointer(outputIndex))
	if key != "" && n.done[key] {
		return events, nil
	}
	if key != "" {
		n.done[key] = true
	}
	item = normalizeResponsesOutputArguments(item)
	done, err := n.syntheticEvent(dto.ResponsesOutputTypeItemDone, dto.ResponsesStreamResponse{
		OutputIndex: intPointer(outputIndex),
		Item:        &item,
	})
	if err != nil {
		return nil, err
	}
	return append(events, done), nil
}

func (n *responsesStreamNormalizer) ensureItemAdded(item dto.ResponsesOutput, outputIndex int) ([]normalizedResponsesStreamEvent, error) {
	key := responsesStreamItemKey(&item, "", intPointer(outputIndex))
	if key != "" && n.added[key] {
		return nil, nil
	}
	if key != "" {
		n.added[key] = true
	}
	addedItem := normalizeResponsesOutputArguments(item)
	addedItem.Status = "in_progress"
	switch addedItem.Type {
	case "function_call":
		addedItem.Arguments = jsonStringArgumentsForResponses("")
	case "message":
		addedItem.Content = []dto.ResponsesOutputContent{}
	}
	added, err := n.syntheticEvent(dto.ResponsesOutputTypeItemAdded, dto.ResponsesStreamResponse{
		OutputIndex: intPointer(outputIndex),
		Item:        &addedItem,
	})
	if err != nil {
		return nil, err
	}
	events := []normalizedResponsesStreamEvent{added}
	if item.Type == "message" {
		contentEvents, contentErr := n.ensureContentAdded(item.ID, intPointer(outputIndex), 0)
		if contentErr != nil {
			return nil, contentErr
		}
		events = append(events, contentEvents...)
	}
	return events, nil
}

func (n *responsesStreamNormalizer) ensureItemPartsDone(item dto.ResponsesOutput, outputIndex int) ([]normalizedResponsesStreamEvent, error) {
	switch item.Type {
	case "function_call":
		key := responsesStreamItemKey(&item, "", intPointer(outputIndex))
		if key != "" && n.argumentsDone[key] {
			return nil, nil
		}
		if key != "" {
			n.argumentsDone[key] = true
		}
		done, err := n.syntheticEvent("response.function_call_arguments.done", dto.ResponsesStreamResponse{
			OutputIndex: intPointer(outputIndex),
			ItemID:      item.ID,
			Arguments:   jsonStringArgumentsForResponses(item.ArgumentsString()),
		})
		if err != nil {
			return nil, err
		}
		return []normalizedResponsesStreamEvent{done}, nil

	case "message":
		events := make([]normalizedResponsesStreamEvent, 0)
		for contentIndex, part := range item.Content {
			if part.Type != "output_text" {
				continue
			}
			contentEvents, err := n.ensureContentAdded(item.ID, intPointer(outputIndex), contentIndex)
			if err != nil {
				return nil, err
			}
			events = append(events, contentEvents...)
			key := responsesStreamContentKey(item.ID, intPointer(outputIndex), intPointer(contentIndex))
			if key == "" || !n.textDone[key] {
				if key != "" {
					n.textDone[key] = true
				}
				textDone, textErr := n.syntheticOutputTextDone(item.ID, intPointer(outputIndex), contentIndex, part.Text)
				if textErr != nil {
					return nil, textErr
				}
				events = append(events, textDone)
			}
			if key == "" || !n.contentDone[key] {
				if key != "" {
					n.contentDone[key] = true
				}
				partDone, partErr := n.syntheticContentPartDone(item.ID, intPointer(outputIndex), contentIndex, part.Text)
				if partErr != nil {
					return nil, partErr
				}
				events = append(events, partDone)
			}
		}
		return events, nil
	}
	return nil, nil
}

func (n *responsesStreamNormalizer) ensureContentAdded(itemID string, outputIndex *int, contentIndex int) ([]normalizedResponsesStreamEvent, error) {
	key := responsesStreamContentKey(itemID, outputIndex, intPointer(contentIndex))
	if key != "" && n.contentAdded[key] {
		return nil, nil
	}
	if key != "" {
		n.contentAdded[key] = true
	}
	added, err := n.syntheticEvent("response.content_part.added", dto.ResponsesStreamResponse{
		OutputIndex:  outputIndex,
		ContentIndex: intPointer(contentIndex),
		ItemID:       itemID,
		Part: &dto.ResponsesReasoningSummaryPart{
			Type:        "output_text",
			Text:        "",
			Annotations: []interface{}{},
			Logprobs:    []interface{}{},
		},
	})
	if err != nil {
		return nil, err
	}
	return []normalizedResponsesStreamEvent{added}, nil
}

func (n *responsesStreamNormalizer) syntheticOutputTextDone(itemID string, outputIndex *int, contentIndex int, value string) (normalizedResponsesStreamEvent, error) {
	emptyLogprobs := []interface{}{}
	return n.syntheticEvent("response.output_text.done", dto.ResponsesStreamResponse{
		OutputIndex:  outputIndex,
		ContentIndex: intPointer(contentIndex),
		ItemID:       itemID,
		Text:         value,
		Logprobs:     &emptyLogprobs,
	})
}

func (n *responsesStreamNormalizer) syntheticContentPartDone(itemID string, outputIndex *int, contentIndex int, value string) (normalizedResponsesStreamEvent, error) {
	return n.syntheticEvent("response.content_part.done", dto.ResponsesStreamResponse{
		OutputIndex:  outputIndex,
		ContentIndex: intPointer(contentIndex),
		ItemID:       itemID,
		Part: &dto.ResponsesReasoningSummaryPart{
			Type:        "output_text",
			Text:        value,
			Annotations: []interface{}{},
			Logprobs:    []interface{}{},
		},
	})
}

func (n *responsesStreamNormalizer) originalEvent(streamResponse dto.ResponsesStreamResponse, data string) ([]normalizedResponsesStreamEvent, error) {
	sequence := n.nextSequence
	n.nextSequence++
	streamResponse.SequenceNumber = intPointer(sequence)
	normalizedData, err := normalizeResponsesStreamEventJSON(data, sequence)
	if err != nil {
		return nil, err
	}
	return []normalizedResponsesStreamEvent{{Response: streamResponse, Data: normalizedData}}, nil
}

func (n *responsesStreamNormalizer) syntheticEvent(eventType string, streamResponse dto.ResponsesStreamResponse) (normalizedResponsesStreamEvent, error) {
	sequence := n.nextSequence
	n.nextSequence++
	streamResponse.Type = eventType
	streamResponse.SequenceNumber = intPointer(sequence)
	body, err := common.Marshal(streamResponse)
	if err != nil {
		return normalizedResponsesStreamEvent{}, err
	}
	return normalizedResponsesStreamEvent{Response: streamResponse, Data: string(body)}, nil
}

func normalizeResponsesStreamEventJSON(data string, sequence int) (string, error) {
	normalized, err := sjson.Set(data, "sequence_number", sequence)
	if err != nil {
		return "", err
	}
	for _, path := range []string{"arguments", "item.arguments"} {
		normalized, err = normalizeResponsesArgumentsAtPath(normalized, path)
		if err != nil {
			return "", err
		}
	}
	outputs := gjson.Get(normalized, "response.output")
	if outputs.IsArray() {
		for outputIndex := range outputs.Array() {
			normalized, err = normalizeResponsesArgumentsAtPath(normalized, "response.output."+strconv.Itoa(outputIndex)+".arguments")
			if err != nil {
				return "", err
			}
		}
	}
	return normalized, nil
}

// normalizeResponsesResponseArgumentsJSON preserves provider-specific response
// fields while enforcing the public Responses wire type for function-call
// arguments. Internally we accept objects or strings; downstream clients always
// receive the JSON-encoded string form.
func normalizeResponsesResponseArgumentsJSON(data []byte) ([]byte, error) {
	normalized := string(data)
	outputs := gjson.Get(normalized, "output")
	if !outputs.IsArray() {
		return data, nil
	}

	changed := false
	for outputIndex, output := range outputs.Array() {
		if output.Get("type").String() != "function_call" {
			continue
		}
		path := "output." + strconv.Itoa(outputIndex) + ".arguments"
		value := gjson.Get(normalized, path)
		if !value.Exists() || value.Type == gjson.String || value.Type == gjson.Null {
			continue
		}
		var err error
		normalized, err = sjson.Set(normalized, path, value.Raw)
		if err != nil {
			return nil, err
		}
		changed = true
	}
	if !changed {
		return data, nil
	}
	return []byte(normalized), nil
}

func normalizeResponsesArgumentsAtPath(data string, path string) (string, error) {
	value := gjson.Get(data, path)
	if !value.Exists() || value.Type == gjson.String || value.Type == gjson.Null {
		return data, nil
	}
	return sjson.Set(data, path, value.Raw)
}

func normalizeResponsesOutputArguments(item dto.ResponsesOutput) dto.ResponsesOutput {
	if item.Type == "function_call" {
		item.Arguments = jsonStringArgumentsForResponses(item.ArgumentsString())
	}
	return item
}

func responsesStreamItemKey(item *dto.ResponsesOutput, itemID string, outputIndex *int) string {
	// output_index is the stable identity for an output item across the SSE
	// lifecycle. Some OpenAI-compatible providers omit item IDs from certain
	// events or regenerate them in response.completed; preferring those IDs
	// would make one logical item look new and synthesize duplicate done events.
	if outputIndex != nil {
		return "index:" + strconv.Itoa(*outputIndex)
	}
	if item != nil && strings.TrimSpace(item.ID) != "" {
		return "id:" + strings.TrimSpace(item.ID)
	}
	if strings.TrimSpace(itemID) != "" {
		return "id:" + strings.TrimSpace(itemID)
	}
	return ""
}

func responsesStreamContentKey(itemID string, outputIndex *int, contentIndex *int) string {
	itemKey := responsesStreamItemKey(nil, itemID, outputIndex)
	if itemKey == "" {
		return ""
	}
	return itemKey + ":content:" + strconv.Itoa(intValue(contentIndex))
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
