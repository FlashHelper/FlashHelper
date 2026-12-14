package usecase

import (
	"context"
	"time"

	"FlashHelper/internal/domain"
)

type Catalog struct {
	transactions Transactor
	now          func() time.Time
}

func NewCatalog(transactions Transactor, now func() time.Time) *Catalog {
	return &Catalog{transactions: transactions, now: now}
}

func (s *Catalog) Import(ctx context.Context, locations []domain.Location) error {
	if len(locations) == 0 {
		return domain.InvalidProfile("Catalog must contain at least one location.")
	}
	codes := make(map[string]bool, len(locations))
	for _, location := range locations {
		if err := location.Validate(); err != nil {
			return err
		}
		if codes[location.Code] {
			return domain.InvalidProfile("Catalog contains duplicate codes.")
		}
		codes[location.Code] = true
	}
	return s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		if err := repos.Catalog.LockForImport(ctx); err != nil {
			return err
		}
		now := s.now().UTC()
		for _, location := range locations {
			if err := repos.Catalog.Upsert(ctx, location, now); err != nil {
				return err
			}
		}
		return repos.Catalog.ClearInactiveAvailability(ctx, now)
	})
}
