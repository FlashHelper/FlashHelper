package config

import (
	"strings"
	"testing"
)

func validConfig() Config {
	return Config{AppPort: "8080", DBHost: "127.0.0.1", DBPort: "5432", DBUser: "test",
		DBPassword: "private", DBName: "test", DBSSLMode: "disable", JWTSecret: strings.Repeat("x", 32),
		GoogleClientIDs: []string{"test.apps.googleusercontent.com"}, GoogleSubjectHMACKey: strings.Repeat("h", 32),
		JWTIssuer: "flashhelper-test", JWTAudience: "flashhelper-mobile"}
}

func TestValidateConfiguration(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Config)
	}{
		{"missing host", func(c *Config) { c.DBHost = "" }},
		{"missing password", func(c *Config) { c.DBPassword = "" }},
		{"short secret", func(c *Config) { c.JWTSecret = "short" }},
		{"legacy default secret", func(c *Config) { c.JWTSecret = "flashhelper-local-development-secret-change-before-deploying" }},
		{"invalid app port", func(c *Config) { c.AppPort = "65536" }},
		{"invalid DB port", func(c *Config) { c.DBPort = "0" }},
		{"missing TLS mode", func(c *Config) { c.DBSSLMode = "" }},
		{"TLS fallback", func(c *Config) { c.DBSSLMode = "prefer" }},
		{"wildcard CORS", func(c *Config) { c.CORSOrigins = []string{"*"} }},
		{"CORS path", func(c *Config) { c.CORSOrigins = []string{"https://example.com/path"} }},
		{"CORS credentials", func(c *Config) { c.CORSOrigins = []string{"https://user:secret@example.com"} }},
		{"missing Google clients", func(c *Config) { c.GoogleClientIDs = nil }},
		{"invalid Google clients", func(c *Config) { c.GoogleClientIDs = []string{"invalid"} }},
		{"short HMAC key", func(c *Config) { c.GoogleSubjectHMACKey = "short" }},
		{"shared HMAC key", func(c *Config) { c.GoogleSubjectHMACKey = c.JWTSecret }},
		{"missing issuer", func(c *Config) { c.JWTIssuer = "" }},
		{"missing audience", func(c *Config) { c.JWTAudience = "" }},
		{"invalid proxy", func(c *Config) { c.TrustedProxies = []string{"host.example"} }},
		{"trust all proxies", func(c *Config) { c.TrustedProxies = []string{"0.0.0.0/0"} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := validConfig()
			test.change(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	cfg := validConfig()
	cfg.CORSOrigins = []string{"http://localhost:5173", "https://example.com"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigWithoutDotenv(t *testing.T) {
	t.Chdir(t.TempDir())
	for key, value := range map[string]string{
		"DB_HOST": "127.0.0.1", "DB_USER": "test", "DB_PASSWORD": "private", "DB_NAME": "test",
		"DB_PORT": "5432", "APP_PORT": "8080", "DB_SSLMODE": "disable",
		"JWT_SECRET_KEY": strings.Repeat("x", 32), "CORS_ORIGINS": "http://localhost:5173, https://example.com",
		"GOOGLE_CLIENT_IDS": "test.apps.googleusercontent.com", "GOOGLE_SUBJECT_HMAC_KEY": strings.Repeat("h", 32),
		"JWT_ISSUER": "flashhelper-test", "JWT_AUDIENCE": "flashhelper-mobile", "TRUSTED_PROXIES": "",
		"SENTRY_DSN": "  https://key@o0.ingest.sentry.io/1  ",
	} {
		t.Setenv(key, value)
	}
	cfg, err := LoadConfig()
	if err != nil || len(cfg.CORSOrigins) != 2 || cfg.CORSOrigins[1] != "https://example.com" || cfg.SentryDSN != "https://key@o0.ingest.sentry.io/1" {
		t.Fatalf("environment configuration: cfg=%v err=%v", cfg != nil, err)
	}
	t.Setenv("DB_PASSWORD", "")
	if _, err := LoadConfig(); err == nil || !strings.Contains(err.Error(), "DB_PASSWORD") {
		t.Fatalf("missing credential not rejected: %v", err)
	}
}
