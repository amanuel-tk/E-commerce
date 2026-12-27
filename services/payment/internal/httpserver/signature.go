package httpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func verifyChapaSignature(body []byte, signature string, secret string) bool {

	if secret == "" || signature == "" {
		return false
	}

	received, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))

	mac.Write(body)

	expected := mac.Sum(nil)

	return hmac.Equal(expected, received)
}
