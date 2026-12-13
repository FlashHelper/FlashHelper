// Command migrate verifies and applies the embedded PostgreSQL migrations.
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/signal"
	"time"

	"FlashHelper/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute() error {
	timeout := flag.Duration("timeout", 2*time.Minute, "connection and migration deadline")
	flag.Parse()
	if flag.NArg() != 1 || (flag.Arg(0) != "up" && flag.Arg(0) != "status") {
		return fmt.Errorf("usage: migrate [-timeout 2m] up|status")
	}
	_ = godotenv.Load()
	dsn, err := databaseURL()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		// pgx connection errors can include a DSN. Do not echo credentials.
		return fmt.Errorf("connect migration database failed; check connection settings and database availability")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = conn.Close(cleanup)
	}()
	statuses, err := migrations.Run(ctx, conn, flag.Arg(0) == "up")
	if err != nil {
		return err
	}
	for _, item := range statuses {
		state := "pending"
		if item.Applied {
			state = "applied"
		}
		fmt.Printf("%s %s\n", state, item.Name)
	}
	return nil
}

func databaseURL() (string, error) {
	if dsn := os.Getenv("MIGRATION_DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	// Local Compose may use DB_*; deployments should supply a dedicated migration
	// role via MIGRATION_DATABASE_URL (including the required TLS settings).
	for _, key := range []string{"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME"} {
		if os.Getenv(key) == "" {
			return "", fmt.Errorf("set MIGRATION_DATABASE_URL or all DB_* connection variables; missing %s", key)
		}
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(os.Getenv("DB_USER"), os.Getenv("DB_PASSWORD")),
		Host:   net.JoinHostPort(os.Getenv("DB_HOST"), os.Getenv("DB_PORT")),
		Path:   "/" + os.Getenv("DB_NAME"),
	}
	if mode := os.Getenv("DB_SSLMODE"); mode != "" {
		query := u.Query()
		query.Set("sslmode", mode)
		u.RawQuery = query.Encode()
	}
	return u.String(), nil
}
