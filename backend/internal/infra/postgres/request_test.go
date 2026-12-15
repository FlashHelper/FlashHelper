package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/infra/academic"
	"FlashHelper/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
)

func requestFixture(t *testing.T) (*pgxpool.Pool, *usecase.Requests, domain.CreateRequestInput, *time.Time) {
	t.Helper()
	pool := integrationPool(t)
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	_, err := pool.Exec(context.Background(), `INSERT INTO locations(id,code,campus,name,latitude,longitude) VALUES(10,'H2','donghoa','Tòa H2',10.880698,106.805107);
		UPDATE users SET nickname='Nickname',real_name='Private Name',home_campus='donghoa',point_balance=100 WHERE id IN (1,2);
		UPDATE users SET notifications_enabled=true,available_to_help=true,share_approximate_location=true,
		available_location_id=10,location_updated_at='2026-12-14T10:00:00Z' WHERE id=2`)
	if err != nil {
		t.Fatal(err)
	}
	p, err := academic.NewPolicy()
	if err != nil {
		t.Fatal(err)
	}
	s := usecase.NewRequests(NewTransactions(pool), p, func() time.Time { return now })
	input := domain.CreateRequestInput{Title: "Borrow a calculator", Category: "small_task", EstimatedMinutes: 10, LocationID: 10, MeetingDetails: "Private lobby"}
	return pool, s, input, &now
}

func requestScalar(t *testing.T, pool *pgxpool.Pool, query string) int {
	t.Helper()
	var value int
	if err := pool.QueryRow(context.Background(), query).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestIntegrationRequestConcurrencyAndReplay(t *testing.T) {
	for _, test := range []struct {
		name              string
		balance, expected int
		sameKey           bool
	}{{"same_key", 100, 1, true}, {"active_cap", 100, 3, false}, {"insufficient_wallet", 25, 2, false}} {
		t.Run(test.name, func(t *testing.T) {
			pool, s, input, now := requestFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if _, err := pool.Exec(ctx, `UPDATE users SET point_balance=$1 WHERE id=1`, test.balance); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			failures := make(chan error, 12)
			ids := make(chan int64, 12)
			for i := range 12 {
				wg.Go(func() {
					key := fmt.Sprintf("request-key-%016d", i)
					if test.sameKey {
						key = "request-key-000001"
					}
					r, err := s.Create(ctx, domain.Session{UserID: 1}, key, input)
					if err == nil {
						ids <- r.ID
					}
					failures <- err
				})
			}
			wg.Wait()
			close(failures)
			close(ids)
			for err := range failures {
				var expected *domain.Error
				if err != nil && (!errors.As(err, &expected) || (expected.Code != "ACTIVE_REQUEST_LIMIT" && expected.Code != "INSUFFICIENT_POINTS")) {
					t.Fatal(err)
				}
			}
			if requestScalar(t, pool, `SELECT count(*) FROM requests`) != test.expected || requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`) != test.balance-10*test.expected ||
				requestScalar(t, pool, `SELECT count(*) FROM point_transactions WHERE type='request_created'`) != test.expected || requestScalar(t, pool, `SELECT count(*) FROM notifications`) != test.expected {
				t.Fatal("concurrent request/wallet/notification invariant failed")
			}
			if !test.sameKey {
				return
			}
			var id int64
			for got := range ids {
				if id != 0 && id != got {
					t.Fatal("same key returned different resource")
				}
				id = got
			}
			changed := input
			changed.MeetingDetails = "changed"
			if _, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-000001", changed); err == nil {
				t.Fatal("changed input replayed")
			}
			*now = now.Add(domain.RequestLifetime)
			r, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-000001", input)
			if err != nil || r.Status != "expired" || requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`) != 100 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions WHERE type='request_refunded'`) != 1 {
				t.Fatalf("expiry replay/refund: %+v %v", r, err)
			}
			*now = now.Add(domain.PrivateRequestLifetime)
			r, err = s.Create(ctx, domain.Session{UserID: 1}, "request-key-000001", input)
			if err != nil || r.MeetingDetails != nil || requestScalar(t, pool, `SELECT count(*) FROM point_transactions WHERE type='request_refunded'`) != 1 {
				t.Fatal("retention or double refund on replay")
			}
		})
	}
}

func TestIntegrationRequestFailuresRollback(t *testing.T) {
	for _, test := range []struct{ name, table, event string }{{"ledger", "point_transactions", "INSERT"}, {"notification", "notifications", "INSERT"}, {"count_update", "requests", "UPDATE"}} {
		t.Run(test.name, func(t *testing.T) {
			pool, s, input, _ := requestFixture(t)
			_, err := pool.Exec(context.Background(), `CREATE FUNCTION reject_request_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END; $$; CREATE TRIGGER reject_request_test BEFORE `+test.event+` ON `+test.table+` FOR EACH ROW EXECUTE FUNCTION reject_request_test()`)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Create(context.Background(), domain.Session{UserID: 1}, "request-key-000001", input); err == nil {
				t.Fatal("injected database failure ignored")
			}
			if requestScalar(t, pool, `SELECT count(*) FROM requests`) != 0 || requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`) != 100 ||
				requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 0 || requestScalar(t, pool, `SELECT count(*) FROM notifications`) != 0 {
				t.Fatal("database failure partially committed request effects")
			}
		})
	}
}

