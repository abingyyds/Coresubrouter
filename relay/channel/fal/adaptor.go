package fal

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/dto"
	"github.com/abingyyds/Coresubrouter/relay/channel"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/types"

	"github.com/gin-gonic/gin"
)

type Adaptor struct{}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if info == nil {
		return "", errors.New("fal.ai adaptor: relay info is nil")
	}
	modelName, err := normalizeEndpointID(falInfoModelName(info))
	if err != nil {
		return "", err
	}
	if modelName == "" {
		return "", errors.New("fal.ai adaptor: model is required")
	}
	info.RequestURLPath = "/" + modelName
	return strings.TrimRight(directBaseURL(info.ChannelBaseUrl), "/") + "/" + modelName, nil
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	if info == nil || strings.TrimSpace(info.ApiKey) == "" {
		return errors.New("fal.ai adaptor: API key is required")
	}
	channel.SetupApiRequestHeader(info, c, req)
	req.Set("Authorization", "Key "+firstKey(info.ApiKey))
	req.Set("Content-Type", "application/json")
	req.Set("Accept", "application/json")
	return nil
}

func (a *Adaptor) ConvertImageRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.ImageRequest) (any, error) {
	input := make(map[string]any)
	if prompt := strings.TrimSpace(request.Prompt); prompt != "" {
		input["prompt"] = prompt
	}
	if request.N > 0 {
		input["num_images"] = int(request.N)
	}
	if request.AspectRatio != "" {
		input["aspect_ratio"] = request.AspectRatio
	}
	if request.ImageSize != "" {
		input["image_size"] = request.ImageSize
	} else if width, height, ok := parseImageSize(request.Size); ok {
		input["image_size"] = map[string]int{"width": width, "height": height}
	}
	if value := rawString(request.OutputFormat); value != "" {
		input["output_format"] = value
	}
	if request.Watermark != nil {
		input["watermark"] = *request.Watermark
	}
	setRawFieldIfMissing(input, "output_resolution", rawStringValue(request.OutputResolution))
	setRawFieldIfMissing(input, "resolution", rawStringValue(request.Resolution))
	setRawFieldIfMissing(input, "quality", rawStringValue(request.Quality))
	setRawFieldIfMissing(input, "style", request.Style)
	setRawFieldIfMissing(input, "user", request.User)
	setRawFieldIfMissing(input, "background", request.Background)
	setRawFieldIfMissing(input, "moderation", request.Moderation)
	setRawFieldIfMissing(input, "output_compression", request.OutputCompression)
	setRawFieldIfMissing(input, "partial_images", request.PartialImages)
	setRawFieldIfMissing(input, "input_fidelity", request.InputFidelity)
	setRawFieldIfMissing(input, "reference_images", request.ReferenceImages)
	setRawFieldIfMissing(input, "seed", request.Seed)
	setRawFieldIfMissing(input, "user_id", request.UserId)
	setRawFieldIfMissing(input, "watermark_enabled", request.WatermarkEnabled)

	mergeRawObject(input, request.ExtraFields)
	for key, raw := range request.Extra {
		if strings.EqualFold(key, "input") {
			mergeRawObject(input, raw)
			continue
		}
		var value any
		if err := common.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("fal.ai adaptor: decode extra field %s: %w", key, err)
		}
		input[key] = value
	}

	if images, err := imageInputsFromRequest(c, request); err != nil {
		return nil, err
	} else if len(images) == 1 {
		if _, exists := input["image_url"]; !exists {
			input["image_url"] = images[0]
		}
	} else if len(images) > 1 {
		if _, exists := input["image_urls"]; !exists {
			input["image_urls"] = images
		}
	}
	if mask, err := maskInputFromRequest(c, request); err != nil {
		return nil, err
	} else if mask != nil {
		if _, exists := input["mask_url"]; !exists {
			input["mask_url"] = mask
		}
	}
	normalizeFalImageInput(input, request, info)
	if len(input) == 0 {
		return nil, errors.New("fal.ai adaptor: image input is empty")
	}
	return input, nil
}

