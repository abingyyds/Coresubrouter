package doubao

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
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
	"github.com/pkg/errors"
)

// ============================
// Request / Response structures
// ============================

type ContentItem struct {
	Type      string     `json:"type,omitempty"`
	Text      string     `json:"text,omitempty"`
	ImageURL  *MediaURL  `json:"image_url,omitempty"`
	VideoURL  *MediaURL  `json:"video_url,omitempty"`
	AudioURL  *MediaURL  `json:"audio_url,omitempty"`
	DraftTask *DraftTask `json:"draft_task,omitempty"`
	Role      string     `json:"role,omitempty"`
}

type MediaURL struct {
	URL string `json:"url,omitempty"`
}

type DraftTask struct {
	ID string `json:"id,omitempty"`
}

type requestPayload struct {
	Model                 string         `json:"model"`
	Content               []ContentItem  `json:"content,omitempty"`
	CallbackURL           string         `json:"callback_url,omitempty"`
	ReturnLastFrame       *dto.BoolValue `json:"return_last_frame,omitempty"`
	ServiceTier           string         `json:"service_tier,omitempty"`
	ExecutionExpiresAfter *dto.IntValue  `json:"execution_expires_after,omitempty"`
	GenerateAudio         *dto.BoolValue `json:"generate_audio,omitempty"`
	Draft                 *dto.BoolValue `json:"draft,omitempty"`
	Tools                 []struct {
		Type string `json:"type,omitempty"`
	} `json:"tools,omitempty"`
	SafetyIdentifier string         `json:"safety_identifier,omitempty"`
	Priority         *dto.IntValue  `json:"priority,omitempty"`
	Resolution       string         `json:"resolution,omitempty"`
	Ratio            string         `json:"ratio,omitempty"`
	Duration         *dto.IntValue  `json:"duration,omitempty"`
	Frames           *dto.IntValue  `json:"frames,omitempty"`
	Seed             *dto.IntValue  `json:"seed,omitempty"`
	CameraFixed      *dto.BoolValue `json:"camera_fixed,omitempty"`
	Watermark        *dto.BoolValue `json:"watermark,omitempty"`
}

type responsePayload struct {
	ID string `json:"id"` // task_id
}

