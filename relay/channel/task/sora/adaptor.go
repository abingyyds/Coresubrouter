package sora

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/model"
	"github.com/abingyyds/Coresubrouter/relay/channel"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/service"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/tidwall/sjson"
)

// ============================
// Request / Response structures
// ============================

type ContentItem struct {
	Type     string    `json:"type"`                // "text" or "image_url"
	Text     string    `json:"text,omitempty"`      // for text type
	ImageURL *ImageURL `json:"image_url,omitempty"` // for image_url type
}

type ImageURL struct {
	URL string `json:"url"`
}

type responseTask struct {
	ID          string `json:"id"`
	TaskID      string `json:"task_id,omitempty"` //兼容旧接口
	Object      string `json:"object"`
	Model       string `json:"model"`
	Status      string `json:"status"`
	Progress    any    `json:"progress,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	CompletedAt int64  `json:"completed_at,omitempty"`
	ExpiresAt   int64  `json:"expires_at,omitempty"`
	Seconds     string `json:"seconds,omitempty"`
	Size        string `json:"size,omitempty"`
	URL         string `json:"url,omitempty"`
	VideoURL    string `json:"video_url,omitempty"`
	Metadata    *struct {
		URL string `json:"url,omitempty"`
	} `json:"metadata,omitempty"`
	Video *struct {
		URL string `json:"url,omitempty"`
	} `json:"video,omitempty"`
	RemixedFromVideoID string `json:"remixed_from_video_id,omitempty"`
	Error              *struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

// ============================
// Adaptor implementation
// ============================

type TaskAdaptor struct {
	ChannelType int
	apiKey      string
	baseURL     string
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.ChannelType = info.ChannelType
	a.baseURL = info.ChannelBaseUrl
	a.apiKey = info.ApiKey
}

func validateRemixRequest(c *gin.Context) *dto.TaskError {
	var req relaycommon.TaskSubmitReq
	if err := common.UnmarshalBodyReusable(c, &req); err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return service.TaskErrorWrapperLocal(fmt.Errorf("field prompt is required"), "invalid_request", http.StatusBadRequest)
	}
	c.Set("task_request", req)
	return nil
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) (taskErr *dto.TaskError) {
	if info.Action == constant.TaskActionRemix {
		return validateRemixRequest(c)
	}
	return relaycommon.ValidateMultipartDirect(c, info)
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if info == nil {
		return "", errors.New("sora task adaptor: relay info is nil")
	}
	path := "/v1/videos"
	action := ""
	if info.TaskRelayInfo != nil {
		action = info.Action
	}
	if action == constant.TaskActionRemix {
		path = fmt.Sprintf("/v1/videos/%s/remix", info.OriginTaskID)
	} else if isLegacyVideoGenerationPath(info.RequestURLPath) {
		path = "/v1/video/generations"
	}
	channelType := a.ChannelType
	if channelType <= 0 {
		channelType = info.ChannelType
	}
	return relaycommon.GetFullRequestURL(a.baseURL, path, channelType), nil
}

func isLegacyVideoGenerationPath(requestPath string) bool {
	requestPath = strings.TrimSpace(strings.SplitN(requestPath, "?", 2)[0])
	return requestPath == "/v1/video/generations" || strings.HasPrefix(requestPath, "/v1/video/generations/")
}

// BuildRequestHeader sets required headers.
func (a *TaskAdaptor) BuildRequestHeader(c *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", c.Request.Header.Get("Content-Type"))
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, errors.Wrap(err, "get_request_body_failed")
	}
	cachedBody, err := storage.Bytes()
	if err != nil {
		return nil, errors.Wrap(err, "read_body_bytes_failed")
	}

	upstreamModel := strings.TrimSpace(info.UpstreamModelName)
	if upstreamModel == "" {
		return bytes.NewReader(cachedBody), nil
	}

	contentType := c.GetHeader("Content-Type")
	if strings.HasPrefix(contentType, "application/json") {
		var bodyMap map[string]interface{}
		if err := common.Unmarshal(cachedBody, &bodyMap); err != nil {
			return bytes.NewReader(cachedBody), nil
		}
		bodyMap["model"] = upstreamModel
		if isSeedanceVideoModel(upstreamModel) {
			normalizeSeedanceVideoJSONBody(bodyMap)
		}
		newBody, err := common.Marshal(bodyMap)
		if err != nil {
			return nil, err
		}
		return bytes.NewReader(newBody), nil
	}

	if strings.Contains(contentType, "multipart/form-data") {
		formData, err := common.ParseMultipartFormReusable(c)
		if err != nil {
			return bytes.NewReader(cachedBody), nil
		}
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		if err := writer.WriteField("model", upstreamModel); err != nil {
			return nil, err
		}
		seedanceModel := isSeedanceVideoModel(upstreamModel)
		seedanceExtraFields := map[string][]string{}
		if seedanceModel {
			seedanceExtraFields = seedanceVideoMultipartAliases(formData.Value, formData.File)
		}
		for key, values := range formData.Value {
			if key == "model" || (seedanceModel && isSeedanceVideoAliasField(key)) {
				continue
			}
			for _, value := range values {
				if err := writer.WriteField(key, value); err != nil {
					return nil, err
				}
			}
		}
		for key, values := range seedanceExtraFields {
			for _, value := range values {
				if err := writer.WriteField(key, value); err != nil {
					return nil, err
				}
			}
		}
		nextImageIndex := nextSeedanceImageFileIndex(formData.Value, formData.File)
		for fieldName, fileHeaders := range formData.File {
			for _, fileHeader := range fileHeaders {
				file, err := fileHeader.Open()
				if err != nil {
					continue
				}
				contentType := fileHeader.Header.Get("Content-Type")
				if contentType == "" || contentType == "application/octet-stream" {
					sniff := make([]byte, 512)
					n, _ := io.ReadFull(file, sniff)
					contentType = http.DetectContentType(sniff[:n])
					_ = file.Close()
					file, err = fileHeader.Open()
					if err != nil {
						continue
					}
				}
				targetFieldName := fieldName
				if seedanceModel && isSeedanceVideoImageAliasField(fieldName) {
					targetFieldName = fmt.Sprintf("image_file_%d", nextImageIndex)
					nextImageIndex++
				}
				header := make(textproto.MIMEHeader)
				header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, targetFieldName, fileHeader.Filename))
				header.Set("Content-Type", contentType)
				part, err := writer.CreatePart(header)
				if err != nil {
					_ = file.Close()
					continue
				}
				_, _ = io.Copy(part, file)
				_ = file.Close()
			}
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())
		return bytes.NewReader(buf.Bytes()), nil
	}

	return bytes.NewReader(cachedBody), nil
}

func isSeedanceVideoModel(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(model, "seedance")
}

func normalizeSeedanceVideoJSONBody(bodyMap map[string]interface{}) {
	copyStringAliasIfMissing(bodyMap, "ratio", "aspect_ratio")
	copyStringAliasIfMissing(bodyMap, "resolution", "quality")

	nextImageIndex := nextSeedanceJSONImageFileIndex(bodyMap)
	addImage := func(value interface{}) {
		if nextImageIndex > 9 {
			return
		}
		image, ok := stringFromJSONValue(value)
		if !ok || strings.TrimSpace(image) == "" {
			return
		}
		bodyMap[fmt.Sprintf("image_file_%d", nextImageIndex)] = image
		nextImageIndex++
	}
	addImages := func(value interface{}) {
		switch typed := value.(type) {
		case []interface{}:
			for _, item := range typed {
				addImage(item)
			}
		case []string:
			for _, item := range typed {
				addImage(item)
			}
		default:
			addImage(value)
		}
	}

	addImage(bodyMap["image"])
	addImage(bodyMap["image_url"])
	addImage(bodyMap["input_reference"])
	addImages(bodyMap["image_urls"])
	addImages(bodyMap["images"])
	if input, ok := bodyMap["input"].(map[string]interface{}); ok {
		addImage(input["image"])
		addImage(input["image_url"])
		addImages(input["image_urls"])
	}

	delete(bodyMap, "aspect_ratio")
	delete(bodyMap, "quality")
	delete(bodyMap, "image")
	delete(bodyMap, "image_url")
	delete(bodyMap, "image_urls")
	delete(bodyMap, "images")
	delete(bodyMap, "input_reference")
	delete(bodyMap, "input")
}

func copyStringAliasIfMissing(bodyMap map[string]interface{}, target string, alias string) {
	if value, ok := stringFromJSONValue(bodyMap[target]); ok && strings.TrimSpace(value) != "" {
		return
	}
	if value, ok := stringFromJSONValue(bodyMap[alias]); ok && strings.TrimSpace(value) != "" {
		bodyMap[target] = value
	}
}

func stringFromJSONValue(value interface{}) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	default:
		return "", false
	}
}

func nextSeedanceJSONImageFileIndex(bodyMap map[string]interface{}) int {
	for i := 1; i <= 9; i++ {
		if value, ok := stringFromJSONValue(bodyMap[fmt.Sprintf("image_file_%d", i)]); !ok || strings.TrimSpace(value) == "" {
			return i
		}
	}
	return 10
}

func seedanceVideoMultipartAliases(values map[string][]string, files map[string][]*multipart.FileHeader) map[string][]string {
	extras := map[string][]string{}
	addFieldAliasIfMissing(values, extras, "ratio", "aspect_ratio")
	addFieldAliasIfMissing(values, extras, "resolution", "quality")

	nextImageIndex := nextSeedanceImageFileIndex(values, files)
	addImageValues := func(items []string) {
		for _, item := range items {
			if nextImageIndex > 9 || strings.TrimSpace(item) == "" {
				continue
			}
			extras[fmt.Sprintf("image_file_%d", nextImageIndex)] = []string{item}
			nextImageIndex++
		}
	}
	addImageValues(values["image"])
	addImageValues(values["image_url"])
	addImageValues(values["input_reference"])
	addImageValues(values["image_urls"])
	addImageValues(values["images"])
	return extras
}

func addFieldAliasIfMissing(values map[string][]string, extras map[string][]string, target string, alias string) {
	if len(values[target]) > 0 && strings.TrimSpace(values[target][0]) != "" {
		return
	}
	if len(values[alias]) > 0 && strings.TrimSpace(values[alias][0]) != "" {
		extras[target] = []string{values[alias][0]}
	}
}

func nextSeedanceImageFileIndex(values map[string][]string, files map[string][]*multipart.FileHeader) int {
	for i := 1; i <= 9; i++ {
		fieldName := fmt.Sprintf("image_file_%d", i)
		if len(values[fieldName]) == 0 && len(files[fieldName]) == 0 {
			return i
		}
	}
	return 10
}

func isSeedanceVideoAliasField(fieldName string) bool {
	switch fieldName {
	case "aspect_ratio", "quality", "image", "image_url", "image_urls", "images", "input_reference":
		return true
	default:
		return false
	}
}

func isSeedanceVideoImageAliasField(fieldName string) bool {
	switch fieldName {
	case "image", "image_url", "image_urls", "images", "input_reference":
		return true
	default:
		return false
	}
}

func canRetrySeedanceWithLegacyEndpoint(c *gin.Context, info *relaycommon.RelayInfo) bool {
	if c == nil || c.Request == nil || info == nil {
		return false
	}
	if isLegacyVideoGenerationPath(info.RequestURLPath) || (info.TaskRelayInfo != nil && info.Action == constant.TaskActionRemix) {
		return false
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type"))), "application/json") {
		return false
	}
	modelName := strings.TrimSpace(info.UpstreamModelName)
	if modelName == "" {
		modelName = strings.TrimSpace(info.OriginModelName)
	}
	if !isSeedanceVideoModel(modelName) {
		return false
	}
	return true
}

func isModelNotFoundResponse(statusCode int, responseBody []byte) bool {
	if statusCode < http.StatusBadRequest {
		return false
	}
	message := strings.ToLower(string(responseBody))
	return strings.Contains(message, "model") &&
		(strings.Contains(message, "not found") ||
			strings.Contains(message, "does not exist") ||
			strings.Contains(message, "unsupported model"))
}

func shouldRetrySeedanceWithLegacyEndpoint(c *gin.Context, info *relaycommon.RelayInfo, statusCode int, responseBody []byte) bool {
	if !canRetrySeedanceWithLegacyEndpoint(c, info) {
		return false
	}
	return isModelNotFoundResponse(statusCode, responseBody)
}

func seedanceResolutionAlias(modelName string) (baseModel string, resolution string, ok bool) {
	modelName = strings.TrimSpace(modelName)
	lowerModel := strings.ToLower(modelName)
	if !isSeedanceVideoModel(lowerModel) {
		return "", "", false
	}
	for _, suffix := range []string{"-1080p", "-720p", "-480p", "-4k"} {
		if strings.HasSuffix(lowerModel, suffix) {
			return strings.TrimSpace(modelName[:len(modelName)-len(suffix)]), strings.TrimPrefix(suffix, "-"), true
		}
	}
	return "", "", false
}

func rewriteSeedanceAliasRequest(requestBytes []byte, fallbackModel string, resolution string) ([]byte, error) {
	var body map[string]interface{}
	if err := common.Unmarshal(requestBytes, &body); err != nil {
		return nil, err
	}
	body["model"] = fallbackModel
	if current, ok := stringFromJSONValue(body["resolution"]); !ok || strings.TrimSpace(current) == "" {
		body["resolution"] = resolution
	}
	return common.Marshal(body)
}

func responseBodyReusable(resp *http.Response) ([]byte, error) {
	if resp == nil || resp.Body == nil {
		return nil, nil
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}

func applySeedanceFallbackModel(info *relaycommon.RelayInfo, fallbackModel string) {
	if info == nil || info.ChannelMeta == nil || strings.TrimSpace(fallbackModel) == "" {
		return
	}
	info.UpstreamModelName = fallbackModel
	info.ChannelMeta.UpstreamModelName = fallbackModel
	info.IsModelMapped = true
}

// DoRequest preserves the public Seedance model name. Some aggregators list
// resolution aliases such as seedance-2.0-fast-480p in /v1/models while their
// generation backend only accepts seedance-2.0-fast plus resolution=480p. We
// try the exact ID first and only fall back after an explicit model-not-found
// response. Every retry follows a non-2xx rejection, so no duplicate job can
// be created. Legacy video-generation is retained as the final compatibility
// route for aggregators that do not expose Seedance through /v1/videos.
func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	if !canRetrySeedanceWithLegacyEndpoint(c, info) {
		return channel.DoTaskApiRequest(a, c, info, requestBody)
	}

	requestBytes, err := io.ReadAll(requestBody)
	if err != nil {
		return nil, err
	}
	resp, err := channel.DoTaskApiRequest(a, c, info, bytes.NewReader(requestBytes))
	if err != nil || resp == nil {
		return resp, err
	}
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return resp, nil
	}

	responseBody, readErr := responseBodyReusable(resp)
	if readErr != nil {
		return resp, nil
	}
	if !shouldRetrySeedanceWithLegacyEndpoint(c, info, resp.StatusCode, responseBody) {
		return resp, nil
	}

	modelName := strings.TrimSpace(info.UpstreamModelName)
	if modelName == "" {
		modelName = strings.TrimSpace(info.OriginModelName)
	}
	if fallbackModel, resolution, ok := seedanceResolutionAlias(modelName); ok {
		fallbackBytes, rewriteErr := rewriteSeedanceAliasRequest(requestBytes, fallbackModel, resolution)
		if rewriteErr == nil {
			fallbackResp, fallbackErr := channel.DoTaskApiRequest(a, c, info, bytes.NewReader(fallbackBytes))
			if fallbackErr == nil && fallbackResp != nil {
				if fallbackResp.StatusCode >= http.StatusOK && fallbackResp.StatusCode < http.StatusMultipleChoices {
					_ = resp.Body.Close()
					applySeedanceFallbackModel(info, fallbackModel)
					return fallbackResp, nil
				}
				fallbackResponseBody, fallbackReadErr := responseBodyReusable(fallbackResp)
				if fallbackReadErr == nil && !isModelNotFoundResponse(fallbackResp.StatusCode, fallbackResponseBody) {
					_ = resp.Body.Close()
					return fallbackResp, nil
				}
				if fallbackResp.Body != nil {
					_ = fallbackResp.Body.Close()
				}
			}
		}
	}

	originalPath := info.RequestURLPath
	info.RequestURLPath = "/v1/video/generations"
	fallbackResp, fallbackErr := channel.DoTaskApiRequest(a, c, info, bytes.NewReader(requestBytes))
	if fallbackErr == nil && fallbackResp != nil && fallbackResp.StatusCode >= http.StatusOK && fallbackResp.StatusCode < http.StatusMultipleChoices {
		_ = resp.Body.Close()
		return fallbackResp, nil
	}
	info.RequestURLPath = originalPath
	if fallbackResp != nil && fallbackResp.Body != nil {
		_ = fallbackResp.Body.Close()
	}
	return resp, nil
}

// DoResponse handles upstream response, returns taskID etc.
func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (taskID string, taskData []byte, taskErr *dto.TaskError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		taskErr = service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
		return
	}
	_ = resp.Body.Close()

	// Parse Sora response
	var dResp responseTask
	if err := common.Unmarshal(responseBody, &dResp); err != nil {
		taskErr = service.TaskErrorWrapper(errors.Wrapf(err, "body: %s", responseBody), "unmarshal_response_body_failed", http.StatusInternalServerError)
		return
	}

	upstreamID := dResp.ID
	if upstreamID == "" {
		upstreamID = dResp.TaskID
	}
	if upstreamID == "" {
		taskErr = service.TaskErrorWrapper(fmt.Errorf("task_id is empty"), "invalid_response", http.StatusInternalServerError)
		return
	}

	if info.PublicTaskID != "" {
		dResp.ID = info.PublicTaskID
		dResp.TaskID = info.PublicTaskID
	}
	if dResp.Object == "" {
		dResp.Object = "video"
	}
	if dResp.Status == "processing" {
		dResp.Status = "in_progress"
	}
	if strings.TrimSpace(info.OriginModelName) != "" {
		dResp.Model = info.OriginModelName
	}

	c.JSON(http.StatusOK, dResp)
	taskData = responseBody
	if strings.TrimSpace(info.OriginModelName) != "" {
		if normalized, setErr := sjson.SetBytes(taskData, "model", info.OriginModelName); setErr == nil {
			taskData = normalized
		}
	}
	return upstreamID, taskData, nil
}

// FetchTask fetch task status
func (a *TaskAdaptor) FetchTask(baseUrl, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid task_id")
	}

	channelType := a.ChannelType
	if channelType <= 0 {
		channelType = constant.ChannelTypeOpenAI
	}
	uri := relaycommon.GetFullRequestURL(baseUrl, fmt.Sprintf("/v1/videos/%s", taskID), channelType)

	req, err := http.NewRequest(http.MethodGet, uri, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+key)

	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	return client.Do(req)
}

func (a *TaskAdaptor) GetModelList() []string {
	return ModelList
}

func (a *TaskAdaptor) GetChannelName() string {
	return ChannelName
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	resTask := responseTask{}
	if err := common.Unmarshal(respBody, &resTask); err != nil {
		return nil, errors.Wrap(err, "unmarshal task result failed")
	}

	taskResult := relaycommon.TaskInfo{
		Code: 0,
	}

	status := strings.ToLower(strings.TrimSpace(resTask.Status))
	switch status {
	case "queued", "pending", "submitted", "created":
		taskResult.Status = model.TaskStatusQueued
	case "processing", "in_progress", "running":
		taskResult.Status = model.TaskStatusInProgress
	case "completed", "succeeded", "success", "done":
		taskResult.Status = model.TaskStatusSuccess
		taskResult.Url = resTask.resultURL()
	case "failed", "failure", "error", "cancelled", "canceled":
		taskResult.Status = model.TaskStatusFailure
		if resTask.Error != nil {
			taskResult.Reason = resTask.Error.Message
		} else {
			taskResult.Reason = "task failed"
		}
	case "unknown":
		taskResult.Status = model.TaskStatusUnknown
	default:
	}
	if progress, ok := numericProgress(resTask.Progress); ok && progress > 0 && progress < 100 {
		taskResult.Progress = fmt.Sprintf("%d%%", progress)
	}

	return &taskResult, nil
}

func (r responseTask) resultURL() string {
	for _, value := range []string{
		r.URL,
		r.VideoURL,
		func() string {
			if r.Metadata == nil {
				return ""
			}
			return r.Metadata.URL
		}(),
		func() string {
			if r.Video == nil {
				return ""
			}
			return r.Video.URL
		}(),
	} {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func numericProgress(progress any) (int, bool) {
	switch value := progress.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	case float32:
		return int(value), true
	case string:
		value = strings.TrimSpace(strings.TrimSuffix(value, "%"))
		if value == "" {
			return 0, false
		}
		i, err := strconv.Atoi(value)
		return i, err == nil
	case map[string]any:
		for _, key := range []string{"percent", "percentage", "progress", "value"} {
			if i, ok := numericProgress(value[key]); ok {
				return i, true
			}
		}
	default:
		return 0, false
	}
	return 0, false
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	data := task.Data
	var err error
	if data, err = sjson.SetBytes(data, "id", task.TaskID); err != nil {
		return nil, errors.Wrap(err, "set id failed")
	}
	if data, err = sjson.SetBytes(data, "task_id", task.TaskID); err != nil {
		return nil, errors.Wrap(err, "set task_id failed")
	}
	return data, nil
}
