package fal

const (
	ChannelName              = "fal.ai"
	PlatformModelsURL        = "https://api.fal.ai/v1/models"
	PlatformPricingURL       = "https://api.fal.ai/v1/models/pricing"
	PlatformBillingEventsURL = "https://api.fal.ai/v1/models/billing-events"
	QueueOpenAPIURL          = "https://fal.ai/api/openapi/queue/openapi.json"
)

var ModelList = []string{
	"fal-ai/flux/schnell",
	"fal-ai/flux/dev",
	"fal-ai/nano-banana-2",
	"fal-ai/nano-banana-2/edit",
	"fal-ai/kling-video/v3/pro/text-to-video",
	"fal-ai/kling-video/v3/pro/image-to-video",
	"fal-ai/veo3.1",
	"fal-ai/elevenlabs/tts/eleven-v3",
	"fal-ai/elevenlabs/speech-to-text/scribe-v2",
	"fal-ai/trellis-2",
}
