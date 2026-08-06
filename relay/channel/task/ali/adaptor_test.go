package ali

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abingyyds/Coresubrouter/constant"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/gin-gonic/gin"
)

func TestProcessAliOtherRatiosUsesOfficialVideoResolutionPrices(t *testing.T) {
	tests := []struct {
		name       string
		model      string
		size       string
		resolution string
		wantKey    string
		wantRatio  float64
	}{
		{name: "wan 2.7 text to video 1080p", model: "wan2.7-t2v", size: "1920*1080", wantKey: "resolution-1080P", wantRatio: 1 / 0.6},
		{name: "wan 2.6 text to video 1080p", model: "wan2.6-t2v", size: "1920*1080", wantKey: "resolution-1080P", wantRatio: 1 / 0.6},
		{name: "wan 2.2 flash 1080p", model: "wan2.2-i2v-flash", resolution: "1080p", wantKey: "resolution-1080P", wantRatio: 4.8},
		{name: "happyhorse 1080p", model: "happyhorse-1.1-i2v", resolution: "1080P", wantKey: "resolution-1080P", wantRatio: 1.2 / 0.9},
		{name: "happyhorse video edit 1080p", model: "happyhorse-1.0-video-edit", resolution: "1080P", wantKey: "resolution-1080P", wantRatio: 1.6 / 0.9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ratios, err := ProcessAliOtherRatios(&AliVideoRequest{
				Model: tt.model,
				Parameters: &AliVideoParameters{
					Size:       tt.size,
					Resolution: tt.resolution,
				},
			})
			if err != nil {
				t.Fatalf("ProcessAliOtherRatios: %v", err)
			}
			if got := ratios[tt.wantKey]; math.Abs(got-tt.wantRatio) > 1e-9 {
				t.Fatalf("ratio %s = %.9f, want %.9f", tt.wantKey, got, tt.wantRatio)
			}
		})
	}
}

func TestAliOfficialSDKBaseURLIsNormalizedForTaskEndpoints(t *testing.T) {
	adaptor := &TaskAdaptor{baseURL: "https://workspace.cn-beijing.maas.aliyuncs.com/compatible-mode/v1"}
	got, err := adaptor.BuildRequestURL(&relaycommon.RelayInfo{})
	if err != nil {
		t.Fatal(err)
	}
	want := "https://workspace.cn-beijing.maas.aliyuncs.com/api/v1/services/aigc/video-generation/video-synthesis"
	if got != want {
		t.Fatalf("request URL = %q, want %q", got, want)
	}
}

func TestWan27T2VUsesResolutionAndRatio(t *testing.T) {
	got, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, relaycommon.TaskSubmitReq{
		Model: "wan2.7-t2v", Prompt: "a cat", Size: "1920*1080", Duration: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Parameters.Size != "" || got.Parameters.Resolution != "1080P" || got.Parameters.Ratio != "16:9" || got.Parameters.Duration != 15 {
		t.Fatalf("parameters = %#v", got.Parameters)
	}
}

func TestWan27T2VPreservesAspectRatioWhenConvertingSize(t *testing.T) {
	got, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, relaycommon.TaskSubmitReq{
		Model: "wan2.7-t2v", Prompt: "a cat", Size: "1080*1920", Duration: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Parameters.Resolution != "1080P" || got.Parameters.Ratio != "9:16" || got.Parameters.Size != "" {
		t.Fatalf("parameters = %#v", got.Parameters)
	}
}

func TestWan27OfficialKeySubmissionAndPollingChain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", strings.NewReader(`{
		"model":"wan2.7-t2v-2026-06-12",
		"input":{"prompt":"a horse running"},
		"parameters":{"resolution":"1080P","ratio":"16:9","duration":15}
	}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:       constant.ChannelTypeAli,
			ChannelBaseUrl:    "https://workspace.cn-beijing.maas.aliyuncs.com/compatible-mode/v1",
			ApiKey:            "sk-test",
			UpstreamModelName: "wan2.7-t2v-2026-06-12",
		},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"},
		OriginModelName: "wan2.7-t2v-2026-06-12",
	}
	adaptor := &TaskAdaptor{}
	adaptor.Init(info)
	if taskErr := adaptor.ValidateRequestAndSetAction(ctx, info); taskErr != nil {
		t.Fatal(taskErr)
	}
	if info.Action != constant.TaskActionTextGenerate {
		t.Fatalf("action = %q", info.Action)
	}
	if ratios := adaptor.EstimateBilling(ctx, info); ratios["seconds"] != 15 || math.Abs(ratios["resolution-1080P"]-(1/0.6)) > 1e-9 {
		t.Fatalf("billing ratios = %#v", ratios)
	}
	requestURL, err := adaptor.BuildRequestURL(info)
	if err != nil {
		t.Fatal(err)
	}
	if requestURL != "https://workspace.cn-beijing.maas.aliyuncs.com/api/v1/services/aigc/video-generation/video-synthesis" {
		t.Fatalf("request URL = %q", requestURL)
	}
	body, err := adaptor.BuildRequestBody(ctx, info)
	if err != nil {
		t.Fatal(err)
	}
	var upstream AliVideoRequest
	if err := json.NewDecoder(body).Decode(&upstream); err != nil {
		t.Fatal(err)
	}
	if upstream.Parameters.Size != "" || upstream.Parameters.Resolution != "1080P" || upstream.Parameters.Ratio != "16:9" || upstream.Parameters.Duration != 15 {
		t.Fatalf("upstream parameters = %#v", upstream.Parameters)
	}
	httpReq := httptest.NewRequest(http.MethodPost, requestURL, nil)
	if err := adaptor.BuildRequestHeader(ctx, httpReq, info); err != nil {
		t.Fatal(err)
	}
	if httpReq.Header.Get("Authorization") != "Bearer sk-test" || httpReq.Header.Get("X-DashScope-Async") != "enable" {
		t.Fatalf("headers = %#v", httpReq.Header)
	}
	taskID, taskData, taskErr := adaptor.DoResponse(ctx, &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"output":{"task_id":"upstream-1","task_status":"PENDING"}}`)),
	}, info)
	if taskErr != nil || taskID != "upstream-1" || len(taskData) == 0 {
		t.Fatalf("submit response = taskID:%q data:%d err:%#v", taskID, len(taskData), taskErr)
	}
	result, err := adaptor.ParseTaskResult([]byte(`{"output":{"task_id":"upstream-1","task_status":"SUCCEEDED","video_url":"https://example.com/out.mp4"},"usage":{"duration":12}}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "SUCCESS" || result.DurationSeconds != 12 || result.Url == "" {
		t.Fatalf("poll result = %#v", result)
	}
}

