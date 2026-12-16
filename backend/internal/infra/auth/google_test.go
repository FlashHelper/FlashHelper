package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"cloud.google.com/go/auth/credentials/idtoken"
	"github.com/golang-jwt/jwt/v5"
)

func TestGoogleSignatureClaimsAndProviderErrors(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	badKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=3600")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{
			"kid": "test-key", "kty": "RSA", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer provider.Close()
	now := time.Now().UTC().Truncate(time.Second)
	cfg := &config.Config{GoogleClientIDs: []string{"test.apps.googleusercontent.com", "mobile.apps.googleusercontent.com"}, GoogleSubjectHMACKey: strings.Repeat("h", 32)}
	g, err := NewGoogle(cfg, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	g.validator, err = idtoken.NewValidator(&idtoken.ValidatorOptions{Client: &http.Client{Transport: certTransport{base: http.DefaultTransport}}, RS256CertsURL: provider.URL})
	if err != nil {
		t.Fatal(err)
	}
	sign := func(change func(jwt.MapClaims), signingKey *rsa.PrivateKey) string {
		claims := jwt.MapClaims{"iss": "https://accounts.google.com", "aud": cfg.GoogleClientIDs[0], "sub": "google-subject", "iat": now.Add(-time.Minute).Unix(), "exp": now.Add(time.Hour).Unix(), "email": "Student@hcmut.edu.vn", "email_verified": true, "hd": "hcmut.edu.vn"}
		if change != nil {
			change(claims)
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "test-key"
		raw, err := token.SignedString(signingKey)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	identity, err := g.Verify(context.Background(), sign(nil, key))
	if err != nil || identity.Email != "student@hcmut.edu.vn" || len(identity.SubjectHash) != 64 || strings.Contains(identity.SubjectHash, "google-subject") || !identity.IssuedAt.Equal(now.Add(-time.Minute)) {
		t.Fatalf("verified identity: %v", err)
	}
	second, err := g.Verify(context.Background(), sign(func(c jwt.MapClaims) { c["email"] = "changed@hcmut.edu.vn"; c["aud"] = cfg.GoogleClientIDs[1] }, key))
	if err != nil || identity.SubjectHash != second.SubjectHash {
		t.Fatal("subject identity changed with email/client")
	}
	for _, test := range []struct {
		name   string
		change func(jwt.MapClaims)
		kind   domain.ErrorKind
		key    *rsa.PrivateKey
	}{
		{name: "wrong signature", key: badKey, kind: domain.Unauthorized},
		{name: "wrong audience", change: func(c jwt.MapClaims) { c["aud"] = "other" }, kind: domain.Unauthorized},
		{name: "wrong issuer", change: func(c jwt.MapClaims) { c["iss"] = "https://attacker.example" }, kind: domain.Unauthorized},
		{name: "expired", change: func(c jwt.MapClaims) { c["exp"] = now.Unix() }, kind: domain.Unauthorized},
		{name: "future issue", change: func(c jwt.MapClaims) { c["iat"] = now.Add(time.Minute).Unix() }, kind: domain.Unauthorized},
		{name: "missing subject", change: func(c jwt.MapClaims) { delete(c, "sub") }, kind: domain.Unauthorized},
		{name: "unverified", change: func(c jwt.MapClaims) { c["email_verified"] = false }, kind: domain.Forbidden},
		{name: "wrong domain", change: func(c jwt.MapClaims) { c["email"] = "student@sub.hcmut.edu.vn" }, kind: domain.Forbidden},
		{name: "wrong hosted domain", change: func(c jwt.MapClaims) { c["hd"] = "other.edu.vn" }, kind: domain.Forbidden},
		{name: "missing hosted domain", change: func(c jwt.MapClaims) { delete(c, "hd") }, kind: domain.Forbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			signingKey := test.key
			if signingKey == nil {
				signingKey = key
			}
			_, err := g.Verify(context.Background(), sign(test.change, signingKey))
			var failure *domain.Error
			if !errors.As(err, &failure) || failure.Kind != test.kind {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
	for _, raw := range []string{"", "a.b.c", "e30.bnVsbA.c2ln", "bnVsbA.e30.c2ln"} {
		if _, err := g.Verify(context.Background(), raw); err == nil {
			t.Fatal("malformed token accepted")
		}
	}
	for _, status := range []int{500, 200} {
		broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("not a key document"))
		}))
		g.validator, _ = idtoken.NewValidator(&idtoken.ValidatorOptions{Client: &http.Client{Transport: certTransport{base: http.DefaultTransport}}, RS256CertsURL: broken.URL})
		_, err := g.Verify(context.Background(), sign(nil, key))
		broken.Close()
		if !errors.Is(err, errGoogleUnavailable) {
			t.Fatalf("provider failure mapped as invalid token: %v", err)
		}
	}
}
