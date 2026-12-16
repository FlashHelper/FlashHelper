// Command maintain runs bounded retention batches under an internal DB service role.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/infra/postgres"
	"FlashHelper/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func options(args []string) (int, time.Duration, error) {
	flags := flag.NewFlagSet("maintain", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	batch := flags.Int("batch-size", 100, "maximum user/request candidates per batch")
	timeout := flags.Duration("timeout", time.Minute, "batch deadline")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *batch < 1 || *batch > 1000 || *timeout <= 0 {
		return 0, 0, fmt.Errorf("usage: maintain [-batch-size 1..1000] [-timeout 1m]")
	}
	return *batch, *timeout, nil
}

func execute(args []string, out io.Writer) error {
	batch, timeout, err := options(args)
	if err != nil {
		return err
	}
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .env: invalid or unreadable configuration")
	}
	dsn, err := config.DatabaseURL("MAINTENANCE_DATABASE_URL")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("configure maintenance database failed")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("connect maintenance database failed")
	}
	stats, runErr := usecase.NewMaintenance(postgres.NewTransactions(pool), time.Now).Run(ctx, batch)
	// Output only aggregate counts; previously committed per-resource batches
	// remain visible even if a later resource fails and is rolled back.
	result := struct {
		Locations      int  `json:"locations"`
		SubjectHMACs   int  `json:"subject_hmacs"`
		Messages       int  `json:"messages"`
		Assignments    int  `json:"assignments"`
		RequestDetails int  `json:"request_details"`
		Evidence       int  `json:"evidence"`
		Failed         bool `json:"failed"`
	}{stats.Locations, stats.SubjectHMACs, stats.Messages, stats.Assignments, stats.RequestDetails, stats.Evidence, runErr != nil}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return fmt.Errorf("write maintenance counters failed")
	}
	if runErr != nil {
		return fmt.Errorf("maintenance batch failed; completed resources remain committed; the failed resource was rolled back")
	}
	return nil
}

func main() {
	if err := execute(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
