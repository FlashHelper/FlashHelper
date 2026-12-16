package usecase

import (
	"context"
	"time"

	"FlashHelper/internal/domain"
)

// NotificationInbox operates only on adapters bound to the current transaction.
type NotificationInbox interface {
	List(context.Context, int64, domain.Page) (domain.NotificationList, error)
	LockOwners(context.Context, []int64) (map[int64]int64, error)
	MarkRead(context.Context, int64, []int64, time.Time) error
}

type Notifications struct {
	transactions Transactor
	now          func() time.Time
}

func NewNotifications(transactions Transactor, now func() time.Time) *Notifications {
	return &Notifications{transactions: transactions, now: now}
}

func (s *Notifications) List(ctx context.Context, session domain.Session, page domain.Page) (domain.NotificationList, error) {
	if err := page.Validate(); err != nil {
		return domain.NotificationList{}, err
	}
	var result domain.NotificationList
	err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		user, err := repos.Users.LockByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkSession(user, session); err != nil {
			return err
		}
		result, err = repos.NotificationInbox.List(ctx, user.ID, page)
		return err
	})
	if err != nil {
		return domain.NotificationList{}, err
	}
	return result, nil
}

func (s *Notifications) MarkRead(ctx context.Context, session domain.Session, ids []int64) error {
	if err := domain.ValidateNotificationIDs(ids); err != nil {
		return err
	}
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if !seen[id] {
			unique = append(unique, id)
			seen[id] = true
		}
	}
	return s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		user, err := repos.Users.LockByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkSession(user, session); err != nil {
			return err
		}
		if len(unique) == 0 {
			return nil
		}
		owners, err := repos.NotificationInbox.LockOwners(ctx, unique)
		if err != nil {
			return err
		}
		for _, id := range unique {
			owner, found := owners[id]
			if !found || owner != user.ID {
				return &domain.Error{Kind: domain.Forbidden, Code: "NOTIFICATION_FORBIDDEN", Message: "Every notification must belong to the current user."}
			}
		}
		return repos.NotificationInbox.MarkRead(ctx, user.ID, unique, s.now().UTC())
	})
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
