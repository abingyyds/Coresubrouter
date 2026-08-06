package ali

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/logger"
	"github.com/abingyyds/Coresubrouter/model"
	"github.com/abingyyds/Coresubrouter/relay/channel"
	aliimage "github.com/abingyyds/Coresubrouter/relay/channel/ali"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
)

// ============================
// Request / Response structures
// ============================

// AliVideoRequest 阿里通义万相视频生成请求
type AliVideoRequest struct {
	Model      string              `json:"model"`
	Input      AliVideoInput       `json:"input"`
	Parameters *AliVideoParameters `json:"parameters,omitempty"`
}

type AliVideoMedia struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

// AliVideoInput 视频输入参数
type AliVideoInput struct {
	Prompt         string          `json:"prompt,omitempty"`          // 文本提示词
	ImgURL         string          `json:"img_url,omitempty"`         // 首帧图像URL或Base64（图生视频）
	FirstFrameURL  string          `json:"first_frame_url,omitempty"` // 首帧图片URL（首尾帧生视频）
	LastFrameURL   string          `json:"last_frame_url,omitempty"`  // 尾帧图片URL（首尾帧生视频）
	AudioURL       string          `json:"audio_url,omitempty"`       // 音频URL（wan2.5支持）
	Media          []AliVideoMedia `json:"media,omitempty"`           // 媒体列表（wan2.7-i2v、HappyHorse）
	NegativePrompt string          `json:"negative_prompt,omitempty"` // 反向提示词
	Template       string          `json:"template,omitempty"`        // 视频特效模板
}

// AliVideoParameters 视频参数
type AliVideoParameters struct {
	Resolution   string `json:"resolution,omitempty"`    // 分辨率: 480P/720P/1080P（图生视频、首尾帧生视频）
	Size         string `json:"size,omitempty"`          // 尺寸: 如 "832*480"（文生视频）
	Duration     int    `json:"duration,omitempty"`      // 时长: 最长15秒（按模型校验）
	Ratio        string `json:"ratio,omitempty"`         // 宽高比（Wan 2.7）
	PromptExtend bool   `json:"prompt_extend,omitempty"` // 是否开启prompt智能改写
	Watermark    bool   `json:"watermark,omitempty"`     // 是否添加水印
	Audio        *bool  `json:"audio,omitempty"`         // 是否添加音频（wan2.5）
	Seed         int    `json:"seed,omitempty"`          // 随机数种子
}

// AliVideoResponse 阿里通义万相响应
type AliVideoResponse struct {
	Output    AliVideoOutput `json:"output"`
	RequestID string         `json:"request_id"`
	Code      string         `json:"code,omitempty"`
	Message   string         `json:"message,omitempty"`
	Usage     *AliUsage      `json:"usage,omitempty"`
}

// AliVideoOutput 输出信息
type AliVideoOutput struct {
	TaskID        string `json:"task_id"`
	TaskStatus    string `json:"task_status"`
	SubmitTime    string `json:"submit_time,omitempty"`
	ScheduledTime string `json:"scheduled_time,omitempty"`
	EndTime       string `json:"end_time,omitempty"`
	OrigPrompt    string `json:"orig_prompt,omitempty"`
	ActualPrompt  string `json:"actual_prompt,omitempty"`
	VideoURL      string `json:"video_url,omitempty"`
	Code          string `json:"code,omitempty"`
	Message       string `json:"message,omitempty"`
}

// AliUsage 使用统计
type AliUsage struct {
	Duration   dto.IntValue `json:"duration,omitempty"`
	VideoCount dto.IntValue `json:"video_count,omitempty"`
	SR         dto.IntValue `json:"SR,omitempty"`
}

type AliMetadata struct {
	// Input 相关
	AudioURL       string          `json:"audio_url,omitempty"`       // 音频URL
	Media          []AliVideoMedia `json:"media,omitempty"`           // 媒体列表（wan2.7-i2v）
	ImgURL         string          `json:"img_url,omitempty"`         // 图片URL（图生视频）
	FirstFrameURL  string          `json:"first_frame_url,omitempty"` // 首帧图片URL（首尾帧生视频）
	LastFrameURL   string          `json:"last_frame_url,omitempty"`  // 尾帧图片URL（首尾帧生视频）
	NegativePrompt string          `json:"negative_prompt,omitempty"` // 反向提示词
	Template       string          `json:"template,omitempty"`        // 视频特效模板

	// Parameters 相关
	Resolution   *string `json:"resolution,omitempty"`    // 分辨率: 480P/720P/1080P
	Size         *string `json:"size,omitempty"`          // 尺寸: 如 "832*480"
	Duration     *int    `json:"duration,omitempty"`      // 时长
	PromptExtend *bool   `json:"prompt_extend,omitempty"` // 是否开启prompt智能改写
	Watermark    *bool   `json:"watermark,omitempty"`     // 是否添加水印
	Audio        *bool   `json:"audio,omitempty"`         // 是否添加音频
	Seed         *int    `json:"seed,omitempty"`          // 随机数种子
}

