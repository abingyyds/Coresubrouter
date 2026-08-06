package common

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

type videoLinkPayload struct {
	URL       string `json:"u"`
	Download  bool   `json:"d"`
	ExpiresAt int64  `json:"e"`
}

func EncodeVideoLinkToken(videoURL string, download bool, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	payloadBytes, err := json.Marshal(videoLinkPayload{
		URL:       videoURL,
		Download:  download,
		ExpiresAt: time.Now().Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(videoLinkKey())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, payloadBytes, nil)
	token := append(nonce, ciphertext...)
	return base64.RawURLEncoding.EncodeToString(token), nil
}

func DecodeVideoLinkToken(token string) (videoURL string, download bool, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", false, err
	}
	block, err := aes.NewCipher(videoLinkKey())
	if err != nil {
		return "", false, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", false, err
	}
	if len(raw) < gcm.NonceSize() {
		return "", false, fmt.Errorf("invalid token")
	}
	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", false, err
	}
	var payload videoLinkPayload
	if err := json.Unmarshal(plaintext, &payload); err != nil {
		return "", false, err
	}
	if payload.URL == "" {
		return "", false, fmt.Errorf("empty video url")
	}
	if payload.ExpiresAt > 0 && time.Now().Unix() > payload.ExpiresAt {
		return "", false, fmt.Errorf("token expired")
	}
	return payload.URL, payload.Download, nil
}

func videoLinkKey() []byte {
	sum := sha256.Sum256([]byte(CryptoSecret))
	return sum[:]
}
