package openaicompat

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
)

func ExtractVideoMarkdownFromResponsesJSON(raw []byte) string {
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ""
	}
	urls := collectVideoURLs(nil, payload, nil)
	if len(urls) == 0 {
		return ""
	}
	return buildVideoLinksMarkdown(urls)
}

func ExtractVideoMarkdownFromResponsesEventJSON(raw []byte) string {
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ""
	}
	response, ok := payload["response"]
	if !ok {
		return ""
	}
	buf, err := json.Marshal(response)
	if err != nil {
		return ""
	}
	return ExtractVideoMarkdownFromResponsesJSON(buf)
}

func collectVideoURLs(path []string, value any, seen map[string]struct{}) []string {
	if seen == nil {
		seen = make(map[string]struct{})
	}

	switch v := value.(type) {
	case map[string]any:
		urls := make([]string, 0)
		for key, child := range v {
			urls = append(urls, collectVideoURLs(append(path, strings.ToLower(key)), child, seen)...)
		}
		return urls
	case []any:
		urls := make([]string, 0, len(v))
		for _, child := range v {
			urls = append(urls, collectVideoURLs(path, child, seen)...)
		}
		return urls
	case string:
		candidate := strings.TrimSpace(v)
		if !isLikelyVideoURL(path, candidate) {
			return nil
		}
		if _, exists := seen[candidate]; exists {
			return nil
		}
		seen[candidate] = struct{}{}
		return []string{candidate}
	default:
		return nil
	}
}

func isLikelyVideoURL(path []string, candidate string) bool {
	if candidate == "" {
		return false
	}
	lowerCandidate := strings.ToLower(candidate)
	if !(strings.HasPrefix(lowerCandidate, "http://") ||
		strings.HasPrefix(lowerCandidate, "https://") ||
		strings.HasPrefix(lowerCandidate, "/")) {
		return false
	}

	if hasVideoPathHint(lowerCandidate) {
		return true
	}

	for _, segment := range path {
		switch segment {
		case "video_url", "video", "videouri", "video_uri":
			return true
		case "url", "uri", "download_url", "content_url":
			if hasVideoPathHint(lowerCandidate) {
				return true
			}
		}
	}

	return false
}

func hasVideoPathHint(candidate string) bool {
	trimmed := candidate
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		trimmed = trimmed[:idx]
	}

	if strings.HasSuffix(trimmed, ".3gp") ||
		strings.HasSuffix(trimmed, ".3g2") ||
		strings.HasSuffix(trimmed, ".avi") ||
		strings.HasSuffix(trimmed, ".m4v") ||
		strings.HasSuffix(trimmed, ".mov") ||
		strings.HasSuffix(trimmed, ".mp4") ||
		strings.HasSuffix(trimmed, ".mpeg") ||
		strings.HasSuffix(trimmed, ".mpg") ||
		strings.HasSuffix(trimmed, ".ogv") ||
		strings.HasSuffix(trimmed, ".webm") {
		return true
	}

	return strings.Contains(trimmed, "/videos/") && strings.Contains(trimmed, "/content")
}

func buildVideoLinksMarkdown(urls []string) string {
	lines := make([]string, 0, len(urls)*2)
	multi := len(urls) > 1
	for i, videoURL := range urls {
		playLabel := "在线播放"
		downloadLabel := "下载原画"
		if multi {
			playLabel = fmt.Sprintf("%s %d", playLabel, i+1)
			downloadLabel = fmt.Sprintf("%s %d", downloadLabel, i+1)
		}
		lines = append(lines, fmt.Sprintf("[%s](%s)", playLabel, buildPlayableURL(videoURL)))
		lines = append(lines, fmt.Sprintf("[%s](%s)", downloadLabel, buildDownloadURL(videoURL)))
	}
	return strings.Join(lines, "\n\n")
}

func buildPlayableURL(videoURL string) string {
	if strings.Contains(strings.ToLower(videoURL), "/videos/") && strings.Contains(strings.ToLower(videoURL), "/content") {
		return videoURL
	}
	token, err := common.EncodeVideoLinkToken(videoURL, false, 24*time.Hour)
	if err != nil {
		return videoURL
	}
	return "/v1/videos/link?token=" + token
}

func buildDownloadURL(videoURL string) string {
	if !strings.Contains(strings.ToLower(videoURL), "/videos/") || !strings.Contains(strings.ToLower(videoURL), "/content") {
		token, err := common.EncodeVideoLinkToken(videoURL, true, 24*time.Hour)
		if err != nil {
			return videoURL
		}
		return "/v1/videos/link?token=" + token
	}
	if strings.Contains(videoURL, "?") {
		return videoURL + "&download=1"
	}
	return videoURL + "?download=1"
}
