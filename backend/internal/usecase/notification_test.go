package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type memoryNotifications struct {
	items  []domain.Notification
	failAt string
}

func (m *memoryNotifications) Create(_ context.Context, n domain.Notification) (bool, error) {
	if n.EventKey == m.failAt {
		return false, errors.New("write failed")
	}
	for _, item := range m.items {
		if item.UserID == n.UserID && item.EventKey == n.EventKey {
			return false, nil
		}
	}
	m.items = append(m.items, n)
	return true, nil
}

func (m *memoryNotifications) WithinTransaction(_ context.Context, fn func(Repositories) error) error {
	before := append([]domain.Notification(nil), m.items...)
	if err := fn(Repositories{Notifications: m}); err != nil {
		m.items = before
		return err
	}
	return nil
}

func TestPublishNotifications(t *testing.T) {
	store := &memoryNotifications{}
	fixed := time.Date(2026, 12, 13, 12, 0, 0, 0, time.FixedZone("local", 7*60*60))
	service := NewNotifications(store, func() time.Time { return fixed })
	first := domain.Notification{UserID: 1, Type: "new_message", Title: "New message", EventKey: "message:1"}
	count, err := service.Publish(context.Background(), []domain.Notification{first, first})
	if err != nil || count != 1 || len(store.items) != 1 {
		t.Fatalf("publish/replay: count=%d err=%v", count, err)
	}
	if !store.items[0].CreatedAt.Equal(fixed) || store.items[0].CreatedAt.Location() != time.UTC {
		t.Fatal("notification timestamp must use injected clock in UTC")
	}
	store.failAt = "message:3"
	second, third := first, first
	second.EventKey, third.EventKey = "message:2", "message:3"
	count, err = service.Publish(context.Background(), []domain.Notification{second, third})
	if err == nil || count != 0 || len(store.items) != 1 {
		t.Fatal("failed batch was partially committed")
	}
	third.Type = "unknown"
	if _, err := service.Publish(context.Background(), []domain.Notification{second, third}); err == nil || len(store.items) != 1 {
		t.Fatal("invalid batch must not write notifications")
	}
}