// ============================
// Adaptor implementation
// ============================

type TaskAdaptor struct {
	ChannelType int
	apiKey      string
	baseURL     string
	aliReq      *AliVideoRequest
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.ChannelType = info.ChannelType
	a.baseURL = info.ChannelBaseUrl
	a.apiKey = info.ApiKey
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) (taskErr *dto.TaskError) {
	// 阿里通义万相支持 JSON 格式，不使用 multipart
	var taskReq relaycommon.TaskSubmitReq
	if err := common.UnmarshalBodyReusable(c, &taskReq); err != nil {
		return service.TaskErrorWrapper(err, "unmarshal_task_request_failed", http.StatusBadRequest)
	}
	aliReq, err := a.convertToAliRequest(info, taskReq)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	a.aliReq = aliReq
	logger.LogJson(c, "ali video request body", aliReq)
	if taskErr = relaycommon.ValidateMultipartDirect(c, info); taskErr != nil {
		return taskErr
	}
	switch normalizeAliModelName(aliReq.Model) {
	case "happyhorse-1.1-r2v":
		info.Action = constant.TaskActionReferenceGenerate
	case "happyhorse-1.1-i2v":
		info.Action = constant.TaskActionGenerate
	case "happyhorse-1.1-t2v":
		info.Action = constant.TaskActionTextGenerate
	default:
		modelName := normalizeAliModelName(aliReq.Model)
		switch {
		case strings.Contains(modelName, "r2v"):
			info.Action = constant.TaskActionReferenceGenerate
		case strings.Contains(modelName, "kf2v"):
			info.Action = constant.TaskActionFirstTailGenerate
		case isAliVideoEditModel(modelName):
			info.Action = constant.TaskActionGenerate
		case strings.Contains(modelName, "i2v"):
			info.Action = constant.TaskActionGenerate
		case strings.Contains(modelName, "t2v"):
			info.Action = constant.TaskActionTextGenerate
		}
	}
	return nil
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return fmt.Sprintf("%s/api/v1/services/aigc/video-generation/video-synthesis", aliimage.NormalizeBaseURL(a.baseURL)), nil
}

// BuildRequestHeader sets required headers for Ali API
func (a *TaskAdaptor) BuildRequestHeader(c *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-DashScope-Async", "enable") // 阿里异步任务必须设置
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	bodyBytes, err := common.Marshal(a.aliReq)
	if err != nil {
		return nil, errors.Wrap(err, "marshal_ali_request_failed")
	}

	return bytes.NewReader(bodyBytes), nil
}

var (
	size480p = []string{
		"832*480",
		"480*832",
		"624*624",
	}
	size720p = []string{
		"1280*720",
		"720*1280",
		"960*960",
		"1088*832",
		"832*1088",
	}
	size1080p = []string{
		"1920*1080",
		"1080*1920",
		"1440*1440",
		"1632*1248",
		"1248*1632",
	}
)

func sizeToResolution(size string) (string, error) {
	if lo.Contains(size480p, size) {
		return "480P", nil
	} else if lo.Contains(size720p, size) {
		return "720P", nil
	} else if lo.Contains(size1080p, size) {
		return "1080P", nil
	}
	return "", fmt.Errorf("invalid size: %s", size)
}

func ratioFromVideoResolution(resolution string) string {
	switch strings.ToUpper(strings.TrimSpace(resolution)) {
	case "720P", "1080P":
		return "16:9"
	default:
		return ""
	}
}

func ratioFromVideoSize(size string) string {
	switch strings.TrimSpace(size) {
	case "1280*720", "1920*1080":
		return "16:9"
	case "720*1280", "1080*1920":
		return "9:16"
	case "960*960", "1440*1440":
		return "1:1"
	case "1088*832", "1632*1248":
		return "4:3"
	case "832*1088", "1248*1632":
		return "3:4"
	default:
		return ""
	}
}

