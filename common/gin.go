package common

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/pkg/errors"

	"github.com/gin-gonic/gin"
)

const KeyRequestBody = "key_request_body"
const KeyBodyStorage = "key_body_storage"
const imageMultipartDiskSpillThreshold = int64(1 << 20)

var ErrRequestBodyTooLarge = errors.New("request body too large")

func IsRequestBodyTooLargeError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrRequestBodyTooLarge) {
		return true
	}
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

func GetRequestBody(c *gin.Context) ([]byte, error) {
	// 首先检查是否有 BodyStorage 缓存
	if storage, exists := c.Get(KeyBodyStorage); exists && storage != nil {
		if bs, ok := storage.(BodyStorage); ok {
			if _, err := bs.Seek(0, io.SeekStart); err != nil {
				return nil, fmt.Errorf("failed to seek body storage: %w", err)
			}
			return bs.Bytes()
		}
	}

	// 检查旧的缓存方式
	cached, exists := c.Get(KeyRequestBody)
	if exists && cached != nil {
		if b, ok := cached.([]byte); ok {
			return b, nil
		}
	}

	maxMB := constant.EffectiveMaxRequestBodyMB()
	maxBytes := int64(maxMB) << 20

	contentLength := c.Request.ContentLength

	// 使用新的存储系统
	storage, err := CreateBodyStorageFromReader(c.Request.Body, contentLength, maxBytes)
	_ = c.Request.Body.Close()

	if err != nil {
		if IsRequestBodyTooLargeError(err) {
			return nil, errors.Wrap(ErrRequestBodyTooLarge, fmt.Sprintf("request body exceeds %d MB", maxMB))
		}
		return nil, err
	}

	// 缓存存储对象
	c.Set(KeyBodyStorage, storage)

	// 获取字节数据
	body, err := storage.Bytes()
	if err != nil {
		return nil, err
	}

	// 同时设置旧的缓存键以保持兼容性
	c.Set(KeyRequestBody, body)

	return body, nil
}

// GetBodyStorage 获取请求体存储对象（用于需要多次读取的场景）
func GetBodyStorage(c *gin.Context) (BodyStorage, error) {
	// 检查是否已有存储
	if storage, exists := c.Get(KeyBodyStorage); exists && storage != nil {
		if bs, ok := storage.(BodyStorage); ok {
			if _, err := bs.Seek(0, io.SeekStart); err != nil {
				return nil, fmt.Errorf("failed to seek body storage: %w", err)
			}
			return bs, nil
		}
	}

	// Large multipart image edits need replayable bodies for provider retries,
	// but keeping the upload in the Go heap can multiply memory usage. Spill
	// them directly to the temporary disk cache when capacity is available.
	if IsMultipartImageEditRequest(c) {
		maxMB := constant.EffectiveMaxRequestBodyMB()
		maxBytes := int64(maxMB) << 20
		reserveBytes := maxBytes
		if c.Request.ContentLength > 0 {
			reserveBytes = c.Request.ContentLength
		}
		if (c.Request.ContentLength <= 0 || c.Request.ContentLength >= imageMultipartDiskSpillThreshold) &&
			CanCreateForcedDiskStorage(reserveBytes) {
			storage, err := CreateBodyStorageFromReaderForceDisk(c.Request.Body, maxBytes)
			_ = c.Request.Body.Close()
			if err != nil {
				return nil, err
			}
			c.Set(KeyBodyStorage, storage)
			c.Request.Body = &bodyStorageReadCloser{storage: storage}
			return storage, nil
		}
	}

	// 如果没有，调用 GetRequestBody 创建存储
	_, err := GetRequestBody(c)
	if err != nil {
		return nil, err
	}

	// 再次获取存储
	if storage, exists := c.Get(KeyBodyStorage); exists && storage != nil {
		if bs, ok := storage.(BodyStorage); ok {
			if _, err := bs.Seek(0, io.SeekStart); err != nil {
				return nil, fmt.Errorf("failed to seek body storage: %w", err)
			}
			return bs, nil
		}
	}

	return nil, errors.New("failed to get body storage")
}

// IsMultipartImageEditRequest identifies the large multipart endpoint that
// benefits from disk-backed replay instead of an in-memory request body.
func IsMultipartImageEditRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return false
	}
	contentType := c.Request.Header.Get("Content-Type")
	if !strings.HasPrefix(strings.ToLower(contentType), "multipart/form-data") {
		return false
	}
	return strings.HasSuffix(c.Request.URL.Path, "/images/edits")
}

