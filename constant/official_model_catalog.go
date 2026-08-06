package constant

var GeminiRetiredOfficialModelCatalog = []string{
	"aqa",
}

// DoubaoVideoOfficialModelCatalog contains the currently callable Seedance
// model IDs published by Volcengine Ark. Seedance 2.5 is intentionally not
// included yet: its model information and pricing are public, but the official
// video-generation documentation still marks API access as upcoming.
//
// Sources:
//   - https://www.volcengine.com/docs/82379/1330310
//   - https://www.volcengine.com/docs/82379/1520757
//
// Verified on 2026-08-03.
var DoubaoVideoOfficialModelCatalog = []string{
	"doubao-seedance-2-0-260128",
	"doubao-seedance-2-0-fast-260128",
	"doubao-seedance-2-0-mini-260615",
	"doubao-seedance-1-5-pro-251215",
	"doubao-seedance-1-0-pro-250528",
	"doubao-seedance-1-0-pro-fast-251015",
}

var OfficialChannelModelCatalog = map[int][]string{
	ChannelTypeOpenAI: {
		"gpt-5.5",
		"gpt-5.4", "gpt-5.4-2026-03-05", "gpt-5.4-pro", "gpt-5.4-pro-2026-03-05",
		"gpt-5.3-chat-latest", "gpt-5.3-codex", "gpt-5.3-codex-spark",
		"gpt-5.2", "gpt-5.2-2025-12-11", "gpt-5.2-chat-latest", "gpt-5.2-pro", "gpt-5.2-pro-2025-12-11", "gpt-5.2-codex",
		"gpt-5.1", "gpt-5.1-2025-11-13", "gpt-5.1-chat-latest", "gpt-5.1-codex", "gpt-5.1-codex-mini", "gpt-5.1-codex-max",
		"gpt-5", "gpt-5-2025-08-07", "gpt-5-chat-latest", "gpt-5-mini", "gpt-5-mini-2025-08-07", "gpt-5-nano", "gpt-5-nano-2025-08-07", "gpt-5-codex", "gpt-5-pro", "gpt-5-pro-2025-10-06", "gpt-5-search-api", "gpt-5-search-api-2025-10-14",
		"o4-mini-deep-research", "o4-mini-deep-research-2025-06-26", "o4-mini", "o4-mini-2025-04-16",
		"o3-deep-research", "o3-deep-research-2025-06-26", "o3-pro", "o3-pro-2025-06-10", "o3", "o3-2025-04-16", "o3-mini", "o3-mini-2025-01-31", "o3-mini-high", "o3-mini-2025-01-31-high", "o3-mini-low", "o3-mini-2025-01-31-low", "o3-mini-medium", "o3-mini-2025-01-31-medium",
		"o1", "o1-2024-12-17", "o1-preview", "o1-preview-2024-09-12", "o1-mini", "o1-mini-2024-09-12", "o1-pro", "o1-pro-2025-03-19",
		"gpt-4.5-preview", "gpt-4.5-preview-2025-02-27",
		"gpt-4.1", "gpt-4.1-2025-04-14", "gpt-4.1-mini", "gpt-4.1-mini-2025-04-14", "gpt-4.1-nano", "gpt-4.1-nano-2025-04-14",
		"chatgpt-4o-latest", "gpt-4o", "gpt-4o-2024-05-13", "gpt-4o-2024-08-06", "gpt-4o-2024-11-20", "gpt-4o-mini", "gpt-4o-mini-2024-07-18",
		"gpt-4o-transcribe", "gpt-4o-transcribe-diarize", "gpt-4o-search-preview", "gpt-4o-search-preview-2025-03-11", "gpt-4o-mini-transcribe", "gpt-4o-mini-transcribe-2025-03-20", "gpt-4o-mini-transcribe-2025-12-15", "gpt-4o-mini-tts", "gpt-4o-mini-tts-2025-03-20", "gpt-4o-mini-tts-2025-12-15", "gpt-4o-mini-search-preview", "gpt-4o-mini-search-preview-2025-03-11",
		"gpt-4", "gpt-4-0613", "gpt-4-1106-preview", "gpt-4-0125-preview", "gpt-4-32k", "gpt-4-32k-0613", "gpt-4-turbo-preview", "gpt-4-turbo", "gpt-4-turbo-2024-04-09", "gpt-4-vision-preview",
		"gpt-3.5-turbo", "gpt-3.5-turbo-0613", "gpt-3.5-turbo-1106", "gpt-3.5-turbo-0125", "gpt-3.5-turbo-16k", "gpt-3.5-turbo-16k-0613", "gpt-3.5-turbo-instruct", "gpt-3.5-turbo-instruct-0914",
		"gpt-audio", "gpt-audio-2025-08-28", "gpt-audio-mini", "gpt-audio-mini-2025-10-06", "gpt-audio-mini-2025-12-15", "gpt-audio-1.5",
		"gpt-realtime", "gpt-realtime-2025-08-28", "gpt-realtime-mini", "gpt-realtime-mini-2025-10-06", "gpt-realtime-mini-2025-12-15", "gpt-realtime-1.5",
		"gpt-4o-audio-preview", "gpt-4o-audio-preview-2024-10-01", "gpt-4o-audio-preview-2024-12-17", "gpt-4o-audio-preview-2025-06-03",
		"gpt-4o-mini-audio-preview", "gpt-4o-mini-audio-preview-2024-12-17",
		"gpt-4o-realtime-preview", "gpt-4o-realtime-preview-2024-10-01", "gpt-4o-realtime-preview-2024-12-17", "gpt-4o-realtime-preview-2025-06-03",
		"gpt-4o-mini-realtime-preview", "gpt-4o-mini-realtime-preview-2024-12-17",
		"text-embedding-ada-002", "text-embedding-3-small", "text-embedding-3-large",
		"text-curie-001", "text-babbage-001", "text-ada-001", "text-davinci-edit-001", "davinci-002", "babbage-002",
		"text-moderation-latest", "text-moderation-stable", "omni-moderation-latest", "omni-moderation-2024-09-26",
		"dall-e-2", "dall-e-3", "gpt-image-1", "gpt-image-1-mini", "gpt-image-1.5", "gpt-image-2", "gpt-image-2-4k", "chatgpt-image-latest",
		"whisper-1", "tts-1", "tts-1-1106", "tts-1-hd", "tts-1-hd-1106",
		"computer-use-preview", "computer-use-preview-2025-03-11",
		"sora-2", "sora-2-pro",
	},
	ChannelTypeAnthropic: {
		"claude-opus-5", "claude-opus-5-max", "claude-opus-5-xhigh", "claude-opus-5-high", "claude-opus-5-medium", "claude-opus-5-low", "claude-opus-5-thinking",
		"claude-sonnet-5", "claude-sonnet-5-max", "claude-sonnet-5-xhigh", "claude-sonnet-5-high", "claude-sonnet-5-medium", "claude-sonnet-5-low", "claude-sonnet-5-thinking",
		"claude-fable-5", "claude-fable-5-max", "claude-fable-5-xhigh", "claude-fable-5-high", "claude-fable-5-medium", "claude-fable-5-low", "claude-fable-5-thinking",
		"claude-opus-4-8", "claude-opus-4-8-max", "claude-opus-4-8-xhigh", "claude-opus-4-8-high", "claude-opus-4-8-medium", "claude-opus-4-8-low", "claude-opus-4-8-thinking",
		"claude-opus-4-7", "claude-opus-4-7-max", "claude-opus-4-7-xhigh", "claude-opus-4-7-high", "claude-opus-4-7-medium", "claude-opus-4-7-low", "claude-opus-4-7-thinking",
		"claude-opus-4-6", "claude-opus-4-6-max", "claude-opus-4-6-high", "claude-opus-4-6-medium", "claude-opus-4-6-low", "claude-sonnet-4-6",
		"claude-opus-4-5-20251101", "claude-opus-4-5-20251101-thinking", "claude-sonnet-4-5-20250929", "claude-sonnet-4-5-20250929-thinking", "claude-haiku-4-5-20251001",
		"claude-opus-4-1-20250805", "claude-opus-4-1-20250805-thinking", "claude-opus-4-20250514", "claude-opus-4-20250514-thinking", "claude-sonnet-4-20250514", "claude-sonnet-4-20250514-thinking",
		"claude-3-7-sonnet-20250219", "claude-3-7-sonnet-20250219-thinking", "claude-3-5-sonnet-20241022", "claude-3-5-sonnet-20240620", "claude-3-5-haiku-20241022", "claude-3-opus-20240229", "claude-3-sonnet-20240229", "claude-3-haiku-20240307",
	},
	ChannelTypeOpenRouter: {
		"openrouter/auto", "openrouter/auto-beta", "openrouter/free", "openrouter/bodybuilder", "openrouter/fusion", "openrouter/pareto-code",
		"google/gemini-3.5-flash-lite", "google/gemini-3.6-flash",
		"meituan/longcat-2.0", "moonshotai/kimi-k3", "thinkingmachines/inkling",
	},
	ChannelTypeGemini: {
		"gemini-3.6-flash", "gemini-3.5-flash", "gemini-3.5-flash-lite", "gemini-3.5-flash-preview", "gemini-3.1-pro-preview", "gemini-3.1-pro-preview-customtools", "gemini-3.1-flash-lite", "gemini-3.1-flash-lite-preview", "gemini-3-flash-preview", "gemini-3-pro-preview",
		"gemini-2.5-flash", "gemini-2.5-pro", "gemini-2.5-flash-lite", "gemini-2.5-flash-lite-preview-09-2025", "gemini-flash-latest", "gemini-flash-lite-latest", "gemini-pro-latest",
		"gemini-2.0-flash", "gemini-2.0-flash-001", "gemini-2.0-flash-lite", "gemini-2.0-flash-lite-001",
		"gemini-2.5-flash-native-audio-latest", "gemini-2.5-flash-native-audio-preview-09-2025", "gemini-2.5-flash-native-audio-preview-12-2025", "gemini-2.5-flash-preview-tts", "gemini-2.5-pro-preview-tts",
		"gemini-3-pro-image", "gemini-3-pro-image-preview", "nano-banana-pro-preview", "gemini-3.1-flash-image", "gemini-3.1-flash-image-preview", "gemini-2.5-flash-image",
		"imagen-4.0-generate-001", "imagen-4.0-ultra-generate-001", "imagen-4.0-fast-generate-001",
		"veo-3.1-generate-001", "veo-3.1-fast-generate-001", "veo-3.1-lite-generate-preview", "veo-3.1-generate-preview", "veo-3.1-fast-generate-preview", "veo-3.0-generate-001", "veo-3.0-fast-generate-001", "veo-2.0-generate-001",
		"gemini-embedding-001", "gemini-embedding-2", "gemini-embedding-2-preview",
		"gemini-2.5-computer-use-preview-10-2025", "gemini-robotics-er-1.5-preview", "deep-research-pro-preview-12-2025",
		"gemma-3-1b-it", "gemma-3-4b-it", "gemma-3-12b-it", "gemma-3-27b-it", "gemma-3n-e4b-it", "gemma-3n-e2b-it",
	},
	ChannelTypeDeepSeek: {
		"deepseek-v4-flash", "deepseek-v4-flash-none", "deepseek-v4-flash-max",
		"deepseek-v4-pro", "deepseek-v4-pro-none", "deepseek-v4-pro-max",
		"deepseek-reasoner", "deepseek-chat",
	},
	ChannelTypeZhipu_v4: {
		"glm-5.2", "glm-5.1", "glm-5", "glm-5-turbo",
		"glm-4.7", "glm-4.7-flashx", "glm-4.7-flash",
		"glm-4.6", "glm-4.5", "glm-4.5-x", "glm-4.5-air", "glm-4.5-airx", "glm-4.5-flash",
		"glm-5v-turbo", "glm-4.6v", "glm-4.6v-flashx", "glm-4.6v-flash", "glm-4.5v", "glm-ocr",
		"glm-4", "glm-4-0520", "glm-4-plus", "glm-4-air", "glm-4-airx", "glm-4-long", "glm-4-flash", "glm-4-alltools", "glm-4v", "glm-4v-plus", "glm-3-turbo",
	},
	ChannelTypeXai: {
		"grok-4.3", "grok-4.3-latest", "grok-latest",
		"grok-4-1-fast-reasoning", "grok-4-1-fast-non-reasoning", "grok-code-fast-1", "grok-4-fast-reasoning", "grok-4-fast-non-reasoning", "grok-4.20-multi-agent-beta-0309", "grok-4", "grok-4-0709", "grok-3-mini", "grok-3", "grok-2-vision-1212",
		"grok-4-1-fast-reasoning-search", "grok-4-1-fast-non-reasoning-search", "grok-4-fast-reasoning-search", "grok-4-fast-non-reasoning-search", "grok-4-0709-search", "grok-3-mini-search", "grok-3-search",
		"grok-3-mini-high", "grok-3-mini-low",
		"grok-imagine-image-pro", "grok-imagine-image", "grok-2-image-1212", "grok-imagine-video",
	},
	ChannelTypeMistral: {
		"mistral-small-latest", "mistral-medium-latest", "mistral-large-latest", "mistral-embed", "open-mistral-7b", "open-mixtral-8x7b",
	},
	ChannelTypeCohere: {
		"command-a-03-2025", "command-r-plus-08-2024", "command-r-08-2024", "command-r-plus", "command-r", "command", "command-nightly", "command-light", "command-light-nightly", "c4ai-aya-23-35b", "c4ai-aya-23-8b", "rerank-english-v3.0", "rerank-multilingual-v3.0", "rerank-english-v2.0", "rerank-multilingual-v2.0",
	},
	ChannelTypeJina: {
		"jina-reranker-m0", "jina-reranker-v2-base-multilingual", "jina-clip-v1",
	},
	ChannelTypeOllama: {
		"llama3-7b",
	},
	ChannelTypeAli: {
		// Filled from AliOfficialModelCatalog in init so the runtime channel and
		// official key market share exactly the same model snapshot.
	},
	ChannelTypeFal: {
		"fal-ai/flux/schnell", "fal-ai/flux/dev", "fal-ai/nano-banana-2", "fal-ai/nano-banana-2/edit",
		"fal-ai/kling-video/v3/pro/text-to-video", "fal-ai/kling-video/v3/pro/image-to-video", "fal-ai/veo3.1",
		"fal-ai/elevenlabs/tts/eleven-v3", "fal-ai/elevenlabs/speech-to-text/scribe-v2", "fal-ai/trellis-2",
	},
}

