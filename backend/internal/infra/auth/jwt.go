package auth

import (
	"strconv"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"github.com/golang-jwt/jwt/v5"
)

type Tokens struct {
	key              []byte
	issuer, audience string
	now              func() time.Time
}

type accessClaims struct {
	Version *int64 `json:"token_version"`
	jwt.RegisteredClaims
}

func NewTokens(cfg *config.Config, now func() time.Time) *Tokens {
	return &Tokens{key: []byte(cfg.JWTSecret), issuer: cfg.JWTIssuer, audience: cfg.JWTAudience, now: now}
}

func (t *Tokens) Issue(session domain.Session) (string, error) {
	now := t.now().UTC()
	claims := accessClaims{Version: &session.TokenVersion, RegisteredClaims: jwt.RegisteredClaims{
		Issuer: t.issuer, Audience: jwt.ClaimStrings{t.audience}, Subject: strconv.FormatInt(session.UserID, 10),
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
}

func (t *Tokens) Verify(raw string) (domain.Session, error) {
	claims := &accessClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(_ *jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(t.issuer), jwt.WithAudience(t.audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(t.now))
	if err != nil || claims.Version == nil || *claims.Version < 0 || *claims.Version > 2147483647 || claims.IssuedAt == nil ||
		claims.ExpiresAt == nil || !claims.ExpiresAt.After(claims.IssuedAt.Time) {
		return domain.Session{}, domain.InvalidToken()
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id < 1 || id > domain.MaxID {
		return domain.Session{}, domain.InvalidToken()
	}
	return domain.Session{UserID: id, TokenVersion: *claims.Version}, nil
}
