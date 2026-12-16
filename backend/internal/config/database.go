package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
)

// DatabaseURL configures operator CLIs independently from OAuth/JWT settings.
func DatabaseURL(variable string) (string, error) {
	if dsn := os.Getenv(variable); dsn != "" {
		return dsn, nil
	}
	for _, key := range []string{"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME"} {
		if os.Getenv(key) == "" {
			return "", fmt.Errorf("set %s or all DB_* connection variables; missing %s", variable, key)
		}
	}
	u := &url.URL{Scheme: "postgres", User: url.UserPassword(os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")),
		Host: net.JoinHostPort(os.Getenv("DB_HOST"), os.Getenv("DB_PORT")), Path: "/" + os.Getenv("DB_NAME")}
	if mode := os.Getenv("DB_SSLMODE"); mode != "" {
		query := u.Query()
		query.Set("sslmode", mode)
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}
