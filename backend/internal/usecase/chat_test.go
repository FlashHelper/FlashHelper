package usecase

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type chatMemory struct {
	mu             sync.Mutex
	m              *requestMemory
	messages       map[requestKey]domain.Message
	sequence       int64
	fail           string
	lookups, lists int
	scope          domain.MessageScope
}

func (q *chatMemory) WithinTransaction(ctx context.Context, fn func(Repositories) error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	before, sequence := maps.Clone(q.messages), q.sequence
	err := q.m.WithinTransaction(ctx, func(repos Repositories) error { repos.Messages = q; return fn(repos) })
	if err != nil {
		q.messages, q.sequence = before, sequence
	}
	return err
}
func (q *chatMemory) FindByKey(_ context.Context, actor int64, key string) (domain.Message, bool, error) {
	q.lookups++
	m, found := q.messages[requestKey{actor, key}]
	if q.fail == "lookup" || (found && q.fail == "read_after_insert") {
		return domain.Message{}, false, errors.New("message lookup failed")
	}
	if found {
		m.Sender = domain.PublicUser{ID: m.SenderID, DisplayName: q.m.actors[m.SenderID].DisplayName()}
	}
	return m, found, nil
}
func (q *chatMemory) Insert(_ context.Context, assignment, actor int64, key, hash, text string, now time.Time) (int64, error) {
	q.sequence++
	m := domain.Message{ID: q.sequence, AssignmentID: assignment, RequestID: q.m.assignments[assignment].RequestID, SenderID: actor, Text: text, InputHash: hash, CreatedAt: now}
	q.messages[requestKey{actor, key}] = m
	if q.fail == "insert" {
		return 0, errors.New("message insert failed")
	}
	return m.ID, nil
}
func (q *chatMemory) List(_ context.Context, scope domain.MessageScope, page domain.Page) (domain.MessageList, error) {
	q.lists++
	q.scope = scope
	if q.fail == "list" {
		return domain.MessageList{}, errors.New("message list failed")
	}
	var rows []domain.Message
	for _, m := range q.messages {
		if a, found := q.m.assignments[m.AssignmentID]; found && a.ChatExpired(scope.Now) {
			continue
		}
		if m.RequestID == scope.RequestID && (scope.AssignmentID == nil || m.AssignmentID == *scope.AssignmentID) {
			m.Sender = domain.PublicUser{ID: m.SenderID, DisplayName: q.m.actors[m.SenderID].DisplayName()}
			rows = append(rows, m)
		}
	}
	slices.SortFunc(rows, func(a, b domain.Message) int {
		if !a.CreatedAt.Equal(b.CreatedAt) {
			if a.CreatedAt.After(b.CreatedAt) {
				return -1
			}
			return 1
		}
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})
	start := min(page.Offset, len(rows))
	end := min(start+page.Limit, len(rows))
	return domain.MessageList{Total: len(rows), Items: append([]domain.Message(nil), rows[start:end]...)}, nil
}
func newChatTest(t *testing.T) (*Chat, *Lifecycle, *chatMemory, int64, *time.Time) {
	t.Helper()
	life, m, id, now := newLifecycleTest(t)
	if _, err := life.Act(context.Background(), domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	q := &chatMemory{m: m, messages: map[requestKey]domain.Message{}}
	return NewChat(NewLifecycle(m, q, func() time.Time { return *now })), life, q, id, now
}

func TestChatSendReplayAndNotificationPrivacy(t *testing.T) {
	s, _, q, id, _ := newChatTest(t)
	ctx := context.Background()
	text := "  private text\r\nTo\u0300a H2  "
	m, err := s.Send(ctx, domain.Session{UserID: 1}, id, "message-key-000001", text)
	if err != nil || m.Sender.ID != 1 || m.Text != text || m.RequestID != id {
		t.Fatalf("send: %+v %v", m, err)
	}
	for range 2 {
		same, err := s.Send(ctx, domain.Session{UserID: 1}, id, "message-key-000001", text)
		if err != nil || same.ID != m.ID {
			t.Fatal("replay changed message", err)
		}
	}
	if len(q.messages) != 1 || len(q.m.events) != 2 {
		t.Fatal("replay duplicated message/notification")
	}
	for _, n := range q.m.events {
		if n.Type == "new_message" && (n.UserID != 2 || n.Body != "" || strings.Contains(n.Title, "private")) {
			t.Fatal("notification copied message text or notified wrong user")
		}
	}
	if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, "message-key-000001", strings.TrimSpace(text)); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("changed exact text replayed", err)
	}
	if other, err := s.Send(ctx, domain.Session{UserID: 2}, id, "message-key-000001", "Helper reply"); err != nil || other.ID == m.ID {
		t.Fatal("actor key scope was shared", err)
	}
	list, err := s.List(ctx, domain.Session{UserID: 1}, id, domain.Page{Limit: 1})
	if err != nil || list.Total != 2 || len(list.Items) != 1 || list.Items[0].SenderID != 2 || q.scope.AssignmentID != nil {
		t.Fatal("requester list ordering/scope incorrect", err)
	}
	list, err = s.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 1, Offset: 100})
	if err != nil || list.Total != 2 || len(list.Items) != 0 || q.scope.AssignmentID == nil {
		t.Fatal("helper page lost authorized total", err)
	}
}

