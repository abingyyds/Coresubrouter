package common

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func GenerateHMACWithKey(key []byte, data string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

func GenerateHMAC(data string) string {
	h := hmac.New(sha256.New, []byte(CryptoSecret))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

// GenerateResourceAccessToken creates a short-lived, tamper-proof token for
// public resource proxy URLs. It carries no credential; it only binds a
// resource identifier to its owner and an expiry timestamp.
func GenerateResourceAccessToken(resource string, userID int, ttl time.Duration) string {
	if strings.TrimSpace(resource) == "" || userID <= 0 {
		return ""
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	expiresAt := time.Now().Add(ttl).Unix()
	payload := fmt.Sprintf("%s|%d|%d", resource, userID, expiresAt)
	data := payload + "|" + GenerateHMAC(payload)
	return base64.RawURLEncoding.EncodeToString([]byte(data))
}

func VerifyResourceAccessToken(token, resource string, userID int) bool {
	if strings.TrimSpace(token) == "" || strings.TrimSpace(resource) == "" || userID <= 0 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 4 {
		return false
	}
	if parts[0] != resource {
		return false
	}
	tokenUserID, err := strconv.Atoi(parts[1])
	if err != nil || tokenUserID != userID {
		return false
	}
	expiresAt, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || expiresAt <= time.Now().Unix() {
		return false
	}
	return hmac.Equal([]byte(parts[3]), []byte(GenerateHMAC(strings.Join(parts[:3], "|"))))
}

func Password2Hash(password string) (string, error) {
	passwordBytes := []byte(password)
	hashedPassword, err := bcrypt.GenerateFromPassword(passwordBytes, bcrypt.DefaultCost)
	return string(hashedPassword), err
}

func ValidatePasswordAndHash(password string, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}
