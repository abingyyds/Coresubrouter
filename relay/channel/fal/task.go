package fal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/model"
	"github.com/abingyyds/Coresubrouter/relay/channel"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/service"

	"github.com/gin-gonic/gin"
)

type TaskAdaptor struct {
	baseURL string
}

const taskRequestTimeout = 30 * time.Second

type QueueSubmitResponse struct {
	RequestID     string `json:"request_id"`
	Status        string `json:"status,omitempty"`
	ResponseURL   string `json:"response_url,omitempty"`
	StatusURL     string `json:"status_url,omitempty"`
	CancelURL     string `json:"cancel_url,omitempty"`
	QueuePosition int    `json:"queue_position,omitempty"`
}

type QueueStatusResponse struct {
	Status        string          `json:"status"`
	RequestID     string          `json:"request_id,omitempty"`
	QueuePosition int             `json:"queue_position,omitempty"`
	Logs          json.RawMessage `json:"logs,omitempty"`
	Metrics       json.RawMessage `json:"metrics,omitempty"`
	Error         any             `json:"error,omitempty"`
	ErrorType     string          `json:"error_type,omitempty"`
}

type QueuePollEnvelope struct {
	QueueStatusResponse
	Result json.RawMessage `json:"result,omitempty"`
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	if info != nil {
		a.baseURL = info.ChannelBaseUrl
	}
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	if c == nil || info == nil {
		return falTaskError(errors.New("fal.ai task request is invalid"), "invalid_request", http.StatusBadRequest)
	}
	if strings.HasPrefix(c.Request.URL.Path, "/v1/fal/") {
		var request relaycommon.TaskSubmitReq
		if strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data") {
			if _, err := common.ParseMultipartFormReusable(c); err != nil {
				return falTaskError(err, "invalid_multipart_form", http.StatusBadRequest)
			}
		}
		if err := common.UnmarshalBodyReusable(c, &request); err != nil {
			return falTaskError(err, "invalid_request", http.StatusBadRequest)
		}
		if err := attachFalMultipartInputs(c, &request); err != nil {
			return falTaskError(err, "invalid_multipart_form", http.StatusBadRequest)
		}
		if strings.TrimSpace(request.Model) == "" {
			return falTaskError(errors.New("model field is required"), "missing_model", http.StatusBadRequest)
		}
		if len(request.Input) == 0 && strings.TrimSpace(request.Prompt) == "" && len(request.Metadata) == 0 && len(request.Extra) == 0 {
			return falTaskError(errors.New("input field is required"), "missing_input", http.StatusBadRequest)
		}
		if info.TaskRelayInfo == nil {
			info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
		}
		info.Action = constant.TaskActionFalQueue
		c.Set("task_request", request)
		return nil
	}

	if taskErr := relaycommon.ValidateBasicTaskRequest(c, info, constant.TaskActionTextGenerate); taskErr != nil {
		// Fal Kling image-to-video allows an image-only request: prompt is
		// optional in the upstream schema. The generic task validator requires a
		// prompt, so reparse only this narrow Fal compatibility case.
		if !strings.Contains(strings.ToLower(taskErr.Message), "prompt is required") {
			return taskErr
		}
		var request relaycommon.TaskSubmitReq
		if strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data") {
			if _, err := common.ParseMultipartFormReusable(c); err != nil {
				return taskErr
			}
		}
		if err := common.UnmarshalBodyReusable(c, &request); err != nil {
			return taskErr
		}
		if err := attachFalMultipartInputs(c, &request); err != nil {
			return falTaskError(err, "invalid_multipart_form", http.StatusBadRequest)
		}
		if !request.HasImage() || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(request.Model)), "fal-ai/kling-video/") {
			return taskErr
		}
		if info.TaskRelayInfo == nil {
			info.TaskRelayInfo = &relaycommon.TaskRelayInfo{}
		}
		info.Action = constant.TaskActionGenerate
		c.Set("task_request", request)
		return nil
	}
	request, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return falTaskError(err, "invalid_request", http.StatusBadRequest)
	}
	if strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data") {
		if err := attachFalMultipartInputs(c, &request); err != nil {
			return falTaskError(err, "invalid_multipart_form", http.StatusBadRequest)
		}
		if len(request.Images) == 0 {
			if imageURL, ok := request.Input["image_url"].(string); ok && strings.TrimSpace(imageURL) != "" {
				request.Images = []string{imageURL}
			}
		}
		c.Set("task_request", request)
	}
	if request.HasImage() {
		info.Action = constant.TaskActionGenerate
	}
	return nil
}

