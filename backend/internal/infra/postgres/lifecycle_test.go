package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
)

func lifecycleFixture(t *testing.T) (*pgxpool.Pool, *usecase.Lifecycle, int64, *time.Time) {
	t.Helper()
	pool, create, input, now := requestFixture(t)
	_, err := pool.Exec(context.Background(), `UPDATE users SET status='active',nickname='Helper three',home_campus='donghoa',point_balance=50 WHERE id=3;
		INSERT INTO users(id,google_subject_hash,email,nickname,home_campus,point_balance)VALUES(4,'four','four@hcmut.edu.vn','Helper four','donghoa',50)`)
	if err != nil {
		t.Fatal(err)
	}
	r, err := create.Create(context.Background(), domain.Session{UserID: 1}, "request-key-000001", input)
	if err != nil {
		t.Fatal(err)
	}
	return pool, usecase.NewLifecycle(NewRequestLookup(pool), NewTransactions(pool), func() time.Time { return *now }), r.ID, now
}

func requireLifecycleConflict(t *testing.T, err error) {
	t.Helper()
	var expected *domain.Error
	if !errors.As(err, &expected) || expected.Kind != domain.Conflict {
		t.Fatalf("expected lifecycle conflict: %v", err)
	}
}

func TestIntegrationLifecycleAcceptAndSettlementRaces(t *testing.T) {
	for _, closeRace := range []bool{false, true} {
		t.Run(fmt.Sprintf("mixed_closure_%t", closeRace), func(t *testing.T) {
			pool, s, id, _ := lifecycleFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			results := make(chan error, 3)
			start := make(chan struct{})
			var wg sync.WaitGroup
			for _, helper := range []int64{2, 3, 4} {
				wg.Go(func() {
					<-start
					_, err := s.Act(ctx, domain.Session{UserID: helper}, id, domain.AcceptRequest)
					results <- err
				})
			}
			close(start)
			wg.Wait()
			close(results)
			wins := 0
			for err := range results {
				if err == nil {
					wins++
				} else {
					requireLifecycleConflict(t, err)
				}
			}
			if wins != 1 || requestScalar(t, pool, `SELECT count(*) FROM request_assignments`) != 1 {
				t.Fatal("multiple helpers won acceptance")
			}
			var helper int64
			if err := pool.QueryRow(ctx, `SELECT helper_id FROM request_assignments WHERE request_id=$1`, id).Scan(&helper); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Act(ctx, domain.Session{UserID: helper}, id, domain.AcceptRequest); err != nil || requestScalar(t, pool, `SELECT count(*) FROM request_assignments`) != 1 {
				t.Fatal("accept retry duplicated assignment", err)
			}
			if _, err := s.Act(ctx, domain.Session{UserID: helper}, id, domain.MarkRequestDone); err != nil {
				t.Fatal(err)
			}
			before := requestScalar(t, pool, fmt.Sprintf(`SELECT point_balance FROM users WHERE id=%d`, helper))
			results = make(chan error, 8)
			start = make(chan struct{})
			for i := range 8 {
				wg.Go(func() {
					<-start
					action := domain.CompleteRequest
					if closeRace && i%2 == 0 {
						action = domain.CancelRequest
					}
					_, err := s.Act(ctx, domain.Session{UserID: 1}, id, action)
					results <- err
				})
			}
			close(start)
			wg.Wait()
			close(results)
			for err := range results {
				if err != nil {
					requireLifecycleConflict(t, err)
				}
			}
			if requestScalar(t, pool, `SELECT count(*) FROM point_transactions WHERE type IN('request_refunded','help_completed')`) != 1 {
				t.Fatal("closure wrote multiple settlements")
			}
			var status string
			var completed, closed, ended *time.Time
			if err := pool.QueryRow(ctx, `SELECT r.status,r.completed_at,r.closed_at,a.ended_at FROM requests r JOIN request_assignments a ON a.request_id=r.id WHERE r.id=$1`, id).Scan(&status, &completed, &closed, &ended); err != nil {
				t.Fatal(err)
			}
			if closed == nil || ended == nil || !closed.Equal(*ended) {
				t.Fatal("closure/assignment timestamps inconsistent")
			}
			requesterBalance := requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`)
			helperBalance := requestScalar(t, pool, fmt.Sprintf(`SELECT point_balance FROM users WHERE id=%d`, helper))
			if status == "completed" {
				if completed == nil || !completed.Equal(*closed) || requesterBalance != 90 || helperBalance != before+10 {
					t.Fatal("completion wallet/timestamps incorrect")
				}
			} else if status == "cancelled" {
				if completed != nil || requesterBalance != 100 || helperBalance != before {
					t.Fatal("cancellation wallet/timestamps incorrect")
				}
			} else {
				t.Fatal("no terminal state")
			}
		})
	}
}

func TestIntegrationLifecycleWithdrawalAndNewAssignment(t *testing.T) {
	for _, delta := range []time.Duration{domain.RequestLifetime - time.Microsecond, domain.RequestLifetime, domain.RequestLifetime + time.Microsecond} {
		t.Run(delta.String(), func(t *testing.T) {
			pool, s, id, now := lifecycleFixture(t)
			ctx := context.Background()
			if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
			deadline := now.Add(domain.RequestLifetime)
			*now = now.Add(delta)
			if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
				t.Fatal(err)
			}
			if requestScalar(t, pool, `SELECT count(*) FROM request_assignments WHERE withdrawn_at=ended_at AND withdrawn_at IS NOT NULL`) != 1 {
				t.Fatal("withdrawal did not end assignment")
			}
			if requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE type='nearby_request'`) != 1 {
				t.Fatal("reopen resent nearby notifications")
			}
			view, err := s.Read(ctx, domain.Session{UserID: 1}, id)
			if err != nil || !view.ExpiresAt.Equal(deadline) {
				t.Fatal("original deadline changed", err)
			}
			if delta < domain.RequestLifetime {
				if view.Status != "open" || requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`) != 90 {
					t.Fatal("early withdrawal lost hold")
				}
				public, err := s.Read(ctx, domain.Session{UserID: 2}, id)
				if err != nil || public.MeetingDetails != nil || public.ShowNotifiedHelperCount {
					t.Fatal("withdrawn helper retained private data", err)
				}
				if _, err := s.Act(ctx, domain.Session{UserID: 3}, id, domain.AcceptRequest); err != nil {
					t.Fatal(err)
				}
				if requestScalar(t, pool, `SELECT count(*) FROM request_assignments`) != 2 {
					t.Fatal("reacceptance reused assignment/chat boundary")
				}
				if _, err := s.Read(ctx, domain.Session{UserID: 2}, id); err == nil {
					t.Fatal("withdrawn helper saw new participant's private request")
				}
			} else if view.Status != "expired" || requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`) != 100 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions WHERE type='request_refunded'`) != 1 {
				t.Fatal("late withdrawal failed expiry/refund")
			}
		})
	}
}

func TestIntegrationLifecycleRollbackAndDisputes(t *testing.T) {
	for _, test := range []struct{ table, event string }{{"request_assignments", "UPDATE"}, {"requests", "UPDATE"}, {"users", "UPDATE"}, {"point_transactions", "INSERT"}, {"notifications", "INSERT"}} {
		t.Run(test.table, func(t *testing.T) {
			pool, s, id, _ := lifecycleFixture(t)
			ctx := context.Background()
			if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
			baselineNotifications := requestScalar(t, pool, `SELECT count(*) FROM notifications`)
			_, err := pool.Exec(ctx, `CREATE FUNCTION fail_lifecycle_test()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'injected failure'; END;$$;
			CREATE TRIGGER fail_lifecycle_test BEFORE `+test.event+` ON `+test.table+` FOR EACH ROW EXECUTE FUNCTION fail_lifecycle_test()`)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err == nil {
				t.Fatal("injected failure was ignored")
			}
			if requestScalar(t, pool, `SELECT count(*) FROM requests WHERE status='in_progress' AND point_state='held' AND closed_at IS NULL`) != 1 ||
				requestScalar(t, pool, `SELECT count(*) FROM request_assignments WHERE ended_at IS NULL`) != 1 || requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=2`) != 100 ||
				requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM notifications`) != baselineNotifications {
				t.Fatal("failed lifecycle action partially committed")
			}
		})
	}
	pool, s, id, now := lifecycleFixture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO reports(request_id,reporter_id,reason_code,reason,blocks_settlement,client_key,input_hash)VALUES($1,1,'other','Blocked',true,'report-key-000001','hash')`, id); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(domain.RequestLifetime)
	if _, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CancelRequest); err == nil {
		t.Fatal("blocking report allowed refund")
	}
	if count, err := s.ExpireDue(ctx, 100); err != nil || count != 0 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1 {
		t.Fatal("expiry worker settled a blocked request", err)
	}
}

func TestIntegrationLifecycleWorkerActionRace(t *testing.T) {
	pool, s, id, now := lifecycleFixture(t)
	*now = now.Add(domain.RequestLifetime)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := make(chan struct{})
	results := make(chan error, 3)
	var wg sync.WaitGroup
	for i := range 3 {
		wg.Go(func() {
			<-start
			if i == 0 {
				_, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest)
				var expected *domain.Error
				if errors.As(err, &expected) && expected.Kind == domain.Conflict {
					err = nil
				}
				results <- err
			} else {
				_, err := s.ExpireDue(ctx, 100)
				results <- err
			}
		})
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	if requestScalar(t, pool, `SELECT count(*) FROM requests WHERE status='expired' AND point_state='refunded'`) != 1 || requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`) != 100 ||
		requestScalar(t, pool, `SELECT count(*) FROM point_transactions WHERE type='request_refunded'`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM request_assignments`) != 0 {
		t.Fatal("worker/action race accepted stale work or refunded twice")
	}
}
