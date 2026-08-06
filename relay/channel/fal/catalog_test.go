package fal

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchModelsPaginatesAndDeduplicates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Key test-key" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("cursor") {
		case "":
			fmt.Fprint(w, `{"models":[{"endpoint_id":"fal-ai/a","metadata":{"category":"text-to-image"}},{"endpoint_id":"fal-ai/b"}],"next_cursor":"next"}`)
		case "next":
			fmt.Fprint(w, `{"models":[{"endpoint_id":"fal-ai/b"},{"endpoint_id":"fal-ai/c"}],"next_cursor":null}`)
		default:
			t.Fatalf("unexpected cursor %q", r.URL.Query().Get("cursor"))
		}
	}))
	defer server.Close()

	models, err := fetchModels(context.Background(), server.Client(), server.URL, "test-key")
	if err != nil {
		t.Fatalf("fetchModels: %v", err)
	}
	if len(models) != 3 {
		t.Fatalf("model count = %d, want 3", len(models))
	}
	if models[0].EndpointID != "fal-ai/a" || models[2].EndpointID != "fal-ai/c" {
		t.Fatalf("models = %#v", models)
	}
}