func attachFalMultipartInputs(c *gin.Context, request *relaycommon.TaskSubmitReq) error {
	if c == nil || c.Request == nil || request == nil || c.Request.MultipartForm == nil {
		return nil
	}
	form := c.Request.MultipartForm
	if err := validateMultipartUploadLimits(form); err != nil {
		return err
	}
	if request.Input == nil {
		request.Input = make(map[string]interface{})
	}
	addFile := func(target string, keys ...string) error {
		if _, exists := request.Input[target]; exists {
			return nil
		}
		for _, key := range keys {
			files := form.File[key]
			if len(files) == 0 {
				continue
			}
			encoded, err := fileHeaderDataURI(files[0])
			if err != nil {
				return err
			}
			request.Input[target] = encoded
			return nil
		}
		return nil
	}
	if err := addFile("audio_url", "audio", "audio_file", "audio_url"); err != nil {
		return err
	}
	if err := addFile("video_url", "video", "video_file", "video_url"); err != nil {
		return err
	}
	if err := addFile("pdf_url", "pdf", "pdf_file", "pdf_url"); err != nil {
		return err
	}
	if err := addFile("image_url", "image", "input_reference", "image_url", "file"); err != nil {
		return err
	}
	if _, exists := request.Input["image_urls"]; !exists {
		var images []string
		for _, key := range []string{"images", "image[]", "reference_images"} {
			for _, file := range form.File[key] {
				encoded, err := fileHeaderDataURI(file)
				if err != nil {
					return err
				}
				images = append(images, encoded)
			}
		}
		if len(images) > 0 {
			request.Input["image_urls"] = images
		}
	}
	if _, exists := request.Input["mask_url"]; !exists {
		if files := form.File["mask"]; len(files) > 0 {
			encoded, err := fileHeaderDataURI(files[0])
			if err != nil {
				return err
			}
			request.Input["mask_url"] = encoded
		}
	}
	return nil
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if info == nil {
		return "", errors.New("fal.ai task adaptor: relay info is nil")
	}
	endpointID, err := normalizeEndpointID(falInfoModelName(info))
	if err != nil {
		return "", err
	}
	if endpointID == "" {
		return "", errors.New("fal.ai task adaptor: model is required")
	}
	return queueBaseURL(info.ChannelBaseUrl) + "/" + endpointID, nil
}

func (a *TaskAdaptor) BuildRequestHeader(c *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	if info == nil || strings.TrimSpace(info.ApiKey) == "" {
		return errors.New("fal.ai task adaptor: API key is required")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Key "+firstKey(info.ApiKey))
	if taskRequest, err := relaycommon.GetTaskRequest(c); err == nil {
		priority := strings.ToLower(strings.TrimSpace(taskRequest.QueuePriority))
		if priority == "" {
			priority = strings.ToLower(strings.TrimSpace(taskRequest.Priority))
		}
		if priority != "" {
			switch priority {
			case "low", "normal":
				req.Header.Set("X-Fal-Queue-Priority", priority)
			default:
				return fmt.Errorf("fal.ai task adaptor: priority must be low or normal")
			}
		}
		if taskRequest.StartTimeout < 0 {
			return fmt.Errorf("fal.ai task adaptor: start_timeout cannot be negative")
		}
		if taskRequest.StartTimeout > 0 {
			req.Header.Set("X-Fal-Request-Timeout", strconv.Itoa(taskRequest.StartTimeout))
		}
		if hint := strings.TrimSpace(taskRequest.RunnerHint); hint != "" {
			if strings.ContainsAny(hint, "\r\n") {
				return fmt.Errorf("fal.ai task adaptor: hint contains an invalid newline")
			}
			req.Header.Set("X-Fal-Runner-Hint", hint)
		}
		if err := applyFalQueueHeaders(req.Header, taskRequest.FalHeaders); err != nil {
			return err
		}
		webhook := strings.TrimSpace(taskRequest.FalWebhook)
		if webhook == "" {
			webhook = strings.TrimSpace(taskRequest.WebhookURL)
		}
		if webhook != "" {
			parsed, err := url.Parse(webhook)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
				return fmt.Errorf("fal.ai task adaptor: webhook_url must be an absolute http(s) URL")
			}
			query := req.URL.Query()
			query.Set("fal_webhook", webhook)
			req.URL.RawQuery = query.Encode()
		}
	}
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	request, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil, err
	}
	input := make(map[string]any, len(request.Input)+len(request.Metadata)+8)
	for key, value := range request.Input {
		if isFalReservedInputField(key) {
			continue
		}
		input[key] = value
	}
	for key, value := range request.Metadata {
		if !isFalReservedInputField(key) {
			input[key] = value
		}
	}
	for key, value := range request.Extra {
		if isFalReservedInputField(key) {
			continue
		}
		setIfMissing(input, key, value)
	}
	setIfMissing(input, "mode", strings.TrimSpace(request.Mode))
	setIfMissing(input, "prompt", strings.TrimSpace(request.Prompt))
	setIfMissing(input, "image_url", strings.TrimSpace(request.Image))
	if len(request.Images) == 1 {
		setIfMissing(input, "image_url", strings.TrimSpace(request.Images[0]))
	} else if len(request.Images) > 1 {
		setIfMissing(input, "image_urls", request.Images)
	}
	setIfMissing(input, "image_url", strings.TrimSpace(request.InputReference))
	setIfMissing(input, "aspect_ratio", strings.TrimSpace(request.Ratio))
	setIfMissing(input, "resolution", strings.TrimSpace(request.Resolution))
	setIfMissing(input, "size", strings.TrimSpace(request.Size))
	if request.Duration > 0 {
		setIfMissing(input, "duration", request.Duration)
	} else if request.Seconds != "" {
		setIfMissing(input, "duration", request.Seconds)
	}
	normalizeFalTaskInput(input, request, info)
	if len(input) == 0 {
		return nil, errors.New("fal.ai task adaptor: input is empty")
	}
	if err := validateFalTaskInput(input, request, info); err != nil {
		return nil, err
	}
	body, err := common.Marshal(input)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(body), nil
}

