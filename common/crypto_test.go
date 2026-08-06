package common

import (
	"testing"
	"time"
)

func TestResourceAccessTokenBindsResourceAndUser(t *testing.T) {
	oldSecret := CryptoSecret
	CryptoSecret = "resource-token-test-secret"
	t.Cleanup(func() { CryptoSecret = oldSecret })

	token := GenerateResourceAccessToken("mj-image:task-1", 42, time.Minute)
	if token == "" {
		t.Fatal("expected access token")
	}
	if !VerifyResourceAccessToken(token, "mj-image:task-1", 42) {
		t.Fatal("expected token to verify for its owner and resource")
	}
	if VerifyResourceAccessToken(token, "mj-image:task-2", 42) {
		t.Fatal("token must not be reusable for another resource")
	}
	if VerifyResourceAccessToken(token, "mj-image:task-1", 43) {
		t.Fatal("token must not be reusable by another user")
	}
}
