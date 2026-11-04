package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const tokenTTL = 7 * 24 * time.Hour

// ErrInvalidToken means the JWT is missing, expired, or forged.
var ErrInvalidToken = errors.New("invalid_token")

type claims struct {
	Sub string `json:"sub"`
	Exp int64  `json:"exp"`
	Iat int64  `json:"iat"`
}

// IssueToken builds a compact HS256 JWT for the user id.
func IssueToken(secret, userID string, now time.Time) (string, error) {
	if len(secret) < 32 {
		return "", fmt.Errorf("jwt secret too short")
	}
	if userID == "" {
		return "", fmt.Errorf("user id required")
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, err := json.Marshal(claims{
		Sub: userID,
		Iat: now.Unix(),
		Exp: now.Add(tokenTTL).Unix(),
	})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(body)
	signing := header + "." + payload
	sig := sign(secret, signing)
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// ParseToken validates the JWT and returns the user id (sub).
func ParseToken(secret, token string, now time.Time) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", ErrInvalidToken
	}
	signing := parts[0] + "." + parts[1]
	want, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", ErrInvalidToken
	}
	got := sign(secret, signing)
	if !hmac.Equal(got, want) {
		return "", ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", ErrInvalidToken
	}
	var c claims
	if err := json.Unmarshal(raw, &c); err != nil || c.Sub == "" {
		return "", ErrInvalidToken
	}
	if now.Unix() > c.Exp {
		return "", ErrInvalidToken
	}
	return c.Sub, nil
}

func sign(secret, signing string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signing))
	return mac.Sum(nil)
}