func normalizeFalTaskInput(input map[string]any, request relaycommon.TaskSubmitReq, info *relaycommon.RelayInfo) {
	if input == nil {
		return
	}
	modelName := strings.ToLower(strings.TrimSpace(falInfoModelName(info)))
	if modelName == "" {
		modelName = strings.ToLower(strings.TrimSpace(request.Model))
	}
	if strings.Contains(modelName, "kling-video") {
		delete(input, "mode")
		delete(input, "resolution")
		delete(input, "image_size")
		if strings.Contains(modelName, "image-to-video") {
			moveFirstMediaInput(input, "start_image_url")
			if _, exists := input["end_image_url"]; !exists {
				moveSecondMediaInput(input, "end_image_url")
			}
			delete(input, "image_url")
			delete(input, "image_urls")
		}
		if value, exists := input["duration"]; exists {
			input["duration"] = normalizeKlingDuration(value)
		}
		if strings.Contains(modelName, "image-to-video") {
			delete(input, "aspect_ratio")
		} else if ratio := constrainedAspectRatio(request.Ratio, request.Size, map[string]bool{"16:9": true, "9:16": true, "1:1": true}); ratio != "" {
			input["aspect_ratio"] = ratio
		} else if ratio := constrainedAspectRatio(stringValue(input["aspect_ratio"]), "", map[string]bool{"16:9": true, "9:16": true, "1:1": true}); ratio != "" {
			input["aspect_ratio"] = ratio
		}
		delete(input, "size")
		return
	}
	if strings.Contains(modelName, "veo3") {
		delete(input, "mode")
		delete(input, "size")
		delete(input, "image_size")
		delete(input, "image_url")
		delete(input, "image_urls")
		if value, exists := input["duration"]; exists {
			input["duration"] = normalizeVeoDuration(value)
		}
		if ratio := constrainedAspectRatio(request.Ratio, request.Size, map[string]bool{"16:9": true, "9:16": true}); ratio != "" {
			input["aspect_ratio"] = ratio
		} else if ratio := constrainedAspectRatio(stringValue(input["aspect_ratio"]), "", map[string]bool{"16:9": true, "9:16": true}); ratio != "" {
			input["aspect_ratio"] = ratio
		} else {
			delete(input, "aspect_ratio")
		}
		if _, exists := input["resolution"]; !exists {
			if resolution := veoResolution(request.Size); resolution != "" {
				input["resolution"] = resolution
			}
		}
		delete(input, "size")
		return
	}
	if strings.Contains(modelName, "nano-banana-2") {
		if strings.Contains(modelName, "/edit") {
			moveFirstMediaInputToList(input, "image_urls")
			moveReferenceImagesToList(input, "image_urls")
			delete(input, "image_url")
		}
		if ratio := nanoAspectRatio(request.Ratio); ratio != "" {
			input["aspect_ratio"] = ratio
		} else if ratio := nanoAspectRatio(request.Size); ratio != "" {
			input["aspect_ratio"] = ratio
		} else if ratio := nanoAspectRatio(stringValue(input["aspect_ratio"])); ratio != "" {
			input["aspect_ratio"] = ratio
		} else {
			delete(input, "aspect_ratio")
		}
		if _, exists := input["resolution"]; !exists {
			if resolution := falResolution(request.Size); resolution != "" {
				input["resolution"] = resolution
			}
		}
		delete(input, "size")
		delete(input, "image_size")
		delete(input, "mode")
		delete(input, "duration")
		return
	}
	if strings.Contains(modelName, "elevenlabs/tts") {
		if _, exists := input["text"]; !exists {
			if prompt, ok := input["prompt"].(string); ok && strings.TrimSpace(prompt) != "" {
				input["text"] = strings.TrimSpace(prompt)
			}
		}
		delete(input, "prompt")
		delete(input, "mode")
		delete(input, "image_url")
		delete(input, "image_urls")
		delete(input, "aspect_ratio")
		delete(input, "resolution")
		delete(input, "size")
		delete(input, "duration")
		return
	}
	if strings.Contains(modelName, "elevenlabs/speech-to-text") {
		if _, exists := input["audio_url"]; !exists {
			if imageURL, ok := input["image_url"].(string); ok && strings.TrimSpace(imageURL) != "" {
				input["audio_url"] = strings.TrimSpace(imageURL)
			} else if imageURLs, ok := input["image_urls"].([]string); ok && len(imageURLs) > 0 {
				input["audio_url"] = strings.TrimSpace(imageURLs[0])
			}
		}
		delete(input, "image_url")
		delete(input, "image_urls")
		delete(input, "mode")
		delete(input, "prompt")
		delete(input, "size")
		delete(input, "duration")
		return
	}
	if strings.Contains(modelName, "trellis-2") {
		if _, exists := input["image_url"]; !exists {
			if imageURLs, ok := input["image_urls"].([]string); ok && len(imageURLs) > 0 {
				input["image_url"] = imageURLs[0]
			}
		}
		delete(input, "image_urls")
		delete(input, "mode")
		delete(input, "prompt")
		delete(input, "size")
		return
	}
	if strings.Contains(modelName, "/flux/") || strings.HasPrefix(modelName, "fal-ai/flux") {
		delete(input, "mode")
		delete(input, "aspect_ratio")
		delete(input, "resolution")
		delete(input, "duration")
		if size, ok := input["size"].(string); ok {
			if width, height, valid := parseFalSize(size); valid {
				input["image_size"] = map[string]int{"width": width, "height": height}
				delete(input, "size")
			} else if isFluxImageSizeEnum(size) {
				input["image_size"] = strings.TrimSpace(size)
				delete(input, "size")
			}
		}
		if imageSize, ok := input["image_size"].(string); ok {
			if width, height, valid := parseFalSize(imageSize); valid {
				input["image_size"] = map[string]int{"width": width, "height": height}
			}
		}
	}
}

