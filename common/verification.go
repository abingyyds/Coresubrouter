package common

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type verificationValue struct {
	code string
	time time.Time
}

const (
	EmailVerificationPurpose     = "v"
	PasswordResetPurpose         = "r"
	SelfPasswordResetCodePurpose = "src"
)

var verificationMutex sync.Mutex
var verificationMap map[string]verificationValue
var verificationMapMaxSize = 10000
var VerificationValidMinutes = 10

func GenerateVerificationCode(length int) string {
	code := uuid.New().String()
	code = strings.Replace(code, "-", "", -1)
	if length == 0 {
		return code
	}
	return code[:length]
}

func GenerateNumericVerificationCode(length int) string {
	if length <= 0 {
		return ""
	}
	digits := make([]byte, 0, length)
	randomBytes := make([]byte, length*2)
	for len(digits) < length {
		if _, err := rand.Read(randomBytes); err != nil {
			fallback := strings.ReplaceAll(uuid.New().String(), "-", "")
			for i := 0; len(digits) < length; i++ {
				digits = append(digits, '0'+fallback[i%len(fallback)]%10)
			}
			break
		}
		for _, value := range randomBytes {
			if value >= 250 {
				continue
			}
			digits = append(digits, '0'+value%10)
			if len(digits) == length {
				break
			}
		}
	}
	return string(digits)
}

func verificationStorageKey(key string, purpose string) string {
	sum := sha256.Sum256([]byte(purpose + "\x00" + key))
	return "verification:" + hex.EncodeToString(sum[:])
}

func RegisterVerificationCodeWithKey(key string, code string, purpose string) {
	if RedisEnabled && RDB != nil {
		ttl := time.Duration(VerificationValidMinutes) * time.Minute
		if err := RDB.Set(context.Background(), verificationStorageKey(key, purpose), code, ttl).Err(); err == nil {
			return
		}
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	verificationMap[purpose+key] = verificationValue{
		code: code,
		time: time.Now(),
	}
	if len(verificationMap) > verificationMapMaxSize {
		removeExpiredPairs()
		removeOldestVerificationPairs()
	}
}

func VerifyCodeWithKey(key string, code string, purpose string) bool {
	if RedisEnabled && RDB != nil {
		value, err := RDB.Get(context.Background(), verificationStorageKey(key, purpose)).Result()
		if err == nil {
			return subtle.ConstantTimeCompare([]byte(value), []byte(code)) == 1
		}
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	value, okay := verificationMap[purpose+key]
	now := time.Now()
	if !okay || int(now.Sub(value.time).Seconds()) >= VerificationValidMinutes*60 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(code), []byte(value.code)) == 1
}

func ConsumeVerificationCodeWithKey(key string, code string, purpose string) bool {
	storageKey := verificationStorageKey(key, purpose)
	if RedisEnabled && RDB != nil {
		result, err := RDB.Eval(context.Background(), `
local stored = redis.call("GET", KEYS[1])
if not stored or stored ~= ARGV[1] then
  return 0
end
redis.call("DEL", KEYS[1])
return 1
`, []string{storageKey}, code).Int()
		if err == nil {
			return result == 1
		}
	}

	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	mapKey := purpose + key
	value, okay := verificationMap[mapKey]
	if !okay || int(time.Since(value.time).Seconds()) >= VerificationValidMinutes*60 {
		delete(verificationMap, mapKey)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(value.code)) != 1 {
		return false
	}
	delete(verificationMap, mapKey)
	return true
}

func DeleteKey(key string, purpose string) {
	if RedisEnabled && RDB != nil {
		_ = RDB.Del(context.Background(), verificationStorageKey(key, purpose)).Err()
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	delete(verificationMap, purpose+key)
}

func removeOldestVerificationPairs() {
	for len(verificationMap) > verificationMapMaxSize {
		oldestKey := ""
		var oldestTime time.Time
		for key, value := range verificationMap {
			if oldestKey == "" || value.time.Before(oldestTime) {
				oldestKey = key
				oldestTime = value.time
			}
		}
		if oldestKey == "" {
			return
		}
		delete(verificationMap, oldestKey)
	}
}

// no lock inside, so the caller must lock the verificationMap before calling!
func removeExpiredPairs() {
	now := time.Now()
	for key := range verificationMap {
		if int(now.Sub(verificationMap[key].time).Seconds()) >= VerificationValidMinutes*60 {
			delete(verificationMap, key)
		}
	}
}

func init() {
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	verificationMap = make(map[string]verificationValue)
}
