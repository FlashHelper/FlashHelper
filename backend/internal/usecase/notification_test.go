package usecase

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type memoryNotifications struct {
	items  []domain.Notification
	failAt string
}

type notificationInboxMemory struct {
	authMemory
	items      []domain.Notification
	listResult domain.NotificationList
	listedUser int64
	listedPage domain.Page
	lockedIDs  []int64
	markCalls  int
	failAt     string
}

func (m *notificationInboxMemory) WithinTransaction(ctx context.Context, fn func(Repositories) error) error {
	before := slices.Clone(m.items)
	err := fn(Repositories{Users: m, NotificationInbox: m})
	if err == nil && m.failAt == "commit" {
		err = errors.New("commit failed")
	}
	if err != nil {
		m.items = before
	}
	return err
}

func (m *notificationInboxMemory) LockByID(ctx context.Context, id int64) (domain.AuthUser, error) {
	if m.failAt == "user" {
		return domain.AuthUser{}, errors.New("user lookup failed")
	}
	return m.authMemory.LockByID(ctx, id)
}

func (m *notificationInboxMemory) List(_ context.Context, userID int64, page domain.Page) (domain.NotificationList, error) {
	m.listedUser, m.listedPage = userID, page
	if m.failAt == "list" {
		return domain.NotificationList{}, errors.New("list failed")
	}
	return m.listResult, nil
}

func (m *notificationInboxMemory) LockOwners(_ context.Context, ids []int64) (map[int64]int64, error) {
	m.lockedIDs = slices.Clone(ids)
	if m.failAt == "owners" {
		return nil, errors.New("owner lookup failed")
	}
	owners := make(map[int64]int64)
	for _, n := range m.items {
		if slices.Contains(ids, n.ID) {
			owners[n.ID] = n.UserID
		}
	}
	return owners, nil
}

func (m *notificationInboxMemory) MarkRead(_ context.Context, userID int64, ids []int64, now time.Time) error {
	m.markCalls++
	for i := range m.items {
		n := &m.items[i]
		if n.UserID == userID && slices.Contains(ids, n.ID) && n.ReadAt == nil {
			n.ReadAt = &now
		}
	}
	if m.failAt == "update" {
		return errors.New("update failed")
	}
	return nil
}

func newNotificationInboxTest() (*Notifications, *notificationInboxMemory, *time.Time) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.FixedZone("local", 7*60*60))
	m := &notificationInboxMemory{
		authMemory: authMemory{user: domain.AuthUser{ID: 1, Status: "active"}},
		items:      []domain.Notification{{ID: 1, UserID: 1}, {ID: 2, UserID: 2}, {ID: 3, UserID: 1}},
	}
	return NewNotifications(m, func() time.Time { return now }), m, &now
}

func TestNotificationsListUsesSessionAndPreservesHistory(t *testing.T) {
	s, m, _ := newNotificationInboxTest()
	m.user.NotificationsEnabled = false
	m.listResult = domain.NotificationList{Items: []domain.Notification{{ID: 3, UserID: 1}}, Total: 12, UnreadCount: 9}
	page := domain.Page{Limit: 1, Offset: 4}
	result, err := s.List(context.Background(), domain.Session{UserID: 1}, page)
	if err != nil || m.listedUser != 1 || m.listedPage != page || result.Total != 12 || result.UnreadCount != 9 || len(result.Items) != 1 {
		t.Fatalf("inbox with notifications disabled: %+v %v", result, err)
	}
}

