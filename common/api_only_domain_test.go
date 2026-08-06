package common

import (
	"reflect"
	"testing"
)

func TestNormalizeDomainForMatch(t *testing.T) {
	tests := map[string]string{
		" https://API.Example.com/v1 ":     "api.example.com",
		"http://api.example.com:8080/path": "api.example.com",
		"api.example.com:443":              "api.example.com",
		"API.Example.com.":                 "api.example.com",
		"api.example.com, proxy.local":     "api.example.com",
	}
	for input, want := range tests {
		if got := NormalizeDomainForMatch(input); got != want {
			t.Fatalf("NormalizeDomainForMatch(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseDomainList(t *testing.T) {
	got := ParseDomainList("https://api-a.example.com, api-b.example.com\napi-a.example.com")
	want := []string{"api-a.example.com", "api-b.example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseDomainList mismatch: got %#v, want %#v", got, want)
	}
}

func TestIsApiOnlyDomain(t *testing.T) {
	OptionMapRWMutex.Lock()
	oldMap := OptionMap
	OptionMap = map[string]string{
		ApiOnlyDomainsOptionKey: "api-a.example.com,api-b.example.com",
	}
	OptionMapRWMutex.Unlock()
	defer func() {
		OptionMapRWMutex.Lock()
		OptionMap = oldMap
		OptionMapRWMutex.Unlock()
	}()

	if !IsApiOnlyDomain("https://api-a.example.com/v1/chat/completions") {
		t.Fatal("expected api-a.example.com to be API-only")
	}
	if IsApiOnlyDomain("www.example.com") {
		t.Fatal("did not expect www.example.com to be API-only")
	}
}
