package doubao

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/model"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"

	"github.com/gin-gonic/gin"
)

func TestModelListCoversCurrentOfficialSeedanceModels(t *testing.T) {
	for _, model := range []string{
		"doubao-seedance-2-0-260128",
		"doubao-seedance-2-0-fast-260128",
		"doubao-seedance-2-0-mini-260615",
		"doubao-seedance-1-5-pro-251215",
		"doubao-seedance-1-0-pro-250528",
		"doubao-seedance-1-0-pro-fast-251015",
	} {
		if !slices.Contains(ModelList, model) {
			t.Fatalf("Doubao task adaptor is missing %s", model)
		}
	}
}

func TestArkEndpointAndMerchantKeyMatchOfficialAPI(t *testing.T) {
	for _, baseURL := range []string{
		"https://ark.cn-beijing.volces.com/",
		"https://ark.cn-beijing.volces.com/api/v3",
		"https://ark.cn-beijing.volces.com/api/v3/contents/generations/tasks",
	} {
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl: baseURL,
			ApiKey:         "merchant-ark-key",
		}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)
		requestURL, err := adaptor.BuildRequestURL(info)
		if err != nil {
			t.Fatal(err)
		}
		if requestURL != "https://ark.cn-beijing.volces.com/api/v3/contents/generations/tasks" {
			t.Fatalf("base %q produced request URL %q", baseURL, requestURL)
		}
		request, err := http.NewRequest(http.MethodPost, requestURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		if err := adaptor.BuildRequestHeader(ctx, request, info); err != nil {
			t.Fatal(err)
		}
		if got := request.Header.Get("Authorization"); got != "Bearer merchant-ark-key" {
			t.Fatalf("authorization = %q", got)
		}
	}
}

