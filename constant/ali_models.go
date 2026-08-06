package constant

// AliOfficialModelCatalog contains the Model Studio models that can be routed
// by the Ali adaptor in this repository. It intentionally excludes native
// TTS, ASR, music and 3D-only models because those APIs do not use one of the
// OpenAI-compatible/image/video endpoints implemented by the adaptor yet.
//
// Keep this list in one place: the official key market and the Ali channel
// adaptor both consume it.
// Source: https://help.aliyun.com/zh/model-studio/models and the linked
// text, vision, image, video and embedding/rerank model pages.
var AliOfficialModelCatalog = []string{
	// Text and vision models.
	"qwen3.7-max", "qwen3.7-max-preview", "qwen3.7-max-2026-06-08", "qwen3.7-max-2026-05-20", "qwen3.7-max-2026-05-17",
	"kimi/kimi-k3",
	"qwen3.7-plus", "qwen3.7-plus-2026-05-26",
	"qwen3.6-flash", "qwen3.6-flash-2026-04-16", "qwen3.6-max-preview",
	"qwen3.6-plus", "qwen3.6-plus-2026-04-02", "qwen3.6-35b-a3b", "qwen3.6-27b",
	"qwen3.5-plus", "qwen3.5-plus-2026-02-15", "qwen3.5-plus-2026-04-20", "qwen3.5-flash", "qwen3.5-flash-2026-02-23",
	"qwen3.5-397b-a17b", "qwen3.5-122b-a10b", "qwen3.5-27b", "qwen3.5-35b-a3b",
	"qwen3-max", "qwen3-max-preview", "qwen3-max-2026-01-23", "qwen3-max-2025-09-23",
	"qwen3-235b-a22b", "qwen3-235b-a22b-thinking-2507", "qwen3-235b-a22b-instruct-2507",
	"qwen3-next-80b-a3b-thinking", "qwen3-next-80b-a3b-instruct",
	"qwen3-32b", "qwen3-30b-a3b", "qwen3-30b-a3b-thinking-2507", "qwen3-30b-a3b-instruct-2507",
	"qwen3-14b", "qwen3-8b",
	"qwen3-coder-plus", "qwen3-coder-plus-2025-09-23", "qwen3-coder-plus-2025-07-22",
	"qwen3-coder-flash", "qwen3-coder-flash-2025-07-28", "qwen3-coder-next",
	"qwen3-coder-480b-a35b-instruct", "qwen3-coder-30b-a3b-instruct",
	"qwen3-vl-plus", "qwen3-vl-plus-2026-01-25", "qwen3-vl-flash", "qwen3-vl-flash-2026-01-25",
	"qwen3.5-ocr",
	"qwen-vl-ocr", "qwen-vl-ocr-latest", "qwen-vl-ocr-2025-07-14", "qwen-vl-max", "qwen-vl-plus",
	"qwen-mt-plus", "qwen-mt-turbo", "qwen-mt-flash", "qwen-mt-lite",
	"qwen-long", "qwen-long-latest", "qwen-long-2025-01-25",
	"qwen-plus-character", "qwen-flash-character",
	"qwen2.5-omni-7b", "qwen-plus", "qwen-max", "qwen-flash", "qwen-turbo",
	"qwq-plus", "qvq-max", "qwen-omni-turbo", "qwen-omni-turbo-latest", "qwen-omni-turbo-2025-03-26",
	"qwen3.5-omni-plus", "qwen3.5-omni-plus-2026-03-15", "qwen3.5-omni-flash", "qwen3.5-omni-flash-2026-03-15",
	"qwen3-omni-flash", "qwen3-omni-flash-2025-10-22",
	"qwen3-livetranslate-flash", "qwen3-livetranslate-flash-2025-12-01",
	"qwen3.5-omni-plus-realtime", "qwen3.5-omni-plus-realtime-2026-03-15",
	"qwen3.5-omni-flash-realtime", "qwen3.5-omni-flash-realtime-2026-03-15",
	"qwen3-omni-flash-realtime", "qwen3-omni-flash-realtime-2025-12-01", "qwen3-omni-flash-realtime-2025-09-15",
	"qwen3.5-livetranslate-flash-realtime", "qwen3.5-livetranslate-flash-realtime-2026-05-19",
	"qwen3-livetranslate-flash-realtime", "qwen3-livetranslate-flash-realtime-2025-09-22",
	// Third-party models hosted by Model Studio.
	"deepseek-v4-pro", "deepseek-v4-flash", "deepseek-v3.2", "deepseek-v3.2-exp", "deepseek-v3.1", "deepseek-v3",
	"deepseek-r1", "deepseek-r1-0528", "deepseek-r1-distill-qwen-32b", "deepseek-r1-distill-qwen-14b", "deepseek-r1-distill-qwen-7b",
	"glm-5.2", "glm-5.1", "glm-5", "glm-4.7", "glm-4.6", "glm-4.5", "glm-4.5-air",
	"MiniMax/MiniMax-M3", "MiniMax-M2.5", "MiniMax-M2.1",
	"kimi-k2.7-code", "kimi-k2.5", "kimi-k2-thinking", "Moonshot-Kimi-K2-Instruct", "xiaomi/mimo-v2.5-pro",
	// Image generation and editing models.
	"wan2.7-image-pro", "wan2.7-image", "wan2.6-t2i", "wan2.6-image", "wan2.5-t2i-preview", "wan2.5-i2i-preview",
	"wan2.2-t2i-plus", "wan2.2-t2i-flash", "wanx2.1-imageedit", "z-image-turbo",
	"qwen-image-2.0-pro", "qwen-image-2.0-pro-2026-06-22", "qwen-image-2.0-pro-2026-04-22", "qwen-image-2.0-pro-2026-03-03",
	"qwen-image-2.0", "qwen-image-2.0-2026-03-03", "qwen-image-max", "qwen-image-max-2025-12-30",
	"qwen-image-plus", "qwen-image-plus-2026-01-09", "qwen-image", "qwen-image-edit-max", "qwen-image-edit-max-2026-01-16",
	"qwen-image-edit-plus", "qwen-image-edit-plus-2025-12-15", "qwen-image-edit-plus-2025-10-30", "qwen-image-edit",
	// Video generation models handled by the Ali task adaptor.
	"wan2.7-t2v", "wan2.7-t2v-2026-06-12", "wan2.7-t2v-2026-04-25",
	"wan2.7-i2v", "wan2.7-i2v-2026-04-25", "wan2.7-r2v-2026-06-12", "wan2.7-videoedit",
	"wan2.6-t2v", "wan2.6-i2v", "wan2.5-t2v-preview", "wan2.5-i2v-preview",
	"wan2.6-i2v-flash",
	"wan2.2-i2v-flash", "wan2.2-i2v-plus", "wanx2.1-i2v-plus", "wanx2.1-i2v-turbo",
	"happyhorse-1.1-t2v", "happyhorse-1.1-i2v", "happyhorse-1.1-r2v",
	"happyhorse-1.0-t2v", "happyhorse-1.0-i2v", "happyhorse-1.0-r2v", "happyhorse-1.0-video-edit",
	// Embedding and rerank models.
	"text-embedding-v4", "text-embedding-v3", "text-embedding-v1", "qwen3-vl-embedding", "qwen2.5-vl-embedding",
	"tongyi-embedding-vision-plus", "tongyi-embedding-vision-plus-2026-03-06", "tongyi-embedding-vision-flash", "tongyi-embedding-vision-flash-2026-03-06",
	"qwen3-rerank", "qwen3-vl-rerank", "gte-rerank-v2",
}

// AliRetiredOfficialModelCatalog contains stale IDs that appeared in earlier
// built-in catalogs but are not valid current Model Studio model codes. Keep
// them explicit so existing installations can disable their persisted rows.
var AliRetiredOfficialModelCatalog = []string{
	"qwen2.5-vl-72b-instruct", "qwen2.5-vl-32b-instruct", "qwen2.5-vl-7b-instruct", "qwen2.5-vl-3b-instruct",
	"qwen-plus-character-ja", "qwen-max-longcontext", "qwq-32b",
	"qwen3.5-livetranslate-flash", "qwen3.5-livetranslate-flash-2026-05-19",
	"deepseek-r1-distill-llama-70b", "deepseek-r1-distill-llama-8b", "deepseek-r1-distill-qwen-1.5b",
	"glm-4.7-flashx", "glm-4.7-flash", "glm-4.5-x", "glm-4.5-airx", "glm-4.5-flash",
	"glm-4.6v", "glm-4.6v-flashx", "glm-4.6v-flash", "glm-4.5v", "glm-ocr",
	"MiniMax-M3", "MiniMax-M2.7",
	"wan2.1-t2i-plus", "wan2.1-t2i-turbo",
}
