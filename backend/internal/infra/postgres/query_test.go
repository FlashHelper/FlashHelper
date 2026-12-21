package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/infra/academic"
	"FlashHelper/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
)

type queryFixture struct {
	pool      *pgxpool.Pool
	queries   *usecase.Queries
	lifecycle *usecase.Lifecycle
	create    *usecase.Requests
	now       time.Time
}

func newQueryFixture(t *testing.T) *queryFixture {
	t.Helper()
	pool := integrationPool(t)
	f := &queryFixture{pool: pool, now: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)}
	_, err := pool.Exec(context.Background(), `INSERT INTO locations(id,code,campus,name,latitude,longitude,active)VALUES(10,'origin','donghoa','Origin',0,0,true),(14,'inactive','donghoa','Inactive',0,0,false);
		UPDATE users SET nickname='Nickname'||id,real_name='Secret name '||id,home_campus='donghoa',status='active',point_balance=50,notifications_enabled=true;
		INSERT INTO users(id,google_subject_hash,email,nickname,real_name,home_campus,point_balance)VALUES(4,'query-four','four@hcmut.edu.vn','Nickname4','Secret name 4','donghoa',50);
		INSERT INTO point_transactions(user_id,type,amount,created_at)SELECT id,'welcome_bonus',50,'2026-12-14T10:00:00Z' FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		id     int
		meters float64
	}{{11, 100}, {12, 300}, {13, 301}} {
		if _, err := pool.Exec(context.Background(), `INSERT INTO locations(id,code,campus,name,latitude,longitude)VALUES($1,$2,'donghoa',$2::text,0,$3)`, item.id, fmt.Sprintf("distance-%d", item.id), item.meters/6371000*180/math.Pi); err != nil {
			t.Fatal(err)
		}
	}
	policy, err := academic.NewPolicy()
	if err != nil {
		t.Fatal(err)
	}
	tx := NewTransactions(pool)
	clock := func() time.Time { return f.now }
	f.create = usecase.NewRequests(tx, policy, clock)
	f.lifecycle = usecase.NewLifecycle(NewRequestLookup(pool), tx, clock)
	f.queries = usecase.NewQueries(NewQueryLookup(pool), tx, f.lifecycle, clock)
	return f
}
func (f *queryFixture) request(t *testing.T, actor, location int64, key, category string) domain.HelpRequest {
	t.Helper()
	r, err := f.create.Create(context.Background(), domain.Session{UserID: actor}, key, domain.CreateRequestInput{Title: "Public title " + key, Description: "Public description", Category: category, EstimatedMinutes: 10, LocationID: location, MeetingDetails: "Private meeting " + key})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func queryCode(err error) string {
	var e *domain.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestIntegrationQueryNearbyFiltersOrderingAndExpiry(t *testing.T) {
	f := newQueryFixture(t)
	ctx := context.Background()
	f.request(t, 1, 10, "own-request-key-001", "small_task")
	near := f.request(t, 2, 11, "near-request-key-01", "borrow_item")
	zeroOlder := f.request(t, 2, 10, "zero-older-key-001", "directions")
	zeroNewer := f.request(t, 2, 10, "zero-newer-key-001", "borrow_item")
	boundary := f.request(t, 3, 12, "boundary-key-00001", "small_task")
	f.request(t, 3, 13, "outside-key-00001", "borrow_item")
	assigned := f.request(t, 4, 10, "assigned-key-00001", "borrow_item")
	if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: 2}, assigned.ID, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(-domain.RequestLifetime)
	old := f.request(t, 4, 10, "expired-key-000001", "directions")
	f.now = f.now.Add(domain.RequestLifetime)
	filter := domain.RequestFilter{Scope: "nearby", Campus: domain.CampusDongHoa, LocationID: 10, Page: domain.Page{Limit: 100}}
	r, err := f.queries.List(ctx, domain.Session{UserID: 1}, filter)
	if err != nil || r.Total != 4 || len(r.Items) != 4 {
		t.Fatalf("nearby list count: %+v %v", r, err)
	}
	for i, id := range []int64{zeroNewer.ID, zeroOlder.ID, near.ID, boundary.ID} {
		item := r.Items[i]
		if item.ID != id || item.MeetingDetails != nil || item.ShowNotifiedHelperCount || item.DistanceMeters == nil || *item.DistanceMeters > 300 || item.RequesterID == 1 || !f.now.Before(item.ExpiresAt) {
			t.Fatalf("nearby scope/order/privacy: %+v", item)
		}
	}
	if requestScalar(t, f.pool, fmt.Sprintf(`SELECT count(*) FROM requests WHERE id=%d AND status='expired'`, old.ID)) != 1 || requestScalar(t, f.pool, `SELECT point_balance FROM users WHERE id=4`) != 40 {
		t.Fatal("nearby filtered expired work without refunding requester")
	}
	filter.Page = domain.Page{Limit: 1, Offset: 100}
	r, err = f.queries.List(ctx, domain.Session{UserID: 1}, filter)
	if err != nil || r.Total != 4 || len(r.Items) != 0 {
		t.Fatalf("empty nearby page lost total: %+v %v", r, err)
	}
	filter.Category = "borrow_item"
	filter.Page = domain.Page{Limit: 1}
	r, err = f.queries.List(ctx, domain.Session{UserID: 1}, filter)
	if err != nil || r.Total != 2 || len(r.Items) != 1 || r.Items[0].ID != zeroNewer.ID {
		t.Fatal("category filter/page count incorrect", err)
	}
	if requestScalar(t, f.pool, `SELECT count(*) FROM point_transactions WHERE type='request_refunded'`) != 1 {
		t.Fatal("repeat list refunded twice")
	}
	filter.LocationID = 14
	if _, err := f.queries.List(ctx, domain.Session{UserID: 1}, filter); queryCode(err) != "INVALID_INPUT" {
		t.Fatal("inactive reference location accepted", err)
	}
}

func TestIntegrationQueryRequestedExpiryAndLateFailureRollback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("late_failure_%t", fail), func(t *testing.T) {
			f := newQueryFixture(t)
			r := f.request(t, 1, 10, "expired-own-key-001", "small_task")
			f.now = f.now.Add(domain.RequestLifetime)
			if fail {
				if _, err := f.pool.Exec(context.Background(), `ALTER TABLE reviews RENAME COLUMN rating TO unavailable`); err != nil {
					t.Fatal(err)
				}
			}
			result, err := f.queries.List(context.Background(), domain.Session{UserID: 1}, domain.RequestFilter{Scope: "requested", Status: "expired", Page: domain.Page{Limit: 20}})
			if fail {
				if err == nil || requestScalar(t, f.pool, `SELECT point_balance FROM users WHERE id=1`) != 40 || requestScalar(t, f.pool, `SELECT count(*) FROM requests WHERE status='open'`) != 1 || requestScalar(t, f.pool, `SELECT count(*) FROM point_transactions WHERE type='request_refunded'`) != 0 {
					t.Fatal("failed result query committed expiry/refund")
				}
				return
			}
			if err != nil || result.Total != 1 || len(result.Items) != 1 || result.Items[0].ID != r.ID || result.Items[0].Status != "expired" || !result.Items[0].ShowNotifiedHelperCount || requestScalar(t, f.pool, `SELECT point_balance FROM users WHERE id=1`) != 50 {
				t.Fatal("expiry was applied after the expired-status filter", err)
			}
			result, err = f.queries.List(context.Background(), domain.Session{UserID: 1}, domain.RequestFilter{Scope: "requested", Status: "open", Page: domain.Page{Limit: 20}})
			if err != nil || result.Total != 0 || len(result.Items) != 0 {
				t.Fatal("stale open remained in requested list", err)
			}
		})
	}
}

func TestIntegrationQueryHistoryContactsWalletAndRetention(t *testing.T) {
	f := newQueryFixture(t)
	ctx := context.Background()
	r1 := f.request(t, 1, 10, "first-history-key-01", "small_task")
	f.now = f.now.Add(time.Minute)
	if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: 2}, r1.ID, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: 2}, r1.ID, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Minute)
	if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: 3}, r1.ID, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := f.queries.Detail(ctx, domain.Session{UserID: 2}, r1.ID); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("withdrawn helper regained private detail", err)
	}
	if r, err := f.queries.Detail(ctx, domain.Session{UserID: 3}, r1.ID); err != nil || r.MeetingDetails == nil || r.ShowNotifiedHelperCount {
		t.Fatal("current helper detail access incorrect", err)
	}
	completed, err := f.lifecycle.Act(ctx, domain.Session{UserID: 1}, r1.ID, domain.CompleteRequest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO reviews(assignment_id,reviewer_id,reviewee_id,rating,client_key,input_hash)SELECT id,1,3,5,'review-key-000001','hash' FROM request_assignments WHERE request_id=$1 AND withdrawn_at IS NULL`, r1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE users SET display_identity='real_name',real_name='Selected helper name' WHERE id=3`); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Minute)
	r2 := f.request(t, 1, 11, "second-history-key01", "borrow_item")
	if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: 3}, r2.ID, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: 1}, r2.ID, domain.CancelRequest); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []int64{1, 3} {
		scope := "requested"
		if actor == 3 {
			scope = "helped"
		}
		list, err := f.queries.List(ctx, domain.Session{UserID: actor}, domain.RequestFilter{Scope: scope, Page: domain.Page{Limit: 1}})
		if err != nil || list.Total != 2 || len(list.Items) != 1 || list.Items[0].ID != r2.ID || list.Items[0].DistanceMeters != nil {
			t.Fatal("requested/helped newest-first scope incorrect", err)
		}
	}
	oldHelper, err := f.queries.List(ctx, domain.Session{UserID: 2}, domain.RequestFilter{Scope: "helped", Page: domain.Page{Limit: 20}})
	if err != nil || oldHelper.Total != 0 || len(oldHelper.Items) != 0 {
		t.Fatal("helped included a withdrawn assignment", err)
	}
	contacts, err := f.queries.Contacts(ctx, domain.Session{UserID: 1}, domain.Page{Limit: 20})
	if err != nil || contacts.Total != 2 || len(contacts.Items) != 2 || contacts.Items[0].ID != 3 || contacts.Items[1].ID != 2 || contacts.Items[0].DisplayName != "Selected helper name" || contacts.Items[0].RatingAverage == nil || *contacts.Items[0].RatingAverage != 5 || contacts.Items[0].RatingCount != 1 || contacts.Items[1].DisplayName != "Nickname2" {
		t.Fatalf("deduplicated contacts/ratings/display choice: %+v %v", contacts, err)
	}
	contacts, err = f.queries.Contacts(ctx, domain.Session{UserID: 1}, domain.Page{Limit: 1, Offset: 99})
	if err != nil || contacts.Total != 2 || len(contacts.Items) != 0 {
		t.Fatal("empty contact page discarded total", err)
	}
	former, err := f.queries.Contacts(ctx, domain.Session{UserID: 2}, domain.Page{Limit: 20})
	if err != nil || former.Total != 1 || former.Items[0].ID != 1 {
		t.Fatal("accepted historical relationship disappeared on withdrawal", err)
	}
	for _, page := range []domain.Page{{Limit: 1}, {Limit: 100}, {Limit: 1, Offset: 100}} {
		wallet, err := f.queries.Wallet(ctx, domain.Session{UserID: 1}, page)
		if err != nil || wallet.Balance != 40 || wallet.RequestedCount != 2 || wallet.HelpedCount != 0 || wallet.TotalTransactions != 4 {
			t.Fatalf("wallet statistics depended on current page: %+v %v", wallet, err)
		}
		if page.Offset > 0 && len(wallet.Transactions) != 0 {
			t.Fatal("wallet out-of-range page returned transactions")
		}
		for i, p := range wallet.Transactions {
			if p.Description == "" {
				t.Fatal("ledger description missing")
			}
			if i > 0 {
				previous := wallet.Transactions[i-1]
				if p.CreatedAt.After(previous.CreatedAt) || (p.CreatedAt.Equal(previous.CreatedAt) && p.ID > previous.ID) {
					t.Fatal("ledger history order unstable")
				}
			}
		}
	}
	helperWallet, err := f.queries.Wallet(ctx, domain.Session{UserID: 3}, domain.Page{Limit: 1})
	if err != nil || helperWallet.Balance != 60 || helperWallet.HelpedCount != 1 || helperWallet.RequestedCount != 0 || helperWallet.TotalTransactions != 2 {
		t.Fatal("completed help statistics incorrect", err)
	}
	f.now = completed.ClosedAt.Add(domain.PrivateRequestLifetime)
	for _, actor := range []int64{1, 3} {
		r, err := f.queries.Detail(ctx, domain.Session{UserID: actor}, r1.ID)
		if err != nil || r.MeetingDetails != nil {
			t.Fatal("detail returned private data at retention deadline", err)
		}
	}
	if _, err := f.queries.Detail(ctx, domain.Session{UserID: 4}, r1.ID); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("outsider read closed request", err)
	}
	// Simulate resource purge through its FKs, retaining ledger records and
	// proving statistics count those records rather than current requests.
	if _, err := f.pool.Exec(ctx, `DELETE FROM request_assignments WHERE request_id=$1`, r2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `DELETE FROM requests WHERE id=$1`, r2.ID); err != nil {
		t.Fatal(err)
	}
	wallet, err := f.queries.Wallet(ctx, domain.Session{UserID: 1}, domain.Page{Limit: 100})
	if err != nil || wallet.RequestedCount != 2 || wallet.TotalTransactions != 4 || wallet.Balance != 40 {
		t.Fatal("purge changed retained wallet statistics", err)
	}
	nullIDs := 0
	for _, entry := range wallet.Transactions {
		if entry.RequestID == nil {
			nullIDs++
		}
	}
	if nullIDs != 3 {
		t.Fatal("purged request ledger IDs were not returned as null")
	}
}