func TestNativeArkContentPassesFullAdaptorValidationAndBuild(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		body string
	}{
		{
			name: "native text content",
			body: `{"model":"doubao-seedance-2-0-260128","duration":5,"content":[{"type":"text","text":"native prompt"}]}`,
		},
		{
			name: "draft task without top-level prompt",
			body: `{"model":"doubao-seedance-1-5-pro-251215","duration":-1,"content":[{"type":"draft_task","draft_task":{"id":"draft-1"}}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(tt.body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType:    54,
				ChannelBaseUrl: "https://ark.cn-beijing.volces.com",
				ApiKey:         "merchant-key",
			}}
			adaptor := &TaskAdaptor{}
			adaptor.Init(info)
			if taskErr := adaptor.ValidateRequestAndSetAction(ctx, info); taskErr != nil {
				t.Fatalf("validation failed: %+v", taskErr)
			}
			bodyReader, err := adaptor.BuildRequestBody(ctx, info)
			if err != nil {
				t.Fatalf("build request body: %v", err)
			}
			encoded, err := io.ReadAll(bodyReader)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(encoded), `"content"`) {
				t.Fatalf("Ark content missing from request: %s", encoded)
			}
		})
	}
}

func TestDoubaoValidationRejectsRequestWithoutAnyContent(t *testing.T) {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{"model":"doubao-seedance-2-0-260128"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}}
	if taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info); taskErr == nil {
		t.Fatal("request without prompt or native content should be rejected")
	}
}

func TestMultipartSeedanceOptionsKeepBooleanTypesAndInputReference(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := map[string]string{
		"model":           "doubao-seedance-1-5-pro-251215",
		"prompt":          "multipart prompt",
		"duration":        "5",
		"input_reference": "https://example.com/reference.png",
		"generate_audio":  "false",
		"draft":           "true",
	}
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &body)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}}
	adaptor := &TaskAdaptor{}
	if taskErr := adaptor.ValidateRequestAndSetAction(ctx, info); taskErr != nil {
		t.Fatalf("multipart validation failed: %+v", taskErr)
	}
	request, err := relaycommon.GetTaskRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := adaptor.convertToRequestPayload(&request)
	if err != nil {
		t.Fatal(err)
	}
	if payload.GenerateAudio == nil || bool(*payload.GenerateAudio) {
		t.Fatalf("generate_audio=false changed: %#v", payload.GenerateAudio)
	}
	if payload.Draft == nil || !bool(*payload.Draft) {
		t.Fatalf("draft=true changed: %#v", payload.Draft)
	}
	if len(payload.Content) != 2 || payload.Content[0].ImageURL == nil || payload.Content[0].ImageURL.URL != fields["input_reference"] {
		t.Fatalf("input_reference was not converted: %#v", payload.Content)
	}
}

func TestGetVideoInputRatioCoversOfficialPriceVariants(t *testing.T) {
	tests := []struct {
		name          string
		model         string
		resolution    string
		hasVideo      bool
		generateAudio bool
		serviceTier   string
		want          float64
	}{
		{name: "seedance 2.0 1080p video input", model: "doubao-seedance-2-0-260128", resolution: "1080p", hasVideo: true, generateAudio: true, want: 31.0 / 46.0},
		{name: "seedance 2.0 mini video input", model: "doubao-seedance-2-0-mini-260615", hasVideo: true, generateAudio: true, want: 14.0 / 23.0},
		{name: "seedance 1.5 silent", model: "doubao-seedance-1-5-pro-251215", resolution: "1080p", generateAudio: false, want: 0.5},
		{name: "seedance 1.5 silent flex", model: "doubao-seedance-1-5-pro-251215", generateAudio: false, serviceTier: "flex", want: 0.25},
		{name: "seedance 1.0 fast flex", model: "doubao-seedance-1-0-pro-fast-251015", resolution: "1080p", generateAudio: true, serviceTier: "flex", want: 0.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := GetVideoInputRatio(tt.model, tt.resolution, tt.hasVideo, tt.generateAudio, tt.serviceTier)
			if !ok || math.Abs(got-tt.want) > 1e-9 {
				t.Fatalf("GetVideoInputRatio() = %f, %v, want %f, true", got, ok, tt.want)
			}
		})
	}
}

func TestConvertToRequestPayloadAcceptsTopLevelSeedanceOptions(t *testing.T) {
	req := &relaycommon.TaskSubmitReq{
		Model:      "doubao-seedance-2-0-mini-260615",
		Prompt:     "cinematic rain",
		Duration:   8,
		Resolution: "720p",
		Ratio:      "16:9",
		WebhookURL: "https://example.com/callback",
		Priority:   "5",
		Extra: map[string]interface{}{
			"generate_audio": false,
			"service_tier":   "default",
			"content": []interface{}{
				map[string]interface{}{
					"type": "video_url",
					"video_url": map[string]interface{}{
						"url": "https://example.com/reference.mp4",
					},
				},
			},
		},
	}

	payload, err := (&TaskAdaptor{}).convertToRequestPayload(req)
	if err != nil {
		t.Fatalf("convertToRequestPayload() error = %v", err)
	}
	if payload.Model != req.Model || payload.Duration == nil || int(*payload.Duration) != 8 {
		t.Fatalf("unexpected model/duration payload: %#v", payload)
	}
	if payload.Resolution != "720p" || payload.Ratio != "16:9" || payload.CallbackURL != req.WebhookURL {
		t.Fatalf("unexpected Seedance request options: %#v", payload)
	}
	if payload.GenerateAudio == nil || bool(*payload.GenerateAudio) {
		t.Fatalf("generate_audio was not preserved: %#v", payload.GenerateAudio)
	}
	if payload.Priority == nil || int(*payload.Priority) != 5 {
		t.Fatalf("priority was not preserved: %#v", payload.Priority)
	}
	if len(payload.Content) != 2 || payload.Content[0].Type != "video_url" || payload.Content[1].Type != "text" {
		t.Fatalf("unexpected multimodal content: %#v", payload.Content)
	}
}

func TestConvertToRequestPayloadAcceptsSecondsAlias(t *testing.T) {
	var req relaycommon.TaskSubmitReq
	if err := json.Unmarshal([]byte(`{
		"model":"doubao-seedance-2-0-260128",
		"prompt":"cinematic rain",
		"seconds":"5"
	}`), &req); err != nil {
		t.Fatalf("unmarshal task request: %v", err)
	}

	payload, err := (&TaskAdaptor{}).convertToRequestPayload(&req)
	if err != nil {
		t.Fatalf("convertToRequestPayload() error = %v", err)
	}
	if payload.Duration == nil || int(*payload.Duration) != 5 {
		t.Fatalf("seconds alias did not map to duration: %#v", payload.Duration)
	}
}

func TestConvertToRequestPayloadPreservesNativeArkContentAndOptions(t *testing.T) {
	var req relaycommon.TaskSubmitReq
	if err := json.Unmarshal([]byte(`{
		"model":"doubao-seedance-1-5-pro-251215",
		"duration":-1,
		"priority":5,
		"content":[
			{"type":"text","text":"native prompt"},
			{"type":"draft_task","draft_task":{"id":"draft-task-1"}}
		]
	}`), &req); err != nil {
		t.Fatalf("unmarshal native Ark task request: %v", err)
	}
	payload, err := (&TaskAdaptor{}).convertToRequestPayload(&req)
	if err != nil {
		t.Fatalf("convert native Ark request: %v", err)
	}
	if payload.Duration == nil || int(*payload.Duration) != -1 {
		t.Fatalf("duration=-1 was not preserved: %#v", payload.Duration)
	}
	if payload.Priority == nil || int(*payload.Priority) != 5 {
		t.Fatalf("numeric priority was not preserved: %#v", payload.Priority)
	}
	if len(payload.Content) != 2 || payload.Content[0].Text != "native prompt" || payload.Content[1].DraftTask == nil || payload.Content[1].DraftTask.ID != "draft-task-1" {
		t.Fatalf("native content changed: %#v", payload.Content)
	}
}

func TestConvertToRequestPayloadCoversImageAliases(t *testing.T) {
	req := &relaycommon.TaskSubmitReq{
		Model:          "doubao-seedance-2-0-260128",
		Image:          "https://example.com/image.png",
		Images:         []string{"https://example.com/images.png"},
		InputReference: "https://example.com/reference.png",
		Input: map[string]interface{}{
			"image_url":       "https://example.com/input.png",
			"start_image_url": "https://example.com/start.png",
			"image_urls":      []interface{}{"https://example.com/list.png"},
		},
	}
	payload, err := (&TaskAdaptor{}).convertToRequestPayload(req)
	if err != nil {
		t.Fatalf("convert image aliases: %v", err)
	}
	if len(payload.Content) != 6 {
		t.Fatalf("image content count = %d, want 6: %#v", len(payload.Content), payload.Content)
	}
	for _, item := range payload.Content {
		if item.Type != "image_url" || item.ImageURL == nil || item.ImageURL.URL == "" {
			t.Fatalf("invalid image content item: %#v", item)
		}
	}
}

func TestConvertToRequestPayloadEnforcesOfficialModelConstraints(t *testing.T) {
	tests := []relaycommon.TaskSubmitReq{
		{Model: "doubao-seedance-2-0-fast-260128", Duration: 5, Resolution: "1080p"},
		{Model: "doubao-seedance-2-0-260128", Duration: 5, Priority: "10"},
		{Model: "doubao-seedance-1-0-pro-250528", Duration: -1},
		{Model: "doubao-seedance-1-0-pro-fast-251015", Extra: map[string]interface{}{"frames": 30}},
	}
	for _, req := range tests {
		if _, err := (&TaskAdaptor{}).convertToRequestPayload(&req); err == nil {
			t.Fatalf("expected invalid request to be rejected: %#v", req)
		}
	}
}

func TestFramesTakePriorityOverDurationForSeedance10(t *testing.T) {
	req := &relaycommon.TaskSubmitReq{
		Model:    "doubao-seedance-1-0-pro-250528",
		Prompt:   "test",
		Duration: -1,
		Extra:    map[string]interface{}{"frames": 49},
	}
	payload, err := (&TaskAdaptor{}).convertToRequestPayload(req)
	if err != nil {
		t.Fatalf("frames should override duration validation: %v", err)
	}
	if payload.Frames == nil || int(*payload.Frames) != 49 {
		t.Fatalf("frames missing: %#v", payload.Frames)
	}
}

func TestEstimateTokenBillingUsesArkFormula(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name  string
		model string
		req   relaycommon.TaskSubmitReq
		want  int
	}{
		{
			name:  "five second 720p",
			model: "doubao-seedance-2-0-260128",
			req:   relaycommon.TaskSubmitReq{Duration: 5, Resolution: "720p", Ratio: "16:9"},
			want:  108000,
		},
		{
			name:  "frames override duration",
			model: "doubao-seedance-1-0-pro-250528",
			req: relaycommon.TaskSubmitReq{Duration: 12, Resolution: "1080p", Ratio: "16:9", Extra: map[string]interface{}{
				"frames": float64(49),
			}},
			want: 99225,
		},
		{
			name:  "dynamic duration with remote video reserves maxima",
			model: "doubao-seedance-2-0-fast-260128",
			req: relaycommon.TaskSubmitReq{Duration: -1, Resolution: "720p", Ratio: "16:9", Extra: map[string]interface{}{
				"content": []interface{}{map[string]interface{}{"type": "video_url"}},
			}},
			want: 648000,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Set("task_request", tt.req)
			got, ok := (&TaskAdaptor{}).EstimateTokenBilling(ctx, &relaycommon.RelayInfo{OriginModelName: tt.model})
			if !ok || got != tt.want {
				t.Fatalf("estimated tokens = %d, %v, want %d, true", got, ok, tt.want)
			}
		})
	}
}

func TestMappedSeedanceModelUsesUpstreamValidationAndBilling(t *testing.T) {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("task_request", relaycommon.TaskSubmitReq{Duration: 5, Resolution: "720p", Ratio: "16:9"})
	info := &relaycommon.RelayInfo{
		OriginModelName: "seedance-platform-alias",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "doubao-seedance-2-0-fast-260128",
		},
	}
	tokens, ok := (&TaskAdaptor{}).EstimateTokenBilling(ctx, info)
	if !ok || tokens != 108000 {
		t.Fatalf("mapped model tokens = %d, %v, want 108000, true", tokens, ok)
	}

	requestCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	requestCtx.Set("task_request", relaycommon.TaskSubmitReq{
		Model:      "seedance-platform-alias",
		Prompt:     "test",
		Duration:   5,
		Resolution: "1080p",
	})
	mappedInfo := &relaycommon.RelayInfo{
		OriginModelName: "seedance-platform-alias",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "doubao-seedance-2-0-fast-260128",
			IsModelMapped:     true,
		},
	}
	if _, err := (&TaskAdaptor{}).BuildRequestBody(requestCtx, mappedInfo); err == nil {
		t.Fatal("mapped Seedance Fast request should enforce upstream 720p maximum")
	}
}

func TestParseTaskResultUsesCompletionTokensAndMapsTerminalFailures(t *testing.T) {
	success, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{
		"status":"succeeded",
		"content":{"video_url":"https://example.com/output.mp4"},
		"usage":{"completion_tokens":108900,"total_tokens":999999}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if success.TotalTokens != 108900 || success.CompletionTokens != 108900 {
		t.Fatalf("billing tokens = total:%d completion:%d, want 108900", success.TotalTokens, success.CompletionTokens)
	}
	for _, status := range []string{"cancelled", "expired"} {
		result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(`{"status":"` + status + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		if result.Status != model.TaskStatusFailure || result.Reason == "" {
			t.Fatalf("status %s mapped to %#v", status, result)
		}
	}
}

