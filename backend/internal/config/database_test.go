package config

import (
	"net/url"
	"testing"
)

func TestCLIDatabaseURL(t *testing.T) {
	t.Setenv("CATALOG_DATABASE_URL", "")
	for key, value := range map[string]string{"DB_HOST": "::1", "DB_PORT": "5432", "DB_USER": "user@campus", "DB_PASSWORD": "p@:/?#% word", "DB_NAME": "test", "DB_SSLMODE": "require"} {
		t.Setenv(key, value)
	}
	dsn, err := DatabaseURL("CATALOG_DATABASE_URL")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	if u.Host != "[::1]:5432" || u.User.Username() != "user@campus" || password != "p@:/?#% word" || u.Query().Get("sslmode") != "require" {
		t.Fatal("connection values did not round trip")
	}
	t.Setenv("CATALOG_DATABASE_URL", "postgres://operator/test")
	if dsn, err := DatabaseURL("CATALOG_DATABASE_URL"); err != nil || dsn != "postgres://operator/test" {
		t.Fatal("operator URL not preferred")
	}
	t.Setenv("CATALOG_DATABASE_URL", "")
	t.Setenv("DB_PASSWORD", "")
	if _, err := DatabaseURL("CATALOG_DATABASE_URL"); err == nil {
		t.Fatal("missing credentials accepted")
	}
}
