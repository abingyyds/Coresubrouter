package dto

import "testing"

func TestImageRequestTokenCountMetaExcludesImageCount(t *testing.T) {
	req := &ImageRequest{
		Model:   "dall-e-3",
		Prompt:  "a cat",
		N:       4,
		Size:    "1024x1024",
		Quality: "hd",
	}

	meta := req.GetTokenCountMeta()

	if meta.ImagePriceRatio != 2 {
		t.Fatalf("expected image price ratio to exclude n, got %.2f", meta.ImagePriceRatio)
	}
	if got := meta.BillingRatios["n"]; got != 4 {
		t.Fatalf("expected billing ratio n=4, got %.2f", got)
	}
}

func TestImageRequestStreamJSON(t *testing.T) {
	var req ImageRequest
	if err := req.UnmarshalJSON([]byte(`{"model":"gpt-image-1","prompt":"draw a cat","stream":true}`)); err != nil {
		t.Fatalf("unmarshal image request: %v", err)
	}

	if !req.Stream {
		t.Fatal("expected stream to be preserved")
	}
	if !req.IsStream(nil) {
		t.Fatal("expected IsStream to follow stream field")
	}
}

func TestImageResponseHasUsableOutput(t *testing.T) {
	tests := []struct {
		name string
		resp *ImageResponse
		want bool
	}{
		{name: "nil", resp: nil, want: false},
		{name: "empty data", resp: &ImageResponse{}, want: false},
		{name: "empty fields", resp: &ImageResponse{Data: []ImageData{{}}}, want: false},
		{name: "url", resp: &ImageResponse{Data: []ImageData{{Url: "https://example.com/image.png"}}}, want: true},
		{name: "base64", resp: &ImageResponse{Data: []ImageData{{B64Json: "abc"}}}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.resp.HasUsableOutput(); got != tt.want {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}
