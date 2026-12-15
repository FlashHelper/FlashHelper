package postgres

import (
	"context"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
)

func TestIntegrationNotificationInboxPaginationCountsAndHistory(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 15, 5, 0, 0, 0, time.UTC)
	_, err := pool.Exec(ctx, `INSERT INTO notifications(id,user_id,type,title,body,event_key,created_at,read_at) VALUES
		(1,1,'new_message','Old','', 'old',$1::timestamptz-interval '40 days',NULL),
		(2,1,'helper_done','Read','', 'read',$1,$1),
		(3,1,'request_completed','Unread','', 'unread',$1,NULL),
		(4,2,'new_message','Other owner','', 'other',$1,NULL)`, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `SELECT setval(pg_get_serial_sequence('notifications','id'),4)`); err != nil {
		t.Fatal(err)
	}
	s := usecase.NewNotifications(NewTransactions(pool), func() time.Time { return now })
	session := domain.Session{UserID: 1}
	for _, test := range []struct {
		offset int
		wantID int64
	}{{0, 3}, {1, 2}, {2, 1}, {3, 0}, {100, 0}} {
		result, err := s.List(ctx, session, domain.Page{Limit: 1, Offset: test.offset})
		if err != nil || result.Total != 3 || result.UnreadCount != 2 {
			t.Fatalf("global counts at offset %d: %+v %v", test.offset, result, err)
		}
		if test.wantID == 0 {
			if result.Items == nil || len(result.Items) != 0 {
				t.Fatal("empty page must retain counts with an empty array")
			}
		} else if len(result.Items) != 1 || result.Items[0].ID != test.wantID || result.Items[0].UserID != 1 || result.Items[0].RequestID != nil {
			t.Fatalf("wrong owner/order/nullable request at offset %d: %+v", test.offset, result)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET notifications_enabled=false WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	n := domain.Notification{UserID: 1, Type: "report_updated", Title: "Report updated", EventKey: "report:1:updated"}
	if count, err := s.Publish(ctx, []domain.Notification{n}); err != nil || count != 0 {
		t.Fatal("disabled notification created", count, err)
	}
	result, err := s.List(ctx, session, domain.Page{Limit: 20})
	if err != nil || result.Total != 3 || result.UnreadCount != 2 {
		t.Fatal("disabling notifications lost history", err)
	}
	if err := s.MarkRead(ctx, session, []int64{1}); err != nil {
		t.Fatal("disabled notifications prevented reading history", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET notifications_enabled=true WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if count, err := s.Publish(ctx, []domain.Notification{n, n}); err != nil || count != 1 {
		t.Fatal("report event was not deduplicated", count, err)
	}
	result, err = s.List(ctx, session, domain.Page{Limit: 20})
	if err != nil || result.Total != 4 || result.UnreadCount != 2 || result.Items[0].Type != "report_updated" {
		t.Fatalf("polling did not see new notification: %+v %v", result, err)
	}
}

func TestIntegrationNotificationReadAtomicConcurrentAndRollback(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := pool.Exec(ctx, `INSERT INTO notifications(id,user_id,type,title,body,event_key) VALUES
		(1,1,'new_message','One','','one'),(2,1,'new_message','Two','','two'),(3,2,'new_message','Other','','other')`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 5, 0, 0, 0, time.UTC)
	s := usecase.NewNotifications(NewTransactions(pool), func() time.Time { return now })
	session := domain.Session{UserID: 1}
	for _, ids := range [][]int64{{1, 3}, {3, 1}, {1, 999}, {999}} {
		if err := s.MarkRead(ctx, session, ids); queryCode(err) != "NOTIFICATION_FORBIDDEN" {
			t.Fatal("unauthorized or missing ID did not reject batch", ids, err)
		}
		if requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE read_at IS NOT NULL`) != 0 {
			t.Fatal("unauthorized batch partially updated")
		}
	}
	// A database failure after touching one row must roll back the whole batch.
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_notification_read() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.id=2 THEN RAISE EXCEPTION 'test read failure'; END IF; RETURN NEW; END $$;
		CREATE TRIGGER fail_notification_read BEFORE UPDATE ON notifications FOR EACH ROW EXECUTE FUNCTION fail_notification_read()`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkRead(ctx, session, []int64{1, 2}); err == nil || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE read_at IS NOT NULL`) != 0 {
		t.Fatal("failed batch did not roll back", err)
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER fail_notification_read ON notifications`); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 8)
	for i := range 8 {
		ids := []int64{1, 2, 1}
		if i%2 == 0 {
			ids = []int64{2, 1, 2}
		}
		go func() { results <- s.MarkRead(ctx, session, ids) }()
	}
	for range 8 {
		if err := <-results; err != nil {
			t.Fatal("concurrent read failed", err)
		}
	}
	now = now.Add(time.Hour)
	if err := s.MarkRead(ctx, session, []int64{2, 1}); err != nil {
		t.Fatal(err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE user_id=1 AND read_at='2026-12-15T05:00:00Z'`) != 2 || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE user_id=2 AND read_at IS NOT NULL`) != 0 {
		t.Fatal("read timestamps changed on retry or another owner's row was updated")
	}
	result, err := s.List(ctx, session, domain.Page{Limit: 20})
	if err != nil || result.Total != 2 || result.UnreadCount != 0 {
		t.Fatal("read counts did not reflect batch", err)
	}
}

func TestIntegrationNotificationPollingLifecycleAndChat(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s := usecase.NewNotifications(NewTransactions(pool), func() time.Time { return *now })
	chat := usecase.NewChat(life)
	for _, step := range []struct {
		actor  int64
		action domain.RequestAction
	}{{2, domain.AcceptRequest}, {2, domain.MarkRequestDone}, {1, domain.CompleteRequest}} {
		for range 2 {
			if _, err := life.Act(ctx, domain.Session{UserID: step.actor}, id, step.action); err != nil {
				t.Fatal(err)
			}
		}
		if step.action == domain.AcceptRequest {
			for range 2 {
				if _, err := chat.Send(ctx, domain.Session{UserID: 2}, id, "notification-chat-key", "Private chat text"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, actor := range []int64{1, 2} {
		result, err := s.List(ctx, domain.Session{UserID: actor}, domain.Page{Limit: 20})
		if err != nil || result.Total != 3 || result.UnreadCount != 3 {
			t.Fatalf("actor %d lifecycle/chat inbox: %+v %v", actor, result, err)
		}
		want := map[string]bool{"request_accepted": true, "helper_done": true, "new_message": true}
		if actor == 2 {
			want = map[string]bool{"nearby_request": true, "request_completed": true, "points_received": true}
		}
		for _, n := range result.Items {
			if !want[n.Type] || n.Body != "" || n.RequestID == nil || *n.RequestID != id {
				t.Fatal("wrong lifecycle/chat event or private body", n)
			}
			delete(want, n.Type)
		}
		if len(want) != 0 {
			t.Fatal("missing events", want)
		}
	}
}