func isAliVideoEditModel(model string) bool {
	model = normalizeAliModelName(model)
	return strings.Contains(model, "video-edit") || strings.Contains(model, "videoedit")
}

func aliBillingSeconds(req *AliVideoRequest) int {
	if req == nil || req.Parameters == nil {
		return 0
	}
	if isAliVideoEditModel(req.Model) {
		// Video-edit tasks do not accept duration in the request. Reserve the
		// maximum duration documented for the model and reconcile on success.
		if strings.HasPrefix(normalizeAliModelName(req.Model), "happyhorse-1.0") {
			return 15
		}
		return 10
	}
	return req.Parameters.Duration
}

func ProcessAliOtherRatios(aliReq *AliVideoRequest) (map[string]float64, error) {
	otherRatios := make(map[string]float64)
	aliRatios := map[string]map[string]float64{
		"wan2.7-t2v": {
			"720P":  1,
			"1080P": 1 / 0.6,
		},
		"wan2.7-i2v": {
			"720P":  1,
			"1080P": 1 / 0.6,
		},
		"wan2.7-r2v": {
			"720P": 1, "1080P": 1 / 0.6,
		},
		"wan2.7-videoedit": {
			"720P": 1, "1080P": 1 / 0.6,
		},
		"wan2.6-t2v": {
			"720P":  1,
			"1080P": 1 / 0.6,
		},
		"wan2.6-i2v": {
			"720P":  1,
			"1080P": 1 / 0.6,
		},
		"wan2.6-i2v-flash": {
			"720P": 1, "1080P": 0.25 / 0.15,
		},
		"wan2.5-t2v-preview": {
			"480P":  1,
			"720P":  2,
			"1080P": 1 / 0.3,
		},
		"wan2.2-t2v-plus": {
			"480P":  1,
			"1080P": 0.7 / 0.14,
		},
		"wan2.5-i2v-preview": {
			"480P":  1,
			"720P":  2,
			"1080P": 1 / 0.3,
		},
		"wan2.2-i2v-plus": {
			"480P":  1,
			"1080P": 0.7 / 0.14,
		},
		"wan2.2-kf2v-flash": {
			"480P":  1,
			"720P":  2,
			"1080P": 4.8,
		},
		"wan2.2-i2v-flash": {
			"480P":  1,
			"720P":  2,
			"1080P": 4.8,
		},
		"wan2.2-s2v": {
			"480P": 1,
			"720P": 0.9 / 0.5,
		},
		"happyhorse-1.1-t2v": {
			"720P":  1,
			"1080P": 1.2 / 0.9,
		},
		"happyhorse-1.1-i2v": {
			"720P":  1,
			"1080P": 1.2 / 0.9,
		},
		"happyhorse-1.1-r2v": {
			"720P":  1,
			"1080P": 1.2 / 0.9,
		},
		"happyhorse-1.0-t2v": {
			"720P": 1, "1080P": 1.6 / 0.9,
		},
		"happyhorse-1.0-i2v": {
			"720P": 1, "1080P": 1.6 / 0.9,
		},
		"happyhorse-1.0-r2v": {
			"720P": 1, "1080P": 1.6 / 0.9,
		},
		"happyhorse-1.0-video-edit": {
			"720P":  1,
			"1080P": 1.6 / 0.9,
		},
	}
	var resolution string

	// size match
	if aliReq.Parameters.Size != "" {
		toResolution, err := sizeToResolution(aliReq.Parameters.Size)
		if err != nil {
			return nil, err
		}
		resolution = toResolution
	} else {
		resolution = strings.ToUpper(aliReq.Parameters.Resolution)
		if !strings.HasSuffix(resolution, "P") {
			resolution = resolution + "P"
		}
	}
	pricingModel := aliVideoPricingModel(aliReq.Model)
	if otherRatio, ok := aliRatios[pricingModel]; ok {
		if ratio, ok := otherRatio[resolution]; ok {
			otherRatios[fmt.Sprintf("resolution-%s", resolution)] = ratio
		}
	}
	if strings.HasPrefix(pricingModel, "wan2.6-i2v-flash") && aliReq.Parameters.Audio != nil && *aliReq.Parameters.Audio {
		otherRatios["audio"] = 2
	}
	return otherRatios, nil
}

