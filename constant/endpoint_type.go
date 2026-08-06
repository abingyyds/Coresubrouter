package constant

type EndpointType string

const (
	EndpointTypeOpenAI                EndpointType = "openai"
	EndpointTypeOpenAICompletion      EndpointType = "openai-completion"
	EndpointTypeOpenAIResponse        EndpointType = "openai-response"
	EndpointTypeOpenAIResponseCompact EndpointType = "openai-response-compact"
	EndpointTypeAnthropic             EndpointType = "anthropic"
	EndpointTypeGemini                EndpointType = "gemini"
	EndpointTypeGeminiStream          EndpointType = "gemini-stream"
	EndpointTypeGeminiEmbedding       EndpointType = "gemini-embedding"
	EndpointTypeGeminiBatchEmbedding  EndpointType = "gemini-batch-embedding"
	EndpointTypeJinaRerank            EndpointType = "jina-rerank"
	EndpointTypeImageGeneration       EndpointType = "image-generation"
	EndpointTypeImageEdit             EndpointType = "image-edit"
	EndpointTypeEmbeddings            EndpointType = "embeddings"
	EndpointTypeModeration            EndpointType = "moderation"
	EndpointTypeAudioSpeech           EndpointType = "audio-speech"
	EndpointTypeAudioTranscription    EndpointType = "audio-transcription"
	EndpointTypeAudioTranslation      EndpointType = "audio-translation"
	EndpointTypeOpenAIVideo           EndpointType = "openai-video"
	EndpointTypeVideoGeneration       EndpointType = "video-generation"
	EndpointTypeFalQueue              EndpointType = "fal-queue"
	//EndpointTypeMidjourney     EndpointType = "midjourney-proxy"
	//EndpointTypeSuno           EndpointType = "suno-proxy"
	//EndpointTypeKling          EndpointType = "kling"
	//EndpointTypeJimeng         EndpointType = "jimeng"
)
