package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
)

func TestIntegrationChatConcurrentReplayAndAtomicNotification(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	chat := usecase.NewChat(life)
	text := "  Private chat\r\nTo\u0300a H2  "
	key := "message-key-000001"
	results := make(chan domain.Message, 12)
	failures := make(chan error, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			m, err := chat.Send(ctx, domain.Session{UserID: 1}, id, key, text)
			results <- m
			failures <- err
		})
	}
	wg.Wait()
	close(results)
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	var first int64
	for m := range results {
		if m.Text != text || m.Sender.ID != 1 || (first != 0 && m.ID != first) {
			t.Fatal("message replay changed text/identity/resource")
		}
		first = m.ID
	}
	if requestScalar(t, pool, `SELECT count(*) FROM chat_messages`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE type='new_message'`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE type='new_message' AND user_id=2 AND body=''`) != 1 {
		t.Fatal("chat replay duplicated message/notification or copied private content")
	}
	if _, err := chat.Send(ctx, domain.Session{UserID: 1}, id, key, "changed"); queryCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("changed text reused key", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone); err != nil {
		t.Fatal(err)
	}
	if _, err := chat.Send(ctx, domain.Session{UserID: 2}, id, "helper-message-key1", "Helper reply"); err != nil {
		t.Fatal("awaiting_confirmation chat not writable", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	closed := *now
	if _, err := chat.Send(ctx, domain.Session{UserID: 1}, id, key, text); err != nil {
		t.Fatal("accessible closed replay failed", err)
	}
	if _, err := chat.Send(ctx, domain.Session{UserID: 1}, id, "fresh-message-key01", "New message"); queryCode(err) != "CHAT_READ_ONLY" {
		t.Fatal("closed chat accepted new message", err)
	}
	*now = closed.Add(domain.PrivateRequestLifetime - time.Microsecond)
	if r, err := chat.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20}); err != nil || r.Total != 2 {
		t.Fatal("chat hidden before retention deadline", err)
	}
	*now = closed.Add(domain.PrivateRequestLifetime)
	if r, err := chat.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20}); err != nil || r.Total != 0 || len(r.Items) != 0 {
		t.Fatal("late purge leaked chat", err)
	}
	if _, err := chat.Send(ctx, domain.Session{UserID: 1}, id, key, text); queryCode(err) != "CHAT_EXPIRED" {
		t.Fatal("expired replay restored old private body", err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM chat_messages`) != 2 {
		t.Fatal("retention test depended on physical purge")
	}
}

func TestIntegrationChatAssignmentScopeAndPagination(t *testing.T) {
	pool, life, id, _ := lifecycleFixture(t)
	ctx := context.Background()
	chat := usecase.NewChat(life)
	if _, err := chat.List(ctx, domain.Session{UserID: 1}, id, domain.Page{Limit: 20}); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("chat without helper assigned was readable", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	old, err := chat.Send(ctx, domain.Session{UserID: 1}, id, "old-message-key-001", "Old assignment secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 3}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := chat.Send(ctx, domain.Session{UserID: 2}, id, "old-helper-key-001", "Old helper"); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("withdrawn helper wrote chat", err)
	}
	if _, err := chat.Send(ctx, domain.Session{UserID: 1}, id, "old-message-key-001", "Old assignment secret"); queryCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("key transferred to new assignment", err)
	}
	current, err := chat.Send(ctx, domain.Session{UserID: 1}, id, "new-message-key-001", "New assignment secret")
	if err != nil {
		t.Fatal(err)
	}
	if current.AssignmentID == old.AssignmentID {
		t.Fatal("reacceptance reused conversation boundary")
	}
	for _, test := range []struct {
		actor int64
		total int
	}{{1, 2}, {3, 1}} {
		list, err := chat.List(ctx, domain.Session{UserID: test.actor}, id, domain.Page{Limit: 1})
		if err != nil || list.Total != test.total || len(list.Items) != 1 || list.Items[0].ID != current.ID {
			t.Fatal("chat authorization/order/page incorrect", err)
		}
		list, err = chat.List(ctx, domain.Session{UserID: test.actor}, id, domain.Page{Limit: 1, Offset: 100})
		if err != nil || list.Total != test.total || len(list.Items) != 0 {
			t.Fatal("empty page lost authorized total", err)
		}
	}
	if _, err := chat.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20}); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("withdrawn helper read new chat", err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM chat_messages`) != 2 {
		t.Fatal("conflicted message was inserted")
	}
}

func TestIntegrationChatNotificationFailureRollsBackMessage(t *testing.T) {
	pool, life, id, _ := lifecycleFixture(t)
	ctx := context.Background()
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_chat_notification()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'injected failure'; END;$$;
		CREATE TRIGGER fail_chat_notification BEFORE INSERT ON notifications FOR EACH ROW WHEN(NEW.type='new_message')EXECUTE FUNCTION fail_chat_notification()`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := usecase.NewChat(life).Send(ctx, domain.Session{UserID: 1}, id, "message-key-000001", "Must roll back"); err == nil {
		t.Fatal("notification failure ignored")
	}
	if requestScalar(t, pool, `SELECT count(*) FROM chat_messages`) != 0 || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE type='new_message'`) != 0 {
		t.Fatal("failed notification partially committed chat")
	}
}
