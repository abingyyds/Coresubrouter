package common

import "strings"

var (
	// OpenAIResponseOnlyModels is a list of models that are only available for OpenAI responses.
	OpenAIResponseOnlyModels = []string{
		"o3-pro",
		"o3-deep-research",
		"o4-mini-deep-research",
	}
	ImageGenerationModels = []string{
		"dall-e-3",
		"dall-e-2",
		"gpt-image-1",
		"gpt-image-2-4k",
		"gpt-image-2",
		"gptimage",
		"grok-imagine-image",
		"grok-2-image",
		"seedream",
		"qwen-image",
		"qwen-image-2.0",
		"wan2.7-image",
		"wan2.6-image",
		"wan2.6-t2i",
		"wan2.5-t2i",
		"wan2.5-i2i",
		"wan2.2-t2i",
		"wan2.1-t2i",
		"wanx2.1-imageedit",
		"z-image",
		"t2i",
		"i2i",
		"imageedit",
		"nano-banana",
		"banana",
		"stable-diffusion",
		"sdxl",
		"midjourney",
		"prefix:imagen-",
		"flux-",
		"flux.1-",
	}
	VideoGenerationModels = []string{
		"sora",
		"jimeng",
		"seedance",
		"veo",
		"kling",
		"video",
		"happyhorse",
		"i2v",
		"t2v",
		"r2v",
		"v2v",
	}
	OpenAITextModels = []string{
		"gpt-",
		"gpt5",
		"gpt4",
		"gpt3",
		"o1",
		"o3",
		"o4",
		"chatgpt",
	}
)

func IsOpenAIResponseOnlyModel(modelName string) bool {
	for _, m := range OpenAIResponseOnlyModels {
		if strings.Contains(modelName, m) {
			return true
		}
	}
	return false
}

func IsImageGenerationModel(modelName string) bool {
	modelName = strings.ToLower(modelName)
	for _, m := range ImageGenerationModels {
		if strings.Contains(modelName, m) {
			return true
		}
		if strings.HasPrefix(m, "prefix:") && strings.HasPrefix(modelName, strings.TrimPrefix(m, "prefix:")) {
			return true
		}
	}
	return false
}

func IsGPTImage2Model(modelName string) bool {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	return modelName == "gpt-image-2" || strings.HasPrefix(modelName, "gpt-image-2-")
}

func IsGPTImage24KModel(modelName string) bool {
	return strings.EqualFold(strings.TrimSpace(modelName), "gpt-image-2-4k")
}

func IsVideoGenerationModel(modelName string) bool {
	modelName = strings.ToLower(modelName)
	for _, m := range VideoGenerationModels {
		if strings.Contains(modelName, m) {
			return true
		}
	}
	return false
}

func IsOpenAITextModel(modelName string) bool {
	modelName = strings.ToLower(modelName)
	if IsImageGenerationModel(modelName) || IsVideoGenerationModel(modelName) || strings.Contains(modelName, "image") {
		return false
	}
	for _, m := range OpenAITextModels {
		if strings.Contains(modelName, m) {
			return true
		}
	}
	return false
}

func IsKnownNonImageModel(modelName string) bool {
	return IsOpenAITextModel(modelName) || IsVideoGenerationModel(modelName)
}
