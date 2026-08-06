package common

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/abingyyds/Coresubrouter/constant"
)

// EndpointInfo 描述单个端点的默认请求信息
// path: 上游路径
// method: HTTP 请求方式，例如 POST/GET
// 目前均为 POST，后续可扩展
//
// json 标签用于直接序列化到 API 输出
// 例如：{"path":"/v1/chat/completions","method":"POST"}

type EndpointInfo struct {
	Path   string `json:"path"`
	Method string `json:"method"`
}

// defaultEndpointInfoMap 保存内置端点的默认 Path 与 Method
var defaultEndpointInfoMap = map[constant.EndpointType]EndpointInfo{
	constant.EndpointTypeOpenAI:                {Path: "/v1/chat/completions", Method: "POST"},
	constant.EndpointTypeOpenAICompletion:      {Path: "/v1/completions", Method: "POST"},
	constant.EndpointTypeOpenAIResponse:        {Path: "/v1/responses", Method: "POST"},
	constant.EndpointTypeOpenAIResponseCompact: {Path: "/v1/responses/compact", Method: "POST"},
	constant.EndpointTypeAnthropic:             {Path: "/v1/messages", Method: "POST"},
	constant.EndpointTypeGemini:                {Path: "/v1beta/models/{model}:generateContent", Method: "POST"},
	constant.EndpointTypeGeminiStream:          {Path: "/v1beta/models/{model}:streamGenerateContent?alt=sse", Method: "POST"},
	constant.EndpointTypeGeminiEmbedding:       {Path: "/v1beta/models/{model}:embedContent", Method: "POST"},
	constant.EndpointTypeGeminiBatchEmbedding:  {Path: "/v1beta/models/{model}:batchEmbedContents", Method: "POST"},
	constant.EndpointTypeJinaRerank:            {Path: "/v1/rerank", Method: "POST"},
	constant.EndpointTypeImageGeneration:       {Path: "/v1/images/generations", Method: "POST"},
	constant.EndpointTypeImageEdit:             {Path: "/v1/images/edits", Method: "POST"},
	constant.EndpointTypeEmbeddings:            {Path: "/v1/embeddings", Method: "POST"},
	constant.EndpointTypeModeration:            {Path: "/v1/moderations", Method: "POST"},
	constant.EndpointTypeAudioSpeech:           {Path: "/v1/audio/speech", Method: "POST"},
	constant.EndpointTypeAudioTranscription:    {Path: "/v1/audio/transcriptions", Method: "POST"},
	constant.EndpointTypeAudioTranslation:      {Path: "/v1/audio/translations", Method: "POST"},
	constant.EndpointTypeOpenAIVideo:           {Path: "/v1/videos", Method: "POST"},
	constant.EndpointTypeVideoGeneration:       {Path: "/v1/video/generations", Method: "POST"},
	constant.EndpointTypeFalQueue:              {Path: "/v1/fal/queue", Method: "POST"},
}

func defaultAudioEndpointType(modelName string) constant.EndpointType {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	switch {
	case strings.Contains(modelName, "translat"):
		return constant.EndpointTypeAudioTranslation
	case strings.Contains(modelName, "whisper"),
		strings.Contains(modelName, "transcri"),
		strings.Contains(modelName, "speech-to-text"),
		strings.Contains(modelName, "scribe"),
		strings.Contains(modelName, "stt"):
		return constant.EndpointTypeAudioTranscription
	case strings.Contains(modelName, "text-to-speech"),
		strings.Contains(modelName, "tts"),
		strings.Contains(modelName, "speech"):
		return constant.EndpointTypeAudioSpeech
	default:
		return constant.EndpointTypeOpenAI
	}
}

