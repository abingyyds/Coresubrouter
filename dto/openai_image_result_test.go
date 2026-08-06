package dto

import "testing"

const onePixelPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestIsUsableBase64Image(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "png", value: onePixelPNGBase64, want: true},
		{name: "empty", value: "", want: false},
		{name: "invalid base64", value: "not-base64", want: false},
		{name: "non image", value: "aGVsbG8gd29ybGQh", want: false},
		{name: "truncated png", value: "iVBORw0KGgo=", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsUsableBase64Image(tt.value); got != tt.want {
				t.Fatalf("IsUsableBase64Image() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResponsesImageGenerationRequiresResult(t *testing.T) {
	response := &OpenAIResponsesResponse{Output: []ResponsesOutput{{
		Type:    ResponsesOutputTypeImageGenerationCall,
		Quality: "high",
		Size:    "1024x1024",
	}}}
	if !response.HasImageGenerationCall() {
		t.Fatal("expected image generation metadata to be detected")
	}
	if response.HasUsableImageGenerationResult() {
		t.Fatal("metadata-only image generation call must not be usable")
	}

	response.Output[0].Result = onePixelPNGBase64
	if !response.HasUsableImageGenerationResult() {
		t.Fatal("expected valid image result to be usable")
	}
	if !response.HasCompleteImageGenerationResults() {
		t.Fatal("expected complete image results")
	}

	response.Output = append(response.Output, ResponsesOutput{Type: ResponsesOutputTypeImageGenerationCall})
	if response.HasCompleteImageGenerationResults() {
		t.Fatal("partial multi-image response must not be complete")
	}
}

func TestImageResponseHasUsableBase64Output(t *testing.T) {
	response := &ImageResponse{Data: []ImageData{{Url: "https://example.com/image.png"}}}
	if response.HasUsableBase64Output() {
		t.Fatal("URL-only response must not satisfy inline image delivery")
	}
	response.Data[0].B64Json = onePixelPNGBase64
	if !response.HasUsableBase64Output() {
		t.Fatal("expected valid b64_json image to satisfy inline delivery")
	}
	response.Data = append(response.Data, ImageData{Url: "https://example.com/second.png"})
	if response.HasUsableBase64Output() {
		t.Fatal("partial multi-image response must not satisfy inline delivery")
	}
}
