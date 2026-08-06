package common

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

type HasPrompt interface {
	GetPrompt() string
}

type HasImage interface {
	HasImage() bool
}

func GetFullRequestURL(baseURL string, requestURL string, channelType int) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	requestURL = "/" + strings.TrimLeft(strings.TrimSpace(requestURL), "/")
	fullRequestURL := fmt.Sprintf("%s%s", baseURL, requestURL)

	if strings.HasPrefix(baseURL, "https://gateway.ai.cloudflare.com") {
		switch channelType {
		case constant.ChannelTypeOpenAI, constant.ChannelTypeSora:
			fullRequestURL = fmt.Sprintf("%s%s", baseURL, strings.TrimPrefix(requestURL, "/v1"))
		case constant.ChannelTypeAzure:
			fullRequestURL = fmt.Sprintf("%s%s", baseURL, strings.TrimPrefix(requestURL, "/openai/deployments"))
		}
	}

	// OpenAI-compatible channels commonly store the API root with a /v1
	// suffix, while relay paths already include /v1. Avoid producing /v1/v1
	// URLs for task endpoints such as /videos and /images.
	if parsed, err := url.Parse(baseURL); err == nil {
		basePath := strings.TrimRight(parsed.Path, "/")
		if strings.HasSuffix(basePath, "/v1") && strings.HasPrefix(requestURL, "/v1/") && !strings.HasPrefix(baseURL, "https://gateway.ai.cloudflare.com") {
			fullRequestURL = fmt.Sprintf("%s%s", baseURL, strings.TrimPrefix(requestURL, "/v1"))
		}
	}
	return fullRequestURL
}

func GetAPIVersion(c *gin.Context) string {
	query := c.Request.URL.Query()
	apiVersion := query.Get("api-version")
	if apiVersion == "" {
		apiVersion = c.GetString("api_version")
	}
	return apiVersion
}

func createTaskError(err error, code string, statusCode int, localError bool) *dto.TaskError {
	return &dto.TaskError{
		Code:       code,
		Message:    err.Error(),
		StatusCode: statusCode,
		LocalError: localError,
		Error:      err,
	}
}

func storeTaskRequest(c *gin.Context, info *RelayInfo, action string, requestObj TaskSubmitReq) {
	if info.TaskRelayInfo == nil {
		info.TaskRelayInfo = &TaskRelayInfo{}
	}
	info.Action = action
	c.Set("task_request", requestObj)
}
func GetTaskRequest(c *gin.Context) (TaskSubmitReq, error) {
	v, exists := c.Get("task_request")
	if !exists {
		return TaskSubmitReq{}, fmt.Errorf("request not found in context")
	}
	req, ok := v.(TaskSubmitReq)
	if !ok {
		return TaskSubmitReq{}, fmt.Errorf("invalid task request type")
	}
	return req, nil
}

func validatePrompt(prompt string) *dto.TaskError {
	if strings.TrimSpace(prompt) == "" {
		return createTaskError(fmt.Errorf("prompt is required"), "invalid_request", http.StatusBadRequest, true)
	}
	return nil
}

func validateMultipartTaskRequest(c *gin.Context, info *RelayInfo, action string) (TaskSubmitReq, error) {
	var req TaskSubmitReq
	if _, err := c.MultipartForm(); err != nil {
		return req, err
	}

	formData := c.Request.PostForm
	req = TaskSubmitReq{
		Prompt:         formData.Get("prompt"),
		Model:          formData.Get("model"),
		Mode:           formData.Get("mode"),
		Image:          formData.Get("image"),
		InputReference: formData.Get("input_reference"),
		Size:           formData.Get("size"),
		Ratio:          formData.Get("ratio"),
		Resolution:     formData.Get("resolution"),
		WebhookURL:     formData.Get("webhook_url"),
		FalWebhook:     formData.Get("fal_webhook"),
		QueuePriority:  formData.Get("queue_priority"),
		Priority:       formData.Get("priority"),
		RunnerHint:     formData.Get("hint"),
		Metadata:       make(map[string]interface{}),
	}
	if startTimeout := strings.TrimSpace(formData.Get("start_timeout")); startTimeout != "" {
		parsed, parseErr := strconv.Atoi(startTimeout)
		if parseErr != nil {
			return req, fmt.Errorf("start_timeout must be an integer")
		}
		req.StartTimeout = parsed
	}
	if headers := strings.TrimSpace(formData.Get("headers")); headers != "" {
		if err := common.Unmarshal([]byte(headers), &req.FalHeaders); err != nil {
			return req, fmt.Errorf("headers must be a JSON object with string values")
		}
	}

	if durationStr := formData.Get("duration"); durationStr != "" {
		if duration, err := strconv.Atoi(durationStr); err == nil {
			req.Duration = duration
		}
		req.Seconds = durationStr
	} else if durationStr := formData.Get("seconds"); durationStr != "" {
		if duration, err := strconv.Atoi(durationStr); err == nil {
			req.Duration = duration
		}
		req.Seconds = durationStr
	}

	if images := formData["images"]; len(images) > 0 {
		req.Images = images
	}

	for key, values := range formData {
		if len(values) > 0 && !isKnownTaskField(key) {
			if isTaskBooleanExtensionField(key) {
				if boolVal, err := strconv.ParseBool(values[0]); err == nil {
					req.Metadata[key] = boolVal
				} else {
					req.Metadata[key] = values[0]
				}
			} else if intVal, err := strconv.Atoi(values[0]); err == nil {
				req.Metadata[key] = intVal
			} else if floatVal, err := strconv.ParseFloat(values[0], 64); err == nil {
				req.Metadata[key] = floatVal
			} else {
				req.Metadata[key] = values[0]
			}
		}
	}
	return req, nil
}