func TestIntegrationNearbyEligibilityBoundaries(t *testing.T) {
	pool, s, input, now := requestFixture(t)
	ctx := context.Background()
	// Use an equatorial reference so distance boundaries can be constructed
	// independently with arc length = radius * longitude in radians.
	if _, err := pool.Exec(ctx, `UPDATE locations SET latitude=0,longitude=0 WHERE id=10;
		INSERT INTO locations(id,code,campus,name,latitude,longitude,active) VALUES
		(11,'near','donghoa','Near',0,0,true),(12,'inactive','donghoa','Inactive',0,0,false)`); err != nil {
		t.Fatal(err)
	}
	expectedRecipients := []int{2}
	for _, test := range []struct {
		id                                         int
		age                                        time.Duration
		distance                                   float64
		status                                     string
		consent, available, notify, activeLocation bool
		eligible                                   bool
	}{
		{20, time.Minute, 299, "active", true, true, true, true, true},
		{21, 15*time.Minute - time.Microsecond, 0, "active", true, true, true, true, true},
		{22, 15 * time.Minute, 0, "active", true, true, true, true, false},
		{23, 15*time.Minute + time.Microsecond, 0, "active", true, true, true, true, false},
		{24, time.Minute, 301, "active", true, true, true, true, false},
		{25, time.Minute, 0, "suspended", true, true, true, true, false},
		{26, time.Minute, 0, "active", true, false, true, true, false},
		{27, time.Minute, 0, "active", true, true, false, true, false},
		{28, time.Minute, 0, "active", true, true, true, false, false},
		{29, -time.Minute, 0, "active", true, true, true, true, false},
		{30, time.Minute, 0, "active", false, false, true, true, false},
		{31, time.Minute, 300, "active", true, true, true, true, true},
	} {
		if test.eligible {
			expectedRecipients = append(expectedRecipients, test.id)
		}
		locationID := 11
		if !test.activeLocation {
			locationID = 12
		} else if test.distance != 0 {
			locationID = 100 + test.id
			if _, err := pool.Exec(ctx, `INSERT INTO locations(id,code,campus,name,latitude,longitude)VALUES($1,$2,'donghoa','Distance test',0,$3)`, locationID, fmt.Sprintf("distance-%d", test.id), test.distance/6371000*180/math.Pi); err != nil {
				t.Fatal(err)
			}
		}
		var selected *int
		var updated *time.Time
		if test.available {
			selected = &locationID
			stamp := now.Add(-test.age)
			updated = &stamp
		}
		_, err := pool.Exec(ctx, `INSERT INTO users(id,google_subject_hash,email,status,share_approximate_location,available_to_help,notifications_enabled,available_location_id,location_updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, test.id, fmt.Sprintf("helper-%d", test.id), fmt.Sprintf("helper%d@hcmut.edu.vn", test.id), test.status, test.consent, test.available, test.notify, selected, updated)
		if err != nil {
			t.Fatal(err)
		}
	}
	// The requester is otherwise eligible but must not notify themselves.
	if _, err := pool.Exec(ctx, `UPDATE users SET share_approximate_location=true,available_to_help=true,available_location_id=10,location_updated_at=$1 WHERE id=1`, *now); err != nil {
		t.Fatal(err)
	}
	r, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-000001", input)
	if err != nil || r.NotifiedHelperCount != len(expectedRecipients) {
		t.Fatalf("nearby recipient count: %+v %v", r, err)
	}
	rows, err := pool.Query(ctx, `SELECT user_id,title,body FROM notifications ORDER BY user_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []int
	for rows.Next() {
		var id int
		var title, body string
		if err := rows.Scan(&id, &title, &body); err != nil {
			t.Fatal(err)
		}
		got = append(got, id)
		if body != "" || title == input.Title {
			t.Fatal("private request content copied to notification")
		}
	}
	if rows.Err() != nil || fmt.Sprint(got) != fmt.Sprint(expectedRecipients) {
		t.Fatalf("eligible recipients: %v %v", got, rows.Err())
	}
}

func TestIntegrationMutualNearbyCreatorsAvoidDeadlock(t *testing.T) {
	pool, s, input, now := requestFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE users SET share_approximate_location=true,available_to_help=true,available_location_id=10,location_updated_at=$1 WHERE id=1`, *now); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	failures := make(chan error, 2)
	start := make(chan struct{})
	for _, id := range []int64{1, 2} {
		wg.Go(func() {
			<-start
			_, err := s.Create(ctx, domain.Session{UserID: id}, "request-key-000001", input)
			failures <- err
		})
	}
	close(start)
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatalf("mutual requester/recipient deadlock or creation failure: %v", err)
		}
	}
	if requestScalar(t, pool, `SELECT count(*) FROM requests`) != 2 || requestScalar(t, pool, `SELECT count(*) FROM notifications`) != 2 {
		t.Fatal("mutual nearby creation lost notifications")
	}
}

func TestIntegrationRequestReplayCurrentParticipants(t *testing.T) {
	pool, s, input, now := requestFixture(t)
	ctx := context.Background()
	key := "request-key-000001"
	r, err := s.Create(ctx, domain.Session{UserID: 1}, key, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO request_assignments(request_id,helper_id,accepted_at,meeting_details)SELECT id,2,$2,meeting_details FROM requests WHERE id=$1`, r.ID, *now); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE requests SET status='in_progress' WHERE id=$1`, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET nickname=NULL WHERE id=1; UPDATE locations SET active=false WHERE id=10`); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(domain.RequestLifetime + time.Minute)
	view, err := s.Create(ctx, domain.Session{UserID: 1}, key, input)
	if err != nil || view.ID != r.ID || view.Status != "in_progress" || view.Helper == nil || view.Helper.ID != 2 || view.AcceptedAt == nil || view.Requester.DisplayName != "" || view.Helper.DisplayName != "Nickname" {
		t.Fatalf("replay did not read current participants/state: %+v %v", view, err)
	}
	if requestScalar(t, pool, `SELECT point_balance FROM users WHERE id=1`) != 90 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM notifications`) != 1 {
		t.Fatal("replay expired assigned request or repeated creation effects")
	}
}
