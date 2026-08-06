package common

import (
	"regexp"
	"testing"
)

func TestGenerateNumericVerificationCode(t *testing.T) {
	digits := regexp.MustCompile(`^[0-9]{6}$`)
	for i := 0; i < 100; i++ {
		code := GenerateNumericVerificationCode(6)
		if !digits.MatchString(code) {
			t.Fatalf("code %q is not a 6-digit verification code", code)
		}
	}
}

func TestVerificationCodeMemoryLifecycle(t *testing.T) {
	oldRedisEnabled := RedisEnabled
	RedisEnabled = false
	defer func() { RedisEnabled = oldRedisEnabled }()

	key := "verification-memory-test"
	purpose := "test"
	RegisterVerificationCodeWithKey(key, "123456", purpose)
	if !VerifyCodeWithKey(key, "123456", purpose) {
		t.Fatalf("registered verification code should validate")
	}
	if VerifyCodeWithKey(key, "654321", purpose) {
		t.Fatalf("incorrect verification code should not validate")
	}
	DeleteKey(key, purpose)
	if VerifyCodeWithKey(key, "123456", purpose) {
		t.Fatalf("deleted verification code should not validate")
	}
}

func TestConsumeVerificationCodeWithKey(t *testing.T) {
	oldRedisEnabled := RedisEnabled
	RedisEnabled = false
	t.Cleanup(func() {
		RedisEnabled = oldRedisEnabled
	})

	key := "consume@example.com"
	purpose := "consume-test"
	RegisterVerificationCodeWithKey(key, "654321", purpose)
	if ConsumeVerificationCodeWithKey(key, "000000", purpose) {
		t.Fatalf("incorrect code must not be consumed")
	}
	if !ConsumeVerificationCodeWithKey(key, "654321", purpose) {
		t.Fatalf("correct code should be consumed")
	}
	if ConsumeVerificationCodeWithKey(key, "654321", purpose) {
		t.Fatalf("consumed code must not be reusable")
	}
}
