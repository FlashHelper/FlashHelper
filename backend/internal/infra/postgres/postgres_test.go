package postgres

import (
	"testing"

	"FlashHelper/internal/config"
)

func TestConnectionSettingsPreserveSpecialCharacters(t *testing.T) {
	cfg := &config.Config{DBHost: "::1", DBPort: "5432", DBUser: "user@campus", DBPassword: "p@:/'?#% word",
		DBName: "database name", DBSSLMode: "verify-full"}
	parsed, err := parsePoolConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	conn := parsed.ConnConfig
	if conn.Host != cfg.DBHost || conn.User != cfg.DBUser || conn.Password != cfg.DBPassword || conn.Database != cfg.DBName {
		t.Fatal("connection settings changed while encoding DSN")
	}
	if conn.TLSConfig == nil || conn.TLSConfig.InsecureSkipVerify || len(conn.Fallbacks) != 0 {
		t.Fatal("verify-full must retain certificate verification without plaintext fallback")
	}
}
