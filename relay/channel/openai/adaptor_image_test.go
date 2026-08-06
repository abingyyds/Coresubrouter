package openai

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abingyyds/Coresubrouter/common"
	"github.com/abingyyds/Coresubrouter/dto"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"

	"github.com/gin-gonic/gin"
)

func TestConvertImageRequestReusesCachedMultipartBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("model", "gpt-image-2"); err != nil {
		t.Fatalf("write model field: %v", err)
	}
	if err := writer.WriteField("prompt", "edit this"); err != nil {
		t.Fatalf("write prompt field: %v", err)
	}
	for _, filename := range []string{"input-1.png", "input-2.png"} {
		part, err := writer.CreateFormFile("image[]", filename)
		if err != nil {
			t.Fatalf("create image file: %v", err)
		}
		if _, err := part.Write([]byte("fake image bytes")); err != nil {
			t.Fatalf("write image file: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())

	var modelOnly struct {
		Model string `json:"model"`
	}
	if err := common.UnmarshalBodyReusable(ctx, &modelOnly); err != nil {
		t.Fatalf("pre-read multipart body: %v", err)
	}
	if modelOnly.Model != "gpt-image-2" {
		t.Fatalf("expected cached model gpt-image-2, got %q", modelOnly.Model)
	}

	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeImagesEdits,
	}, dto.ImageRequest{
		Model:  "gpt-image-2",
		Prompt: "edit this",
		N:      1,
	})
	if err != nil {
		t.Fatalf("convert image request: %v", err)
	}
	sized, ok := converted.(interface{ ContentLength() int64 })
	if !ok || sized.ContentLength() <= 0 {
		t.Fatalf("expected streaming multipart body to expose a positive content length, got %T", converted)
	}

	upstreamReader, ok := converted.(io.ReadCloser)
	if !ok {
		t.Fatalf("expected io.ReadCloser, got %T", converted)
	}
	defer upstreamReader.Close()
	upstreamBody, err := io.ReadAll(upstreamReader)
	if err != nil {
		t.Fatalf("read converted multipart body: %v", err)
	}
	if int64(len(upstreamBody)) != sized.ContentLength() {
		t.Fatalf("streaming multipart content length mismatch: declared=%d actual=%d", sized.ContentLength(), len(upstreamBody))
	}
	_, params, err := mime.ParseMediaType(ctx.Request.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("parse converted content type: %v", err)
	}
	form, err := multipart.NewReader(bytes.NewReader(upstreamBody), params["boundary"]).ReadForm(32 << 20)
	if err != nil {
		t.Fatalf("parse converted multipart body: %v", err)
	}
	defer form.RemoveAll()

	if got := form.Value["model"]; len(got) != 1 || got[0] != "gpt-image-2" {
		t.Fatalf("expected converted model field, got %#v", got)
	}
	if got := form.Value["prompt"]; len(got) != 1 || got[0] != "edit this" {
		t.Fatalf("expected converted prompt field, got %#v", got)
	}
	if got := form.Value["stream"]; len(got) != 1 || got[0] != "false" {
		t.Fatalf("expected converted multipart request to declare stream=false, got %#v", got)
	}
	if got := form.File["image"]; len(got) != 2 {
		t.Fatalf("expected two converted image files, got %d", len(got))
	}
	if got := form.File["image[]"]; len(got) != 0 {
		t.Fatalf("expected converted upstream request not to use image[] fields, got %d", len(got))
	}
}

func TestConvertGPTImage24KMultipartOmitsStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("model", "gpt-image-2-4k")
	_ = writer.WriteField("prompt", "edit this")
	_ = writer.WriteField("async", "true")
	part, err := writer.CreateFormFile("image[]", "input.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("fake image bytes"))
	_ = writer.Close()

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
	ctx.Request.Header.Set("Content-Type", writer.FormDataContentType())

	converted, err := (&Adaptor{}).ConvertImageRequest(ctx, &relaycommon.RelayInfo{RelayMode: relayconstant.RelayModeImagesEdits}, dto.ImageRequest{Model: "gpt-image-2-4k", Prompt: "edit this", N: 1, Async: true})
	if err != nil {
		t.Fatal(err)
	}
	reader := converted.(io.ReadCloser)
	defer reader.Close()
	convertedBody, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(ctx.Request.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	form, err := multipart.NewReader(bytes.NewReader(convertedBody), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	defer form.RemoveAll()
	if _, exists := form.Value["stream"]; exists {
		t.Fatalf("gpt-image-2-4k multipart request must omit stream: %#v", form.Value["stream"])
	}
	if got := len(form.File["image"]); got != 1 {
		t.Fatalf("expected repeated image field, got %d", got)
	}
	if got := len(form.File["image[]"]); got != 0 {
		t.Fatalf("image[] must be normalized to image, got %d", got)
	}
}
