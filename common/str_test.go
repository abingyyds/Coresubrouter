package common

import (
	"strings"
	"testing"
)

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "plain", in: "https://api.apinova.cc", want: "https://api.apinova.cc"},
		{name: "trailing slash", in: "https://api.apinova.cc/", want: "https://api.apinova.cc"},
		{name: "multiple trailing slashes", in: "https://api.apinova.cc///", want: "https://api.apinova.cc"},
		{name: "spaces", in: "  https://api.apinova.cc/  ", want: "https://api.apinova.cc"},
		{name: "path", in: "https://example.com/openai/v1/", want: "https://example.com/openai/v1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeBaseURL(tt.in); got != tt.want {
				t.Fatalf("NormalizeBaseURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestStripSensitiveURLsRemovesBareDomains(t *testing.T) {
	in := "HTTP 524 Cloudflare timeout on origin.example.com origin 120s, retry_after=120s"
	got := StripSensitiveURLs(in)
	if got == in {
		t.Fatalf("StripSensitiveURLs did not change input")
	}
	if strings.Contains(got, "origin.example.com") {
		t.Fatalf("StripSensitiveURLs leaked domain: %q", got)
	}
}

func TestSensitiveMasksRemoveCredentialForms(t *testing.T) {
	secret := "placeholder-upstream-credential"
	in := `Authorization: Bearer ` + secret + ` x-api-key=` + secret + ` access_token: "` + secret + `" private_key: "` + secret + `" {"authorization":"Bearer ` + secret + `","api_key":"` + secret + `"}`
	for name, got := range map[string]string{
		"preview": LocalLogPreview(in),
		"mask":    MaskSensitiveInfo(in),
		"strip":   StripSensitiveURLs(in),
	} {
		if strings.Contains(got, secret) {
			t.Fatalf("%s leaked credential: %q", name, got)
		}
	}
}
