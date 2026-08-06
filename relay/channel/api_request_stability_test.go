package channel

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type blockingPingWriter struct {
	gin.ResponseWriter
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *blockingPingWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(": PING")) {
		w.once.Do(func() { close(w.started) })
		<-w.release
	}
	return w.ResponseWriter.Write(p)
}

func TestStopPingKeepAliveWaitsForInFlightWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	writer := &blockingPingWriter{
		ResponseWriter: ctx.Writer,
		started:        make(chan struct{}),
		release:        make(chan struct{}),
	}
	ctx.Writer = writer

	stop := startPingKeepAlive(ctx, time.Millisecond)
	select {
	case <-writer.started:
	case <-time.After(time.Second):
		t.Fatal("keepalive ping did not start")
	}

	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
		t.Fatal("stop returned while a keepalive write was still running")
	case <-time.After(20 * time.Millisecond):
	}

	close(writer.release)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("stop did not return after the in-flight write completed")
	}
}