// GetRequestBodyReader returns a replayable request-body reader backed by the
// reusable storage. Its Close method is intentionally a no-op; cleanup owns
// the storage lifecycle so retries can seek it again.
func GetRequestBodyReader(c *gin.Context) (io.ReadCloser, error) {
	storage, err := GetBodyStorage(c)
	if err != nil {
		return nil, err
	}
	if _, err := storage.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("failed to seek body storage: %w", err)
	}
	return &bodyStorageReadCloser{storage: storage}, nil
}

// ResetRequestBodyFromStorage resets the request body for a retry without
// allocating a second byte slice for the complete payload.
func ResetRequestBodyFromStorage(c *gin.Context) error {
	reader, err := GetRequestBodyReader(c)
	if err != nil {
		return err
	}
	c.Request.Body = reader
	return nil
}

// CleanupBodyStorage 清理请求体存储（应在请求结束时调用）
func CleanupBodyStorage(c *gin.Context) {
	if c != nil && c.Request != nil && c.Request.MultipartForm != nil {
		_ = c.Request.MultipartForm.RemoveAll()
		c.Request.MultipartForm = nil
	}

	if storage, exists := c.Get(KeyBodyStorage); exists && storage != nil {
		if bs, ok := storage.(BodyStorage); ok {
			bs.Close()
		}
		c.Set(KeyBodyStorage, nil)
	}
}

func UnmarshalBodyReusable(c *gin.Context, v any) error {
	requestBody, err := GetRequestBody(c)
	if err != nil {
		return err
	}
	//if DebugEnabled {
	//	println("UnmarshalBodyReusable request body:", string(requestBody))
	//}
	contentType := c.Request.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "application/json") {
		err = Unmarshal(requestBody, v)
	} else if strings.Contains(contentType, gin.MIMEPOSTForm) {
		err = parseFormData(requestBody, v)
	} else if strings.Contains(contentType, gin.MIMEMultipartPOSTForm) {
		err = parseMultipartFormData(c, requestBody, v)
	} else {
		// skip for now
		// TODO: someday non json request have variant model, we will need to implementation this
	}
	if err != nil {
		return err
	}
	// Reset request body
	c.Request.Body = io.NopCloser(bytes.NewBuffer(requestBody))
	return nil
}

func SetContextKey(c *gin.Context, key constant.ContextKey, value any) {
	c.Set(string(key), value)
}

func DeleteContextKey(c *gin.Context, key constant.ContextKey) {
	delete(c.Keys, string(key))
}

func GetContextKey(c *gin.Context, key constant.ContextKey) (any, bool) {
	return c.Get(string(key))
}

func GetContextKeyString(c *gin.Context, key constant.ContextKey) string {
	return c.GetString(string(key))
}

func GetContextKeyInt(c *gin.Context, key constant.ContextKey) int {
	return c.GetInt(string(key))
}

func GetContextKeyBool(c *gin.Context, key constant.ContextKey) bool {
	return c.GetBool(string(key))
}

func GetContextKeyStringSlice(c *gin.Context, key constant.ContextKey) []string {
	return c.GetStringSlice(string(key))
}

func GetContextKeyStringMap(c *gin.Context, key constant.ContextKey) map[string]any {
	return c.GetStringMap(string(key))
}

func GetContextKeyTime(c *gin.Context, key constant.ContextKey) time.Time {
	return c.GetTime(string(key))
}

func GetContextKeyType[T any](c *gin.Context, key constant.ContextKey) (T, bool) {
	if value, ok := c.Get(string(key)); ok {
		if v, ok := value.(T); ok {
			return v, true
		}
	}
	var t T
	return t, false
}

func ApiError(c *gin.Context, err error) {
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": err.Error(),
	})
}

func ApiErrorMsg(c *gin.Context, msg string) {
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": msg,
	})
}

func ApiSuccess(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
}

// ApiErrorI18n returns a translated error message based on the user's language preference
// key is the i18n message key, args is optional template data
func ApiErrorI18n(c *gin.Context, key string, args ...map[string]any) {
	msg := TranslateMessage(c, key, args...)
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": msg,
	})
}

// ApiSuccessI18n returns a translated success message based on the user's language preference
func ApiSuccessI18n(c *gin.Context, key string, data any, args ...map[string]any) {
	msg := TranslateMessage(c, key, args...)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": msg,
		"data":    data,
	})
}

// TranslateMessage is a helper function that calls i18n.T
// This function is defined here to avoid circular imports
// The actual implementation will be set during init
var TranslateMessage func(c *gin.Context, key string, args ...map[string]any) string