func isFluxImageSizeEnum(value string) bool {
	switch strings.TrimSpace(value) {
	case "square_hd", "square", "portrait_4_3", "portrait_16_9", "landscape_4_3", "landscape_16_9":
		return true
	default:
		return false
	}
}

func falInfoModelName(info *relaycommon.RelayInfo) string {
	if info == nil {
		return ""
	}
	if info.ChannelMeta != nil && strings.TrimSpace(info.ChannelMeta.UpstreamModelName) != "" {
		return info.ChannelMeta.UpstreamModelName
	}
	return info.OriginModelName
}

func isFalReservedInputField(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "model", "webhook_url", "fal_webhook", "queue_priority", "priority", "start_timeout", "hint", "headers":
		return true
	default:
		return false
	}
}

func applyFalQueueHeaders(header http.Header, values map[string]string) error {
	for key, value := range values {
		canonicalKey := http.CanonicalHeaderKey(strings.TrimSpace(key))
		if !strings.HasPrefix(strings.ToLower(canonicalKey), "x-fal-") {
			return fmt.Errorf("fal.ai task adaptor: only X-Fal-* custom headers are allowed")
		}
		switch strings.ToLower(canonicalKey) {
		case "x-fal-queue-priority", "x-fal-request-timeout", "x-fal-runner-hint":
			return fmt.Errorf("fal.ai task adaptor: %s must use its dedicated request field", canonicalKey)
		}
		if strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("fal.ai task adaptor: header %s contains an invalid newline", canonicalKey)
		}
		header.Set(canonicalKey, value)
	}
	return nil
}

