package usecase

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type queryMemory struct {
	m                                    *requestMemory
	previewOwners, currentOwners         []int64
	list                                 domain.RequestList
	wallet                               domain.PointsWallet
	contacts                             domain.ContactList
	listFn                               func() (domain.RequestList, error)
	err                                  error
	listCalls, walletCalls, contactCalls int
	filter                               domain.RequestFilter
	page                                 domain.Page
}
type queryLookupMemory struct{ q *queryMemory }

func (r queryLookupMemory) Reference(context.Context, int64) (domain.Location, error) {
	return r.q.m.location, nil
}
func (r queryLookupMemory) ExpiredOwners(context.Context, int64, domain.RequestFilter, domain.Location, time.Time) ([]int64, error) {
	return append([]int64(nil), r.q.previewOwners...), nil
}
func (q *queryMemory) WithinTransaction(ctx context.Context, fn func(Repositories) error) error {
	return q.m.WithinTransaction(ctx, func(repos Repositories) error { repos.Queries = q; return fn(repos) })
}
func (q *queryMemory) ExpiredOwners(context.Context, int64, domain.RequestFilter, domain.Location, time.Time) ([]int64, error) {
	return append([]int64(nil), q.currentOwners...), nil
}
func (q *queryMemory) ListRequests(_ context.Context, _ int64, f domain.RequestFilter, _ domain.Location, _ time.Time) (domain.RequestList, error) {
	q.listCalls++
	q.filter = f
	if q.listFn != nil {
		return q.listFn()
	}
	result := q.list
	result.Items = append([]domain.HelpRequest(nil), q.list.Items...)
	return result, q.err
}
func (q *queryMemory) Wallet(_ context.Context, _ int64, p domain.Page) (domain.PointsWallet, error) {
	q.walletCalls++
	q.page = p
	r := q.wallet
	r.Transactions = append([]domain.PointTransaction(nil), r.Transactions...)
	return r, q.err
}
func (q *queryMemory) Contacts(_ context.Context, _ int64, p domain.Page) (domain.ContactList, error) {
	q.contactCalls++
	q.page = p
	return q.contacts, q.err
}

func newQueryTest(t *testing.T) (*Queries, *queryMemory, int64, *time.Time) {
	t.Helper()
	lifecycle, m, id, now := newLifecycleTest(t)
	q := &queryMemory{m: m}
	return NewQueries(queryLookupMemory{q: q}, q, lifecycle, func() time.Time { return *now }), q, id, now
}

func TestQueryListPrivacyAndPagination(t *testing.T) {
	s, q, _, now := newQueryTest(t)
	private := "Secret meeting"
	distance := 0.0
	q.list = domain.RequestList{Total: 9, Items: []domain.HelpRequest{{ID: 8, RequesterID: 2, Status: "open", ExpiresAt: now.Add(time.Minute),
		MeetingDetails: &private, Input: domain.CreateRequestInput{MeetingDetails: private}, NotifiedHelperCount: 10, DistanceMeters: &distance}}}
	f := domain.RequestFilter{Scope: "nearby", Campus: domain.CampusDongHoa, LocationID: 10, Page: domain.Page{Limit: 1, Offset: 2}}
	r, err := s.List(context.Background(), domain.Session{UserID: 1}, f)
	if err != nil || r.Total != 9 || len(r.Items) != 1 || r.Items[0].MeetingDetails != nil || r.Items[0].ShowNotifiedHelperCount || r.Items[0].Input.MeetingDetails != "" || r.Items[0].DistanceMeters == nil || q.filter != f {
		t.Fatalf("public list: %+v %v", r, err)
	}
	q.list.Items = nil
	r, err = s.List(context.Background(), domain.Session{UserID: 1}, f)
	if err != nil || r.Total != 9 || len(r.Items) != 0 {
		t.Fatal("empty page discarded total", err)
	}
}