func aliVideoPricingModel(model string) string {
	model = normalizeAliModelName(model)
	for _, prefix := range []string{
		"wan2.7-t2v", "wan2.7-i2v", "wan2.7-r2v", "wan2.7-videoedit",
		"wan2.6-t2v", "wan2.6-i2v-flash", "wan2.6-i2v", "wan2.5-t2v-preview", "wan2.5-i2v-preview",
		"wan2.2-t2v-plus", "wan2.2-i2v-plus", "wan2.2-i2v-flash", "wan2.2-kf2v-flash",
		"happyhorse-1.1-t2v", "happyhorse-1.1-i2v", "happyhorse-1.1-r2v",
		"happyhorse-1.0-t2v", "happyhorse-1.0-i2v", "happyhorse-1.0-r2v", "happyhorse-1.0-video-edit",
	} {
		if strings.HasPrefix(model, prefix) {
			return prefix
		}
	}
	return model
}

// EstimateBilling returns the duration and resolution multipliers before the
// quota is calculated. Populating these only in BuildRequestBody is too late:
// the relay has already computed the pre-charge by then.
func (a *TaskAdaptor) EstimateBilling(c *gin.Context, info *relaycommon.RelayInfo) map[string]float64 {
	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return nil
	}
	aliReq, err := a.convertToAliRequest(info, req)
	if err != nil || aliReq == nil || aliReq.Parameters == nil {
		return nil
	}
	seconds := aliBillingSeconds(aliReq)
	if seconds <= 0 {
		return nil
	}
	ratios := map[string]float64{"seconds": float64(seconds)}
	resolutionRatios, err := ProcessAliOtherRatios(aliReq)
	if err == nil {
		for key, value := range resolutionRatios {
			ratios[key] = value
		}
	}
	return ratios
}

