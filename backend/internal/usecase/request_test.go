package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type requestKey struct {
	actor int64
	key   string
}
type requestMemory struct {
	mu                    sync.Mutex
	actors                map[int64]domain.AuthUser
	balances              map[int64]int
	requests              map[requestKey]domain.HelpRequest
	entries               []domain.PointEntry
	notified, helperCount int
	lastNotification      domain.NearbyNotification
	location              domain.Location
	failAt                string
	sequence              int64
	assignments           map[int64]domain.Assignment
	events                map[string]domain.Notification
	blocked               map[int64]bool
	assignmentSequence    int64
	lastLocks             []int64
	changedSnapshot       bool
}

func (m *requestMemory) fail(stage string) error {
	if m.failAt == stage {
		return errors.New("injected " + stage)
	}
	return nil
}
func (m *requestMemory) WithinTransaction(_ context.Context, fn func(Repositories) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	balances, requests := maps.Clone(m.balances), maps.Clone(m.requests)
	entries, notified, sequence := append([]domain.PointEntry(nil), m.entries...), m.notified, m.sequence
	assignments, events, assignmentSequence := maps.Clone(m.assignments), maps.Clone(m.events), m.assignmentSequence
	err := fn(Repositories{Requests: m, Wallets: m, Catalog: m, NearbyNotifications: m, Lifecycle: m, Notifications: m})
	if err == nil {
		err = m.fail("commit")
	}
	if err != nil {
		m.balances, m.requests, m.entries, m.notified, m.sequence = balances, requests, entries, notified, sequence
		m.assignments, m.events, m.assignmentSequence = assignments, events, assignmentSequence
	}
	return err
}
func (m *requestMemory) LockActor(_ context.Context, id int64) (domain.AuthUser, error) {
	return m.actors[id], m.fail("lock")
}
func (m *requestMemory) FindByKey(_ context.Context, actor int64, key string) (domain.HelpRequest, bool, error) {
	r, found := m.requests[requestKey{actor, key}]
	if found && m.failAt == "read_after_insert" {
		return r, found, m.fail("read_after_insert")
	}
	return r, found, m.fail("lookup")
}
func (m *requestMemory) LockExpiredUnclaimed(_ context.Context, actor int64, now time.Time) ([]domain.RequestState, error) {
	var states []domain.RequestState
	for _, r := range m.requests {
		if r.RequesterID == actor && r.Status == "open" && m.assignmentFor(r.ID) == nil && r.Helper == nil && !m.blocked[r.ID] && !now.Before(r.ExpiresAt) {
			states = append(states, requestState(r))
		}
	}
	return states, m.fail("expire")
}

func requestState(r domain.HelpRequest) domain.RequestState {
	pointState := "held"
	if r.Status == "completed" {
		pointState = "paid"
	}
	if r.Status == "cancelled" || r.Status == "expired" {
		pointState = "refunded"
	}
	return domain.RequestState{ID: r.ID, RequesterID: r.RequesterID, Status: r.Status, PointState: pointState, ExpiresAt: r.ExpiresAt, HelperDoneAt: r.HelperDoneAt, CompletedAt: r.CompletedAt, ClosedAt: r.ClosedAt, DisputedFromStatus: r.DisputedFromStatus}
}