func GetOfficialChannelModelList(channelType int) []string {
	models := OfficialChannelModelCatalog[channelType]
	if len(models) == 0 {
		return nil
	}
	result := make([]string, len(models))
	copy(result, models)
	return result
}

func init() {
	OfficialChannelModelCatalog[ChannelTypeAli] = copyOfficialModelNames(AliOfficialModelCatalog)
	OfficialChannelModelCatalog[ChannelTypeVolcEngine] = copyOfficialModelNames(DoubaoVideoOfficialModelCatalog)
	OfficialChannelModelCatalog[ChannelTypeDoubaoVideo] = copyOfficialModelNames(DoubaoVideoOfficialModelCatalog)
	OfficialChannelModelCatalog[ChannelTypeAzure] = copyOfficialModelNames(OfficialChannelModelCatalog[ChannelTypeOpenAI])
	OfficialChannelModelCatalog[ChannelTypeAzureClaude] = copyOfficialModelNames(OfficialChannelModelCatalog[ChannelTypeAnthropic])
	OfficialChannelModelCatalog[ChannelTypeAws] = []string{
		"claude-opus-5",
		"claude-opus-4-8", "claude-opus-4-7", "claude-opus-4-6", "claude-sonnet-4-6",
		"claude-opus-4-5-20251101", "claude-sonnet-4-5-20250929", "claude-haiku-4-5-20251001",
		"claude-opus-4-1-20250805", "claude-opus-4-20250514", "claude-sonnet-4-20250514",
		"claude-3-7-sonnet-20250219", "claude-3-5-sonnet-20241022", "claude-3-5-sonnet-20240620",
		"claude-3-5-haiku-20241022", "claude-3-opus-20240229", "claude-3-sonnet-20240229", "claude-3-haiku-20240307",
		"nova-premier-v1:0", "nova-pro-v1:0", "nova-lite-v1:0", "nova-micro-v1:0",
	}
	vertexModels := copyOfficialModelNames(OfficialChannelModelCatalog[ChannelTypeGemini])
	vertexModels = appendUniqueOfficialModelNames(vertexModels, OfficialChannelModelCatalog[ChannelTypeAnthropic]...)
	vertexModels = appendUniqueOfficialModelNames(vertexModels, "meta/llama3-405b-instruct-maas")
	OfficialChannelModelCatalog[ChannelTypeVertexAi] = vertexModels
}

func copyOfficialModelNames(models []string) []string {
	if len(models) == 0 {
		return nil
	}
	result := make([]string, len(models))
	copy(result, models)
	return result
}

func appendUniqueOfficialModelNames(models []string, extra ...string) []string {
	seen := make(map[string]bool, len(models)+len(extra))
	for _, model := range models {
		seen[model] = true
	}
	for _, model := range extra {
		if model == "" || seen[model] {
			continue
		}
		models = append(models, model)
		seen[model] = true
	}
	return models
}