func validateFalTaskInput(input map[string]any, request relaycommon.TaskSubmitReq, info *relaycommon.RelayInfo) error {
	modelName := strings.ToLower(strings.TrimSpace(falInfoModelName(info)))
	if modelName == "" {
		modelName = strings.ToLower(strings.TrimSpace(request.Model))
	}
	hasValue := func(key string) bool {
		value, exists := input[key]
		if !exists || value == nil {
			return false
		}
		if text, ok := value.(string); ok {
			return strings.TrimSpace(text) != ""
		}
		if values, ok := value.([]string); ok {
			return len(values) > 0
		}
		if values, ok := value.([]any); ok {
			return len(values) > 0
		}
		return true
	}
	switch {
	case strings.Contains(modelName, "/flux/") || strings.HasPrefix(modelName, "fal-ai/flux"):
		if !hasValue("prompt") {
			return errors.New("fal.ai flux requires prompt")
		}
	case strings.Contains(modelName, "nano-banana-2"):
		if !hasValue("prompt") {
			return errors.New("fal.ai nano-banana-2 requires prompt")
		}
		if strings.Contains(modelName, "/edit") && !hasValue("image_urls") && !hasValue("video_url") && !hasValue("audio_url") && !hasValue("pdf_url") {
			return errors.New("fal.ai nano-banana-2/edit requires image_urls, video_url, audio_url, or pdf_url")
		}
	case strings.Contains(modelName, "kling-video"):
		if strings.Contains(modelName, "image-to-video") {
			if !hasValue("start_image_url") {
				return errors.New("fal.ai Kling image-to-video requires start_image_url")
			}
		} else if !hasValue("prompt") && !hasValue("multi_prompt") {
			return errors.New("fal.ai Kling text-to-video requires prompt or multi_prompt")
		}
	case strings.Contains(modelName, "veo3"):
		if !hasValue("prompt") {
			return errors.New("fal.ai Veo requires prompt")
		}
	case strings.Contains(modelName, "elevenlabs/tts"):
		if !hasValue("text") {
			return errors.New("fal.ai ElevenLabs TTS requires text")
		}
	case strings.Contains(modelName, "elevenlabs/speech-to-text"):
		if !hasValue("audio_url") {
			return errors.New("fal.ai ElevenLabs speech-to-text requires audio_url")
		}
	case strings.Contains(modelName, "trellis-2"):
		if !hasValue("image_url") {
			return errors.New("fal.ai Trellis requires image_url")
		}
	}
	return nil
}

func moveFirstMediaInput(input map[string]any, target string) {
	if _, exists := input[target]; exists {
		return
	}
	if value, ok := input["image_url"].(string); ok && strings.TrimSpace(value) != "" {
		input[target] = value
		return
	}
	if values, ok := input["image_urls"].([]string); ok && len(values) > 0 {
		input[target] = values[0]
		return
	}
	if values, ok := input["image_urls"].([]any); ok && len(values) > 0 {
		if value, ok := values[0].(string); ok {
			input[target] = value
		}
	}
}

func moveSecondMediaInput(input map[string]any, target string) {
	values, ok := input["image_urls"].([]string)
	if ok && len(values) > 1 {
		input[target] = values[1]
		return
	}
	anyValues, ok := input["image_urls"].([]any)
	if ok && len(anyValues) > 1 {
		if value, ok := anyValues[1].(string); ok {
			input[target] = value
		}
	}
}

func moveFirstMediaInputToList(input map[string]any, target string) {
	if _, exists := input[target]; exists {
		return
	}
	if value, ok := input["image_url"].(string); ok && strings.TrimSpace(value) != "" {
		input[target] = []string{value}
	}
}

func moveReferenceImagesToList(input map[string]any, target string) {
	if value, exists := input["reference_images"]; exists {
		input[target] = appendMediaValues(input[target], value)
		delete(input, "reference_images")
	}
}

func appendMediaValues(existing, extra any) []string {
	values := make([]string, 0, 4)
	var appendValue func(any)
	appendValue = func(value any) {
		switch typed := value.(type) {
		case string:
			if strings.TrimSpace(typed) != "" {
				values = append(values, strings.TrimSpace(typed))
			}
		case []string:
			for _, item := range typed {
				appendValue(item)
			}
		case []any:
			for _, item := range typed {
				appendValue(item)
			}
		}
	}
	appendValue(existing)
	appendValue(extra)
	return values
}

func normalizeFalDuration(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return fmt.Sprint(value)
	}
}

func normalizeKlingDuration(value any) string {
	duration := strings.TrimSpace(normalizeFalDuration(value))
	parsed, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(duration), "s"))
	if err != nil || parsed <= 0 {
		return duration
	}
	if parsed < 3 {
		parsed = 3
	}
	if parsed > 15 {
		parsed = 15
	}
	return strconv.Itoa(parsed)
}

