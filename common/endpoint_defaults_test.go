package common

import (
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
)

func TestNormalizeEndpointInfoJSONAnySupportsDefaultVideoEndpointArray(t *testing.T) {
	got, err := NormalizeEndpointInfoJSONAny(`["openai-video"]`)
	if err != nil {
		t.Fatalf("NormalizeEndpointInfoJSONAny: %v", err)
	}
	want := `{"openai-video":{"path":"/v1/videos","method":"POST"}}`
	if got != want {
		t.Fatalf("NormalizeEndpointInfoJSONAny() = %s, want %s", got, want)
	}
}

func TestNormalizeEndpointInfoJSONAnySupportsLegacyVideoEndpointArray(t *testing.T) {
	got, err := NormalizeEndpointInfoJSONAny(`["video-generation"]`)
	if err != nil {
		t.Fatalf("NormalizeEndpointInfoJSONAny: %v", err)
	}
	want := `{"video-generation":{"path":"/v1/video/generations","method":"POST"}}`
	if got != want {
		t.Fatalf("NormalizeEndpointInfoJSONAny() = %s, want %s", got, want)
	}
}

func TestNormalizeEndpointInfoJSONAnyRejectsWhitespaceInPath(t *testing.T) {
	values := []string{
		`{"openai":{"path":"/v1/chat completions","method":"POST"}}`,
		"{\"openai\":{\"path\":\"/v1/chat\\n-H injected\",\"method\":\"POST\"}}",
	}
	for _, value := range values {
		if _, err := NormalizeEndpointInfoJSONAny(value); err == nil {
			t.Fatalf("expected unsafe endpoint path to be rejected: %q", value)
		}
	}
}

func TestGetEndpointTypesByChannelTypeIncludesXAIResponses(t *testing.T) {
	got := GetEndpointTypesByChannelType(constant.ChannelTypeXai, "grok-4")
	want := []constant.EndpointType{constant.EndpointTypeOpenAI, constant.EndpointTypeOpenAIResponse}
	if len(got) != len(want) {
		t.Fatalf("endpoint types = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("endpoint types = %#v, want %#v", got, want)
		}
	}
}

func TestGetEndpointTypesByChannelTypeResponseOnlyModel(t *testing.T) {
	got := GetEndpointTypesByChannelType(constant.ChannelTypeOpenAI, "o3-pro")
	want := []constant.EndpointType{constant.EndpointTypeOpenAIResponse}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("endpoint types = %#v, want %#v", got, want)
	}
}