func TestChatAssignmentBoundariesAndLostAccess(t *testing.T) {
	s, life, q, id, _ := newChatTest(t)
	ctx := context.Background()
	if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, "old-message-key-001", "Old requester secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Send(ctx, domain.Session{UserID: 2}, id, "old-helper-key-001", "Old helper secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []int64{1, 2} {
		if _, err := s.List(ctx, domain.Session{UserID: actor}, id, domain.Page{Limit: 20}); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
			t.Fatal("chat without a current/retained assignment was readable", err)
		}
	}
	if _, err := s.Send(ctx, domain.Session{UserID: 2}, id, "old-helper-key-001", "Old helper secret"); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("withdrawn helper replayed private data", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 3}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, "old-message-key-001", "Old requester secret"); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("key crossed assignment boundary", err)
	}
	if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, "new-message-key-001", "New assignment secret"); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, domain.Session{UserID: 3}, id, domain.Page{Limit: 20})
	if err != nil || list.Total != 1 || list.Items[0].Text != "New assignment secret" {
		t.Fatal("new helper read prior assignment", err)
	}
	list, err = s.List(ctx, domain.Session{UserID: 1}, id, domain.Page{Limit: 20})
	if err != nil || list.Total != 3 {
		t.Fatal("requester could not read all assignment history", err)
	}
	if _, err := s.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20}); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("old helper regained chat", err)
	}
	if len(q.messages) != 3 {
		t.Fatal("conflicted key created a message")
	}
}

func TestChatReadonlyReplayAndRetention(t *testing.T) {
	for _, status := range []string{"completed", "cancelled", "disputed"} {
		t.Run(status, func(t *testing.T) {
			s, life, q, id, now := newChatTest(t)
			ctx := context.Background()
			key := "message-key-000001"
			if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, key, "Retained secret"); err != nil {
				t.Fatal(err)
			}
			if status == "disputed" {
				for k, r := range q.m.requests {
					r.Status = "disputed"
					r.DisputedFromStatus = valuePtr("in_progress")
					q.m.requests[k] = r
				}
			} else {
				action := domain.CompleteRequest
				if status == "cancelled" {
					action = domain.CancelRequest
				}
				if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, action); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, "new-message-key-002", "New text"); errorCode(err) != "CHAT_READ_ONLY" {
				t.Fatal("readonly chat accepted new message", err)
			}
			if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, key, "Retained secret"); err != nil {
				t.Fatal("accessible read-only replay was blocked", err)
			}
			if status == "disputed" {
				return
			}
			closed := *now
			*now = closed.Add(domain.PrivateRequestLifetime - time.Nanosecond)
			if r, err := s.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20}); err != nil || r.Total != 1 {
				t.Fatal("chat expired early", err)
			}
			*now = closed.Add(domain.PrivateRequestLifetime)
			lookups, lists := q.lookups, q.lists
			if r, err := s.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20}); err != nil || r.Total != 0 || len(r.Items) != 0 {
				t.Fatal("late purge exposed chat", err)
			}
			if _, err := s.Send(ctx, domain.Session{UserID: 1}, id, key, "Retained secret"); errorCode(err) != "CHAT_EXPIRED" {
				t.Fatal("expired chat replayed", err)
			}
			if q.lookups != lookups || q.lists != lists || len(q.messages) != 1 {
				t.Fatal("retention depended on reading/purging stored message")
			}
		})
	}
}

