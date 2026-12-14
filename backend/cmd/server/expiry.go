package main

import (
	"context"
	"time"

	"github.com/rs/zerolog/log"
)

type requestExpirer interface {
	ExpireDue(context.Context, int) (int, error)
}

func startExpiryWorker(parent context.Context, service requestExpirer, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			batch, stop := context.WithTimeout(ctx, 20*time.Second)
			count, err := service.ExpireDue(batch, 100)
			stop()
			if err != nil {
				if ctx.Err() == nil {
					log.Error().Msg("request expiry batch failed")
				}
			} else if count > 0 {
				log.Info().Int("expired_requests", count).Msg("request expiry batch completed")
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}
