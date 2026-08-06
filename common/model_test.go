package common

import "testing"

func TestIsVideoGenerationModelRecognizesSeedance(t *testing.T) {
	for _, model := range []string{"seedance-2-0-pro", "veo-3.1", "omni-v2v-no-water"} {
		if !IsVideoGenerationModel(model) {
			t.Fatalf("expected %s to be recognized as video model", model)
		}
	}
}

func TestImageAndTextModelClassification(t *testing.T) {
	if !IsImageGenerationModel("gptimage2") {
		t.Fatal("expected gptimage2 to be recognized as image model alias")
	}
	if !IsImageGenerationModel("grok-imagine-image") {
		t.Fatal("expected grok-imagine-image to be recognized as image model")
	}
	if IsOpenAITextModel("gpt-image-2") {
		t.Fatal("expected gpt-image-2 not to be recognized as text model")
	}
	if !IsKnownNonImageModel("gpt5.5") {
		t.Fatal("expected gpt5.5 to be recognized as known non-image model")
	}
}

func TestAliModelFamiliesAreRecognized(t *testing.T) {
	for _, model := range []string{"qwen-image-2.0-pro", "wan2.7-image-pro", "wan2.6-t2i"} {
		if !IsImageGenerationModel(model) {
			t.Fatalf("expected %s to be recognized as an image model", model)
		}
	}
	for _, model := range []string{"wan2.7-i2v", "wan2.6-t2v", "happyhorse-1.1-r2v"} {
		if !IsVideoGenerationModel(model) {
			t.Fatalf("expected %s to be recognized as a video model", model)
		}
	}
}