func (m *requestMemory) SaveState(_ context.Context, s domain.RequestState, _ time.Time) error {
	for key, r := range m.requests {
		if r.ID == s.ID {
			r.Status, r.HelperDoneAt, r.CompletedAt, r.ClosedAt, r.DisputedFromStatus = s.Status, s.HelperDoneAt, s.CompletedAt, s.ClosedAt, s.DisputedFromStatus
			m.requests[key] = r
		}
	}
	return m.fail("state")
}
func (m *requestMemory) CountActive(_ context.Context, actor int64) (int, error) {
	count := 0
	for _, r := range m.requests {
		if r.RequesterID == actor && (r.Status == "open" || r.Status == "in_progress" || r.Status == "awaiting_confirmation" || r.Status == "disputed") {
			count++
		}
	}
	return count, m.fail("count")
}
func (m *requestMemory) Insert(_ context.Context, actor int64, key, hash string, input domain.CreateRequestInput, now time.Time) (int64, error) {
	if err := m.fail("insert"); err != nil {
		return 0, err
	}
	m.sequence++
	details := input.MeetingDetails
	r := domain.HelpRequest{ID: m.sequence, RequesterID: actor, Input: input, InputHash: hash, ClientKey: key, Status: "open", Location: m.location,
		MeetingDetails: &details, CreatedAt: now, ExpiresAt: now.Add(domain.RequestLifetime), Requester: domain.PublicUser{ID: actor, DisplayName: m.actors[actor].DisplayName()}}
	m.requests[requestKey{actor, key}] = r
	return r.ID, nil
}
func (m *requestMemory) SetNotifiedCount(_ context.Context, id int64, count int) error {
	for key, r := range m.requests {
		if r.ID == id {
			r.NotifiedHelperCount = count
			m.requests[key] = r
		}
	}
	return m.fail("set_count")
}
func (m *requestMemory) Balance(_ context.Context, id int64) (int, error) {
	return m.balances[id], m.fail("balance")
}
func (m *requestMemory) Adjust(_ context.Context, id int64, delta int, _ time.Time) error {
	m.balances[id] += delta
	return m.fail("adjust")
}
func (m *requestMemory) Record(_ context.Context, p domain.PointEntry) error {
	m.entries = append(m.entries, p)
	return m.fail("ledger")
}
func (m *requestMemory) CreateNearby(_ context.Context, n domain.NearbyNotification) (int, error) {
	m.lastNotification = n
	m.notified += m.helperCount
	return m.helperCount, m.fail("notify")
}
func (m *requestMemory) FindActiveByID(_ context.Context, id int64) (domain.Location, error) {
	if err := m.fail("location"); err != nil {
		return domain.Location{}, err
	}
	if id != m.location.ID || !m.location.Active {
		return domain.Location{}, domain.InvalidProfile("invalid location")
	}
	return m.location, nil
}
func (m *requestMemory) LockForImport(context.Context) error                        { return nil }
func (m *requestMemory) Upsert(context.Context, domain.Location, time.Time) error   { return nil }
func (m *requestMemory) ClearInactiveAvailability(context.Context, time.Time) error { return nil }

func newRequestTest(t *testing.T, clock func() time.Time) (*Requests, *requestMemory, domain.CreateRequestInput) {
	t.Helper()
	policy, err := domain.NewAcademicPolicy(1, []domain.AcademicRule{{Code: "exam", Patterns: []string{"thi hộ"}}})
	if err != nil {
		t.Fatal(err)
	}
	m := &requestMemory{actors: map[int64]domain.AuthUser{}, balances: map[int64]int{1: 50, 2: 50}, requests: map[requestKey]domain.HelpRequest{}, helperCount: 2,
		location: domain.Location{ID: 10, Campus: domain.CampusDongHoa, Name: "H2", Active: true, Position: domain.Point{Latitude: 10.880698, Longitude: 106.805107}}}
	for _, id := range []int64{1, 2} {
		m.actors[id] = domain.AuthUser{ID: id, Status: "active", Nickname: valuePtr("Nickname"), HomeCampus: valuePtr(domain.CampusDongHoa), DisplayIdentity: "nickname"}
	}
	input := domain.CreateRequestInput{Title: "Borrow a calculator", Description: "For an hour", Category: "small_task", EstimatedMinutes: 10, LocationID: 10, MeetingDetails: "Private lobby"}
	return NewRequests(m, policy, clock), m, input
}