func TestEstimateBillingUsesEffectiveRequestOptions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("top-level resolution and extra content win", func(t *testing.T) {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Set("task_request", relaycommon.TaskSubmitReq{
			Resolution: "4k",
			Metadata: map[string]interface{}{
				"resolution": "1080p",
				"content": []interface{}{
					map[string]interface{}{"type": "video_url"},
				},
			},
			Extra: map[string]interface{}{
				"resolution": "720p",
				"content":    []interface{}{},
			},
		})
		got := (&TaskAdaptor{}).EstimateBilling(ctx, &relaycommon.RelayInfo{OriginModelName: "doubao-seedance-2-0-260128"})
		if math.Abs(got["video_input"]-(26.0/46.0)) > 1e-9 {
			t.Fatalf("billing ratio = %#v, want 4K text-input ratio", got)
		}
	})

	t.Run("top-level extension options win over metadata", func(t *testing.T) {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Set("task_request", relaycommon.TaskSubmitReq{
			Metadata: map[string]interface{}{
				"generate_audio": true,
				"service_tier":   "default",
			},
			Extra: map[string]interface{}{
				"generate_audio": false,
				"service_tier":   "flex",
			},
		})
		got := (&TaskAdaptor{}).EstimateBilling(ctx, &relaycommon.RelayInfo{OriginModelName: "doubao-seedance-1-5-pro-251215"})
		if math.Abs(got["video_input"]-0.25) > 1e-9 {
			t.Fatalf("billing ratio = %#v, want silent flex ratio", got)
		}
	})
}