// GetDefaultEndpointInfoForModel returns the canonical New API-compatible
// endpoint for a model without an explicit endpoint configuration.
func GetDefaultEndpointInfoForModel(category string, modelName string) (constant.EndpointType, EndpointInfo, bool) {
	category = strings.ToLower(strings.TrimSpace(category))
	modelName = strings.ToLower(strings.TrimSpace(modelName))

	var endpointType constant.EndpointType
	switch category {
	case "completion", "completions":
		endpointType = constant.EndpointTypeOpenAICompletion
	case "response", "responses":
		endpointType = constant.EndpointTypeOpenAIResponse
	case "response-compact", "responses-compact", "compaction":
		endpointType = constant.EndpointTypeOpenAIResponseCompact
	case "embedding", "embeddings":
		endpointType = constant.EndpointTypeEmbeddings
	case "rerank", "reranker":
		endpointType = constant.EndpointTypeJinaRerank
	case "moderation", "moderations":
		endpointType = constant.EndpointTypeModeration
	case "image-to-image", "image-edit", "image-edits":
		endpointType = constant.EndpointTypeImageEdit
	case "image", "text-to-image":
		endpointType = constant.EndpointTypeImageGeneration
	case "text-to-speech", "speech-synthesis", "tts":
		if strings.HasPrefix(modelName, "fal-ai/") {
			endpointType = constant.EndpointTypeFalQueue
		} else {
			endpointType = constant.EndpointTypeAudioSpeech
		}
	case "speech-to-text", "transcription", "stt":
		if strings.HasPrefix(modelName, "fal-ai/") {
			endpointType = constant.EndpointTypeFalQueue
		} else {
			endpointType = constant.EndpointTypeAudioTranscription
		}
	case "audio-translation", "speech-translation":
		endpointType = constant.EndpointTypeAudioTranslation
	case "audio":
		endpointType = defaultAudioEndpointType(modelName)
	case "video", "text-to-video", "image-to-video":
		endpointType = constant.EndpointTypeOpenAIVideo
	case "computer":
		if strings.Contains(modelName, "computer-use") {
			endpointType = constant.EndpointTypeOpenAIResponse
		} else {
			endpointType = constant.EndpointTypeOpenAI
		}
	case "image-to-3d":
		if strings.HasPrefix(modelName, "fal-ai/") {
			endpointType = constant.EndpointTypeFalQueue
		} else {
			return "", EndpointInfo{}, false
		}
	case "chat", "robotics", "":
		if IsOpenAIResponseOnlyModel(modelName) {
			endpointType = constant.EndpointTypeOpenAIResponse
		} else {
			endpointType = constant.EndpointTypeOpenAI
		}
	default:
		if strings.HasPrefix(modelName, "fal-ai/") {
			endpointType = constant.EndpointTypeFalQueue
		} else if IsVideoGenerationModel(modelName) {
			endpointType = constant.EndpointTypeOpenAIVideo
		} else if IsImageGenerationModel(modelName) {
			endpointType = constant.EndpointTypeImageGeneration
		} else {
			endpointType = constant.EndpointTypeOpenAI
		}
	}

	info, ok := GetDefaultEndpointInfo(endpointType)
	return endpointType, info, ok
}

func IsVideoModelCategory(category string) bool {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "video", "text-to-video", "image-to-video":
		return true
	default:
		return false
	}
}

// GetDefaultEndpointInfo 返回指定端点类型的默认信息以及是否存在
func GetDefaultEndpointInfo(et constant.EndpointType) (EndpointInfo, bool) {
	info, ok := defaultEndpointInfoMap[et]
	return info, ok
}

// ValidateStandardEndpointConfiguration ensures a model can be documented with
// the platform's canonical New API request schemas. Custom paths or methods
// require a merchant-authored integration guide because their wire format
// cannot be inferred safely.
func ValidateStandardEndpointConfiguration(category string, modelName string, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if _, _, ok := GetDefaultEndpointInfoForModel(category, modelName); ok {
			return nil
		}
		return fmt.Errorf("模型分类 %q 无法自动匹配 New API 标准端点", category)
	}

	endpoints, err := ParseEndpointInfoMapAny(raw)
	if err != nil {
		return err
	}
	if len(endpoints) == 0 {
		return fmt.Errorf("至少需要一个 New API 标准端点")
	}
	for endpointType, endpoint := range endpoints {
		standard, ok := GetDefaultEndpointInfo(constant.EndpointType(endpointType))
		if !ok || endpoint.Path != standard.Path || !strings.EqualFold(endpoint.Method, standard.Method) {
			return fmt.Errorf("端点 %s (%s %s) 不是平台支持的 New API 标准端点", endpointType, endpoint.Method, endpoint.Path)
		}
	}
	if IsVideoModelCategory(category) {
		if _, ok := endpoints[string(constant.EndpointTypeOpenAIVideo)]; !ok {
			if _, legacyOK := endpoints[string(constant.EndpointTypeVideoGeneration)]; !legacyOK {
				return fmt.Errorf("视频模型至少需要 openai-video (/v1/videos) 或 video-generation (/v1/video/generations) 端点")
			}
		}
	}
	return nil
}

