package constant

import "testing"

func TestAliOfficialModelCatalogIncludesCurrentModelStudioModels(t *testing.T) {
	models := GetOfficialChannelModelList(ChannelTypeAli)
	if len(models) < 170 {
		t.Fatalf("Ali official catalog has %d models, want the current expanded catalog", len(models))
	}
	for _, want := range []string{
		"qwen3.7-max",
		"qwen3.7-plus",
		"kimi/kimi-k3",
		"qwen3.6-27b",
		"qwen3.5-plus-2026-04-20",
		"deepseek-v4-pro",
		"qwen3.5-omni-plus",
		"wan2.7-image-pro",
		"qwen-image-2.0-pro",
		"wan2.7-i2v",
		"wan2.7-t2v-2026-06-12",
		"wan2.7-r2v-2026-06-12",
		"wan2.7-videoedit",
		"wan2.6-i2v-flash",
		"happyhorse-1.0-i2v",
		"text-embedding-v4",
		"tongyi-embedding-vision-plus-2026-03-06",
		"tongyi-embedding-vision-flash",
		"qwen3-rerank",
	} {
		found := false
		for _, model := range models {
			if model == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("Ali official catalog does not contain %q", want)
		}
	}

	for _, removed := range []string{
		"qwen2.5-vl-72b-instruct",
		"qwen-plus-character-ja",
		"qwen-max-longcontext",
		"qwq-32b",
		"qwen3.5-livetranslate-flash",
		"deepseek-r1-distill-llama-70b",
		"glm-4.7-flashx",
		"glm-4.6v",
		"MiniMax-M3",
		"MiniMax-M2.7",
		"wan2.1-t2i-plus",
	} {
		for _, model := range models {
			if model == removed {
				t.Fatalf("Ali official catalog still contains retired model %q", removed)
			}
		}
	}
}