func TestGetDefaultEndpointInfoForModelMatchesNewAPIRoutes(t *testing.T) {
	tests := []struct {
		category  string
		modelName string
		wantType  constant.EndpointType
		wantPath  string
	}{
		{"chat", "gpt-4o", constant.EndpointTypeOpenAI, "/v1/chat/completions"},
		{"completion", "text-davinci-003", constant.EndpointTypeOpenAICompletion, "/v1/completions"},
		{"responses", "gpt-5", constant.EndpointTypeOpenAIResponse, "/v1/responses"},
		{"responses-compact", "gpt-5-codex", constant.EndpointTypeOpenAIResponseCompact, "/v1/responses/compact"},
		{"embedding", "text-embedding-3-small", constant.EndpointTypeEmbeddings, "/v1/embeddings"},
		{"rerank", "jina-reranker-m0", constant.EndpointTypeJinaRerank, "/v1/rerank"},
		{"moderation", "omni-moderation-latest", constant.EndpointTypeModeration, "/v1/moderations"},
		{"text-to-image", "gpt-image-1", constant.EndpointTypeImageGeneration, "/v1/images/generations"},
		{"image-to-image", "gpt-image-1", constant.EndpointTypeImageEdit, "/v1/images/edits"},
		{"text-to-speech", "tts-1", constant.EndpointTypeAudioSpeech, "/v1/audio/speech"},
		{"speech-to-text", "whisper-1", constant.EndpointTypeAudioTranscription, "/v1/audio/transcriptions"},
		{"audio-translation", "whisper-1", constant.EndpointTypeAudioTranslation, "/v1/audio/translations"},
		{"audio", "whisper-1", constant.EndpointTypeAudioTranscription, "/v1/audio/transcriptions"},
		{"audio", "tts-1-hd", constant.EndpointTypeAudioSpeech, "/v1/audio/speech"},
		{"audio", "gpt-4o-audio-preview", constant.EndpointTypeOpenAI, "/v1/chat/completions"},
		{"text-to-video", "sora-2", constant.EndpointTypeOpenAIVideo, "/v1/videos"},
		{"computer", "computer-use-preview", constant.EndpointTypeOpenAIResponse, "/v1/responses"},
		{"robotics", "gemini-robotics-er-1.5-preview", constant.EndpointTypeOpenAI, "/v1/chat/completions"},
		{"image-to-3d", "fal-ai/trellis-2", constant.EndpointTypeFalQueue, "/v1/fal/queue"},
		{"speech-to-text", "fal-ai/elevenlabs/speech-to-text/scribe-v2", constant.EndpointTypeFalQueue, "/v1/fal/queue"},
	}

	for _, test := range tests {
		t.Run(test.category+"/"+test.modelName, func(t *testing.T) {
			gotType, gotInfo, ok := GetDefaultEndpointInfoForModel(test.category, test.modelName)
			if !ok {
				t.Fatal("expected a default endpoint")
			}
			if gotType != test.wantType || gotInfo.Path != test.wantPath || gotInfo.Method != "POST" {
				t.Fatalf("endpoint = %s %s %s, want %s POST %s", gotType, gotInfo.Method, gotInfo.Path, test.wantType, test.wantPath)
			}
		})
	}
}

func TestGetDefaultEndpointInfoForModelRejectsUnsupportedGeneric3D(t *testing.T) {
	if _, _, ok := GetDefaultEndpointInfoForModel("image-to-3d", "custom-3d-model"); ok {
		t.Fatal("custom 3D models need an explicit endpoint")
	}
}

func TestValidateStandardEndpointConfiguration(t *testing.T) {
	tests := []struct {
		name      string
		category  string
		modelName string
		endpoints string
		wantErr   bool
	}{
		{name: "inferred chat", category: "chat", modelName: "gpt-4o"},
		{name: "canonical video", category: "video", modelName: "sora-2", endpoints: `{"openai-video":{"path":"/v1/videos","method":"POST"}}`},
		{name: "canonical legacy video", category: "video", modelName: "kling-v1", endpoints: `{"video-generation":{"path":"/v1/video/generations","method":"POST"}}`},
		{name: "video cannot use chat endpoint only", category: "video", modelName: "veo-3.1", endpoints: `{"openai":{"path":"/v1/chat/completions","method":"POST"}}`, wantErr: true},
		{name: "canonical gemini stream", category: "chat", modelName: "gemini-2.5-flash", endpoints: `{"gemini-stream":{"path":"/v1beta/models/{model}:streamGenerateContent?alt=sse","method":"POST"}}`},
		{name: "alias type is rejected", category: "chat", modelName: "gpt-4o", endpoints: `{"legacy-chat":{"path":"/v1/chat/completions","method":"POST"}}`, wantErr: true},
		{name: "mismatched type and path", category: "chat", modelName: "gpt-4o", endpoints: `{"openai":{"path":"/v1/images/edits","method":"POST"}}`, wantErr: true},
		{name: "custom path needs custom guide", category: "chat", modelName: "gpt-4o", endpoints: `{"openai":{"path":"/custom/chat","method":"POST"}}`, wantErr: true},
		{name: "wrong method", category: "video", modelName: "sora-2", endpoints: `{"openai-video":{"path":"/v1/videos","method":"GET"}}`, wantErr: true},
		{name: "unsupported inferred 3d", category: "image-to-3d", modelName: "custom-3d", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateStandardEndpointConfiguration(test.category, test.modelName, test.endpoints)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateStandardEndpointConfiguration() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
