package postgres

import (
	"context"
	"fmt"
	"net"
	"net/url"

	"github.com/jackc/pgx/v5/pgxpool"

	"FlashHelper/internal/config"
)

func NewDB(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, func(), error) {
	poolConfig, err := parsePoolConfig(cfg)
	if err != nil {
		return nil, nil, err
	}

	poolConfig.MinConns = 2
	poolConfig.MaxConns = 10

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("create PostgreSQL pool failed; check DB_* settings")
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("connect PostgreSQL failed; check DB_* settings and database availability")
	}

	cleanup := func() { pool.Close() }

	return pool, cleanup, nil
}

func parsePoolConfig(cfg *config.Config) (*pgxpool.Config, error) {
	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.DBUser, cfg.DBPassword),
		Host:     net.JoinHostPort(cfg.DBHost, cfg.DBPort),
		Path:     "/" + cfg.DBName,
		RawQuery: url.Values{"sslmode": {cfg.DBSSLMode}}.Encode(),
	}
	poolConfig, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		// Parse errors can contain the DSN, including credentials.
		return nil, fmt.Errorf("parse PostgreSQL configuration failed; check DB_* settings")
	}
	return poolConfig, nil
}