func TestChatRollbackAndConcurrentReplay(t *testing.T) {
	for _, stage := range []string{"lookup", "insert", "read_after_insert", "notification", "commit"} {
		t.Run(stage, func(t *testing.T) {
			s, _, q, id, _ := newChatTest(t)
			if stage == "notification" || stage == "commit" {
				q.m.failAt = stage
			} else {
				q.fail = stage
			}
			if m, err := s.Send(context.Background(), domain.Session{UserID: 1}, id, "message-key-000001", "Never return uncommitted text"); err == nil || m.ID != 0 || m.Text != "" {
				t.Fatal("failed send leaked response")
			}
			if len(q.messages) != 0 || len(q.m.events) != 1 {
				t.Fatal("failed send partially committed")
			}
		})
	}
	s, _, q, id, _ := newChatTest(t)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	ids := make(chan int64, 12)
	for range 12 {
		wg.Go(func() {
			m, err := s.Send(context.Background(), domain.Session{UserID: 1}, id, "message-key-000001", "Once only")
			errs <- err
			ids <- m.ID
		})
	}
	wg.Wait()
	close(errs)
	close(ids)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var first int64
	for id := range ids {
		if first != 0 && first != id {
			t.Fatal("concurrent replay returned different message")
		}
		first = id
	}
	if len(q.messages) != 1 || len(q.m.events) != 2 {
		t.Fatal("concurrent replay duplicated effects")
	}
}

func TestChatSameHelperReacceptAndCrossRequestKeys(t *testing.T) {
	s, life, q, id, _ := newChatTest(t)
	ctx := context.Background()
	key := "helper-message-key1"
	if _, err := s.Send(ctx, domain.Session{UserID: 2}, id, key, "Old helper text"); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20}); err != nil || list.Total != 0 {
		t.Fatal("same helper reacceptance exposed its old assignment", err)
	}
	if _, err := s.Send(ctx, domain.Session{UserID: 2}, id, key, "Old helper text"); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("same helper replay crossed assignments", err)
	}
	for _, r := range q.m.requests {
		if r.ID == id {
			copy := r
			copy.ID = 99
			copy.Status = "open"
			copy.ClientKey = "second-request-key01"
			q.m.requests[requestKey{1, copy.ClientKey}] = copy
			break
		}
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, 99, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Send(ctx, domain.Session{UserID: 2}, 99, key, "Old helper text"); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("key replay crossed request IDs", err)
	}
	if len(q.messages) != 1 {
		t.Fatal("conflicted key created another message")
	}
}

func TestChatDisabledNotificationsDoNotBlockMessages(t *testing.T) {
	s, _, q, id, _ := newChatTest(t)
	actor := q.m.actors[2]
	actor.NotificationsEnabled = false
	q.m.actors[2] = actor
	if _, err := s.Send(context.Background(), domain.Session{UserID: 1}, id, "message-key-000001", "Message still persists"); err != nil || len(q.messages) != 1 || len(q.m.events) != 1 {
		t.Fatal("disabled notifications blocked or duplicated message", err)
	}
}
