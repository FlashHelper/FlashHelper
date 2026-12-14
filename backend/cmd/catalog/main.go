// Command catalog explicitly imports an approved location catalog, separately
// from schema migrations and application startup.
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
	"FlashHelper/internal/domain"
	"FlashHelper/internal/infra/postgres"
	"FlashHelper/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute() error {
	file := flag.String("file", "data/locations.json", "approved catalog JSON file")
	timeout := flag.Duration("timeout", 2*time.Minute, "import deadline")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("usage: catalog [-file data/locations.json] [-timeout 2m]")
	}
	f, err := os.Open(*file)
	if err != nil {
		return fmt.Errorf("open catalog: %w", err)
	}
	defer f.Close()
	locations, err := decodeCatalog(f)
	if err != nil {
		return err
	}
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .env: invalid or unreadable configuration")
	}
	dsn, err := config.DatabaseURL("CATALOG_DATABASE_URL")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("configure catalog database failed; check connection settings")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("connect catalog database failed; check connection settings and database availability")
	}
	service := usecase.NewCatalog(postgres.NewTransactions(pool), time.Now)
	if err := service.Import(ctx, locations); err != nil {
		// Database errors can include private row values or connection details.
		return fmt.Errorf("catalog import failed; transaction rolled back; verify migrations, catalog and database permissions")
	}
	fmt.Printf("Imported %d catalog entries. Existing codes retain their IDs.\n", len(locations))
	return nil
}

func decodeCatalog(reader io.Reader) ([]domain.Location, error) {
	var document struct {
		Locations []struct {
			Code      *string  `json:"code"`
			Campus    *string  `json:"campus"`
			Name      *string  `json:"name"`
			Latitude  *float64 `json:"latitude"`
			Longitude *float64 `json:"longitude"`
			Active    *bool    `json:"active"`
		} `json:"locations"`
	}
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("invalid catalog JSON: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("catalog must contain one JSON document")
	}
	if len(document.Locations) == 0 {
		return nil, fmt.Errorf("catalog must contain at least one location")
	}
	result := make([]domain.Location, 0, len(document.Locations))
	codes := map[string]bool{}
	for i, item := range document.Locations {
		if item.Code == nil || item.Campus == nil || item.Name == nil || item.Latitude == nil || item.Longitude == nil || item.Active == nil {
			return nil, fmt.Errorf("catalog entry %d requires code, campus, name, latitude, longitude and active", i+1)
		}
		location := domain.Location{Code: *item.Code, Campus: *item.Campus, Name: *item.Name,
			Position: domain.Point{Latitude: *item.Latitude, Longitude: *item.Longitude}, Active: *item.Active}
		if err := location.Validate(); err != nil {
			return nil, fmt.Errorf("catalog entry %d: %w", i+1, err)
		}
		if codes[location.Code] {
			return nil, fmt.Errorf("catalog entry %d has a duplicate code", i+1)
		}
		codes[location.Code] = true
		result = append(result, location)
	}
	return result, nil
}
