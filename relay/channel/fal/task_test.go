package fal

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/model"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/setting/system_setting"
	"github.com/gin-gonic/gin"
)

func TestTaskRequestForwardsArbitraryInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/fal/queue", nil)
	ctx.Set("task_request", relaycommon.TaskSubmitReq{
		Model: "fal-ai/trellis-2",
		Input: map[string]any{
			"image_url":    "https://example.com/input.png",
			"texture_size": 2048,
		},
	})

	adaptor := &TaskAdaptor{}
	body, err := adaptor.BuildRequestBody(ctx, &relaycommon.RelayInfo{})
	if err != nil {
		t.Fatalf("BuildRequestBody: %v", err)
	}
	data, _ := io.ReadAll(body)
	var input map[string]any
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if input["image_url"] != "https://example.com/input.png" || input["texture_size"] != float64(2048) {
		t.Fatalf("input = %#v", input)
	}
}

func TestTaskRequestForwardsModelSpecificTopLevelFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{
		"model":"fal-ai/video",
		"prompt":"a red fox",
		"duration":5,
		"aspect_ratio":"16:9",
		"negative_prompt":"blurry",
		"seed":42
	}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	var request relaycommon.TaskSubmitReq
	if err := common.UnmarshalBodyReusable(ctx, &request); err != nil {
		t.Fatal(err)
	}
	ctx.Set("task_request", request)
	body, err := (&TaskAdaptor{}).BuildRequestBody(ctx, &relaycommon.RelayInfo{})
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.NewDecoder(body).Decode(&input); err != nil {
		t.Fatal(err)
	}
	if input["negative_prompt"] != "blurry" || input["seed"] != float64(42) || input["aspect_ratio"] != "16:9" || input["duration"] != float64(5) {
		t.Fatalf("model-specific input = %#v", input)
	}
}

func TestTaskRequestKeepsExtensionsWithStringMetadata(t *testing.T) {
	var request relaycommon.TaskSubmitReq
	if err := json.Unmarshal([]byte(`{"model":"fal-ai/veo3.1","metadata":"{\"generate_audio\":true}","negative_prompt":"blurry"}`), &request); err != nil {
		t.Fatal(err)
	}
	if request.Metadata["generate_audio"] != true || request.Extra["negative_prompt"] != "blurry" {
		t.Fatalf("request metadata/extra = %#v / %#v", request.Metadata, request.Extra)
	}
}

func TestTaskRequestSetsFalQueueOptions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/fal/queue", nil)
	ctx.Set("task_request", relaycommon.TaskSubmitReq{
		Model:        "fal-ai/video",
		Input:        map[string]interface{}{"prompt": "test"},
		Priority:     "low",
		StartTimeout: 30,
		RunnerHint:   "session-1",
		FalHeaders:   map[string]string{"X-Fal-No-Retry": "1"},
		FalWebhook:   "https://example.com/fal-hook",
	})
	req := httptest.NewRequest("POST", "https://queue.fal.run/fal-ai/video", nil)
	if err := (&TaskAdaptor{}).BuildRequestHeader(ctx, req, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ApiKey: "test-key"}}); err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("X-Fal-Queue-Priority") != "low" || req.URL.Query().Get("fal_webhook") != "https://example.com/fal-hook" {
		t.Fatalf("queue options header=%q query=%q", req.Header.Get("X-Fal-Queue-Priority"), req.URL.Query().Get("fal_webhook"))
	}
	if req.Header.Get("X-Fal-Request-Timeout") != "30" || req.Header.Get("X-Fal-Runner-Hint") != "session-1" || req.Header.Get("X-Fal-No-Retry") != "1" {
		t.Fatalf("queue control headers = %#v", req.Header)
	}
}

func TestTaskRequestRejectsUnsupportedQueuePriorityAndAuthOverride(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/fal/queue", nil)
	req := httptest.NewRequest("POST", "https://queue.fal.run/fal-ai/video", nil)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ApiKey: "test-key"}}

	ctx.Set("task_request", relaycommon.TaskSubmitReq{Priority: "high"})
	if err := (&TaskAdaptor{}).BuildRequestHeader(ctx, req, info); err == nil || !strings.Contains(err.Error(), "low or normal") {
		t.Fatalf("unsupported priority error = %v", err)
	}

	ctx.Set("task_request", relaycommon.TaskSubmitReq{FalHeaders: map[string]string{"Authorization": "Bearer attacker"}})
	if err := (&TaskAdaptor{}).BuildRequestHeader(ctx, req, info); err == nil || !strings.Contains(err.Error(), "only X-Fal-*") {
		t.Fatalf("authorization override error = %v", err)
	}
}

