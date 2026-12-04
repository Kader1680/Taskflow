package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// A small, dependency-free HS256 JWT implementation. It deliberately
// supports only what this project needs (a "sub" and "exp" claim) rather
// than the full JWT/JWS spec surface.

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

type Claims struct {
	Subject   string `json:"sub"`
	ExpiresAt int64  `json:"exp"`
	IssuedAt  int64  `json:"iat"`
}

type header struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

func b64encode(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func b64decode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

// GenerateToken issues a signed JWT for the given user ID, valid for `ttl`.
func GenerateToken(userID string, secret string, ttl time.Duration) (string, error) {
	h := header{Alg: "HS256", Typ: "JWT"}
	hBytes, err := json.Marshal(h)
	if err != nil {
		return "", err
	}

	now := time.Now()
	c := Claims{
		Subject:   userID,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(),
	}
	cBytes, err := json.Marshal(c)
	if err != nil {
		return "", err
	}

	signingInput := b64encode(hBytes) + "." + b64encode(cBytes)
	sig := sign(signingInput, secret)

	return signingInput + "." + b64encode(sig), nil
}

func sign(input, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(input))
	return mac.Sum(nil)
}

// ParseToken verifies the signature and expiry of a token and returns its
// claims.
func ParseToken(token string, secret string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}

	signingInput := parts[0] + "." + parts[1]
	expectedSig := sign(signingInput, secret)

	actualSig, err := b64decode(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}

	if subtle.ConstantTimeCompare(expectedSig, actualSig) != 1 {
		return nil, ErrInvalidToken
	}

	claimBytes, err := b64decode(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}

	var c Claims
	if err := json.Unmarshal(claimBytes, &c); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidToken, err)
	}

	if time.Now().Unix() > c.ExpiresAt {
		return nil, ErrExpiredToken
	}

	return &c, nil
}
