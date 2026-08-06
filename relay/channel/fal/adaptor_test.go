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

	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	"github.com/gin-gonic/gin"
)

func TestConvertImageRequestPreservesFalInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/images/generations", nil)

	request := dto.ImageRequest{
		Model:  "fal-ai/flux/dev",
		Prompt: "a lighthouse",
		N:      2,
		Size:   "1280x720",
		Extra: map[string]json.RawMessage{
			"input": json.RawMessage(`{"guidance_scale":3.5,"seed":42}`),
		},
	}
	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{}, request)
	if err != nil {
		t.Fatalf("ConvertImageRequest: %v", err)
	}
	input := converted.(map[string]any)
	if input["prompt"] != "a lighthouse" || input["num_images"] != 2 {
		t.Fatalf("converted input = %#v", input)
	}
	if input["guidance_scale"] != 3.5 || input["seed"] != float64(42) {
		t.Fatalf("extra input was not preserved: %#v", input)
	}
	size := input["image_size"].(map[string]int)
	if size["width"] != 1280 || size["height"] != 720 {
		t.Fatalf("image_size = %#v", size)
	}
}

func TestAdaptorBuildsDirectModelURL(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		UpstreamModelName: "fal-ai/flux/schnell",
		ChannelBaseUrl:    "https://queue.fal.run",
	}}
	got, err := (&Adaptor{}).GetRequestURL(info)
	if err != nil {
		t.Fatalf("GetRequestURL: %v", err)
	}
	if got != "https://fal.run/fal-ai/flux/schnell" {
		t.Fatalf("URL = %q", got)
	}
}

func TestAdaptorBuildsURLFromMappedUpstreamModel(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		UpstreamModelName: "fal-ai/flux/schnell",
		ChannelBaseUrl:    "https://fal.run",
	}}
	info.UpstreamModelName = "fal-ai/flux/dev"
	got, err := (&Adaptor{}).GetRequestURL(info)
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://fal.run/fal-ai/flux/dev" {
		t.Fatalf("URL = %q", got)
	}
}

func TestConvertImageRequestEncodesMultipartImageAndMask(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	imagePart, err := writer.CreateFormFile("image", "input.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = imagePart.Write([]byte("image-bytes"))
	maskPart, err := writer.CreateFormFile("mask", "mask.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = maskPart.Write([]byte("mask-bytes"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/images/edits", &body)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())
	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{}, dto.ImageRequest{Prompt: "edit"})
	if err != nil {
		t.Fatalf("ConvertImageRequest: %v", err)
	}
	input := converted.(map[string]any)
	for _, key := range []string{"image_url", "mask_url"} {
		value, ok := input[key].(string)
		if !ok || !strings.HasPrefix(value, "data:") {
			t.Fatalf("%s = %#v, want data URI", key, input[key])
		}
	}
}

func TestConvertImageRequestPreservesStandardAndModelSpecificFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/images/generations", nil)
	request := dto.ImageRequest{
		Prompt:           "a cat",
		N:                2,
		Quality:          "high",
		Resolution:       "1024x1024",
		OutputResolution: "2K",
		Style:            json.RawMessage(`"photorealistic"`),
		Seed:             json.RawMessage(`42`),
		ReferenceImages:  json.RawMessage(`["https://example.com/ref.png"]`),
	}
	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{}, request)
	if err != nil {
		t.Fatal(err)
	}
	input := converted.(map[string]any)
	if input["quality"] != "high" || input["resolution"] != "1024x1024" || input["output_resolution"] != "2K" || input["seed"] != float64(42) {
		t.Fatalf("image fields = %#v", input)
	}
	refs, ok := input["reference_images"].([]any)
	if !ok || len(refs) != 1 || refs[0] != "https://example.com/ref.png" {
		t.Fatalf("reference_images = %#v", input["reference_images"])
	}
}

func TestConvertImageRequestNormalizesNanoBananaEditSchema(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/images/edits", nil)
	request := dto.ImageRequest{
		Model:  "fal-ai/nano-banana-2/edit",
		Prompt: "make it cinematic",
		Size:   "1024x1792",
		Image:  json.RawMessage(`"https://example.com/input.png"`),
	}
	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: request.Model}}, request)
	if err != nil {
		t.Fatal(err)
	}
	input := converted.(map[string]any)
	if input["aspect_ratio"] != "9:16" || input["resolution"] != "1K" {
		t.Fatalf("nano banana input = %#v", input)
	}
	images, ok := input["image_urls"].([]string)
	if !ok || len(images) != 1 || images[0] != "https://example.com/input.png" {
		t.Fatalf("nano banana image_urls = %#v", input["image_urls"])
	}
	if _, exists := input["image_size"]; exists {
		t.Fatalf("nano banana input has unsupported image_size: %#v", input)
	}
}

func TestConvertImageRequestNormalizesFluxSchema(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/images/generations", nil)
	request := dto.ImageRequest{
		Model:            "fal-ai/flux/schnell",
		Prompt:           "a mountain",
		Size:             "1024x768",
		AspectRatio:      "16:9",
		Quality:          "high",
		OutputResolution: "2K",
		ImageSize:        "1024x1024",
	}
	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: request.Model}}, request)
	if err != nil {
		t.Fatal(err)
	}
	input := converted.(map[string]any)
	size, ok := input["image_size"].(map[string]int)
	if !ok || size["width"] != 1024 || size["height"] != 1024 {
		t.Fatalf("flux image_size = %#v", input["image_size"])
	}
	for _, key := range []string{"aspect_ratio", "quality", "output_resolution"} {
		if _, exists := input[key]; exists {
			t.Fatalf("flux input contains unsupported %s: %#v", key, input)
		}
	}
}

func TestConvertImageRequestCombinesNanoBananaReferenceImages(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest("POST", "/v1/images/edits", nil)
	request := dto.ImageRequest{
		Model:           "fal-ai/nano-banana-2/edit",
		Prompt:          "combine",
		Image:           json.RawMessage(`"https://example.com/base.png"`),
		ReferenceImages: json.RawMessage(`["https://example.com/ref.png"]`),
	}
	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: request.Model}}, request)
	if err != nil {
		t.Fatal(err)
	}
	input := converted.(map[string]any)
	images, ok := input["image_urls"].([]string)
	if !ok || len(images) != 2 || images[0] != "https://example.com/base.png" || images[1] != "https://example.com/ref.png" {
		t.Fatalf("nano banana image_urls = %#v", input["image_urls"])
	}
}

func TestDoResponseParsesFalImageObjectAndReturnsOpenAIImages(t *testing.T) {
	responseBody := `{"images":[{"url":"https://example.com/a.png","width":1024,"height":1024},{"url":"https://example.com/b.png"}],"seed":42}`
	resp := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(responseBody))}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/v1/images/generations", nil)
	info := &relaycommon.RelayInfo{Request: &dto.ImageRequest{ResponseFormat: "url"}}
	if _, apiErr := (&Adaptor{}).DoResponse(ctx, resp, info); apiErr != nil {
		t.Fatal(apiErr)
	}
	var output dto.ImageResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &output); err != nil {
		t.Fatal(err)
	}
	if len(output.Data) != 2 || output.Data[0].Url != "https://example.com/a.png" || output.Data[1].Url != "https://example.com/b.png" {
		t.Fatalf("image response = %#v", output)
	}
}