func TestTaskRequestNormalizesKlingImageToVideoSchema(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/videos", nil)
	ctx.Set("task_request", relaycommon.TaskSubmitReq{
		Prompt:   "camera move",
		Images:   []string{"https://example.com/start.png", "https://example.com/end.png"},
		Duration: 5,
		Size:     "1280x720",
	})
	body, err := (&TaskAdaptor{}).BuildRequestBody(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "fal-ai/kling-video/v3/pro/image-to-video"}})
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.NewDecoder(body).Decode(&input); err != nil {
		t.Fatal(err)
	}
	if input["start_image_url"] != "https://example.com/start.png" || input["end_image_url"] != "https://example.com/end.png" || input["duration"] != "5" {
		t.Fatalf("kling input = %#v", input)
	}
	if _, exists := input["image_url"]; exists {
		t.Fatalf("kling schema input still has image_url: %#v", input)
	}
}

func TestTaskRequestAllowsKlingImageToVideoWithoutPrompt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{"model":"fal-ai/kling-video/v3/pro/image-to-video","input_reference":"https://example.com/start.png"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{}
	if taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info); taskErr != nil {
		t.Fatal(taskErr)
	}
	request, err := relaycommon.GetTaskRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if info.Action != constant.TaskActionGenerate || !request.HasImage() {
		t.Fatalf("action/request = %q/%#v", info.Action, request)
	}
}

func TestTaskRequestNormalizesVeoSchema(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/videos", nil)
	ctx.Set("task_request", relaycommon.TaskSubmitReq{
		Prompt:   "a cinematic mountain",
		Duration: 5,
		Size:     "1920x1080",
	})
	body, err := (&TaskAdaptor{}).BuildRequestBody(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "fal-ai/veo3.1"}})
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.NewDecoder(body).Decode(&input); err != nil {
		t.Fatal(err)
	}
	if input["duration"] != "6s" || input["aspect_ratio"] != "16:9" || input["resolution"] != "1080p" {
		t.Fatalf("veo input = %#v", input)
	}
}

func TestTaskRequestNormalizesElevenLabsSchemas(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/fal/queue", nil)
	ctx.Set("task_request", relaycommon.TaskSubmitReq{
		Prompt: "hello from fal",
		Extra:  map[string]any{"voice": "Rachel"},
	})
	body, err := (&TaskAdaptor{}).BuildRequestBody(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "fal-ai/elevenlabs/tts/eleven-v3"}})
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.NewDecoder(body).Decode(&input); err != nil {
		t.Fatal(err)
	}
	if input["text"] != "hello from fal" || input["voice"] != "Rachel" {
		t.Fatalf("tts input = %#v", input)
	}
	if _, exists := input["prompt"]; exists {
		t.Fatalf("tts input still contains prompt: %#v", input)
	}

	ctx.Set("task_request", relaycommon.TaskSubmitReq{Input: map[string]any{"audio_url": "https://example.com/input.mp3"}})
	body, err = (&TaskAdaptor{}).BuildRequestBody(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "fal-ai/elevenlabs/speech-to-text/scribe-v2"}})
	if err != nil {
		t.Fatal(err)
	}
	input = map[string]any{}
	if err := json.NewDecoder(body).Decode(&input); err != nil {
		t.Fatal(err)
	}
	if input["audio_url"] != "https://example.com/input.mp3" {
		t.Fatalf("stt input = %#v", input)
	}
}

func TestTaskRequestValidatesKnownFalRequiredFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/fal/queue", nil)
	ctx.Set("task_request", relaycommon.TaskSubmitReq{Prompt: "only prompt"})
	if _, err := (&TaskAdaptor{}).BuildRequestBody(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "fal-ai/trellis-2"}}); err == nil {
		t.Fatal("expected Trellis image_url validation error")
	}
}

func TestValidateFalMultipartMapsAudioUpload(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("model", "fal-ai/elevenlabs/speech-to-text/scribe-v2")
	part, err := writer.CreateFormFile("audio", "input.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("audio-bytes")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/fal/queue", &body)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
	info := &relaycommon.RelayInfo{}
	if taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info); taskErr != nil {
		t.Fatal(taskErr)
	}
	request, err := relaycommon.GetTaskRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if request.Input["audio_url"] == nil || !strings.HasPrefix(request.Input["audio_url"].(string), "data:") {
		t.Fatalf("multipart audio input = %#v", request.Input)
	}
}

