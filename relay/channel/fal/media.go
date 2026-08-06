package fal

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
)

func collectMediaURLs(value any) []string {
	return collectNamedMediaURLs(value, map[string]bool{
		"image": true, "images": true, "image_url": true, "image_urls": true,
		"video": true, "videos": true, "video_url": true, "video_urls": true,
		"audio": true, "audios": true, "audio_url": true, "audio_urls": true,
		"file": true, "files": true, "file_url": true, "file_urls": true,
		"output": true, "outputs": true, "output_url": true, "output_urls": true,
		"model_glb": true, "model_obj": true, "model_mesh": true, "glb": true,
		"mesh": true, "texture": true, "textures": true, "preview": true,
		"previews": true, "thumbnail": true, "thumbnails": true,
		"wav": true, "mp3": true, "mp4": true,
	})
}

func collectImageURLs(value any) []string {
	return collectNamedMediaURLs(value, map[string]bool{
		"image": true, "images": true, "image_url": true, "image_urls": true,
		"output_image": true, "output_images": true, "preview": true,
		"previews": true, "thumbnail": true, "thumbnails": true,
		"rendered_image": true, "rendered_images": true,
	})
}

func collectNamedMediaURLs(value any, mediaKeys map[string]bool) []string {
	urls := make([]string, 0)
	seen := make(map[string]struct{})
	appendCandidate := func(value any) {
		candidate, ok := value.(string)
		if !ok {
			return
		}
		candidate = strings.TrimSpace(candidate)
		if !isMediaReference(candidate) {
			return
		}
		if _, ok := seen[candidate]; ok {
			return
		}
		seen[candidate] = struct{}{}
		urls = append(urls, candidate)
	}
	var walk func(any, bool)
	walk = func(current any, mediaContext bool) {
		switch typed := current.(type) {
		case map[string]any:
			if mediaContext {
				appendCandidate(typed["url"])
			}
			for _, key := range []string{
				"images", "image", "output_images", "output_image", "image_urls", "image_url",
				"videos", "video", "video_urls", "video_url",
				"audios", "audio", "audio_urls", "audio_url",
				"files", "file", "file_urls", "file_url",
				"outputs", "output", "output_urls", "output_url",
				"model_glb", "model_obj", "model_mesh", "glb", "mesh", "texture", "textures",
				"preview", "previews", "thumbnail", "thumbnails", "rendered_image", "rendered_images",
				"wav", "mp3", "mp4",
			} {
				if mediaKeys[key] {
					if child, exists := typed[key]; exists {
						walk(child, true)
					}
				}
			}
		case []any:
			if mediaContext {
				for _, child := range typed {
					walk(child, true)
				}
			}
		case string:
			if mediaContext {
				appendCandidate(typed)
			}
		}
	}
	if root, ok := value.(map[string]any); ok {
		walk(root, false)
		appendCandidate(root["url"])
	} else {
		walk(value, true)
	}
	return urls
}

func decodeJSONValue(data []byte) (any, error) {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, err
	}
	return value, nil
}

func isMediaReference(value string) bool {
	if strings.HasPrefix(value, "data:") {
		return true
	}
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != ""
}

func dataURIBase64(value string) (string, bool) {
	if !strings.HasPrefix(value, "data:") {
		return "", false
	}
	comma := strings.IndexByte(value, ',')
	metadata := ""
	if comma >= 0 {
		metadata = strings.ToLower(strings.TrimSpace(value[len("data:"):comma]))
	}
	if comma < 0 || !strings.HasPrefix(metadata, "image/") || !strings.Contains(metadata, ";base64") {
		return "", false
	}
	raw := value[comma+1:]
	if _, err := base64.StdEncoding.DecodeString(raw); err != nil {
		return "", false
	}
	return raw, true
}