func (a *TaskAdaptor) convertToAliRequest(info *relaycommon.RelayInfo, req relaycommon.TaskSubmitReq) (*AliVideoRequest, error) {
	upstreamModel := strings.TrimSpace(req.Model)
	if info != nil && info.ChannelMeta != nil && strings.TrimSpace(info.UpstreamModelName) != "" {
		upstreamModel = strings.TrimSpace(info.UpstreamModelName)
	}
	aliReq := &AliVideoRequest{
		Model: upstreamModel,
		Input: AliVideoInput{
			Prompt: req.Prompt,
			ImgURL: firstTaskImage(req),
		},
		Parameters: &AliVideoParameters{
			PromptExtend: true, // 默认开启智能改写
			Watermark:    false,
		},
	}
	modelName := normalizeAliModelName(upstreamModel)
	isWan27T2V := strings.HasPrefix(modelName, "wan2.7-t2v")
	isVideoEdit := isAliVideoEditModel(modelName)

	// 处理分辨率映射
	if req.Size != "" {
		// text to video size must be contained *
		if strings.Contains(modelName, "t2v") && !strings.Contains(req.Size, "*") {
			if isWan27T2V {
				resolution := strings.ToUpper(strings.TrimSpace(req.Size))
				if resolution != "720P" && resolution != "1080P" {
					return nil, fmt.Errorf("invalid resolution: %s", req.Size)
				}
				aliReq.Parameters.Resolution = resolution
			} else {
				return nil, fmt.Errorf("invalid size: %s, example: %s", req.Size, "1920*1080")
			}
		}
		if strings.Contains(req.Size, "*") {
			if isWan27T2V {
				resolution, err := sizeToResolution(req.Size)
				if err != nil {
					return nil, err
				}
				aliReq.Parameters.Resolution = resolution
			} else {
				aliReq.Parameters.Size = req.Size
			}
		} else {
			resolution := strings.ToUpper(req.Size)
			// 支持 480p, 720p, 1080p 或 480P, 720P, 1080P
			if !strings.HasSuffix(resolution, "P") {
				resolution = resolution + "P"
			}
			aliReq.Parameters.Resolution = resolution
		}
	} else {
		// 根据模型设置默认分辨率
		if strings.Contains(modelName, "t2v") { // text to video
			if strings.HasPrefix(upstreamModel, "wan2.5") {
				aliReq.Parameters.Size = "1920*1080"
			} else if strings.HasPrefix(upstreamModel, "wan2.2") {
				aliReq.Parameters.Size = "1920*1080"
			} else {
				if isWan27T2V {
					aliReq.Parameters.Resolution = "720P"
				} else {
					aliReq.Parameters.Size = "1280*720"
				}
			}
		} else {
			if strings.HasPrefix(upstreamModel, "wan2.6") {
				aliReq.Parameters.Resolution = "1080P"
			} else if strings.HasPrefix(upstreamModel, "wan2.5") {
				aliReq.Parameters.Resolution = "1080P"
			} else if strings.HasPrefix(upstreamModel, "wan2.2-i2v-flash") {
				aliReq.Parameters.Resolution = "720P"
			} else if strings.HasPrefix(upstreamModel, "wan2.2-i2v-plus") {
				aliReq.Parameters.Resolution = "1080P"
			} else {
				aliReq.Parameters.Resolution = "720P"
			}
		}
	}

	// 处理时长
	if req.Duration > 0 {
		aliReq.Parameters.Duration = req.Duration
	} else if req.Seconds != "" {
		seconds, err := strconv.Atoi(req.Seconds)
		if err != nil {
			return nil, errors.Wrap(err, "convert seconds to int failed")
		} else {
			aliReq.Parameters.Duration = seconds
		}
	}
	if isVideoEdit {
		// DashScope video-edit schemas intentionally omit duration; billing is
		// reconciled from the duration returned by the completed task.
		aliReq.Parameters.Duration = 0
	} else if aliReq.Parameters.Duration <= 0 {
		aliReq.Parameters.Duration = 5 // 默认5秒
	}
	if aliReq.Parameters.Duration > 15 {
		return nil, fmt.Errorf("duration must be between 1 and 15 seconds")
	}
	if isWan27T2V {
		aliReq.Parameters.Ratio = strings.TrimSpace(req.Ratio)
		if aliReq.Parameters.Ratio == "" {
			aliReq.Parameters.Ratio = ratioFromVideoSize(req.Size)
		}
		if aliReq.Parameters.Ratio == "" {
			aliReq.Parameters.Ratio = ratioFromVideoResolution(aliReq.Parameters.Resolution)
		}
	}

	// 从 metadata 中提取额外参数
	if req.Metadata != nil {
		if metadataBytes, err := common.Marshal(req.Metadata); err == nil {
			err = common.Unmarshal(metadataBytes, aliReq)
			if err != nil {
				return nil, errors.Wrap(err, "unmarshal metadata failed")
			}
		} else {
			return nil, errors.Wrap(err, "marshal metadata failed")
		}
	}
	if err := mergeAliTaskParameters(aliReq, req.Parameters); err != nil {
		return nil, err
	}
	if aliReq.Parameters == nil {
		return nil, errors.New("parameters is required")
	}
	if isVideoEdit {
		aliReq.Parameters.Duration = 0
	}
	if isWan27T2V {
		aliReq.Parameters.Size = ""
		aliReq.Parameters.Resolution = strings.ToUpper(strings.TrimSpace(aliReq.Parameters.Resolution))
		if aliReq.Parameters.Resolution != "720P" && aliReq.Parameters.Resolution != "1080P" {
			return nil, fmt.Errorf("wan2.7-t2v resolution must be 720P or 1080P")
		}
		if strings.TrimSpace(aliReq.Parameters.Ratio) == "" {
			aliReq.Parameters.Ratio = ratioFromVideoResolution(aliReq.Parameters.Resolution)
		}
	}
	if !isVideoEdit && (aliReq.Parameters.Duration < 1 || aliReq.Parameters.Duration > 15) {
		return nil, fmt.Errorf("duration must be between 1 and 15 seconds")
	}

	if aliReq.Model != upstreamModel {
		return nil, errors.New("can't change model with metadata")
	}
	if err := mergeAliTaskInput(aliReq, req.Input); err != nil {
		return nil, err
	}
	if err := normalizeWan27I2VInput(aliReq, req); err != nil {
		return nil, err
	}
	if err := normalizeHappyHorseInput(aliReq, req); err != nil {
		return nil, err
	}

	if info != nil {
		seconds := aliBillingSeconds(aliReq)
		info.PriceData.OtherRatios = map[string]float64{
			"seconds": float64(seconds),
		}

		ratios, err := ProcessAliOtherRatios(aliReq)
		if err != nil {
			return nil, err
		}
		for s, f := range ratios {
			info.PriceData.OtherRatios[s] = f
		}
	}

	return aliReq, nil
}

