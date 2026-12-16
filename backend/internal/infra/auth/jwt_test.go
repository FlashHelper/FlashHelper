package auth

import (
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"github.com/golang-jwt/jwt/v5"
)

func TestAccessTokens(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	cfg := &config.Config{JWTSecret: strings.Repeat("x", 32), JWTIssuer: "flashhelper-test", JWTAudience: "flashhelper-mobile"}
	tokens := NewTokens(cfg, func() time.Time { return now })
	want := domain.Session{UserID: 7, TokenVersion: 3}
	raw, err := tokens.Issue(want)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tokens.Verify(raw); err != nil || got != want {
		t.Fatalf("valid token: %v %v", got, err)
	}
	for _, test := range []struct {
		name   string
		change func(jwt.MapClaims)
		method jwt.SigningMethod
		key    string
	}{
		{name: "wrong issuer", change: func(c jwt.MapClaims) { c["iss"] = "other" }},
		{name: "wrong audience", change: func(c jwt.MapClaims) { c["aud"] = "other" }},
		{name: "missing expiry", change: func(c jwt.MapClaims) { delete(c, "exp") }},
		{name: "expired", change: func(c jwt.MapClaims) { c["exp"] = now.Unix() }},
		{name: "missing issue time", change: func(c jwt.MapClaims) { delete(c, "iat") }},
		{name: "future issue time", change: func(c jwt.MapClaims) { c["iat"] = now.Add(time.Minute).Unix() }},
		{name: "missing version", change: func(c jwt.MapClaims) { delete(c, "token_version") }},
		{name: "negative version", change: func(c jwt.MapClaims) { c["token_version"] = -1 }},
		{name: "fractional version", change: func(c jwt.MapClaims) { c["token_version"] = 0.5 }},
		{name: "bad subject", change: func(c jwt.MapClaims) { c["sub"] = "9007199254740992" }},
		{name: "wrong algorithm", method: jwt.SigningMethodHS384},
		{name: "wrong key", key: strings.Repeat("y", 32)},
	} {
		t.Run(test.name, func(t *testing.T) {
			claims := jwt.MapClaims{"iss": cfg.JWTIssuer, "aud": cfg.JWTAudience, "sub": "7", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "token_version": 3}
			if test.change != nil {
				test.change(claims)
			}
			method := test.method
			if method == nil {
				method = jwt.SigningMethodHS256
			}
			key := test.key
			if key == "" {
				key = cfg.JWTSecret
			}
			raw, err := jwt.NewWithClaims(method, claims).SignedString([]byte(key))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tokens.Verify(raw); err == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
	now = now.Add(time.Hour)
	if _, err := tokens.Verify(raw); err == nil {
		t.Fatal("token still valid at expiration")
	}
}
