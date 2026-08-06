package service

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/abingyyds/Coresubrouter/dto"
)

// EnsureInlineBase64ImageResults guarantees every image carries a valid inline
// b64_json payload. Upstream merchants sometimes return url-only results, data
// URIs, or base64 with embedded whitespace even for gpt-image models that must
// deliver inline base64; normalize those instead of failing the whole request.
func EnsureInlineBase64ImageResults(response *dto.ImageResponse) error {
	if response == nil || len(response.Data) == 0 {
		return fmt.Errorf("image response has no data entries")
	}
	for i := range response.Data {
		item := &response.Data[i]
		if b64, ok := normalizeInlineBase64Image(item.B64Json); ok {
			item.B64Json = b64
			continue
		}
		sourceURL := strings.TrimSpace(item.Url)
		if b64, ok := normalizeInlineBase64Image(sourceURL); ok {
			item.B64Json = b64
			item.Url = ""
			continue
		}
		if sourceURL == "" {
			return fmt.Errorf("image #%d has neither b64_json nor url", i+1)
		}
		_, data, err := GetImageFromUrl(sourceURL)
		if err != nil {
			return fmt.Errorf("image #%d: failed to download upstream url result: %w", i+1, err)
		}
		if !dto.IsUsableBase64Image(data) {
			return fmt.Errorf("image #%d: downloaded url result is not a supported image", i+1)
		}
		item.B64Json = data
		item.Url = ""
	}
	return nil
}

// normalizeInlineBase64Image accepts raw base64, base64 with embedded
// whitespace, or a base64 data URI, and returns clean raw base64 when it
// decodes to a supported image format.
func normalizeInlineBase64Image(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(value), "data:") {
		idx := strings.Index(value, ",")
		if idx < 0 || !strings.Contains(strings.ToLower(value[:idx]), ";base64") {
			return "", false
		}
		value = value[idx+1:]
	}
	value = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, value)
	if !dto.IsUsableBase64Image(value) {
		return "", false
	}
	return value, true
}

func ValidateGPTImage24KResult(response *dto.ImageResponse) error {
	if response == nil || len(response.Data) != 1 {
		return fmt.Errorf("gpt-image-2-4k must return exactly one PNG URL")
	}
	resultURL := strings.TrimSpace(response.Data[0].Url)
	if resultURL == "" {
		return fmt.Errorf("gpt-image-2-4k completed without a PNG URL")
	}
	// The provider contract settles on the completed response envelope. Do not
	// fetch signed or region-scoped CDN URLs here and turn a valid task into a
	// false failure because this server cannot download the asset immediately.
	parsed, err := url.Parse(resultURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("image result URL must use http or https")
	}
	return nil
}
