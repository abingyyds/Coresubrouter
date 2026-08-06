package common

import (
	"io"
	"net/http"
	"testing"
)

func TestReaderOnlyKeepsBodyStorageReplayableAfterRequestClose(t *testing.T) {
	payload := []byte(`{"model":"claude-opus-5","stream":true}`)
	storage := newMemoryStorage(payload)
	t.Cleanup(func() {
		_ = storage.Close()
	})

	reader := ReaderOnly(storage)
	if _, ok := reader.(io.Closer); ok {
		t.Fatal("ReaderOnly exposed io.Closer")
	}

	req, err := http.NewRequest(http.MethodPost, "https://example.com/v1/messages", reader)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	got, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("read request body: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("request body = %q, want %q", got, payload)
	}
	if err := req.Body.Close(); err != nil {
		t.Fatalf("close request body: %v", err)
	}

	if _, err := storage.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("storage was closed by request body: %v", err)
	}
	replayed, err := io.ReadAll(storage)
	if err != nil {
		t.Fatalf("replay storage: %v", err)
	}
	if string(replayed) != string(payload) {
		t.Fatalf("replayed body = %q, want %q", replayed, payload)
	}
}