func init() {
	// Default implementation that returns the key as-is
	// This will be replaced by i18n.T during i18n initialization
	TranslateMessage = func(c *gin.Context, key string, args ...map[string]any) string {
		return key
	}
}

func ParseMultipartFormReusable(c *gin.Context) (*multipart.Form, error) {
	return ParseMultipartFormReusableWithMemory(c, multipartMemoryLimit())
}

// ParseMultipartFormReusableWithMemory parses a multipart request from the
// reusable body storage without first copying the entire request into a new
// byte slice. maxMemory controls how much file content multipart keeps in
// memory before spilling it to a temporary file.
func ParseMultipartFormReusableWithMemory(c *gin.Context, maxMemory int64) (*multipart.Form, error) {
	if c.Request.MultipartForm != nil {
		if c.Request.PostForm == nil {
			c.Request.PostForm = url.Values(c.Request.MultipartForm.Value)
		}
		return c.Request.MultipartForm, nil
	}

	storage, err := GetBodyStorage(c)
	if err != nil {
		return nil, err
	}

	contentType := c.Request.Header.Get("Content-Type")
	boundary, err := parseBoundary(contentType)
	if err != nil {
		return nil, err
	}

	if _, err := storage.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("failed to seek body storage: %w", err)
	}
	reader := multipart.NewReader(storage, boundary)
	form, err := reader.ReadForm(maxMemory)
	if err != nil {
		return nil, err
	}

	c.Request.MultipartForm = form
	c.Request.PostForm = url.Values(form.Value)

	// Reset the reusable storage position and expose it as the request body
	// without copying the complete payload again. The storage itself is closed
	// by BodyStorageCleanup after the request finishes.
	if _, err := storage.Seek(0, io.SeekStart); err != nil {
		_ = form.RemoveAll()
		return nil, fmt.Errorf("failed to reset body storage: %w", err)
	}
	c.Request.Body = &bodyStorageReadCloser{storage: storage}
	return form, nil
}

type bodyStorageReadCloser struct {
	storage BodyStorage
}

func (r *bodyStorageReadCloser) Read(p []byte) (int, error) {
	return r.storage.Read(p)
}

func (r *bodyStorageReadCloser) Close() error {
	// BodyStorageCleanup owns the storage lifecycle. Closing the request body
	// here must not make retries unable to seek and replay it.
	return nil
}

func processFormMap(formMap map[string]any, v any) error {
	jsonData, err := Marshal(formMap)
	if err != nil {
		return err
	}

	err = Unmarshal(jsonData, v)
	if err != nil {
		return err
	}

	return nil
}

func parseFormData(data []byte, v any) error {
	values, err := url.ParseQuery(string(data))
	if err != nil {
		return err
	}
	formMap := make(map[string]any)
	for key, vals := range values {
		if len(vals) == 1 {
			formMap[key] = vals[0]
		} else {
			formMap[key] = vals
		}
	}

	return processFormMap(formMap, v)
}

func parseMultipartFormData(c *gin.Context, data []byte, v any) error {
	contentType := c.Request.Header.Get("Content-Type")
	boundary, err := parseBoundary(contentType)
	if err != nil {
		if errors.Is(err, errBoundaryNotFound) {
			return Unmarshal(data, v) // Fallback to JSON
		}
		return err
	}

	reader := multipart.NewReader(bytes.NewReader(data), boundary)
	form, err := reader.ReadForm(multipartMemoryLimit())
	if err != nil {
		return err
	}
	defer form.RemoveAll()
	formMap := make(map[string]any)
	for key, vals := range form.Value {
		if len(vals) == 1 {
			formMap[key] = vals[0]
		} else {
			formMap[key] = vals
		}
	}

	return processFormMap(formMap, v)
}

var errBoundaryNotFound = errors.New("multipart boundary not found")

// parseBoundary extracts the multipart boundary from the Content-Type header using mime.ParseMediaType
func parseBoundary(contentType string) (string, error) {
	if contentType == "" {
		return "", errBoundaryNotFound
	}
	// Boundary-UUID / boundary-------xxxxxx
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", err
	}
	boundary, ok := params["boundary"]
	if !ok || boundary == "" {
		return "", errBoundaryNotFound
	}
	return boundary, nil
}

// multipartMemoryLimit returns the configured multipart memory limit in bytes
func multipartMemoryLimit() int64 {
	limitMB := constant.MaxFileDownloadMB
	if limitMB <= 0 {
		limitMB = 32
	}
	return int64(limitMB) << 20
}