func ParseEndpointInfoMap(raw string) (map[string]EndpointInfo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]EndpointInfo{}, nil
	}
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, fmt.Errorf("端点映射必须是 JSON 对象: %w", err)
	}
	result := make(map[string]EndpointInfo, len(data))
	for key, value := range data {
		endpointType := strings.TrimSpace(key)
		if endpointType == "" {
			return nil, fmt.Errorf("端点类型不能为空")
		}
		if len(endpointType) > 128 {
			return nil, fmt.Errorf("端点类型 %q 过长", endpointType)
		}

		info := EndpointInfo{Method: "POST"}
		switch typed := value.(type) {
		case string:
			info.Path = strings.TrimSpace(typed)
		case map[string]interface{}:
			if path, ok := typed["path"].(string); ok {
				info.Path = strings.TrimSpace(path)
			}
			if method, ok := typed["method"].(string); ok {
				info.Method = strings.ToUpper(strings.TrimSpace(method))
			}
		default:
			return nil, fmt.Errorf("端点 %s 必须是路径字符串或 {path, method} 对象", endpointType)
		}
		if info.Path == "" {
			return nil, fmt.Errorf("端点 %s 缺少 path", endpointType)
		}
		if !strings.HasPrefix(info.Path, "/") {
			return nil, fmt.Errorf("端点 %s 的 path 必须以 / 开头", endpointType)
		}
		if strings.IndexFunc(info.Path, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) >= 0 {
			return nil, fmt.Errorf("端点 %s 的 path 不能包含空白或控制字符", endpointType)
		}
		if info.Method == "" {
			info.Method = "POST"
		}
		switch info.Method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			return nil, fmt.Errorf("端点 %s 的 method 不支持: %s", endpointType, info.Method)
		}
		result[endpointType] = info
	}
	return result, nil
}

func ParseEndpointInfoMapAny(raw string) (map[string]EndpointInfo, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]EndpointInfo{}, nil
	}

	if endpoints, err := ParseEndpointInfoMap(raw); err == nil {
		return endpoints, nil
	}

	var types []string
	if err := json.Unmarshal([]byte(raw), &types); err != nil {
		return nil, fmt.Errorf("端点映射必须是 JSON 对象或端点类型数组: %w", err)
	}
	result := make(map[string]EndpointInfo, len(types))
	for _, endpointType := range types {
		endpointType = strings.TrimSpace(endpointType)
		if endpointType == "" {
			continue
		}
		if info, ok := GetDefaultEndpointInfo(constant.EndpointType(endpointType)); ok {
			result[endpointType] = info
		}
	}
	return result, nil
}

func NormalizeEndpointInfoMapJSON(endpoints map[string]EndpointInfo) (string, error) {
	if len(endpoints) == 0 {
		return "", nil
	}
	keys := make([]string, 0, len(endpoints))
	for key := range endpoints {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	ordered := make(map[string]EndpointInfo, len(endpoints))
	for _, key := range keys {
		ordered[key] = endpoints[key]
	}
	data, err := json.Marshal(ordered)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func NormalizeEndpointInfoJSON(raw string) (string, error) {
	endpoints, err := ParseEndpointInfoMap(raw)
	if err != nil {
		return "", err
	}
	return NormalizeEndpointInfoMapJSON(endpoints)
}

func NormalizeEndpointInfoJSONAny(raw string) (string, error) {
	endpoints, err := ParseEndpointInfoMapAny(raw)
	if err != nil {
		return "", err
	}
	return NormalizeEndpointInfoMapJSON(endpoints)
}