func normalizeFalImageInput(input map[string]any, request dto.ImageRequest, info *relaycommon.RelayInfo) {
	if input == nil {
		return
	}
	modelName := strings.ToLower(strings.TrimSpace(falInfoModelName(info)))
	if modelName == "" {
		modelName = strings.ToLower(strings.TrimSpace(request.Model))
	}
	if strings.Contains(modelName, "/flux/") || strings.HasPrefix(modelName, "fal-ai/flux") {
		if imageSize, ok := input["image_size"].(string); ok {
			if width, height, valid := parseFalSize(imageSize); valid {
				input["image_size"] = map[string]int{"width": width, "height": height}
			}
		}
		// Flux accepts image_size as either an enum or {width,height}; the
		// OpenAI-only image controls below are not part of its input schema.
		deleteFalImageFields(input,
			"quality", "resolution", "output_resolution", "style", "user",
			"background", "moderation", "output_compression", "partial_images",
			"input_fidelity", "reference_images", "user_id", "watermark_enabled",
			"watermark", "image_url", "image_urls", "mask_url", "size", "aspect_ratio",
			"mode", "duration")
		return
	}
	if strings.Contains(modelName, "nano-banana-2") {
		if strings.Contains(modelName, "/edit") {
			moveFirstMediaInputToList(input, "image_urls")
			moveReferenceImagesToList(input, "image_urls")
			delete(input, "image_url")
		} else {
			deleteFalImageFields(input, "image_url", "image_urls", "reference_images", "mask_url")
		}
		size := request.Size
		if strings.TrimSpace(size) == "" {
			size = request.ImageSize
		}
		if ratio := nanoAspectRatio(request.AspectRatio); ratio != "" {
			input["aspect_ratio"] = ratio
		} else if ratio := nanoAspectRatio(size); ratio != "" {
			input["aspect_ratio"] = ratio
		}
		if _, exists := input["resolution"]; !exists {
			if resolution := falResolution(size); resolution != "" {
				input["resolution"] = resolution
			}
		}
		deleteFalImageFields(input,
			"quality", "output_resolution", "style", "user", "background", "moderation",
			"output_compression", "partial_images", "input_fidelity", "user_id",
			"watermark_enabled", "watermark", "image_size", "size", "mode", "duration")
	}
}

func deleteFalImageFields(input map[string]any, keys ...string) {
	for _, key := range keys {
		delete(input, key)
	}
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	return channel.DoApiRequest(a, c, info, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (any, *types.NewAPIError) {
	if resp == nil {
		return nil, types.NewError(errors.New("fal.ai adaptor: empty response"), types.ErrorCodeBadResponse)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeReadResponseBodyFailed)
	}
	value, err := decodeJSONValue(body)
	if err != nil {
		return nil, types.NewError(fmt.Errorf("fal.ai adaptor: decode response: %w", err), types.ErrorCodeBadResponseBody)
	}
	if resultError, resultErrorType := falResultError(value); resultError != nil || resultErrorType != "" {
		statusCode := resp.StatusCode
		if statusCode < http.StatusBadRequest {
			statusCode = http.StatusBadGateway
		}
		return nil, types.NewErrorWithStatusCode(errors.New(falErrorMessage(resultError, resultErrorType)), types.ErrorCodeBadResponse, statusCode)
	}
	urls := collectImageURLs(value)
	if len(urls) == 0 {
		return nil, types.NewError(errors.New("fal.ai adaptor: response contains no media output"), types.ErrorCodeBadResponseBody)
	}

	wantsBase64 := false
	if info != nil {
		if request, ok := info.Request.(*dto.ImageRequest); ok && request != nil {
			wantsBase64 = strings.EqualFold(request.ResponseFormat, "b64_json")
		}
	}
	response := dto.ImageResponse{Created: common.GetTimestamp(), Data: make([]dto.ImageData, 0, len(urls))}
	for _, mediaURL := range urls {
		if wantsBase64 {
			if encoded, ok := dataURIBase64(mediaURL); ok {
				response.Data = append(response.Data, dto.ImageData{B64Json: encoded})
				continue
			}
			mimeType, encoded, downloadErr := service.GetImageFromUrl(mediaURL)
			if downloadErr != nil {
				return nil, types.NewError(fmt.Errorf("fal.ai adaptor: download image: %w", downloadErr), types.ErrorCodeBadResponse)
			}
			if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(mimeType)), "image/") {
				return nil, types.NewError(fmt.Errorf("fal.ai adaptor: downloaded output is not an image: %s", mimeType), types.ErrorCodeBadResponse)
			}
			response.Data = append(response.Data, dto.ImageData{B64Json: encoded})
		} else {
			response.Data = append(response.Data, dto.ImageData{Url: mediaURL})
		}
	}
	responseBody, err := common.Marshal(response)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	c.Data(http.StatusOK, "application/json", responseBody)
	return &dto.Usage{}, nil
}