func TestCreateRequestReplayAndCurrentResource(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	s, m, input := newRequestTest(t, func() time.Time { return now })
	key := "request-key-000001"
	r, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, input)
	if err != nil || r.Status != "open" || m.balances[1] != 40 || len(m.entries) != 1 || r.NotifiedHelperCount != 2 || !r.ExpiresAt.Equal(now.Add(30*time.Minute)) {
		t.Fatalf("create: %+v %v", r, err)
	}
	if m.lastNotification.Notification.Body != "" || m.lastNotification.Notification.Title == input.Title || !m.lastNotification.FreshAfter.Equal(now.Add(-15*time.Minute)) {
		t.Fatal("notification privacy/clock incorrect")
	}
	retry := input
	retry.Title = " \t" + input.Title + " \n"
	retry.MeetingDetails = " " + input.MeetingDetails + " "
	for range 2 {
		same, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, retry)
		if err != nil || same.ID != r.ID {
			t.Fatalf("replay: %v", err)
		}
	}
	if m.balances[1] != 40 || len(m.entries) != 1 || m.notified != 2 {
		t.Fatal("replay repeated effects")
	}
	retry.MeetingDetails = "Changed private details"
	if _, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, retry); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("changed input: %v", err)
	}
	// Same key is scoped to the actor, rather than shared across accounts.
	if other, err := s.Create(context.Background(), domain.Session{UserID: 2}, key, input); err != nil || other.ID == r.ID {
		t.Fatalf("actor scope: %v", err)
	}
	// Replay survives catalog/profile changes; it checks current authentication.
	m.location.Active = false
	actor := m.actors[1]
	actor.Nickname = nil
	m.actors[1] = actor
	if _, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, input); err != nil {
		t.Fatal(err)
	}
	now = r.ExpiresAt.Add(-time.Nanosecond)
	if view, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, input); err != nil || view.Status != "open" {
		t.Fatal("expired before deadline")
	}
	now = r.ExpiresAt
	view, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, input)
	if err != nil || view.Status != "expired" || m.balances[1] != 50 || len(m.entries) != 3 {
		t.Fatalf("expiry/refund at deadline: %+v %v", view, err)
	}
	now = now.Add(domain.PrivateRequestLifetime)
	view, err = s.Create(context.Background(), domain.Session{UserID: 1}, key, input)
	if err != nil || view.MeetingDetails != nil || len(m.entries) != 3 {
		t.Fatal("replay restored retained private data or refunded twice")
	}
	actor.Status = "suspended"
	m.actors[1] = actor
	if _, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, input); errorCode(err) != "ACCOUNT_FORBIDDEN" {
		t.Fatal("replay bypassed account status")
	}
}

func errorCode(err error) string {
	var expected *domain.Error
	if errors.As(err, &expected) {
		return expected.Code
	}
	return ""
}

func TestCreateRequestGuardsAndRollback(t *testing.T) {
	for _, stage := range []string{"lock", "lookup", "expire", "location", "count", "balance", "insert", "adjust", "ledger", "notify", "set_count", "read_after_insert", "commit"} {
		t.Run(stage, func(t *testing.T) {
			s, m, input := newRequestTest(t, time.Now)
			m.failAt = stage
			if r, err := s.Create(context.Background(), domain.Session{UserID: 1}, "request-key-000001", input); err == nil || r.ID != 0 {
				t.Fatal("failure did not propagate")
			}
			if m.balances[1] != 50 || len(m.requests) != 0 || len(m.entries) != 0 || m.notified != 0 {
				t.Fatal("partial effects survived rollback")
			}
		})
	}
	for _, test := range []struct {
		name, expected string
		change         func(*requestMemory, *domain.CreateRequestInput)
	}{
		{"incomplete", "PROFILE_INCOMPLETE", func(m *requestMemory, _ *domain.CreateRequestInput) {
			a := m.actors[1]
			a.HomeCampus = nil
			m.actors[1] = a
		}},
		{"insufficient", "INSUFFICIENT_POINTS", func(m *requestMemory, _ *domain.CreateRequestInput) { m.balances[1] = 9 }},
		{"academic", "ACADEMIC_CONTENT_PROHIBITED", func(_ *requestMemory, i *domain.CreateRequestInput) { i.MeetingDetails = "Nhờ THI HỘ" }},
		{"inactive", "INVALID_INPUT", func(m *requestMemory, _ *domain.CreateRequestInput) { m.location.Active = false }},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, m, input := newRequestTest(t, time.Now)
			test.change(m, &input)
			before := m.balances[1]
			if _, err := s.Create(context.Background(), domain.Session{UserID: 1}, "request-key-000001", input); errorCode(err) != test.expected {
				t.Fatalf("expected %s: %v", test.expected, err)
			}
			if m.balances[1] != before || len(m.requests) != 0 || len(m.entries) != 0 || m.notified != 0 {
				t.Fatal("rejected request had side effects")
			}
		})
	}
}