func normalizeVeoDuration(value any) string {
	parsed, err := strconv.Atoi(strings.TrimSuffix(normalizeFalDuration(value), "s"))
	if err != nil || parsed <= 0 {
		return normalizeFalDuration(value)
	}
	switch {
	case parsed <= 4:
		return "4s"
	case parsed <= 6:
		return "6s"
	default:
		return "8s"
	}
}

func falAspectRatio(value string) string {
	width, height, ok := parseFalSize(value)
	if !ok {
		return strings.TrimSpace(value)
	}
	originalHeight := height
	gcd := width
	for height != 0 {
		gcd, height = height, gcd%height
	}
	return fmt.Sprintf("%d:%d", width/gcd, originalHeight/gcd)
}

func constrainedAspectRatio(primary, fallback string, allowed map[string]bool) string {
	for _, value := range []string{primary, fallback} {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		ratio := falAspectRatio(value)
		if allowed[ratio] {
			return ratio
		}
		numerator, denominator, ok := parseRatio(ratio)
		if !ok {
			continue
		}
		target := numerator / denominator
		best := ""
		bestDistance := 1e9
		for candidate := range allowed {
			left, right, ok := parseRatio(candidate)
			if !ok {
				continue
			}
			distance := left/right - target
			if distance < 0 {
				distance = -distance
			}
			if distance < bestDistance {
				bestDistance = distance
				best = candidate
			}
		}
		if best != "" {
			return best
		}
	}
	return ""
}

func nanoAspectRatio(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	allowed := []string{"auto", "21:9", "16:9", "3:2", "4:3", "5:4", "1:1", "4:5", "3:4", "2:3", "9:16", "4:1", "1:4", "8:1", "1:8"}
	for _, candidate := range allowed {
		if value == candidate {
			return candidate
		}
	}
	if value == "auto" {
		return value
	}
	ratio := falAspectRatio(value)
	if ratio == "" {
		return ""
	}
	numerator, denominator, ok := parseRatio(ratio)
	if !ok {
		return ""
	}
	target := numerator / denominator
	best := ""
	bestDistance := 1e9
	for _, candidate := range allowed[1:] {
		left, right, ok := parseRatio(candidate)
		if !ok {
			continue
		}
		distance := left/right - target
		if distance < 0 {
			distance = -distance
		}
		if distance < bestDistance {
			bestDistance = distance
			best = candidate
		}
	}
	return best
}

func parseRatio(value string) (float64, float64, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	left, leftErr := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	right, rightErr := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	return left, right, leftErr == nil && rightErr == nil && left > 0 && right > 0
}

func parseFalSize(value string) (int, int, bool) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(value)), "x")
	if len(parts) != 2 {
		return 0, 0, false
	}
	width, widthErr := strconv.Atoi(strings.TrimSpace(parts[0]))
	height, heightErr := strconv.Atoi(strings.TrimSpace(parts[1]))
	return width, height, widthErr == nil && heightErr == nil && width > 0 && height > 0
}

func falResolution(value string) string {
	width, height, ok := parseFalSize(value)
	if !ok {
		return ""
	}
	maxDimension := width
	if height > maxDimension {
		maxDimension = height
	}
	switch {
	case maxDimension >= 3840:
		return "4K"
	case maxDimension >= 2048:
		return "2K"
	case maxDimension >= 1024:
		return "1K"
	default:
		return "0.5K"
	}
}