type responseTask struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Status  string `json:"status"`
	Content struct {
		VideoURL string `json:"video_url"`
	} `json:"content"`
	Seed            int    `json:"seed"`
	Resolution      string `json:"resolution"`
	Duration        int    `json:"duration"`
	Ratio           string `json:"ratio"`
	FramesPerSecond int    `json:"framespersecond"`
	ServiceTier     string `json:"service_tier"`
	Tools           []struct {
		Type string `json:"type"`
	} `json:"tools"`
	Usage struct {
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
		ToolUsage        struct {
			WebSearch int `json:"web_search"`
		} `json:"tool_usage"`
	} `json:"usage"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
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

// ValidateRequestAndSetAction parses body, validates fields and sets default action.
func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) (taskErr *dto.TaskError) {
	if taskErr = relaycommon.ValidateBasicTaskRequestAllowEmptyPrompt(c, info, constant.TaskActionGenerate); taskErr != nil {
		return taskErr
	}
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if req.GetPrompt() == "" && !req.HasImage() && !taskHasNativeContent(req.Extra, req.Metadata) {
		return service.TaskErrorWrapperLocal(fmt.Errorf("content is required"), "invalid_request", http.StatusBadRequest)
	}
	return nil
}

// BuildRequestURL constructs the upstream URL.
func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return arkTaskCollectionURL(a.baseURL), nil
}

// BuildRequestHeader sets required headers.
func (a *TaskAdaptor) BuildRequestHeader(c *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	return nil
}

func (a *TaskAdaptor) EstimateBilling(c *gin.Context, info *relaycommon.RelayInfo) map[string]float64 {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil
	}
	hasVideo := taskHasVideoInput(req.Metadata, req.Extra)
	resolution := strings.TrimSpace(req.Resolution)
	if resolution == "" {
		resolution, _ = taskStringOption(req.Extra, req.Metadata, "resolution")
	}
	generateAudio := true
	if configured, exists := taskBoolOption(req.Extra, req.Metadata, "generate_audio"); exists {
		generateAudio = configured
	}
	serviceTier, _ := taskStringOption(req.Extra, req.Metadata, "service_tier")
	billingModel := seedanceBillingModelName(info)
	ratio, ok := GetVideoInputRatio(billingModel, resolution, hasVideo, generateAudio, serviceTier)
	if !ok {
		return nil
	}
	ratios := make(map[string]float64, 2)
	if ratio != 1.0 {
		ratios["video_input"] = ratio
	}
	if draft, _ := taskBoolOption(req.Extra, req.Metadata, "draft"); draft && billingModel == "doubao-seedance-1-5-pro-251215" {
		if generateAudio {
			ratios["draft"] = 0.6
		} else {
			ratios["draft"] = 0.7
		}
	}
	if len(ratios) == 0 {
		return nil
	}
	return ratios
}

// EstimateTokenBilling reserves a conservative Ark token budget. Ark bills a
// successful Seedance task as:
//
//	(input video seconds + output video seconds) * width * height * 24 / 1024
//
// The exact completion_tokens returned by Ark replaces this estimate after the
// task succeeds. Remote reference-video duration is not reliably inspectable at
// submission time, so video input reserves the documented 15-second maximum.
func (a *TaskAdaptor) EstimateTokenBilling(c *gin.Context, info *relaycommon.RelayInfo) (int, bool) {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil || info == nil {
		return 0, false
	}
	billingModel := seedanceBillingModelName(info)
	if _, ok := videoPriceTable[billingModel]; !ok {
		return 0, false
	}

	outputSeconds := 5.0
	if frames, ok := taskIntOption(req.Extra, req.Metadata, "frames"); ok && frames > 0 {
		outputSeconds = float64(frames) / 24.0
	} else if req.Duration == -1 {
		outputSeconds = float64(seedanceMaximumDuration(billingModel))
	} else if req.Duration > 0 {
		outputSeconds = float64(req.Duration)
	}
	inputSeconds := 0.0
	if taskHasVideoInput(req.Metadata, req.Extra) {
		inputSeconds = 15
	}

	resolution := strings.TrimSpace(req.Resolution)
	if resolution == "" {
		resolution, _ = taskStringOption(req.Extra, req.Metadata, "resolution")
	}
	if resolution == "" {
		resolution = seedanceDefaultResolution(billingModel)
	}
	ratio := strings.TrimSpace(req.Ratio)
	if ratio == "" {
		ratio, _ = taskStringOption(req.Extra, req.Metadata, "ratio")
	}
	width, height := seedanceOutputDimensions(resolution, ratio)
	if width <= 0 || height <= 0 {
		return 0, false
	}
	estimated := math.Ceil((inputSeconds + outputSeconds) * float64(width) * float64(height) * 24 / 1024)
	if estimated <= 0 || estimated > float64(math.MaxInt) {
		return 0, false
	}
	return int(estimated), true
}

func seedanceBillingModelName(info *relaycommon.RelayInfo) string {
	if info == nil {
		return ""
	}
	if _, ok := videoPriceTable[info.OriginModelName]; ok {
		return info.OriginModelName
	}
	if _, ok := videoPriceTable[info.UpstreamModelName]; ok {
		return info.UpstreamModelName
	}
	return info.OriginModelName
}

func taskIntOption(primary, secondary map[string]interface{}, key string) (int, bool) {
	for _, options := range []map[string]interface{}{primary, secondary} {
		value, ok := options[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case int:
			return typed, true
		case int64:
			return int(typed), true
		case float64:
			return int(typed), true
		case json.Number:
			if parsed, err := strconv.Atoi(typed.String()); err == nil {
				return parsed, true
			}
		case string:
			if parsed, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}

func seedanceMaximumDuration(modelName string) int {
	if strings.HasPrefix(modelName, "doubao-seedance-2-0-") {
		return 15
	}
	return 12
}

func seedanceDefaultResolution(modelName string) string {
	switch modelName {
	case "doubao-seedance-1-0-pro-250528", "doubao-seedance-1-0-pro-fast-251015":
		return "1080p"
	default:
		return "720p"
	}
}

func seedanceOutputDimensions(resolution, ratio string) (int, int) {
	shortEdge := 0
	switch strings.ToLower(strings.TrimSpace(resolution)) {
	case "480p":
		shortEdge = 480
	case "720p":
		shortEdge = 720
	case "1080p":
		shortEdge = 1080
	case "4k":
		shortEdge = 2160
	default:
		return 0, 0
	}

	numerator, denominator := 16, 9
	cleanRatio := strings.ToLower(strings.TrimSpace(ratio))
	if cleanRatio == "adaptive" || cleanRatio == "auto" {
		// The source aspect ratio is unknown, so reserve the widest supported
		// common video canvas. Exact Ark usage will refund the difference.
		numerator, denominator = 21, 9
	} else if cleanRatio != "" {
		parts := strings.Split(cleanRatio, ":")
		if len(parts) != 2 {
			numerator, denominator = 21, 9
		} else {
			parsedNumerator, numeratorErr := strconv.Atoi(strings.TrimSpace(parts[0]))
			parsedDenominator, denominatorErr := strconv.Atoi(strings.TrimSpace(parts[1]))
			if numeratorErr != nil || denominatorErr != nil || parsedNumerator <= 0 || parsedDenominator <= 0 {
				numerator, denominator = 21, 9
			} else {
				numerator, denominator = parsedNumerator, parsedDenominator
			}
		}
	}
	if numerator == denominator {
		return shortEdge, shortEdge
	}
	longRatio, shortRatio := numerator, denominator
	if longRatio < shortRatio {
		longRatio, shortRatio = shortRatio, longRatio
	}
	longEdge := int(math.Ceil(float64(shortEdge*longRatio) / float64(shortRatio)))
	if numerator > denominator {
		return longEdge, shortEdge
	}
	return shortEdge, longEdge
}

func taskStringOption(primary, secondary map[string]interface{}, key string) (string, bool) {
	for _, options := range []map[string]interface{}{primary, secondary} {
		if value, ok := options[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

func taskBoolOption(primary, secondary map[string]interface{}, key string) (bool, bool) {
	for _, options := range []map[string]interface{}{primary, secondary} {
		if value, ok := options[key].(bool); ok {
			return value, true
		}
	}
	return false, false
}

func taskHasVideoInput(metadata, extra map[string]interface{}) bool {
	if _, exists := extra["content"]; exists {
		return hasVideoInMetadata(extra)
	}
	return hasVideoInMetadata(metadata)
}

func taskHasNativeContent(primary, secondary map[string]interface{}) bool {
	for _, options := range []map[string]interface{}{primary, secondary} {
		if options == nil {
			continue
		}
		switch content := options["content"].(type) {
		case []interface{}:
			if len(content) > 0 {
				return true
			}
		case []ContentItem:
			if len(content) > 0 {
				return true
			}
		}
	}
	return false
}

func hasVideoInMetadata(metadata map[string]interface{}) bool {
	if metadata == nil {
		return false
	}
	contentRaw, ok := metadata["content"]
	if !ok {
		return false
	}
	contentSlice, ok := contentRaw.([]interface{})
	if !ok {
		return false
	}
	for _, item := range contentSlice {
		itemMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if itemType, _ := itemMap["type"].(string); itemType == "video_url" {
			return true
		}
		if _, has := itemMap["video_url"]; has {
			return true
		}
	}
	return false
}

// BuildRequestBody converts request into Doubao specific format.
func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil, err
	}

	body, err := a.convertToRequestPayload(&req)
	if err != nil {
		return nil, errors.Wrap(err, "convert request payload failed")
	}
	if info.IsModelMapped {
		body.Model = info.UpstreamModelName
	} else {
		info.UpstreamModelName = body.Model
	}
	if err := validateSeedanceRequestPayload(body); err != nil {
		return nil, err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

// DoRequest delegates to common helper.
func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

// DoResponse handles upstream response, returns taskID etc.
func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (taskID string, taskData []byte, taskErr *dto.TaskError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		taskErr = service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
		return
	}
	_ = resp.Body.Close()

	// Parse Doubao response
	var dResp responsePayload
	if err := json.Unmarshal(responseBody, &dResp); err != nil {
		taskErr = service.TaskErrorWrapper(errors.Wrapf(err, "body: %s", responseBody), "unmarshal_response_body_failed", http.StatusInternalServerError)
		return
	}

	if dResp.ID == "" {
		taskErr = service.TaskErrorWrapper(fmt.Errorf("task_id is empty"), "invalid_response", http.StatusInternalServerError)
		return
	}

	ov := dto.NewOpenAIVideo()
	responseID := dResp.ID
	if info.TaskRelayInfo != nil && info.PublicTaskID != "" {
		responseID = info.PublicTaskID
	}
	ov.ID = responseID
	ov.TaskID = responseID
	ov.CreatedAt = time.Now().Unix()
	ov.Model = info.OriginModelName

	c.JSON(http.StatusOK, ov)
	return dResp.ID, responseBody, nil
}

// FetchTask fetch task status
func (a *TaskAdaptor) FetchTask(baseUrl, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid task_id")
	}

	uri := arkTaskCollectionURL(baseUrl) + "/" + url.PathEscape(taskID)

	req, err := http.NewRequest(http.MethodGet, uri, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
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

func arkTaskCollectionURL(baseURL string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	const apiRoot = "/api/v3"
	const taskPath = "/contents/generations/tasks"
	if strings.HasSuffix(baseURL, apiRoot+taskPath) {
		return baseURL
	}
	if strings.HasSuffix(baseURL, apiRoot) {
		return baseURL + taskPath
	}
	return baseURL + apiRoot + taskPath
}

func (a *TaskAdaptor) convertToRequestPayload(req *relaycommon.TaskSubmitReq) (*requestPayload, error) {
	r := requestPayload{
		Model:   req.Model,
		Content: []ContentItem{},
	}

	extensions := make(map[string]interface{}, len(req.Metadata)+len(req.Extra))
	for key, value := range req.Metadata {
		if key != "model" {
			extensions[key] = value
		}
	}
	for key, value := range req.Extra {
		if key != "model" {
			extensions[key] = value
		}
	}
	extensionBytes, err := json.Marshal(extensions)
	if err != nil {
		return nil, errors.Wrap(err, "marshal video extension fields failed")
	}
	err = json.Unmarshal(extensionBytes, &r)
	if err != nil {
		return nil, errors.Wrap(err, "unmarshal video extension fields failed")
	}
	// Metadata is an extension bag and cannot replace the selected model.
	r.Model = req.Model

	// OpenAI-compatible image aliases are converted into Ark content items.
	// Preserve any native content supplied by the caller and avoid duplicating
	// a URL that is already present there.
	if imageURLs := taskImageURLs(req); len(imageURLs) > 0 {
		existing := make(map[string]bool, len(r.Content))
		for _, item := range r.Content {
			if item.ImageURL != nil {
				existing[strings.TrimSpace(item.ImageURL.URL)] = true
			}
		}
		aliases := make([]ContentItem, 0, len(imageURLs))
		for _, imageURL := range imageURLs {
			if imageURL == "" || existing[imageURL] {
				continue
			}
			existing[imageURL] = true
			aliases = append(aliases, ContentItem{
				Type:     "image_url",
				ImageURL: &MediaURL{URL: imageURL},
			})
		}
		if len(aliases) > 0 {
			r.Content = append(aliases, r.Content...)
		}
	}

	if req.Duration != 0 {
		duration := dto.IntValue(req.Duration)
		r.Duration = &duration
	}
	if resolution := strings.TrimSpace(req.Resolution); resolution != "" {
		r.Resolution = resolution
	} else if size := strings.ToLower(strings.TrimSpace(req.Size)); size == "480p" || size == "720p" || size == "1080p" || size == "4k" {
		r.Resolution = size
	}
	if ratio := strings.TrimSpace(req.Ratio); ratio != "" {
		r.Ratio = ratio
	}
	if callbackURL := strings.TrimSpace(req.WebhookURL); callbackURL != "" {
		r.CallbackURL = callbackURL
	}
	if priority, err := strconv.Atoi(strings.TrimSpace(req.Priority)); err == nil && priority >= 0 {
		value := dto.IntValue(priority)
		r.Priority = &value
	} else if strings.TrimSpace(req.Priority) != "" {
		return nil, fmt.Errorf("priority must be an integer between 0 and 9")
	}

	prompt := req.GetPrompt()
	if prompt != "" {
		filteredContent := make([]ContentItem, 0, len(r.Content)+1)
		for _, item := range r.Content {
			if item.Type == "text" {
				continue
			}
			filteredContent = append(filteredContent, item)
		}
		filteredContent = append(filteredContent, ContentItem{
			Type: "text",
			Text: prompt,
		})
		r.Content = filteredContent
	}
	if err := validateSeedanceRequestPayload(&r); err != nil {
		return nil, err
	}

	return &r, nil
}

func validateSeedanceRequestPayload(payload *requestPayload) error {
	if payload == nil {
		return fmt.Errorf("request payload is nil")
	}
	modelName := strings.TrimSpace(payload.Model)
	if _, official := videoPriceTable[modelName]; !official {
		return nil
	}
	if len(payload.Content) == 0 {
		return fmt.Errorf("content is required")
	}
	if payload.Priority != nil && (int(*payload.Priority) < 0 || int(*payload.Priority) > 9) {
		return fmt.Errorf("priority must be between 0 and 9")
	}
	serviceTier := strings.ToLower(strings.TrimSpace(payload.ServiceTier))
	if serviceTier != "" && serviceTier != "default" && serviceTier != "flex" {
		return fmt.Errorf("service_tier must be default or flex")
	}
	resolution := strings.ToLower(strings.TrimSpace(payload.Resolution))
	if payload.Draft != nil && modelName != "doubao-seedance-1-5-pro-251215" {
		return fmt.Errorf("draft is only supported by Seedance 1.5 Pro")
	}
	duration := 0
	if payload.Duration != nil {
		duration = int(*payload.Duration)
	}

	allowedResolution := func(values ...string) bool {
		if resolution == "" {
			return true
		}
		for _, value := range values {
			if resolution == value {
				return true
			}
		}
		return false
	}
	validDuration := func(minimum, maximum int, allowDynamic bool) bool {
		if duration == 0 {
			return true
		}
		if allowDynamic && duration == -1 {
			return true
		}
		return duration >= minimum && duration <= maximum
	}

	switch modelName {
	case "doubao-seedance-2-0-260128":
		if serviceTier == "flex" {
			return fmt.Errorf("Seedance 2.0 does not support service_tier=flex")
		}
		if !allowedResolution("480p", "720p", "1080p", "4k") {
			return fmt.Errorf("resolution %q is not supported by %s", payload.Resolution, modelName)
		}
		if !validDuration(4, 15, true) {
			return fmt.Errorf("duration must be -1 or between 4 and 15 for %s", modelName)
		}
		if payload.Frames != nil {
			return fmt.Errorf("frames is only supported by Seedance 1.0 Pro/Fast")
		}
	case "doubao-seedance-2-0-fast-260128", "doubao-seedance-2-0-mini-260615":
		if serviceTier == "flex" {
			return fmt.Errorf("Seedance 2.0 does not support service_tier=flex")
		}
		if !allowedResolution("480p", "720p") {
			return fmt.Errorf("resolution %q is not supported by %s", payload.Resolution, modelName)
		}
		if !validDuration(4, 15, true) {
			return fmt.Errorf("duration must be -1 or between 4 and 15 for %s", modelName)
		}
		if payload.Frames != nil {
			return fmt.Errorf("frames is only supported by Seedance 1.0 Pro/Fast")
		}
	case "doubao-seedance-1-5-pro-251215":
		if !allowedResolution("480p", "720p", "1080p") {
			return fmt.Errorf("resolution %q is not supported by %s", payload.Resolution, modelName)
		}
		if !validDuration(4, 12, true) {
			return fmt.Errorf("duration must be -1 or between 4 and 12 for %s", modelName)
		}
		if payload.Frames != nil {
			return fmt.Errorf("frames is only supported by Seedance 1.0 Pro/Fast")
		}
	case "doubao-seedance-1-0-pro-250528", "doubao-seedance-1-0-pro-fast-251015":
		if !allowedResolution("480p", "720p", "1080p") {
			return fmt.Errorf("resolution %q is not supported by %s", payload.Resolution, modelName)
		}
		if payload.Frames == nil && !validDuration(2, 12, false) {
			return fmt.Errorf("duration must be between 2 and 12 for %s", modelName)
		}
		if payload.Frames != nil {
			frames := int(*payload.Frames)
			if frames < 29 || frames > 289 || (frames-25)%4 != 0 {
				return fmt.Errorf("frames must be between 29 and 289 and satisfy 25+4n")
			}
		}
	}

	imageCount, videoCount, audioCount := 0, 0, 0
	for _, item := range payload.Content {
		switch item.Type {
		case "image_url":
			imageCount++
		case "video_url":
			videoCount++
		case "audio_url":
			audioCount++
		case "draft_task":
			if modelName != "doubao-seedance-1-5-pro-251215" {
				return fmt.Errorf("draft_task is only supported by Seedance 1.5 Pro")
			}
		}
	}
	if strings.HasPrefix(modelName, "doubao-seedance-2-0-") && (imageCount > 9 || videoCount > 3 || audioCount > 3) {
		return fmt.Errorf("Seedance 2.0 content supports at most 9 images, 3 videos, and 3 audio files")
	}
	return nil
}

func taskImageURLs(req *relaycommon.TaskSubmitReq) []string {
	if req == nil {
		return nil
	}
	urls := make([]string, 0, len(req.Images)+3)
	appendURL := func(value string) {
		if value = strings.TrimSpace(value); value != "" {
			urls = append(urls, value)
		}
	}
	appendURL(req.Image)
	for _, value := range req.Images {
		appendURL(value)
	}
	appendURL(req.InputReference)
	if req.Input != nil {
		for _, key := range []string{"image_url", "start_image_url", "image_urls", "input_reference", "media"} {
			appendTaskImageValue(&urls, req.Input[key])
		}
	}
	return urls
}

func appendTaskImageValue(urls *[]string, value interface{}) {
	if urls == nil || value == nil {
		return
	}
	appendURL := func(value string) {
		if value = strings.TrimSpace(value); value != "" {
			*urls = append(*urls, value)
		}
	}
	switch typed := value.(type) {
	case string:
		appendURL(typed)
	case []string:
		for _, item := range typed {
			appendURL(item)
		}
	case []interface{}:
		for _, item := range typed {
			appendTaskImageValue(urls, item)
		}
	case map[string]interface{}:
		if mediaType, _ := typed["type"].(string); strings.Contains(strings.ToLower(mediaType), "video") || strings.Contains(strings.ToLower(mediaType), "audio") {
			return
		}
		for _, key := range []string{"url", "image_url"} {
			if nested, ok := typed[key]; ok {
				appendTaskImageValue(urls, nested)
			}
		}
	}
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	resTask := responseTask{}
	if err := json.Unmarshal(respBody, &resTask); err != nil {
		return nil, errors.Wrap(err, "unmarshal task result failed")
	}

	taskResult := relaycommon.TaskInfo{
		Code: 0,
	}

	// Map Doubao status to internal status
	switch strings.ToLower(strings.TrimSpace(resTask.Status)) {
	case "pending", "queued":
		taskResult.Status = model.TaskStatusQueued
		taskResult.Progress = "10%"
	case "processing", "running":
		taskResult.Status = model.TaskStatusInProgress
		taskResult.Progress = "50%"
	case "succeeded":
		taskResult.Status = model.TaskStatusSuccess
		taskResult.Progress = "100%"
		taskResult.Url = resTask.Content.VideoURL
		// 解析 usage 信息用于按倍率计费
		taskResult.CompletionTokens = resTask.Usage.CompletionTokens
		taskResult.TotalTokens = resTask.Usage.CompletionTokens
		if taskResult.TotalTokens <= 0 {
			taskResult.TotalTokens = resTask.Usage.TotalTokens
		}
	case "failed", "cancelled", "expired":
		taskResult.Status = model.TaskStatusFailure
		taskResult.Progress = "100%"
		taskResult.Reason = strings.TrimSpace(resTask.Error.Message)
		if taskResult.Reason == "" {
			taskResult.Reason = "task " + strings.ToLower(strings.TrimSpace(resTask.Status))
		}
	default:
		// Unknown status, treat as processing
		taskResult.Status = model.TaskStatusInProgress
		taskResult.Progress = "30%"
	}

	return &taskResult, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(originTask *model.Task) ([]byte, error) {
	var dResp responseTask
	if err := json.Unmarshal(originTask.Data, &dResp); err != nil {
		return nil, errors.Wrap(err, "unmarshal doubao task data failed")
	}

	openAIVideo := dto.NewOpenAIVideo()
	openAIVideo.ID = originTask.TaskID
	openAIVideo.TaskID = originTask.TaskID
	openAIVideo.Status = originTask.Status.ToVideoStatus()
	openAIVideo.SetProgressStr(originTask.Progress)
	if dResp.Duration > 0 {
		openAIVideo.Seconds = strconv.Itoa(dResp.Duration)
	}
	if dResp.Resolution != "" {
		openAIVideo.Size = dResp.Resolution
	}
	resultURL := originTask.GetResultURL()
	if resultURL == "" {
		resultURL = dResp.Content.VideoURL
	}
	if resultURL != "" {
		openAIVideo.SetMetadata("url", resultURL)
	}
	if dResp.Ratio != "" {
		openAIVideo.SetMetadata("ratio", dResp.Ratio)
	}
	if dResp.Seed != 0 {
		openAIVideo.SetMetadata("seed", dResp.Seed)
	}
	if dResp.FramesPerSecond != 0 {
		openAIVideo.SetMetadata("frames_per_second", dResp.FramesPerSecond)
	}
	if dResp.ServiceTier != "" {
		openAIVideo.SetMetadata("service_tier", dResp.ServiceTier)
	}
	if len(dResp.Tools) > 0 {
		toolTypes := make([]string, 0, len(dResp.Tools))
		for _, tool := range dResp.Tools {
			if tool.Type != "" {
				toolTypes = append(toolTypes, tool.Type)
			}
		}
		if len(toolTypes) > 0 {
			openAIVideo.SetMetadata("tools", toolTypes)
		}
	}
	if dResp.Usage.ToolUsage.WebSearch != 0 {
		openAIVideo.SetMetadata("web_search", dResp.Usage.ToolUsage.WebSearch)
	}
	openAIVideo.CreatedAt = originTask.CreatedAt
	if originTask.FinishTime > 0 {
		openAIVideo.CompletedAt = originTask.FinishTime
	} else {
		openAIVideo.CompletedAt = originTask.UpdatedAt
	}
	openAIVideo.Model = originTask.Properties.OriginModelName

	if dResp.Status == "failed" {
		openAIVideo.Error = &dto.OpenAIVideoError{
			Message: strings.TrimSpace(dResp.Error.Message),
			Code:    dResp.Error.Code,
		}
		if openAIVideo.Error.Message == "" {
			openAIVideo.Error.Message = "task failed"
		}
	}

	jsonData, _ := common.Marshal(openAIVideo)
	return jsonData, nil
}