func mergeAliTaskInput(aliReq *AliVideoRequest, input map[string]interface{}) error {
	if aliReq == nil || len(input) == 0 {
		return nil
	}
	inputBytes, err := common.Marshal(input)
	if err != nil {
		return errors.Wrap(err, "marshal input failed")
	}
	if err := common.Unmarshal(inputBytes, &aliReq.Input); err != nil {
		return errors.Wrap(err, "unmarshal input failed")
	}
	return nil
}

func mergeAliTaskParameters(aliReq *AliVideoRequest, parameters map[string]interface{}) error {
	if aliReq == nil || len(parameters) == 0 {
		return nil
	}
	if aliReq.Parameters == nil {
		aliReq.Parameters = &AliVideoParameters{}
	}
	parametersBytes, err := common.Marshal(parameters)
	if err != nil {
		return errors.Wrap(err, "marshal parameters failed")
	}
	if err := common.Unmarshal(parametersBytes, aliReq.Parameters); err != nil {
		return errors.Wrap(err, "unmarshal parameters failed")
	}
	return nil
}

func normalizeAliModelName(model string) string {
	return strings.ToLower(strings.TrimSpace(model))
}

func isWan27I2VModel(model string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "wan2.7-i2v")
}

func isWan27R2VModel(model string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "wan2.7-r2v")
}

func isWan27VideoEditModel(model string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "wan2.7-videoedit")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func firstTaskImage(req relaycommon.TaskSubmitReq) string {
	if image := strings.TrimSpace(req.Image); image != "" {
		return image
	}
	for _, image := range req.Images {
		if image = strings.TrimSpace(image); image != "" {
			return image
		}
	}
	return strings.TrimSpace(req.InputReference)
}

func secondTaskImage(req relaycommon.TaskSubmitReq) string {
	count := 0
	for _, image := range req.Images {
		if image = strings.TrimSpace(image); image == "" {
			continue
		}
		count++
		if count == 2 {
			return image
		}
	}
	return ""
}

func taskImageReferences(req relaycommon.TaskSubmitReq, aliInput AliVideoInput) []string {
	candidates := make([]string, 0, len(req.Images)+6)
	candidates = append(candidates, req.Image)
	candidates = append(candidates, req.Images...)
	candidates = append(candidates,
		req.InputReference,
		aliInput.ImgURL,
		aliInput.FirstFrameURL,
		aliInput.LastFrameURL,
	)

	seen := make(map[string]struct{}, len(candidates))
	references := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		references = append(references, candidate)
	}
	return references
}

func referenceMediaType(rawURL string) string {
	value := strings.ToLower(strings.TrimSpace(rawURL))
	for _, suffix := range []string{".mp4", ".mov", ".webm", ".mkv", ".avi"} {
		if strings.Contains(value, suffix) {
			return "reference_video"
		}
	}
	return "reference_image"
}

func normalizeHappyHorseInput(aliReq *AliVideoRequest, req relaycommon.TaskSubmitReq) error {
	if aliReq == nil {
		return nil
	}
	model := normalizeAliModelName(aliReq.Model)
	isR2V := model == "happyhorse-1.1-r2v" || model == "happyhorse-1.0-r2v"
	isI2V := model == "happyhorse-1.1-i2v" || model == "happyhorse-1.0-i2v"
	if !isR2V && !isI2V {
		return nil
	}

	if len(aliReq.Input.Media) == 0 {
		references := taskImageReferences(req, aliReq.Input)
		if isR2V {
			for _, reference := range references {
				aliReq.Input.Media = append(aliReq.Input.Media, AliVideoMedia{
					Type: "reference_image",
					URL:  reference,
				})
			}
		} else if len(references) > 0 {
			aliReq.Input.Media = []AliVideoMedia{{Type: "first_frame", URL: references[0]}}
		}
	}

	if len(aliReq.Input.Media) == 0 {
		if isR2V {
			return fmt.Errorf("%s requires 1 to 9 reference images via image, images, input_reference, or input.media", model)
		}
		return fmt.Errorf("%s requires an image via image, images, input_reference, or input.media", model)
	}
	if isR2V && len(aliReq.Input.Media) > 9 {
		return fmt.Errorf("%s supports at most 9 reference images", model)
	}
	for index, media := range aliReq.Input.Media {
		if strings.TrimSpace(media.URL) == "" {
			return fmt.Errorf("happyhorse input.media[%d].url is required", index)
		}
		expectedType := "first_frame"
		if isR2V {
			expectedType = "reference_image"
		}
		if strings.TrimSpace(media.Type) != expectedType {
			return fmt.Errorf("happyhorse input.media[%d].type must be %s", index, expectedType)
		}
	}

	aliReq.Input.ImgURL = ""
	aliReq.Input.FirstFrameURL = ""
	aliReq.Input.LastFrameURL = ""
	return nil
}