func TestAliOfficialNativeInputAndParametersAreForwarded(t *testing.T) {
	got, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, relaycommon.TaskSubmitReq{
		Model: "wan2.7-t2v",
		Input: map[string]interface{}{"prompt": "a horse running"},
		Parameters: map[string]interface{}{
			"resolution": "1080P", "ratio": "9:16", "duration": 15, "audio": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Input.Prompt != "a horse running" || got.Parameters.Resolution != "1080P" || got.Parameters.Ratio != "9:16" || got.Parameters.Duration != 15 || got.Parameters.Audio == nil || !*got.Parameters.Audio {
		t.Fatalf("native request conversion = input:%#v parameters:%#v", got.Input, got.Parameters)
	}
}

func TestWan26FlashBillingUsesSilentBaseAndAudioMultiplier(t *testing.T) {
	audio := true
	ratios, err := ProcessAliOtherRatios(&AliVideoRequest{
		Model:      "wan2.6-i2v-flash",
		Parameters: &AliVideoParameters{Resolution: "1080P", Audio: &audio},
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(ratios["resolution-1080P"]-(0.25/0.15)) > 1e-9 || ratios["audio"] != 2 {
		t.Fatalf("ratios = %#v", ratios)
	}
}

func TestHappyHorse10I2VUsesOfficialMediaSchema(t *testing.T) {
	got, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, relaycommon.TaskSubmitReq{
		Model: "happyhorse-1.0-i2v", Prompt: "move", Image: "https://example.com/first.png",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Input.Media) != 1 || got.Input.Media[0] != (AliVideoMedia{Type: "first_frame", URL: "https://example.com/first.png"}) || got.Input.ImgURL != "" {
		t.Fatalf("input = %#v", got.Input)
	}
}

func TestParseAliVideoResultIncludesActualDuration(t *testing.T) {
	body := []byte(`{"output":{"task_id":"upstream-1","task_status":"SUCCEEDED","video_url":"https://example.com/out.mp4"},"usage":{"duration":12}}`)
	result, err := (&TaskAdaptor{}).ParseTaskResult(body)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "SUCCESS" || result.DurationSeconds != 12 {
		t.Fatalf("result = %#v", result)
	}
}

func TestConvertHappyHorseR2VMapsReferenceAliasesToMedia(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "happyhorse-1.1-r2v"}}
	req := relaycommon.TaskSubmitReq{
		Model:          "happyhorse-1.1-r2v",
		Prompt:         "a running horse",
		Image:          "https://example.com/a.png",
		Images:         []string{"https://example.com/b.png", "https://example.com/a.png"},
		InputReference: "https://example.com/c.png",
	}

	got, err := (&TaskAdaptor{}).convertToAliRequest(info, req)
	if err != nil {
		t.Fatalf("convertToAliRequest: %v", err)
	}
	wantURLs := []string{
		"https://example.com/a.png",
		"https://example.com/b.png",
		"https://example.com/c.png",
	}
	if len(got.Input.Media) != len(wantURLs) {
		t.Fatalf("media = %#v, want %d entries", got.Input.Media, len(wantURLs))
	}
	for index, wantURL := range wantURLs {
		if got.Input.Media[index].Type != "reference_image" || got.Input.Media[index].URL != wantURL {
			t.Fatalf("media[%d] = %#v, want reference_image %s", index, got.Input.Media[index], wantURL)
		}
	}
	if got.Input.ImgURL != "" {
		t.Fatalf("img_url = %q, want omitted", got.Input.ImgURL)
	}

	body, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte(`"media"`)) || bytes.Contains(body, []byte(`"img_url"`)) {
		t.Fatalf("serialized request = %s", body)
	}
}

func TestConvertHappyHorseR2VPreservesExplicitInputMedia(t *testing.T) {
	req := relaycommon.TaskSubmitReq{
		Model:  "happyhorse-1.1-r2v",
		Prompt: "a running horse",
		Input: map[string]interface{}{
			"media": []interface{}{
				map[string]interface{}{"type": "reference_image", "url": "https://example.com/direct.png"},
			},
		},
	}
	got, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, req)
	if err != nil {
		t.Fatalf("convertToAliRequest: %v", err)
	}
	if len(got.Input.Media) != 1 || got.Input.Media[0].URL != "https://example.com/direct.png" {
		t.Fatalf("media = %#v", got.Input.Media)
	}
}

