package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"cloud.google.com/go/auth/credentials/idtoken"
	"github.com/golang-jwt/jwt/v5"
)

var errGoogleUnavailable = errors.New("Google signing key service unavailable")

type Google struct {
	validator *idtoken.Validator
	clientIDs map[string]bool
	hmacKey   []byte
	now       func() time.Time
}

func NewGoogle(cfg *config.Config, now func() time.Time) (*Google, error) {
	validator, err := idtoken.NewValidator(&idtoken.ValidatorOptions{
		Client: &http.Client{Timeout: 5 * time.Second, Transport: certTransport{base: http.DefaultTransport}},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(cfg.GoogleClientIDs))
	for _, id := range cfg.GoogleClientIDs {
		ids[id] = true
	}
	return &Google{validator: validator, clientIDs: ids, hmacKey: []byte(cfg.GoogleSubjectHMACKey), now: now}, nil
}

func invalidGoogleToken() error {
	return &domain.Error{Kind: domain.Unauthorized, Code: "INVALID_GOOGLE_TOKEN", Message: "Invalid Google ID token."}
}

func (g *Google) Verify(ctx context.Context, raw string) (domain.GoogleIdentity, error) {
	// These untrusted claims only reject malformed/ineligible tokens early.
	// Identity is used only after the Google library verifies the signature.
	claims := &jwt.RegisteredClaims{}
	token, _, err := jwt.NewParser().ParseUnverified(raw, claims)
	if err != nil || token.Method.Alg() != "RS256" || len(claims.Audience) != 1 || !g.clientIDs[claims.Audience[0]] ||
		(claims.Issuer != "https://accounts.google.com" && claims.Issuer != "accounts.google.com") ||
		claims.Subject == "" || claims.ExpiresAt == nil || !g.now().Before(claims.ExpiresAt.Time) ||
		claims.IssuedAt == nil || claims.IssuedAt.After(g.now()) {
		return domain.GoogleIdentity{}, invalidGoogleToken()
	}
	if _, err := idtoken.ParsePayload(raw); err != nil {
		return domain.GoogleIdentity{}, invalidGoogleToken()
	}
	payload, err := g.validator.Validate(ctx, raw, claims.Audience[0])
	if err != nil {
		var syntax *json.SyntaxError
		var shape *json.UnmarshalTypeError
		if errors.Is(err, errGoogleUnavailable) || errors.As(err, &syntax) || errors.As(err, &shape) {
			return domain.GoogleIdentity{}, errGoogleUnavailable
		}
		return domain.GoogleIdentity{}, invalidGoogleToken()
	}
	email, ok := payload.Claims["email"].(string)
	verified, validVerified := payload.Claims["email_verified"].(bool)
	hd, validHD := payload.Claims["hd"].(string)
	email = strings.ToLower(email)
	address, parseErr := mail.ParseAddress(email)
	if !ok || !validVerified || !verified || !validHD || hd != "hcmut.edu.vn" || parseErr != nil || address.Address != email ||
		strings.Count(email, "@") != 1 || !strings.HasSuffix(email, "@hcmut.edu.vn") || strings.ContainsAny(email, " \t\r\n") {
		return domain.GoogleIdentity{}, domain.AccountForbidden()
	}
	mac := hmac.New(sha256.New, g.hmacKey)
	_, _ = mac.Write([]byte(payload.Subject))
	return domain.GoogleIdentity{SubjectHash: hex.EncodeToString(mac.Sum(nil)), Email: email, IssuedAt: claims.IssuedAt.Time}, nil
}

type certTransport struct{ base http.RoundTripper }

func (t certTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := t.base.RoundTrip(request)
	if err != nil {
		return nil, errGoogleUnavailable
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, errGoogleUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	_ = response.Body.Close()
	var keys struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err != nil || len(body) > 1<<20 || json.Unmarshal(body, &keys) != nil || len(keys.Keys) == 0 {
		return nil, errGoogleUnavailable
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	return response, nil
}