func normalizeWan27I2VInput(aliReq *AliVideoRequest, req relaycommon.TaskSubmitReq) error {
	if aliReq == nil || (!isWan27I2VModel(aliReq.Model) && !isWan27R2VModel(aliReq.Model) && !isWan27VideoEditModel(aliReq.Model)) {
		return nil
	}
	if len(aliReq.Input.Media) == 0 {
		if isWan27R2VModel(aliReq.Model) || isWan27VideoEditModel(aliReq.Model) {
			refs := taskImageReferences(req, aliReq.Input)
			if isWan27VideoEditModel(aliReq.Model) && len(refs) > 0 {
				videoURL := strings.TrimSpace(req.InputReference)
				if videoURL == "" {
					for _, reference := range refs {
						if referenceMediaType(reference) == "reference_video" {
							videoURL = reference
							break
						}
					}
				}
				if videoURL == "" {
					videoURL = refs[0]
				}
				aliReq.Input.Media = append(aliReq.Input.Media, AliVideoMedia{Type: "video", URL: videoURL})
				for _, reference := range refs {
					if reference != videoURL {
						aliReq.Input.Media = append(aliReq.Input.Media, AliVideoMedia{Type: "reference_image", URL: reference})
					}
				}
			} else {
				for _, reference := range refs {
					aliReq.Input.Media = append(aliReq.Input.Media, AliVideoMedia{Type: referenceMediaType(reference), URL: reference})
				}
			}
		}
	}
	if len(aliReq.Input.Media) == 0 && isWan27I2VModel(aliReq.Model) {
		if first := firstNonEmpty(aliReq.Input.FirstFrameURL, aliReq.Input.ImgURL, firstTaskImage(req)); first != "" {
			aliReq.Input.Media = append(aliReq.Input.Media, AliVideoMedia{Type: "first_frame", URL: first})
		}
		if last := firstNonEmpty(aliReq.Input.LastFrameURL, secondTaskImage(req)); last != "" {
			aliReq.Input.Media = append(aliReq.Input.Media, AliVideoMedia{Type: "last_frame", URL: last})
		}
		if audio := strings.TrimSpace(aliReq.Input.AudioURL); audio != "" {
			aliReq.Input.Media = append(aliReq.Input.Media, AliVideoMedia{Type: "driving_audio", URL: audio})
		}
	}
	if len(aliReq.Input.Media) == 0 {
		return errors.New("Ali video model requires input media")
	}
	if (isWan27R2VModel(aliReq.Model) || isWan27VideoEditModel(aliReq.Model)) && len(aliReq.Input.Media) > 5 {
		return errors.New("Wan 2.7 reference/video-edit requests support at most 5 media items")
	}
	for index, media := range aliReq.Input.Media {
		if strings.TrimSpace(media.URL) == "" {
			return fmt.Errorf("input.media[%d].url is required", index)
		}
		if isWan27R2VModel(aliReq.Model) && media.Type != "reference_image" && media.Type != "reference_video" {
			return fmt.Errorf("input.media[%d].type must be reference_image or reference_video", index)
		}
		if isWan27VideoEditModel(aliReq.Model) {
			expectedType := "reference_image"
			if index == 0 {
				expectedType = "video"
			}
			if media.Type != expectedType {
				return fmt.Errorf("input.media[%d].type must be %s", index, expectedType)
			}
		}
	}
	aliReq.Input.ImgURL = ""
	aliReq.Input.FirstFrameURL = ""
	aliReq.Input.LastFrameURL = ""
	aliReq.Input.AudioURL = ""
	return nil
}

// DoRequest delegates to common helper
func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