func TestFetchTaskRetrievesCompletedResultResource(t *testing.T) {
	service.InitHttpClient()
	fetchSetting := system_setting.GetFetchSetting()
	previousAllowPrivateIP := fetchSetting.AllowPrivateIp
	previousAllowedPorts := append([]string(nil), fetchSetting.AllowedPorts...)
	fetchSetting.AllowPrivateIp = true
	fetchSetting.AllowedPorts = nil
	t.Cleanup(func() {
		fetchSetting.AllowPrivateIp = previousAllowPrivateIP
		fetchSetting.AllowedPorts = previousAllowedPorts
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fal-ai/model/requests/req-1/status" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"COMPLETED","request_id":"req-1"}`))
			return
		}
		if r.URL.Path == "/fal-ai/model/requests/req-1" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"video":{"url":"https://example.com/result.mp4"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	resp, err := (&TaskAdaptor{}).FetchTask(server.URL, "test-key", map[string]any{
		"task_id": "req-1",
		"model":   "fal-ai/model",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"video"`) {
		t.Fatalf("response status=%d body=%s", resp.StatusCode, body)
	}
}

func TestFetchTaskMapsTerminalResultHTTPError(t *testing.T) {
	service.InitHttpClient()
	fetchSetting := system_setting.GetFetchSetting()
	previousAllowPrivateIP := fetchSetting.AllowPrivateIp
	previousAllowedPorts := append([]string(nil), fetchSetting.AllowedPorts...)
	fetchSetting.AllowPrivateIp = true
	fetchSetting.AllowedPorts = nil
	t.Cleanup(func() {
		fetchSetting.AllowPrivateIp = previousAllowPrivateIP
		fetchSetting.AllowedPorts = previousAllowedPorts
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/status") {
			_, _ = w.Write([]byte(`{"status":"COMPLETED","request_id":"req-error"}`))
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"detail":"content policy rejected"}`))
	}))
	defer server.Close()

	resp, err := (&TaskAdaptor{}).FetchTask(server.URL, "test-key", map[string]any{
		"task_id": "req-error",
		"model":   "fal-ai/model",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("response status=%d body=%s", resp.StatusCode, body)
	}
	info, err := (&TaskAdaptor{}).ParseTaskResult(body)
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != string(model.TaskStatusFailure) || !strings.Contains(info.Reason, "content policy rejected") {
		t.Fatalf("task info = %#v, body=%s", info, body)
	}
}

func TestParseTaskResultKeepsModelSpecificMedia(t *testing.T) {
	result := []byte(`{"status":"COMPLETED","request_id":"upstream-id","result":{"video":{"url":"https://example.com/out.mp4"},"seed":7}}`)
	info, err := (&TaskAdaptor{}).ParseTaskResult(result)
	if err != nil {
		t.Fatalf("ParseTaskResult: %v", err)
	}
	if info.Status != string(model.TaskStatusSuccess) || info.Url != "https://example.com/out.mp4" || info.Progress != "100%" {
		t.Fatalf("task info = %#v", info)
	}
}

func TestParseTaskResultMapsQueueFailure(t *testing.T) {
	result := []byte(`{"status":"COMPLETED","request_id":"upstream-id","error":"content policy","error_type":"model_error"}`)
	info, err := (&TaskAdaptor{}).ParseTaskResult(result)
	if err != nil {
		t.Fatalf("ParseTaskResult: %v", err)
	}
	if info.Status != string(model.TaskStatusFailure) || info.Reason != "content policy" {
		t.Fatalf("task info = %#v", info)
	}
}

func TestParseTaskResultMapsErrorTypeOnlyFailure(t *testing.T) {
	result := []byte(`{"status":"COMPLETED","request_id":"upstream-id","error_type":"model_error"}`)
	info, err := (&TaskAdaptor{}).ParseTaskResult(result)
	if err != nil {
		t.Fatalf("ParseTaskResult: %v", err)
	}
	if info.Status != string(model.TaskStatusFailure) || info.Reason != "model_error" {
		t.Fatalf("task info = %#v", info)
	}
}

func TestParseTaskResultMapsErrorInsideCompletedResult(t *testing.T) {
	result := []byte(`{"status":"COMPLETED","request_id":"upstream-id","result":{"error":"generation failed","error_type":"model_error"}}`)
	info, err := (&TaskAdaptor{}).ParseTaskResult(result)
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != string(model.TaskStatusFailure) || info.Reason != "generation failed" {
		t.Fatalf("task info = %#v", info)
	}
}

func TestParseTaskResultFinds3DMediaAlias(t *testing.T) {
	result := []byte(`{"status":"COMPLETED","request_id":"upstream-id","result":{"model_glb":{"url":"https://example.com/model.glb"}}}`)
	info, err := (&TaskAdaptor{}).ParseTaskResult(result)
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != string(model.TaskStatusSuccess) || info.Url != "https://example.com/model.glb" {
		t.Fatalf("task info = %#v", info)
	}
}
