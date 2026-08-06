package dto

import (
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
)

func TestImageRequestPreservesEditReferenceFields(t *testing.T) {
	var req ImageRequest
	body := []byte(`{
		"model":"gpt-image-1",
		"prompt":"edit this",
		"images":["file_ref_1","file_ref_2"],
		"reference_images":["https://example.com/reference.png"],
		"mask":"mask_ref",
		"input_fidelity":"high"
	}`)

	if err := common.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal image request: %v", err)
	}

	data, err := common.Marshal(req)
	if err != nil {
		t.Fatalf("marshal image request: %v", err)
	}
	got := string(data)
	for _, want := range []string{
		`"images":["file_ref_1","file_ref_2"]`,
		`"reference_images":["https://example.com/reference.png"]`,
		`"mask":"mask_ref"`,
		`"input_fidelity":"high"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected marshaled request to contain %s, got %s", want, got)
		}
	}
}

func TestImageRequestPreservesGPTImageResolutionFields(t *testing.T) {
	var req ImageRequest
	body := []byte(`{
		"model":"gpt-image-2-4k",
		"prompt":"city at night",
		"aspect_ratio":"16:9",
		"image_size":"4K",
		"output_resolution":"4K"
	}`)

	if err := common.Unmarshal(body, &req); err != nil {
		t.Fatalf("unmarshal image request: %v", err)
	}
	data, err := common.Marshal(req)
	if err != nil {
		t.Fatalf("marshal image request: %v", err)
	}
	got := string(data)
	for _, want := range []string{
		`"aspect_ratio":"16:9"`,
		`"image_size":"4K"`,
		`"output_resolution":"4K"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected marshaled request to contain %s, got %s", want, got)
		}
	}
	if strings.Contains(got, `"stream"`) {
		t.Fatalf("gpt-image-2-4k request must not include unsupported stream field: %s", got)
	}
}