func veoResolution(value string) string {
	width, height, ok := parseFalSize(value)
	if !ok {
		return ""
	}
	maxDimension := width
	if height > maxDimension {
		maxDimension = height
	}
	switch {
	case maxDimension >= 3840:
		return "4k"
	case maxDimension >= 1920:
		return "1080p"
	default:
		return "720p"
	}
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (string, []byte, *dto.TaskError) {
	if resp == nil {
		return "", nil, falTaskError(errors.New("fal.ai task adaptor: empty response"), "empty_response", http.StatusBadGateway)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, falTaskError(err, "read_response_failed", http.StatusInternalServerError)
	}
	var submitted QueueSubmitResponse
	if err := common.Unmarshal(body, &submitted); err != nil {
		return "", nil, falTaskError(fmt.Errorf("decode fal.ai queue response: %w", err), "invalid_response", http.StatusBadGateway)
	}
	if strings.TrimSpace(submitted.RequestID) == "" {
		return "", nil, falTaskError(errors.New("fal.ai queue response is missing request_id"), "invalid_response", http.StatusBadGateway)
	}
	publicID := submitted.RequestID
	if info != nil && strings.TrimSpace(info.PublicTaskID) != "" {
		publicID = info.PublicTaskID
	}

	if c != nil && strings.HasPrefix(c.Request.URL.Path, "/v1/videos") {
		video := dto.NewOpenAIVideo()
		video.ID = publicID
		video.TaskID = publicID
		video.Model = info.OriginModelName
		video.Status = dto.VideoStatusQueued
		video.CreatedAt = time.Now().Unix()
		c.JSON(http.StatusOK, video)
	} else {
		status := strings.TrimSpace(submitted.Status)
		if status == "" {
			status = "IN_QUEUE"
		}
		c.JSON(http.StatusOK, gin.H{
			"request_id":     publicID,
			"status":         status,
			"queue_position": submitted.QueuePosition,
			"status_url":     "/v1/fal/requests/" + url.PathEscape(publicID) + "/status",
			"response_url":   "/v1/fal/requests/" + url.PathEscape(publicID),
			"cancel_url":     "/v1/fal/requests/" + url.PathEscape(publicID) + "/cancel",
		})
	}
	return submitted.RequestID, body, nil
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	requestID := strings.TrimSpace(stringValue(body["task_id"]))
	endpointID, err := normalizeEndpointID(stringValue(body["model"]))
	if err != nil {
		return nil, err
	}
	if requestID == "" || endpointID == "" {
		return nil, errors.New("fal.ai task adaptor: task_id and model are required")
	}
	base := queueBaseURL(baseURL) + "/" + endpointID + "/requests/" + url.PathEscape(requestID)
	statusCtx, statusCancel := context.WithTimeout(context.Background(), taskRequestTimeout)
	defer statusCancel()
	statusResp, err := doFalTaskRequest(statusCtx, http.MethodGet, base+"/status?logs=1", key, proxy)
	if err != nil {
		return nil, err
	}
	statusBody, err := io.ReadAll(statusResp.Body)
	_ = statusResp.Body.Close()
	if err != nil {
		return nil, err
	}
	if statusResp.StatusCode < http.StatusOK || statusResp.StatusCode >= http.StatusMultipleChoices {
		return responseFromBytes(statusResp.StatusCode, statusResp.Header, statusBody), nil
	}
	var status QueueStatusResponse
	if err := common.Unmarshal(statusBody, &status); err != nil {
		return responseFromBytes(http.StatusBadGateway, nil, statusBody), nil
	}
	envelope := QueuePollEnvelope{QueueStatusResponse: status}
	if strings.EqualFold(status.Status, "COMPLETED") && status.Error == nil && strings.TrimSpace(status.ErrorType) == "" {
		resultCtx, resultCancel := context.WithTimeout(context.Background(), taskRequestTimeout)
		defer resultCancel()
		// fal's queue API exposes the completed payload at the request resource.
		// The sibling /status resource only contains queue state.
		resultResp, requestErr := doFalTaskRequest(resultCtx, http.MethodGet, base, key, proxy)
		if requestErr != nil {
			return nil, requestErr
		}
		resultBody, readErr := io.ReadAll(resultResp.Body)
		_ = resultResp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if resultResp.StatusCode < http.StatusOK || resultResp.StatusCode >= http.StatusMultipleChoices {
			if isTerminalFalResultHTTPStatus(resultResp.StatusCode) {
				var resultError any
				if decodeErr := common.Unmarshal(resultBody, &resultError); decodeErr != nil {
					resultError = strings.TrimSpace(string(resultBody))
				}
				envelope.Error = resultError
				envelope.ErrorType = fmt.Sprintf("result_http_%d", resultResp.StatusCode)
				responseBody, marshalErr := common.Marshal(envelope)
				if marshalErr != nil {
					return nil, marshalErr
				}
				return responseFromBytes(http.StatusOK, http.Header{"Content-Type": []string{"application/json"}}, responseBody), nil
			}
			return responseFromBytes(resultResp.StatusCode, resultResp.Header, resultBody), nil
		}
		envelope.Result = json.RawMessage(resultBody)
	}
	responseBody, err := common.Marshal(envelope)
	if err != nil {
		return nil, err
	}
	return responseFromBytes(http.StatusOK, http.Header{"Content-Type": []string{"application/json"}}, responseBody), nil
}

func isTerminalFalResultHTTPStatus(statusCode int) bool {
	if statusCode < http.StatusBadRequest || statusCode >= http.StatusInternalServerError {
		return false
	}
	switch statusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound,
		http.StatusRequestTimeout, http.StatusConflict, http.StatusTooEarly,
		http.StatusTooManyRequests:
		return false
	default:
		return true
	}
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var response QueuePollEnvelope
	if err := common.Unmarshal(respBody, &response); err != nil {
		return nil, err
	}
	info := &relaycommon.TaskInfo{TaskID: response.RequestID}
	switch strings.ToUpper(strings.TrimSpace(response.Status)) {
	case "IN_QUEUE":
		info.Status = string(model.TaskStatusQueued)
		info.Progress = "20%"
	case "IN_PROGRESS":
		info.Status = string(model.TaskStatusInProgress)
		info.Progress = "50%"
	case "FAILED", "FAILURE", "ERROR", "CANCELLED", "CANCELED":
		info.Status = string(model.TaskStatusFailure)
		info.Progress = "100%"
		info.Reason = falErrorMessage(response.Error, response.ErrorType)
	case "COMPLETED":
		if response.Error != nil || response.ErrorType != "" {
			info.Status = string(model.TaskStatusFailure)
			info.Progress = "100%"
			info.Reason = falErrorMessage(response.Error, response.ErrorType)
			break
		}
		info.Status = string(model.TaskStatusSuccess)
		info.Progress = "100%"
		if len(response.Result) > 0 {
			value, err := decodeJSONValue(response.Result)
			if err != nil {
				return nil, err
			}
			if resultError, resultErrorType := falResultError(value); resultError != nil || resultErrorType != "" {
				info.Status = string(model.TaskStatusFailure)
				info.Reason = falErrorMessage(resultError, resultErrorType)
				break
			}
			if urls := collectMediaURLs(value); len(urls) > 0 {
				info.Url = urls[0]
			}
		}
	default:
		info.Status = string(model.TaskStatusUnknown)
	}
	return info, nil
}

