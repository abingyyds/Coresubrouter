package common

import (
	"net/http"
	"testing"
)

func TestRelayInfoUpstreamAttemptState(t *testing.T) {
	info := &RelayInfo{}
	info.MarkUpstreamRequestSent()
	info.MarkUpstreamResponse(http.StatusOK)

	if !info.UpstreamRequestSent || !info.UpstreamResponseReceived || !info.UpstreamRequestAccepted {
		t.Fatalf("expected accepted upstream attempt state, got sent=%t response=%t accepted=%t", info.UpstreamRequestSent, info.UpstreamResponseReceived, info.UpstreamRequestAccepted)
	}
	if info.UpstreamResponseStatusCode != http.StatusOK {
		t.Fatalf("expected response status 200, got %d", info.UpstreamResponseStatusCode)
	}

	info.ResetForRetry()
	if info.UpstreamRequestSent || info.UpstreamResponseReceived || info.UpstreamRequestAccepted || info.UpstreamResponseStatusCode != 0 {
		t.Fatalf("expected upstream attempt state to reset, got sent=%t response=%t accepted=%t status=%d", info.UpstreamRequestSent, info.UpstreamResponseReceived, info.UpstreamRequestAccepted, info.UpstreamResponseStatusCode)
	}
}

func TestRelayInfoNonSuccessResponseIsNotAccepted(t *testing.T) {
	info := &RelayInfo{}
	info.MarkUpstreamResponse(http.StatusTooManyRequests)

	if !info.UpstreamResponseReceived {
		t.Fatal("expected response to be recorded")
	}
	if info.UpstreamRequestAccepted {
		t.Fatal("expected 429 response not to be treated as an accepted request")
	}
}
