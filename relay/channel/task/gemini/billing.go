package gemini

import (
	"strconv"
	"strings"

	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
)

func ParseVeoDurationSeconds(metadata map[string]interface{}) int {
	if metadata != nil {
		switch value := metadata["durationSeconds"].(type) {
		case float64:
			if value > 0 {
				return clampVeoDuration(int(value))
			}
		case int:
			if value > 0 {
				return clampVeoDuration(value)
			}
		}
	}
	return 8
}

func ResolveVeoDuration(metadata map[string]interface{}, standardDuration int, standardSeconds string) int {
	if metadata != nil {
		if _, exists := metadata["durationSeconds"]; exists {
			return ParseVeoDurationSeconds(metadata)
		}
	}
	if standardDuration > 0 {
		return clampVeoDuration(standardDuration)
	}
	if seconds, err := strconv.Atoi(strings.TrimSpace(standardSeconds)); err == nil && seconds > 0 {
		return clampVeoDuration(seconds)
	}
	return 8
}

func clampVeoDuration(seconds int) int {
	if seconds > relaycommon.MaxTaskDurationSeconds {
		return relaycommon.MaxTaskDurationSeconds
	}
	return seconds
}

func ParseVeoResolution(metadata map[string]interface{}) string {
	if metadata != nil {
		if value, ok := metadata["resolution"].(string); ok && strings.TrimSpace(value) != "" {
			return strings.ToLower(strings.TrimSpace(value))
		}
	}
	return "720p"
}

func ResolveVeoResolution(metadata map[string]interface{}, size string) string {
	if metadata != nil {
		if _, exists := metadata["resolution"]; exists {
			if resolution := ParseVeoResolution(metadata); resolution != "" {
				return resolution
			}
		}
	}
	if strings.TrimSpace(size) != "" {
		return SizeToVeoResolution(size)
	}
	return "720p"
}

func SizeToVeoResolution(size string) string {
	parts := strings.SplitN(strings.ToLower(size), "x", 2)
	if len(parts) != 2 {
		return "720p"
	}
	w, _ := strconv.Atoi(parts[0])
	h, _ := strconv.Atoi(parts[1])
	maxDimension := w
	if h > maxDimension {
		maxDimension = h
	}
	if maxDimension >= 3840 {
		return "4k"
	}
	if maxDimension >= 1920 {
		return "1080p"
	}
	return "720p"
}

func VeoResolutionRatio(modelName, resolution string) float64 {
	if resolution != "4k" {
		return 1
	}
	if strings.Contains(modelName, "3.1-fast-generate") {
		return 2.333333
	}
	if strings.Contains(modelName, "3.1-generate") || strings.Contains(modelName, "3.1") {
		return 1.5
	}
	return 1
}