// DoResponse handles upstream response
func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (taskID string, taskData []byte, taskErr *dto.TaskError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		taskErr = service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
		return
	}
	_ = resp.Body.Close()

	// 解析阿里响应
	var aliResp AliVideoResponse
	if err := common.Unmarshal(responseBody, &aliResp); err != nil {
		taskErr = service.TaskErrorWrapper(errors.Wrapf(err, "body: %s", responseBody), "unmarshal_response_body_failed", http.StatusInternalServerError)
		return
	}

	// 检查错误
	if aliResp.Code != "" {
		taskErr = service.TaskErrorWrapper(fmt.Errorf("%s: %s", aliResp.Code, aliResp.Message), "ali_api_error", resp.StatusCode)
		return
	}

	if aliResp.Output.TaskID == "" {
		taskErr = service.TaskErrorWrapper(fmt.Errorf("task_id is empty"), "invalid_response", http.StatusInternalServerError)
		return
	}

	// 转换为 OpenAI 格式响应
	openAIResp := dto.NewOpenAIVideo()
	responseID := aliResp.Output.TaskID
	if info != nil && strings.TrimSpace(info.PublicTaskID) != "" {
		responseID = info.PublicTaskID
	}
	openAIResp.ID = responseID
	openAIResp.TaskID = responseID
	openAIResp.Model = c.GetString("model")
	if openAIResp.Model == "" && info != nil {
		openAIResp.Model = info.OriginModelName
	}
	openAIResp.Status = convertAliStatus(aliResp.Output.TaskStatus)
	openAIResp.CreatedAt = common.GetTimestamp()

	// 返回 OpenAI 格式
	c.JSON(http.StatusOK, openAIResp)

	return aliResp.Output.TaskID, responseBody, nil
}

// FetchTask 查询任务状态
func (a *TaskAdaptor) FetchTask(baseUrl, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid task_id")
	}

	uri := fmt.Sprintf("%s/api/v1/tasks/%s", aliimage.NormalizeBaseURL(baseUrl), taskID)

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

// ParseTaskResult 解析任务结果
func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var aliResp AliVideoResponse
	if err := common.Unmarshal(respBody, &aliResp); err != nil {
		return nil, errors.Wrap(err, "unmarshal task result failed")
	}

	taskResult := relaycommon.TaskInfo{
		Code: 0,
	}

	// 状态映射
	switch aliResp.Output.TaskStatus {
	case "PENDING":
		taskResult.Status = model.TaskStatusQueued
	case "RUNNING":
		taskResult.Status = model.TaskStatusInProgress
	case "SUCCEEDED":
		taskResult.Status = model.TaskStatusSuccess
		if aliResp.Usage != nil {
			taskResult.DurationSeconds = int(aliResp.Usage.Duration)
		}
		// 阿里直接返回视频URL，不需要额外的代理端点
		taskResult.Url = aliResp.Output.VideoURL
	case "FAILED", "CANCELED", "UNKNOWN":
		taskResult.Status = model.TaskStatusFailure
		if aliResp.Message != "" {
			taskResult.Reason = aliResp.Message
		} else if aliResp.Output.Message != "" {
			taskResult.Reason = fmt.Sprintf("task failed, code: %s , message: %s", aliResp.Output.Code, aliResp.Output.Message)
		} else {
			taskResult.Reason = "task failed"
		}
	default:
		taskResult.Status = model.TaskStatusQueued
	}

	return &taskResult, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	var aliResp AliVideoResponse
	if err := common.Unmarshal(task.Data, &aliResp); err != nil {
		return nil, errors.Wrap(err, "unmarshal ali response failed")
	}

	openAIResp := dto.NewOpenAIVideo()
	openAIResp.ID = task.TaskID
	openAIResp.Status = convertAliStatus(aliResp.Output.TaskStatus)
	openAIResp.Model = task.Properties.OriginModelName
	openAIResp.SetProgressStr(task.Progress)
	openAIResp.CreatedAt = task.CreatedAt
	openAIResp.CompletedAt = task.UpdatedAt

	// 设置视频URL（核心字段）
	openAIResp.SetMetadata("url", aliResp.Output.VideoURL)

	// 错误处理
	if aliResp.Code != "" {
		openAIResp.Error = &dto.OpenAIVideoError{
			Code:    aliResp.Code,
			Message: aliResp.Message,
		}
	} else if aliResp.Output.Code != "" {
		openAIResp.Error = &dto.OpenAIVideoError{
			Code:    aliResp.Output.Code,
			Message: aliResp.Output.Message,
		}
	}

	return common.Marshal(openAIResp)
}

func convertAliStatus(aliStatus string) string {
	switch aliStatus {
	case "PENDING":
		return dto.VideoStatusQueued
	case "RUNNING":
		return dto.VideoStatusInProgress
	case "SUCCEEDED":
		return dto.VideoStatusCompleted
	case "FAILED", "CANCELED", "UNKNOWN":
		return dto.VideoStatusFailed
	default:
		return dto.VideoStatusUnknown
	}
}