func TestConcurrentCreationLimitWalletAndIdempotency(t *testing.T) {
	for _, test := range []struct {
		name              string
		balance, expected int
		sameKey           bool
	}{{"cap", 100, 3, false}, {"wallet", 25, 2, false}, {"same_key", 50, 1, true}} {
		t.Run(test.name, func(t *testing.T) {
			s, m, input := newRequestTest(t, time.Now)
			m.balances[1] = test.balance
			results := make(chan error, 12)
			var wg sync.WaitGroup
			for i := range 12 {
				wg.Go(func() {
					key := fmt.Sprintf("request-key-%016d", i)
					if test.sameKey {
						key = "request-key-000001"
					}
					_, err := s.Create(context.Background(), domain.Session{UserID: 1}, key, input)
					results <- err
				})
			}
			wg.Wait()
			close(results)
			for err := range results {
				if err != nil && errorCode(err) != "ACTIVE_REQUEST_LIMIT" && errorCode(err) != "INSUFFICIENT_POINTS" {
					t.Fatal(err)
				}
			}
			if len(m.requests) != test.expected || m.balances[1] != test.balance-10*test.expected || len(m.entries) != test.expected || m.notified != 2*test.expected {
				t.Fatal("concurrent creation broke request/wallet/idempotency invariant")
			}
		})
	}
}

func TestActiveRequestStatesAndExpiryFreeSlot(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	s, m, input := newRequestTest(t, func() time.Time { return now })
	ctx := context.Background()
	for i, status := range []string{"in_progress", "awaiting_confirmation", "disputed"} {
		key := fmt.Sprintf("request-key-%016d", i)
		r, err := s.Create(ctx, domain.Session{UserID: 1}, key, input)
		if err != nil {
			t.Fatal(err)
		}
		r.Status = status
		m.requests[requestKey{1, key}] = r
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-new-001", input); errorCode(err) != "ACTIVE_REQUEST_LIMIT" {
		t.Fatal("active lifecycle states did not count toward limit")
	}
	oldKey := requestKey{1, "request-key-0000000000000000"}
	old := m.requests[oldKey]
	old.Status = "completed"
	m.requests[oldKey] = old
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-new-001", input); err != nil {
		t.Fatal("completed request consumed active slot", err)
	}
	// Expire the sole unclaimed open request; in-progress/awaiting/disputed work
	// must survive passing its original acceptance deadline.
	now = now.Add(domain.RequestLifetime)
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-new-002", input); err != nil {
		t.Fatal("expired open request did not release slot", err)
	}
	refunded := 0
	for _, entry := range m.entries {
		if entry.Type == "request_refunded" {
			refunded++
		}
	}
	if refunded != 1 || m.balances[1] != 10 {
		t.Fatalf("expiry freed incorrect requests/wallet: refunds=%d balance=%d", refunded, m.balances[1])
	}
}

func TestFailedCreationRollsBackEarlierExpiryRefund(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	s, m, input := newRequestTest(t, func() time.Time { return now })
	ctx := context.Background()
	key := "request-key-000001"
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, key, input); err != nil {
		t.Fatal(err)
	}
	now = now.Add(domain.RequestLifetime)
	m.failAt = "notify"
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-000002", input); err == nil {
		t.Fatal("notification failure ignored")
	}
	if len(m.requests) != 1 || m.requests[requestKey{1, key}].Status != "open" || m.balances[1] != 40 || len(m.entries) != 1 || m.notified != 2 {
		t.Fatal("expiry/refund survived failed creation")
	}
	m.failAt = ""
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, "request-key-000002", input); err != nil {
		t.Fatal(err)
	}
	if len(m.requests) != 2 || m.requests[requestKey{1, key}].Status != "expired" || m.balances[1] != 40 || len(m.entries) != 3 || m.notified != 4 {
		t.Fatal("retry did not atomically expire and create")
	}
}
