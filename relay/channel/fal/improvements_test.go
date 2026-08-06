package fal

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"

	"github.com/gin-gonic/gin"
)

func TestNormalizeEndpointIDRejectsEncodedAndControlCharacters(t *testing.T) {
	for _, endpoint := range []string{"fal-ai/model%2fadmin", "fal-ai/model\nadmin", "https://fal.run/model"} {
		if _, err := normalizeEndpointID(endpoint); err == nil {
			t.Fatalf("endpoint %q should be rejected", endpoint)
		}
	}
	if got, err := normalizeEndpointID("fal-ai/flux/dev"); err != nil || got != "fal-ai/flux/dev" {
		t.Fatalf("valid endpoint = %q, err=%v", got, err)
	}
}

func TestFirstKeyAcceptsAuthorizationHeaderFormat(t *testing.T) {
	for _, input := range []string{"fal-secret", "Key fal-secret", "Bearer fal-secret", "  key   fal-secret  "} {
		if got := firstKey(input); got != "fal-secret" {
			t.Fatalf("firstKey(%q) = %q", input, got)
		}
	}
}

func TestTaskHeaderDoesNotForwardClientFalSchedulingHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/fal/queue", nil)
	ctx.Request.Header.Set("X-Fal-Runner-Hint", "expensive-runner")
	request := httptest.NewRequest(http.MethodPost, "https://queue.fal.run/fal-ai/flux/dev", bytes.NewReader(nil))
	err := (&TaskAdaptor{}).BuildRequestHeader(ctx, request, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ApiKey: "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := request.Header.Get("X-Fal-Runner-Hint"); got != "" {
		t.Fatalf("forwarded scheduling header = %q", got)
	}
}

func TestCollectMediaURLsPrioritizesStandardImageFields(t *testing.T) {
	value := map[string]any{
		"documentation_url": "https://example.com/docs",
		"url":               "https://example.com/direct.png",
		"image":             map[string]any{"url": "https://example.com/image.png"},
		"images": []any{
			map[string]any{"url": "https://example.com/first.png"},
			map[string]any{"url": "https://example.com/second.png"},
		},
	}
	urls := collectMediaURLs(value)
	want := []string{"https://example.com/first.png", "https://example.com/second.png", "https://example.com/image.png", "https://example.com/direct.png"}
	if len(urls) < len(want) {
		t.Fatalf("urls = %#v", urls)
	}
	for i := range want {
		if urls[i] != want[i] {
			t.Fatalf("urls[%d] = %q, want %q; all=%#v", i, urls[i], want[i], urls)
		}
	}
	for _, got := range urls {
		if got == "https://example.com/docs" {
			t.Fatal("documentation URL must not be returned as media")
		}
	}
}

func TestDataURIBase64RequiresImageMIME(t *testing.T) {
	if _, ok := dataURIBase64("data:text/plain;base64,aGVsbG8="); ok {
		t.Fatal("text data URI should be rejected")
	}
	if got, ok := dataURIBase64("data:image/png;base64,aGVsbG8="); !ok || got != "aGVsbG8=" {
		t.Fatalf("image data URI = %q, ok=%v", got, ok)
	}
}

func TestValidateMultipartUploadLimits(t *testing.T) {
	tooMany := &multipart.Form{File: map[string][]*multipart.FileHeader{"image": {}}}
	for i := 0; i < maxMultipartFiles+1; i++ {
		tooMany.File["image"] = append(tooMany.File["image"], &multipart.FileHeader{Filename: "image.png", Size: 1})
	}
	if err := validateMultipartUploadLimits(tooMany); err == nil {
		t.Fatal("expected file count limit error")
	}

	tooLarge := &multipart.Form{File: map[string][]*multipart.FileHeader{
		"image": {&multipart.FileHeader{Filename: "large.png", Size: maxMultipartFileBytes + 1}},
	}}
	if err := validateMultipartUploadLimits(tooLarge); err == nil {
		t.Fatal("expected per-file limit error")
	}

	total := &multipart.Form{File: map[string][]*multipart.FileHeader{
		"image": {
			&multipart.FileHeader{Filename: "a.png", Size: 20 * 1024 * 1024},
			&multipart.FileHeader{Filename: "b.png", Size: 20 * 1024 * 1024},
			&multipart.FileHeader{Filename: "c.png", Size: 20 * 1024 * 1024},
			&multipart.FileHeader{Filename: "d.png", Size: 5 * 1024 * 1024},
		},
	}}
	if err := validateMultipartUploadLimits(total); err == nil {
		t.Fatal("expected aggregate limit error")
	}

	unknownFields := &multipart.Form{File: map[string][]*multipart.FileHeader{"unused": {}}}
	for i := 0; i < maxMultipartFiles+1; i++ {
		unknownFields.File["unused"] = append(unknownFields.File["unused"], &multipart.FileHeader{Filename: "unused.bin", Size: 1})
	}
	if err := validateMultipartUploadLimits(unknownFields); err == nil {
		t.Fatal("all multipart file fields must count toward the limit")
	}
}
