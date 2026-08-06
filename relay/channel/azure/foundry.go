package azure

import (
	"net/url"
	"strings"

	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/setting/reasoning"
)

const (
	FoundryHostSuffix       = ".services.ai.azure.com"
	FoundryAnthropicSegment = "anthropic"
	FoundryGeminiSegment    = "gemini"
)

func ParseBaseURL(raw string) (*url.URL, bool) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return nil, false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil {
		return nil, false
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "" || !(host == strings.TrimPrefix(FoundryHostSuffix, ".") || strings.HasSuffix(host, FoundryHostSuffix)) {
		return nil, false
	}
	return parsed, true
}

func IsFoundryBaseURL(raw string) bool {
	_, ok := ParseBaseURL(raw)
	return ok
}

func IsFoundryResourceBaseURL(raw string) bool {
	parsed, ok := ParseBaseURL(raw)
	if !ok {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	return host != strings.TrimPrefix(FoundryHostSuffix, ".")
}

func PathHasSegment(path string, segment string) bool {
	segment = strings.ToLower(strings.Trim(segment, "/"))
	if segment == "" {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if strings.EqualFold(strings.TrimSpace(part), segment) {
			return true
		}
	}
	return false
}

func IsAnthropicBaseURL(raw string) bool {
	parsed, ok := ParseBaseURL(raw)
	return ok && PathHasSegment(parsed.Path, FoundryAnthropicSegment)
}

func IsAnthropicResourceBaseURL(raw string) bool {
	parsed, ok := ParseBaseURL(raw)
	if !ok || !IsFoundryResourceBaseURL(raw) {
		return false
	}
	path := strings.TrimSpace(strings.Trim(parsed.Path, "/"))
	return path == "" || PathHasSegment(parsed.Path, FoundryAnthropicSegment)
}

func AnthropicEndpointBaseURL(baseURL string) string {
	if IsFoundryBaseURL(baseURL) && !IsAnthropicBaseURL(baseURL) {
		return AppendPath(baseURL, FoundryAnthropicSegment)
	}
	return strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

func IsGeminiBaseURL(raw string) bool {
	parsed, ok := ParseBaseURL(raw)
	return ok && PathHasSegment(parsed.Path, FoundryGeminiSegment)
}

func IsClaudeModel(modelName string) bool {
	return reasoning.IsClaudeModel(modelName)
}

func IsGeminiModel(modelName string) bool {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	return strings.HasPrefix(modelName, "gemini-") ||
		strings.HasPrefix(modelName, "gemma-") ||
		strings.HasPrefix(modelName, "imagen-") ||
		strings.HasPrefix(modelName, "veo-") ||
		strings.HasPrefix(modelName, "text-embedding-") ||
		strings.HasPrefix(modelName, "embedding-")
}

func ShouldUseAnthropic(info *relaycommon.RelayInfo) bool {
	if info == nil || info.ChannelMeta == nil {
		return false
	}
	return IsAnthropicBaseURL(info.ChannelBaseUrl) ||
		(IsFoundryBaseURL(info.ChannelBaseUrl) && IsClaudeModel(info.UpstreamModelName))
}

func ShouldUseGemini(info *relaycommon.RelayInfo) bool {
	if info == nil || info.ChannelMeta == nil {
		return false
	}
	return IsGeminiBaseURL(info.ChannelBaseUrl) ||
		(IsFoundryBaseURL(info.ChannelBaseUrl) && IsGeminiModel(info.UpstreamModelName))
}

func AppendPath(baseURL string, parts ...string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if len(parts) == 0 {
		return baseURL
	}
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.Trim(part, "/")
		if part != "" {
			clean = append(clean, part)
		}
	}
	if len(clean) == 0 {
		return baseURL
	}
	return baseURL + "/" + strings.Join(clean, "/")
}
