package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppPort              string
	DBHost               string
	DBPort               string
	DBUser               string
	DBPassword           string
	DBName               string
	JWTSecret            string
	DBSSLMode            string
	CORSOrigins          []string
	GoogleClientIDs      []string
	GoogleSubjectHMACKey string
	JWTIssuer            string
	JWTAudience          string
	TrustedProxies       []string
	SentryDSN            string
}

func LoadConfig() (*Config, error) {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read .env: invalid or unreadable configuration")
	}

	cfg := &Config{
		AppPort:              getEnv("APP_PORT", "8080"),
		DBHost:               os.Getenv("DB_HOST"),
		DBPort:               getEnv("DB_PORT", "5432"),
		DBUser:               os.Getenv("DB_USER"),
		DBPassword:           os.Getenv("DB_PASSWORD"),
		DBName:               os.Getenv("DB_NAME"),
		JWTSecret:            os.Getenv("JWT_SECRET_KEY"),
		DBSSLMode:            os.Getenv("DB_SSLMODE"),
		GoogleClientIDs:      splitList(os.Getenv("GOOGLE_CLIENT_IDS")),
		GoogleSubjectHMACKey: os.Getenv("GOOGLE_SUBJECT_HMAC_KEY"),
		JWTIssuer:            os.Getenv("JWT_ISSUER"),
		JWTAudience:          os.Getenv("JWT_AUDIENCE"),
		TrustedProxies:       splitList(os.Getenv("TRUSTED_PROXIES")),
		SentryDSN:            strings.TrimSpace(os.Getenv("SENTRY_DSN")),
	}
	if origins := os.Getenv("CORS_ORIGINS"); strings.TrimSpace(origins) != "" {
		for _, origin := range strings.Split(origins, ",") {
			cfg.CORSOrigins = append(cfg.CORSOrigins, strings.TrimSpace(origin))
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (cfg *Config) Validate() error {
	for _, field := range []struct{ name, value string }{
		{"DB_HOST", cfg.DBHost}, {"DB_USER", cfg.DBUser},
		{"DB_PASSWORD", cfg.DBPassword}, {"DB_NAME", cfg.DBName},
	} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("%s is required", field.name)
		}
	}
	for _, field := range []struct{ name, value string }{{"APP_PORT", cfg.AppPort}, {"DB_PORT", cfg.DBPort}} {
		port, err := strconv.Atoi(field.value)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("%s must be a port between 1 and 65535", field.name)
		}
	}
	if len(cfg.JWTSecret) < 32 || strings.HasPrefix(cfg.JWTSecret, "replace-") || cfg.JWTSecret == "flashhelper-local-development-secret-change-before-deploying" {
		return fmt.Errorf("JWT_SECRET_KEY must be a private secret of at least 32 bytes")
	}
	if len(cfg.GoogleSubjectHMACKey) < 32 || strings.HasPrefix(cfg.GoogleSubjectHMACKey, "replace-") || cfg.GoogleSubjectHMACKey == cfg.JWTSecret {
		return fmt.Errorf("GOOGLE_SUBJECT_HMAC_KEY must be a private secret of at least 32 bytes, distinct from JWT_SECRET_KEY")
	}
	if strings.TrimSpace(cfg.JWTIssuer) == "" || strings.TrimSpace(cfg.JWTAudience) == "" {
		return fmt.Errorf("JWT_ISSUER and JWT_AUDIENCE are required")
	}
	if len(cfg.GoogleClientIDs) == 0 {
		return fmt.Errorf("GOOGLE_CLIENT_IDS is required")
	}
	for _, id := range cfg.GoogleClientIDs {
		if !strings.HasSuffix(id, ".apps.googleusercontent.com") || strings.ContainsAny(id, " \t\r\n") || strings.HasPrefix(id, "replace-") {
			return fmt.Errorf("GOOGLE_CLIENT_IDS must contain registered Google OAuth client IDs")
		}
	}
	for _, proxy := range cfg.TrustedProxies {
		if net.ParseIP(proxy) == nil {
			_, network, err := net.ParseCIDR(proxy)
			if err != nil {
				return fmt.Errorf("TRUSTED_PROXIES must contain IP addresses or CIDRs")
			}
			ones, _ := network.Mask.Size()
			if ones == 0 {
				return fmt.Errorf("TRUSTED_PROXIES must not trust every address")
			}
		}
	}
	switch cfg.DBSSLMode {
	case "disable", "require", "verify-ca", "verify-full":
	default:
		return fmt.Errorf("DB_SSLMODE must be disable, require, verify-ca or verify-full")
	}
	for _, origin := range cfg.CORSOrigins {
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || strings.Contains(origin, "*") {
			return fmt.Errorf("CORS_ORIGINS must contain explicit http(s) origins without paths or wildcards")
		}
	}
	return nil
}

func splitList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func getEnv(key, fallback string) string {
	value, exists := os.LookupEnv(key)
	if exists && value != "" {
		return value
	}

	return fallback
}