func (a *Adaptor) GetModelList() []string { return ModelList }
func (a *Adaptor) GetChannelName() string { return ChannelName }

func directBaseURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = constant.ChannelBaseURLs[constant.ChannelTypeFal]
	}
	parsed, err := url.Parse(baseURL)
	if err == nil {
		switch strings.ToLower(parsed.Hostname()) {
		case "queue.fal.run", "api.fal.ai":
			parsed.Host = "fal.run"
			baseURL = parsed.String()
		}
	}
	return strings.TrimRight(baseURL, "/")
}

func queueBaseURL(baseURL string) string {
	baseURL = directBaseURL(baseURL)
	parsed, err := url.Parse(baseURL)
	if err == nil && strings.EqualFold(parsed.Hostname(), "fal.run") {
		parsed.Host = "queue.fal.run"
		baseURL = parsed.String()
	}
	return strings.TrimRight(baseURL, "/")
}

func normalizeEndpointID(value string) (string, error) {
	value = strings.Trim(strings.TrimSpace(value), "/")
	if value == "" {
		return "", nil
	}
	if len(value) > 512 || !utf8.ValidString(value) || strings.ContainsAny(value, "?#\\%") || strings.Contains(value, "..") || strings.Contains(value, "://") {
		return "", errors.New("fal.ai adaptor: invalid model endpoint")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("fal.ai adaptor: invalid model endpoint")
		}
	}
	return value, nil
}

func parseImageSize(value string) (int, int, bool) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(value)), "x")
	if len(parts) != 2 {
		return 0, 0, false
	}
	width, errWidth := strconv.Atoi(strings.TrimSpace(parts[0]))
	height, errHeight := strconv.Atoi(strings.TrimSpace(parts[1]))
	return width, height, errWidth == nil && errHeight == nil && width > 0 && height > 0
}

func rawString(raw json.RawMessage) string {
	var value string
	if len(raw) > 0 && json.Unmarshal(raw, &value) == nil {
		return strings.TrimSpace(value)
	}
	return ""
}

func rawValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	return value
}

func rawStringValue(raw string) json.RawMessage {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return json.RawMessage(strconv.Quote(raw))
}

func setRawFieldIfMissing(target map[string]any, key string, raw json.RawMessage) {
	if _, exists := target[key]; exists || len(raw) == 0 {
		return
	}
	if value := rawValue(raw); value != nil {
		target[key] = value
	}
}

func mergeRawObject(target map[string]any, raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var values map[string]any
	if json.Unmarshal(raw, &values) != nil {
		return
	}
	for key, value := range values {
		target[key] = value
	}
}

func imageInputsFromRequest(c *gin.Context, request dto.ImageRequest) ([]string, error) {
	images := make([]string, 0)
	appendRaw := func(raw json.RawMessage) {
		if len(raw) == 0 {
			return
		}
		var list []string
		if json.Unmarshal(raw, &list) == nil {
			images = append(images, list...)
			return
		}
		var single string
		if json.Unmarshal(raw, &single) == nil && strings.TrimSpace(single) != "" {
			images = append(images, single)
		}
	}
	appendRaw(request.Images)
	appendRaw(request.Image)
	if c == nil || c.Request == nil || !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data") {
		return images, nil
	}
	form := c.Request.MultipartForm
	if form == nil {
		if _, err := common.ParseMultipartFormReusable(c); err != nil {
			return nil, fmt.Errorf("fal.ai adaptor: parse multipart form: %w", err)
		}
		form = c.Request.MultipartForm
	}
	if form == nil {
		return images, nil
	}
	if err := validateMultipartUploadLimits(form); err != nil {
		return nil, err
	}
	for _, key := range []string{"image", "image[]", "images", "input_reference"} {
		for _, fileHeader := range form.File[key] {
			encoded, err := fileHeaderDataURI(fileHeader)
			if err != nil {
				return nil, err
			}
			images = append(images, encoded)
		}
	}
	return images, nil
}