func falResultError(value any) (any, string) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, ""
	}
	if errValue, exists := object["error"]; exists && errValue != nil {
		return errValue, stringValue(object["error_type"])
	}
	if errorType, exists := object["error_type"]; exists && strings.TrimSpace(stringValue(errorType)) != "" {
		return nil, stringValue(errorType)
	}
	return nil, ""
}

func (a *TaskAdaptor) GetModelList() []string { return ModelList }
func (a *TaskAdaptor) GetChannelName() string { return ChannelName }

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	if task == nil {
		return nil, errors.New("fal.ai task is nil")
	}
	video := dto.NewOpenAIVideo()
	video.ID = task.TaskID
	video.TaskID = task.TaskID
	video.Model = task.Properties.OriginModelName
	video.Status = task.Status.ToVideoStatus()
	video.SetProgressStr(task.Progress)
	video.CreatedAt = task.CreatedAt
	if task.FinishTime > 0 {
		video.CompletedAt = task.FinishTime
	} else if task.UpdatedAt > 0 {
		video.CompletedAt = task.UpdatedAt
	}
	return common.Marshal(video)
}

func CancelTask(ctx context.Context, baseURL string, key string, endpointID string, requestID string, proxy string) (*http.Response, error) {
	endpointID, err := normalizeEndpointID(endpointID)
	if err != nil {
		return nil, err
	}
	requestID = strings.TrimSpace(requestID)
	if endpointID == "" || requestID == "" {
		return nil, errors.New("fal.ai cancel requires model and request_id")
	}
	requestURL := queueBaseURL(baseURL) + "/" + endpointID + "/requests/" + url.PathEscape(requestID) + "/cancel"
	return doFalTaskRequest(ctx, http.MethodPut, requestURL, key, proxy)
}

func doFalTaskRequest(ctx context.Context, method string, requestURL string, key string, proxy string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Key "+firstKey(key))
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("fal.ai task adaptor: HTTP client is not initialized")
	}
	return client.Do(request)
}

func setIfMissing(input map[string]any, key string, value any) {
	if _, exists := input[key]; exists {
		return
	}
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return
		}
	case []string:
		if len(typed) == 0 {
			return
		}
	}
	input[key] = value
}

func falTaskError(err error, code string, status int) *dto.TaskError {
	return &dto.TaskError{Code: code, Message: err.Error(), StatusCode: status, LocalError: true, Error: err}
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func falErrorMessage(value any, errorType string) string {
	if value != nil {
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			return text
		}
		if encoded, err := json.Marshal(value); err == nil && len(encoded) > 0 {
			return string(encoded)
		}
	}
	if strings.TrimSpace(errorType) != "" {
		return errorType
	}
	return "fal.ai request failed"
}

func responseFromBytes(status int, header http.Header, body []byte) *http.Response {
	if header == nil {
		header = make(http.Header)
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(bytes.NewReader(body))}
}
