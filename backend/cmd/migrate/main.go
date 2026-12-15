// Command migrate verifies and applies the embedded PostgreSQL migrations.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"FlashHelper/internal/config"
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
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("read .env: invalid or unreadable configuration")
	}
	return config.DatabaseURL("MIGRATION_DATABASE_URL")
}
