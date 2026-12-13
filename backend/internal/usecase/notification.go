package usecase

import (
	"context"
	"time"

	"FlashHelper/internal/domain"
)

type Notifications struct {
	transactions Transactor
	now          func() time.Time
}

func NewNotifications(transactions Transactor, now func() time.Time) *Notifications {
	return &Notifications{transactions: transactions, now: now}
}

// Publish commits the entire batch or returns an error without a partial result.
func (s *Notifications) Publish(ctx context.Context, items []domain.Notification) (int, error) {
	var count int
	err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		var err error
		count, err = s.Write(ctx, repos.Notifications, items)
		return err
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

// Write joins an existing business transaction, e.g. request creation and its notifications.
// The caller must propagate errors so the owning transaction rolls back.
func (s *Notifications) Write(ctx context.Context, writer NotificationWriter, items []domain.Notification) (int, error) {
	for _, item := range items {
		if err := item.Validate(); err != nil {
			return 0, err
		}
	}
	now := s.now().UTC()
	count := 0
	for _, item := range items {
		item.CreatedAt = now
		created, err := writer.Create(ctx, item)
		if err != nil {
			return 0, err
		}
		if created {
			count++
		}
	}
	return count, nil
}