func isTaskBooleanExtensionField(field string) bool {
	switch field {
	case "return_last_frame", "generate_audio", "draft", "camera_fixed", "watermark":
		return true
	default:
		return false
	}
}

func ValidateMultipartDirect(c *gin.Context, info *RelayInfo) *dto.TaskError {
	var prompt string
	var model string
	var seconds int
	var size string
	var hasInputReference bool

	var req TaskSubmitReq
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		return createTaskError(err, "invalid_json", http.StatusBadRequest, true)
	}

	prompt = req.GetPrompt()
	model = req.Model
	size = req.Size
	seconds, _ = strconv.Atoi(req.Seconds)
	if seconds == 0 {
		seconds = req.Duration
	}
	if req.InputReference != "" {
		req.Images = []string{req.InputReference}
	}

	if strings.TrimSpace(req.Model) == "" {
		return createTaskError(fmt.Errorf("model field is required"), "missing_model", http.StatusBadRequest, true)
	}

	if req.HasImage() {
		hasInputReference = true
	}

	if taskErr := validatePrompt(prompt); taskErr != nil {
		return taskErr
	}

	action := constant.TaskActionTextGenerate
	if hasInputReference {
		action = constant.TaskActionGenerate
	}
	if strings.HasPrefix(model, "sora-2") {

		if size == "" {
			size = "720x1280"
		}

		if seconds <= 0 {
			seconds = 4
		}

		if model == "sora-2" && !lo.Contains([]string{"720x1280", "1280x720"}, size) {
			return createTaskError(fmt.Errorf("sora-2 size is invalid"), "invalid_size", http.StatusBadRequest, true)
		}
		if model == "sora-2-pro" && !lo.Contains([]string{"720x1280", "1280x720", "1792x1024", "1024x1792"}, size) {
			return createTaskError(fmt.Errorf("sora-2 size is invalid"), "invalid_size", http.StatusBadRequest, true)
		}
		info.PriceData.OtherRatios = map[string]float64{
			"seconds": float64(seconds),
			"size":    1,
		}
		if lo.Contains([]string{"1792x1024", "1024x1792"}, size) {
			info.PriceData.OtherRatios["size"] = 1.666667
		}
	}

	storeTaskRequest(c, info, action, req)

	return nil
}

func isKnownTaskField(field string) bool {
	knownFields := map[string]bool{
		"prompt":          true,
		"model":           true,
		"mode":            true,
		"image":           true,
		"images":          true,
		"size":            true,
		"ratio":           true,
		"resolution":      true,
		"duration":        true,
		"seconds":         true,
		"input_reference": true, // Sora 特有字段
		"webhook_url":     true,
		"fal_webhook":     true,
		"queue_priority":  true,
		"priority":        true,
		"start_timeout":   true,
		"hint":            true,
		"headers":         true,
	}
	return knownFields[field]
}

func ValidateBasicTaskRequest(c *gin.Context, info *RelayInfo, action string) *dto.TaskError {
	return validateBasicTaskRequest(c, info, action, true)
}

// ValidateBasicTaskRequestAllowEmptyPrompt parses and stores a task request
// without imposing the OpenAI-compatible top-level prompt requirement. Native
// multimodal providers can validate their own content array semantics.
func ValidateBasicTaskRequestAllowEmptyPrompt(c *gin.Context, info *RelayInfo, action string) *dto.TaskError {
	return validateBasicTaskRequest(c, info, action, false)
}

func validateBasicTaskRequest(c *gin.Context, info *RelayInfo, action string, requirePrompt bool) *dto.TaskError {
	var err error
	contentType := c.GetHeader("Content-Type")
	var req TaskSubmitReq
	if strings.HasPrefix(contentType, "multipart/form-data") {
		req, err = validateMultipartTaskRequest(c, info, action)
		if err != nil {
			return createTaskError(err, "invalid_multipart_form", http.StatusBadRequest, true)
		}
	} else if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		return createTaskError(err, "invalid_request", http.StatusBadRequest, true)
	}

	if requirePrompt {
		if taskErr := validatePrompt(req.Prompt); taskErr != nil {
			return taskErr
		}
	}

	if len(req.Images) == 0 && strings.TrimSpace(req.Image) != "" {
		// 兼容单图上传
		req.Images = []string{req.Image}
	}

	storeTaskRequest(c, info, action, req)
	return nil
}