func TestConvertHappyHorseR2VValidatesReferenceCount(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		_, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, relaycommon.TaskSubmitReq{
			Model:  "happyhorse-1.1-r2v",
			Prompt: "a running horse",
		})
		if err == nil || !strings.Contains(err.Error(), "requires 1 to 9 reference images") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("more than nine", func(t *testing.T) {
		images := make([]string, 10)
		for index := range images {
			images[index] = "https://example.com/" + string(rune('a'+index)) + ".png"
		}
		_, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, relaycommon.TaskSubmitReq{
			Model:  "happyhorse-1.1-r2v",
			Prompt: "a running horse",
			Images: images,
		})
		if err == nil || !strings.Contains(err.Error(), "at most 9") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestConvertHappyHorseI2VMapsFirstFrameMedia(t *testing.T) {
	got, err := (&TaskAdaptor{}).convertToAliRequest(&relaycommon.RelayInfo{}, relaycommon.TaskSubmitReq{
		Model:  "happyhorse-1.1-i2v",
		Prompt: "make it move",
		Images: []string{"https://example.com/first.png", "https://example.com/ignored.png"},
	})
	if err != nil {
		t.Fatalf("convertToAliRequest: %v", err)
	}
	if len(got.Input.Media) != 1 || got.Input.Media[0] != (AliVideoMedia{Type: "first_frame", URL: "https://example.com/first.png"}) {
		t.Fatalf("media = %#v", got.Input.Media)
	}
}

func TestValidateHappyHorseR2VSetsActionAndRejectsMissingMedia(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Run("sets reference action", func(t *testing.T) {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{
			"model":"happyhorse-1.1-r2v",
			"prompt":"a running horse",
			"image":"https://example.com/reference.png"
		}`))
		ctx.Request.Header.Set("Content-Type", "application/json")
		info := &relaycommon.RelayInfo{
			ChannelMeta:   &relaycommon.ChannelMeta{UpstreamModelName: "happyhorse-1.1-r2v"},
			TaskRelayInfo: &relaycommon.TaskRelayInfo{},
		}
		if taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info); taskErr != nil {
			t.Fatal(taskErr)
		}
		if info.Action != constant.TaskActionReferenceGenerate {
			t.Fatalf("action = %q, want %q", info.Action, constant.TaskActionReferenceGenerate)
		}
	})

	t.Run("missing media is local bad request", func(t *testing.T) {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest("POST", "/v1/videos", strings.NewReader(`{
			"model":"happyhorse-1.1-r2v",
			"prompt":"a running horse"
		}`))
		ctx.Request.Header.Set("Content-Type", "application/json")
		taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, &relaycommon.RelayInfo{
			ChannelMeta:   &relaycommon.ChannelMeta{UpstreamModelName: "happyhorse-1.1-r2v"},
			TaskRelayInfo: &relaycommon.TaskRelayInfo{},
		})
		if taskErr == nil || taskErr.StatusCode != 400 || !taskErr.LocalError {
			t.Fatalf("task error = %#v", taskErr)
		}
	})
}
