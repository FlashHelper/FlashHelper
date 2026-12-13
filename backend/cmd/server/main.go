package main

import (
	"context"
	"fmt"

	"github.com/rs/zerolog/log"

	"FlashHelper/internal/config"
	"FlashHelper/internal/infra"

	_ "FlashHelper/docs"
)

func main() {
	// Logger
	infra.InitZerolog()

	// Configuration
	cfg := config.LoadConfig()

	// Initialize application
	router, cleanup, err := InitializeServer(
		context.Background(),
		cfg,
	)
	if err != nil {
		log.Fatal().
			Err(err).
			Msg("failed to initialize server")
	}

	defer cleanup()

	// Start HTTP server
	addr := fmt.Sprintf(":%s", cfg.AppPort)

	log.Info().
		Str("addr", addr).
		Msg("server started")

	if err := router.Run(addr); err != nil {
		log.Fatal().
			Err(err).
			Msg("server stopped")
	}
}