func TestNotificationsMarkReadChecksWholeBatchAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	for _, ids := range [][]int64{{1, 2}, {2, 1}, {1, 999}, {999}} {
		s, m, _ := newNotificationInboxTest()
		if err := s.MarkRead(ctx, domain.Session{UserID: 1}, ids); errorCode(err) != "NOTIFICATION_FORBIDDEN" || m.markCalls != 0 || m.items[0].ReadAt != nil {
			t.Fatalf("unauthorized batch %v partially updated: %v", ids, err)
		}
	}
	s, m, now := newNotificationInboxTest()
	if err := s.MarkRead(ctx, domain.Session{UserID: 1}, []int64{3, 1, 3}); err != nil || !slices.Equal(m.lockedIDs, []int64{3, 1}) {
		t.Fatal("valid duplicate IDs failed", err)
	}
	stamp := *m.items[0].ReadAt
	if !stamp.Equal(*now) || stamp.Location() != time.UTC || m.items[1].ReadAt != nil || m.items[2].ReadAt == nil {
		t.Fatal("incorrect timestamp or recipient")
	}
	*now = now.Add(time.Hour)
	if err := s.MarkRead(ctx, domain.Session{UserID: 1}, []int64{1, 3}); err != nil || !m.items[0].ReadAt.Equal(stamp) || !m.items[2].ReadAt.Equal(stamp) {
		t.Fatal("repeated read changed timestamp", err)
	}
	if err := s.MarkRead(ctx, domain.Session{UserID: 1}, []int64{}); err != nil || m.markCalls != 2 {
		t.Fatal("empty array must be a no-op", err)
	}
}

func TestNotificationsSessionAndInputGuards(t *testing.T) {
	for _, action := range []string{"list", "read", "empty_read"} {
		for _, status := range []string{"revoked", "suspended", "deleted", "wrong_user"} {
			t.Run(action+"_"+status, func(t *testing.T) {
				s, m, _ := newNotificationInboxTest()
				want := "ACCOUNT_FORBIDDEN"
				switch status {
				case "revoked":
					m.user.TokenVersion++
					want = "UNAUTHORIZED"
				case "wrong_user":
					m.user.ID = 2
					want = "UNAUTHORIZED"
				default:
					m.user.Status = status
				}
				var err error
				switch action {
				case "list":
					_, err = s.List(context.Background(), domain.Session{UserID: 1}, domain.Page{Limit: 20})
				case "read":
					err = s.MarkRead(context.Background(), domain.Session{UserID: 1}, []int64{1})
				default:
					err = s.MarkRead(context.Background(), domain.Session{UserID: 1}, nil)
				}
				if status == "suspended" {
					if err != nil {
						t.Fatal("suspension prevented access to notification history", err)
					}
					return
				}
				if errorCode(err) != want || m.markCalls != 0 || m.listedUser != 0 || len(m.lockedIDs) != 0 {
					t.Fatalf("session guard failed: %v", err)
				}
			})
		}
	}
	s, m, _ := newNotificationInboxTest()
	if _, err := s.List(context.Background(), domain.Session{UserID: 1}, domain.Page{Limit: 101}); err == nil || m.listedUser != 0 {
		t.Fatal("invalid page reached inbox")
	}
	if err := s.MarkRead(context.Background(), domain.Session{UserID: 1}, []int64{0}); err == nil || m.markCalls != 0 {
		t.Fatal("invalid IDs reached inbox")
	}
}

func TestNotificationsFailuresRollBackAndDoNotReturnResults(t *testing.T) {
	for _, stage := range []string{"user", "owners", "update", "commit"} {
		s, m, _ := newNotificationInboxTest()
		m.failAt = stage
		if err := s.MarkRead(context.Background(), domain.Session{UserID: 1}, []int64{1, 3}); err == nil || m.items[0].ReadAt != nil || m.items[2].ReadAt != nil {
			t.Fatalf("%s failure partially committed: %v", stage, err)
		}
	}
	for _, stage := range []string{"user", "list", "commit"} {
		s, m, _ := newNotificationInboxTest()
		m.failAt = stage
		m.listResult = domain.NotificationList{Items: m.items, Total: len(m.items)}
		result, err := s.List(context.Background(), domain.Session{UserID: 1}, domain.Page{Limit: 20})
		if err == nil || len(result.Items) != 0 || result.Total != 0 {
			t.Fatalf("%s failure returned data: %+v %v", stage, result, err)
		}
	}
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