func maskInputFromRequest(c *gin.Context, request dto.ImageRequest) (any, error) {
	if value := rawValue(request.Mask); value != nil {
		return value, nil
	}
	if c == nil || c.Request == nil || !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data") {
		return nil, nil
	}
	form := c.Request.MultipartForm
	if form == nil {
		if _, err := common.ParseMultipartFormReusable(c); err != nil {
			return nil, fmt.Errorf("fal.ai adaptor: parse multipart form: %w", err)
		}
		form = c.Request.MultipartForm
	}
	if form == nil || len(form.File["mask"]) == 0 {
		return nil, nil
	}
	if err := validateMultipartUploadLimits(form); err != nil {
		return nil, err
	}
	return fileHeaderDataURI(form.File["mask"][0])
}

func fileHeaderDataURI(fileHeader *multipart.FileHeader) (string, error) {
	if fileHeader == nil {
		return "", errors.New("fal.ai adaptor: upload is missing")
	}
	if fileHeader.Size > maxMultipartFileBytes {
		return "", fmt.Errorf("fal.ai adaptor: upload %s exceeds %d MB", fileHeader.Filename, maxMultipartFileBytes/(1024*1024))
	}
	file, err := fileHeader.Open()
	if err != nil {
		return "", fmt.Errorf("fal.ai adaptor: open upload: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxMultipartFileBytes+1))
	if err != nil {
		return "", fmt.Errorf("fal.ai adaptor: read upload: %w", err)
	}
	if int64(len(data)) > maxMultipartFileBytes {
		return "", fmt.Errorf("fal.ai adaptor: upload %s exceeds %d MB", fileHeader.Filename, maxMultipartFileBytes/(1024*1024))
	}
	contentType := strings.TrimSpace(fileHeader.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

const (
	maxMultipartFiles     = 8
	maxMultipartFileBytes = int64(20 * 1024 * 1024)
	maxMultipartTotal     = int64(64 * 1024 * 1024)
)

func validateMultipartUploadLimits(form *multipart.Form) error {
	if form == nil {
		return nil
	}
	fileCount := 0
	totalBytes := int64(0)
	for _, fileHeaders := range form.File {
		for _, fileHeader := range fileHeaders {
			if fileHeader == nil {
				continue
			}
			fileCount++
			if fileCount > maxMultipartFiles {
				return fmt.Errorf("fal.ai adaptor: multipart request exceeds %d files", maxMultipartFiles)
			}
			if fileHeader.Size < 0 || fileHeader.Size > maxMultipartFileBytes {
				return fmt.Errorf("fal.ai adaptor: upload %s exceeds %d MB", fileHeader.Filename, maxMultipartFileBytes/(1024*1024))
			}
			totalBytes += fileHeader.Size
			if totalBytes > maxMultipartTotal {
				return fmt.Errorf("fal.ai adaptor: multipart uploads exceed %d MB total", maxMultipartTotal/(1024*1024))
			}
		}
	}
	return nil
}

func (a *Adaptor) ConvertOpenAIRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeneralOpenAIRequest) (any, error) {
	return nil, errors.New("fal.ai adaptor: use /v1/fal/queue for non-image model schemas")
}
func (a *Adaptor) ConvertRerankRequest(*gin.Context, int, dto.RerankRequest) (any, error) {
	return nil, errors.New("fal.ai adaptor: use /v1/fal/queue for rerank models")
}
func (a *Adaptor) ConvertEmbeddingRequest(*gin.Context, *relaycommon.RelayInfo, dto.EmbeddingRequest) (any, error) {
	return nil, errors.New("fal.ai adaptor: use /v1/fal/queue for embedding models")
}
func (a *Adaptor) ConvertAudioRequest(*gin.Context, *relaycommon.RelayInfo, dto.AudioRequest) (io.Reader, error) {
	return nil, errors.New("fal.ai adaptor: use /v1/fal/queue for audio models")
}
func (a *Adaptor) ConvertOpenAIResponsesRequest(*gin.Context, *relaycommon.RelayInfo, dto.OpenAIResponsesRequest) (any, error) {
	return nil, errors.New("fal.ai adaptor: use /v1/fal/queue for arbitrary model schemas")
}
func (a *Adaptor) ConvertClaudeRequest(*gin.Context, *relaycommon.RelayInfo, *dto.ClaudeRequest) (any, error) {
	return nil, errors.New("fal.ai adaptor: use /v1/fal/queue for arbitrary model schemas")
}
func (a *Adaptor) ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error) {
	return nil, errors.New("fal.ai adaptor: use /v1/fal/queue for arbitrary model schemas")
}