func TestQueryExpiryBeforeFilterAndRollback(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "expire_before_expired_filter", true: "query_failure_rolls_back_refund"}[failure], func(t *testing.T) {
			s, q, id, now := newQueryTest(t)
			*now = now.Add(domain.RequestLifetime)
			q.previewOwners, q.currentOwners = []int64{1}, []int64{1}
			q.listFn = func() (domain.RequestList, error) {
				r, err := q.m.View(context.Background(), id)
				if err != nil {
					return domain.RequestList{}, err
				}
				if r.Status != "expired" || q.m.balances[1] != 50 || len(q.m.entries) != 2 {
					t.Fatal("query ran before expiry/refund")
				}
				if failure {
					return domain.RequestList{}, errors.New("query failed")
				}
				return domain.RequestList{Total: 1, Items: []domain.HelpRequest{r}}, nil
			}
			r, err := s.List(context.Background(), domain.Session{UserID: 1}, domain.RequestFilter{Scope: "requested", Status: "expired", Page: domain.Page{Limit: 20}})
			if failure {
				if err == nil || r.Total != 0 || q.m.balances[1] != 40 || len(q.m.entries) != 1 {
					t.Fatal("failed read committed expiry/refund")
				}
			} else if err != nil || r.Total != 1 || !r.Items[0].ShowNotifiedHelperCount {
				t.Fatal("expired requested list omitted requester details", err)
			}
		})
	}
}

func TestQueryDoesNotAcquireLateUserLocks(t *testing.T) {
	s, q, _, _ := newQueryTest(t)
	q.previewOwners = []int64{2}
	q.currentOwners = []int64{1, 2}
	_, err := s.List(context.Background(), domain.Session{UserID: 3}, domain.RequestFilter{Scope: "nearby", Campus: domain.CampusDongHoa, LocationID: 10, Page: domain.Page{Limit: 20}})
	if errorCode(err) != "QUERY_CHANGED" || q.listCalls != 0 || !slices.Equal(q.m.lastLocks, []int64{2, 3}) || len(q.m.entries) != 1 {
		t.Fatal("changed cleanup set acquired users out of order", err)
	}
}

func TestQueryWalletStatisticsAndDescriptions(t *testing.T) {
	s, q, _, _ := newQueryTest(t)
	q.wallet = domain.PointsWallet{Balance: 120, HelpedCount: 8, RequestedCount: 9, TotalTransactions: 30, Transactions: []domain.PointTransaction{{ID: 99, Type: "request_created", Amount: -10}}}
	for _, page := range []domain.Page{{Limit: 1}, {Limit: 20, Offset: 100}} {
		if page.Offset != 0 {
			q.wallet.Transactions = nil
		}
		r, err := s.Wallet(context.Background(), domain.Session{UserID: 1}, page)
		if err != nil || r.Balance != 120 || r.HelpedCount != 8 || r.RequestedCount != 9 || r.TotalTransactions != 30 || q.page != page {
			t.Fatal("wallet statistics changed with page", err)
		}
		if len(r.Transactions) > 0 && r.Transactions[0].Description != "Request created" {
			t.Fatal("ledger description missing")
		}
	}
	q.wallet.Transactions = []domain.PointTransaction{{Type: "unsupported"}}
	if _, err := s.Wallet(context.Background(), domain.Session{UserID: 1}, domain.Page{Limit: 20}); err == nil {
		t.Fatal("unknown ledger type silently accepted")
	}
}

func TestQuerySessionAndPrivateDetail(t *testing.T) {
	s, q, id, _ := newQueryTest(t)
	ctx := context.Background()
	if r, err := s.Detail(ctx, domain.Session{UserID: 1}, id); err != nil || r.MeetingDetails == nil || !r.ShowNotifiedHelperCount {
		t.Fatal("own detail missing", err)
	}
	if r, err := s.Detail(ctx, domain.Session{UserID: 2}, id); err != nil || r.MeetingDetails != nil || r.ShowNotifiedHelperCount {
		t.Fatal("public detail exposed private data", err)
	}
	q.contacts = domain.ContactList{Total: 1, Items: []domain.PublicUser{{ID: 2, DisplayName: "Chosen nickname"}}}
	if r, err := s.Contacts(ctx, domain.Session{UserID: 1}, domain.Page{Limit: 20}); err != nil || r.Total != 1 || len(r.Items) != 1 {
		t.Fatal("contacts query failed", err)
	}
	actor := q.m.actors[1]
	actor.TokenVersion = 1
	q.m.actors[1] = actor
	if _, err := s.Wallet(ctx, domain.Session{UserID: 1}, domain.Page{Limit: 20}); errorCode(err) != "UNAUTHORIZED" {
		t.Fatal("wallet bypassed token revocation")
	}
	if _, err := s.Contacts(ctx, domain.Session{UserID: 1}, domain.Page{Limit: 20}); errorCode(err) != "UNAUTHORIZED" {
		t.Fatal("contacts bypassed token revocation")
	}
	if _, err := s.List(ctx, domain.Session{UserID: 1}, domain.RequestFilter{Scope: "requested", Page: domain.Page{Limit: 20}}); errorCode(err) != "UNAUTHORIZED" {
		t.Fatal("list bypassed token revocation")
	}
}
