package usecase

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

func (m *requestMemory) assignmentFor(id int64) *domain.Assignment {
	for _, a := range m.assignments {
		if a.RequestID == id && a.WithdrawnAt == nil {
			copy := a
			return &copy
		}
	}
	return nil
}
func (m *requestMemory) participants(id int64) (domain.Participants, error) {
	for _, r := range m.requests {
		if r.ID == id {
			p := domain.Participants{RequesterID: r.RequesterID}
			if a := m.assignmentFor(id); a != nil {
				p.AssignmentID, p.HelperID = a.ID, a.HelperID
			}
			return p, nil
		}
	}
	return domain.Participants{}, domain.RequestNotFound()
}
func (m *requestMemory) Participants(_ context.Context, id int64) (domain.Participants, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, err := m.participants(id)
	if m.changedSnapshot {
		p.AssignmentID++
	}
	return p, err
}
func (m *requestMemory) DueRequesterIDs(_ context.Context, now time.Time, limit int) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[int64]bool{}
	for _, r := range m.requests {
		if r.Status == "open" && !now.Before(r.ExpiresAt) && m.assignmentFor(r.ID) == nil && !m.blocked[r.ID] {
			seen[r.RequesterID] = true
		}
	}
	var ids []int64
	for id := range seen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}
func (m *requestMemory) LockUsers(_ context.Context, ids []int64) ([]domain.AuthUser, error) {
	m.lastLocks = append([]int64(nil), ids...)
	var users []domain.AuthUser
	for _, id := range ids {
		if user, ok := m.actors[id]; ok {
			users = append(users, user)
		}
	}
	return users, m.fail("lock_users")
}
func (m *requestMemory) LockRequest(_ context.Context, id int64) (domain.RequestState, error) {
	for _, r := range m.requests {
		if r.ID == id {
			return requestState(r), m.fail("lock_request")
		}
	}
	return domain.RequestState{}, domain.RequestNotFound()
}
func (m *requestMemory) LockAssignment(_ context.Context, id int64) (*domain.Assignment, error) {
	return m.assignmentFor(id), m.fail("lock_assignment")
}
func (m *requestMemory) HasBlockingReports(_ context.Context, id int64) (bool, error) {
	return m.blocked[id], m.fail("reports")
}
func (m *requestMemory) CreateAssignment(_ context.Context, id, helper int64, now time.Time) (domain.Assignment, error) {
	if m.assignments == nil {
		m.assignments = map[int64]domain.Assignment{}
	}
	m.assignmentSequence++
	a := domain.Assignment{ID: m.assignmentSequence, RequestID: id, HelperID: helper, AcceptedAt: now}
	m.assignments[a.ID] = a
	return a, m.fail("assignment")
}
func (m *requestMemory) EndAssignment(_ context.Context, id int64, withdraw bool, now time.Time) error {
	a := m.assignments[id]
	a.EndedAt = &now
	if withdraw {
		a.WithdrawnAt = &now
	}
	m.assignments[id] = a
	return m.fail("end_assignment")
}
func (m *requestMemory) View(_ context.Context, id int64) (domain.HelpRequest, error) {
	for _, r := range m.requests {
		if r.ID == id {
			r.Requester.DisplayName = m.actors[r.RequesterID].DisplayName()
			r.Helper = nil
			r.AcceptedAt = nil
			if a := m.assignmentFor(id); a != nil {
				r.Helper = &domain.PublicUser{ID: a.HelperID, DisplayName: m.actors[a.HelperID].DisplayName()}
				r.AcceptedAt = &a.AcceptedAt
				r.HelperMeetingDetails = r.MeetingDetails
				r.AssignmentEndedAt = a.EndedAt
			}
			return r, m.fail("view")
		}
	}
	return domain.HelpRequest{}, domain.RequestNotFound()
}
func (m *requestMemory) Create(_ context.Context, n domain.Notification) (bool, error) {
	if m.events == nil {
		m.events = map[string]domain.Notification{}
	}
	u := m.actors[n.UserID]
	key := fmt.Sprintf("%d:%s", n.UserID, n.EventKey)
	if _, found := m.events[key]; found || u.Status != "active" || !u.NotificationsEnabled {
		return false, nil
	}
	m.events[key] = n
	return true, m.fail("notification")
}

func newLifecycleTest(t *testing.T) (*Lifecycle, *requestMemory, int64, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	create, m, input := newRequestTest(t, func() time.Time { return now })
	for _, id := range []int64{1, 2, 3, 4} {
		m.actors[id] = domain.AuthUser{ID: id, Status: "active", Nickname: valuePtr(fmt.Sprintf("user%d", id)), HomeCampus: valuePtr(domain.CampusDongHoa), DisplayIdentity: "nickname", NotificationsEnabled: true}
	}
	m.balances[3], m.balances[4] = 50, 50
	r, err := create.Create(context.Background(), domain.Session{UserID: 1}, "request-key-000001", input)
	if err != nil {
		t.Fatal(err)
	}
	return NewLifecycle(m, m, func() time.Time { return now }), m, r.ID, &now
}

func TestLifecycleAcceptDoneCompleteAndRetries(t *testing.T) {
	s, m, id, now := newLifecycleTest(t)
	ctx := context.Background()
	accepted, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest)
	if err != nil || accepted.Status != "in_progress" || accepted.Helper == nil || accepted.MeetingDetails == nil || accepted.ShowNotifiedHelperCount || len(m.assignments) != 1 {
		t.Fatalf("accept: %+v %v", accepted, err)
	}
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil || len(m.assignments) != 1 || len(m.events) != 1 {
		t.Fatal("accept retry duplicated effects", err)
	}
	*now = now.Add(31 * time.Minute)
	done, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone)
	if err != nil || done.Status != "awaiting_confirmation" || done.HelperDoneAt == nil || m.balances[2] != 50 || len(m.entries) != 1 {
		t.Fatal("mark-done settled or expired assigned work", err)
	}
	stamp := *done.HelperDoneAt
	*now = now.Add(time.Minute)
	done, err = s.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone)
	if err != nil || !done.HelperDoneAt.Equal(stamp) || len(m.events) != 2 {
		t.Fatal("mark-done retry changed timestamp/event", err)
	}
	completed, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest)
	if err != nil || completed.Status != "completed" || completed.CompletedAt == nil || completed.ClosedAt == nil || !completed.CompletedAt.Equal(*completed.ClosedAt) || m.balances[2] != 60 || m.balances[1] != 40 || len(m.entries) != 2 || !completed.ShowNotifiedHelperCount {
		t.Fatalf("complete: %+v %v", completed, err)
	}
	a := m.assignmentFor(id)
	if a == nil || a.EndedAt == nil || a.WithdrawnAt != nil {
		t.Fatal("final helper was not retained")
	}
	if _, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil || len(m.entries) != 2 || len(m.events) != 4 {
		t.Fatal("complete retry duplicated settlement", err)
	}
	if _, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CancelRequest); errorCode(err) != "REQUEST_STATE_CONFLICT" {
		t.Fatal("cancel reopened completed settlement", err)
	}
	*now = now.Add(domain.PrivateRequestLifetime)
	view, err := s.Read(ctx, domain.Session{UserID: 2}, id)
	if err != nil || view.MeetingDetails != nil || view.ShowNotifiedHelperCount {
		t.Fatal("retention/count privacy on helper read", err)
	}
	if !slices.Equal(m.lastLocks, []int64{1, 2}) {
		t.Fatal("participants were not locked in ID order")
	}
}

func TestLifecycleWithdrawalBoundaryAndPrivacy(t *testing.T) {
	for _, delta := range []time.Duration{domain.RequestLifetime - time.Nanosecond, domain.RequestLifetime, domain.RequestLifetime + time.Nanosecond} {
		t.Run(delta.String(), func(t *testing.T) {
			s, m, id, now := newLifecycleTest(t)
			ctx := context.Background()
			if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
			original := m.assignmentFor(id).ID
			deadline := now.Add(domain.RequestLifetime)
			*now = now.Add(delta)
			if r, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil || r.ID != 0 {
				t.Fatal("withdraw exposed a private response", err)
			}
			a := m.assignments[original]
			if a.WithdrawnAt == nil || a.EndedAt == nil || !a.WithdrawnAt.Equal(*a.EndedAt) {
				t.Fatal("withdrawal timestamps incorrect")
			}
			if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
				t.Fatal("withdrawn helper retained mutation permission", err)
			}
			view, err := s.Read(ctx, domain.Session{UserID: 2}, id)
			if delta < domain.RequestLifetime {
				if err != nil || view.Status != "open" || view.MeetingDetails != nil || m.balances[1] != 40 || !view.ExpiresAt.Equal(deadline) || m.notified != 2 {
					t.Fatal("reopen changed deadline/hold or exposed private data", err)
				}
				next, err := s.Act(ctx, domain.Session{UserID: 3}, id, domain.AcceptRequest)
				if err != nil || next.Helper.ID != 3 || m.assignmentFor(id).ID == original || m.notified != 2 {
					t.Fatal("new helper did not get a new assignment", err)
				}
				if _, err := s.Read(ctx, domain.Session{UserID: 2}, id); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
					t.Fatal("withdrawn helper read the new assignment", err)
				}
			} else if errorCode(err) != "PARTICIPANT_FORBIDDEN" || m.balances[1] != 50 || len(m.entries) != 2 {
				t.Fatal("late withdrawal did not expire/refund once", err)
			}
		})
	}
}

func TestLifecycleExpiryCommitsBeforeConflictAndReadDenial(t *testing.T) {
	for _, mode := range []string{"accept", "cancel", "read", "job"} {
		t.Run(mode, func(t *testing.T) {
			s, m, id, now := newLifecycleTest(t)
			*now = now.Add(domain.RequestLifetime)
			var err error
			switch mode {
			case "accept":
				_, err = s.Act(context.Background(), domain.Session{UserID: 2}, id, domain.AcceptRequest)
			case "cancel":
				_, err = s.Act(context.Background(), domain.Session{UserID: 1}, id, domain.CancelRequest)
			case "read":
				_, err = s.Read(context.Background(), domain.Session{UserID: 2}, id)
			case "job":
				var count int
				count, err = s.ExpireDue(context.Background(), 100)
				if count != 1 {
					t.Fatal("expiry job count incorrect")
				}
			}
			if mode == "read" && errorCode(err) != "PARTICIPANT_FORBIDDEN" {
				t.Fatal(err)
			}
			if (mode == "accept" || mode == "cancel") && errorCode(err) != "REQUEST_STATE_CONFLICT" {
				t.Fatal(err)
			}
			if mode == "job" && err != nil {
				t.Fatal(err)
			}
			state, _ := m.LockRequest(context.Background(), id)
			if state.Status != "expired" || m.balances[1] != 50 || len(m.entries) != 2 {
				t.Fatal("expiry was rolled back with action conflict/read denial")
			}
			if count, err := s.ExpireDue(context.Background(), 100); err != nil || count != 0 || len(m.entries) != 2 {
				t.Fatal("worker refunded twice", err)
			}
		})
	}
}

func TestLifecycleGuardsAndRollback(t *testing.T) {
	for _, stage := range []string{"lock_users", "lock_request", "lock_assignment", "reports", "assignment", "state", "notification", "view", "commit"} {
		t.Run("accept_"+stage, func(t *testing.T) {
			s, m, id, _ := newLifecycleTest(t)
			m.failAt = stage
			if _, err := s.Act(context.Background(), domain.Session{UserID: 2}, id, domain.AcceptRequest); err == nil {
				t.Fatal("failure ignored")
			}
			state, _ := m.LockRequest(context.Background(), id)
			if state.Status != "open" || len(m.assignments) != 0 || len(m.events) != 0 || len(m.entries) != 1 {
				t.Fatal("accept partially committed")
			}
		})
	}
	for _, stage := range []string{"end_assignment", "state", "adjust", "ledger", "notification", "view", "commit"} {
		t.Run("complete_"+stage, func(t *testing.T) {
			s, m, id, _ := newLifecycleTest(t)
			if _, err := s.Act(context.Background(), domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
			m.failAt = stage
			if _, err := s.Act(context.Background(), domain.Session{UserID: 1}, id, domain.CompleteRequest); err == nil {
				t.Fatal("failure ignored")
			}
			state, _ := m.LockRequest(context.Background(), id)
			if state.Status != "in_progress" || m.assignmentFor(id).EndedAt != nil || m.balances[2] != 50 || len(m.entries) != 1 || len(m.events) != 1 {
				t.Fatal("completion partially committed")
			}
		})
	}
	s, m, id, _ := newLifecycleTest(t)
	ctx := context.Background()
	if _, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.AcceptRequest); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("self-accept permitted")
	}
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.CompleteRequest); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("nonrequester completed")
	}
	m.changedSnapshot = true
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); errorCode(err) != "REQUEST_CHANGED" {
		t.Fatal("participant change was not revalidated")
	}
	m.changedSnapshot = false
	m.blocked = map[int64]bool{id: true}
	if _, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CancelRequest); errorCode(err) != "REQUEST_DISPUTED" {
		t.Fatal("blocker allowed refund")
	}
}

func TestLifecycleConcurrentAcceptAndSettlement(t *testing.T) {
	s, m, id, _ := newLifecycleTest(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, helper := range []int64{2, 3} {
		wg.Go(func() { _, err := s.Act(ctx, domain.Session{UserID: helper}, id, domain.AcceptRequest); results <- err })
	}
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		} else if errorCode(err) != "REQUEST_CHANGED" && errorCode(err) != "REQUEST_STATE_CONFLICT" {
			t.Fatal(err)
		}
	}
	if winners != 1 || len(m.assignments) != 1 {
		t.Fatal("multiple helper assignments won")
	}
	results = make(chan error, 2)
	for _, action := range []domain.RequestAction{domain.CompleteRequest, domain.CancelRequest} {
		wg.Go(func() { _, err := s.Act(ctx, domain.Session{UserID: 1}, id, action); results <- err })
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil && errorCode(err) != "REQUEST_STATE_CONFLICT" {
			t.Fatal(err)
		}
	}
	if len(m.entries) != 2 {
		t.Fatal("competing closure wrote multiple settlements")
	}
	view, _ := m.View(ctx, id)
	if view.Status != "completed" && view.Status != "cancelled" {
		t.Fatal("request did not reach one terminal state")
	}
}

func TestLifecycleEligibilityAndDisputeGuards(t *testing.T) {
	s, m, id, now := newLifecycleTest(t)
	ctx := context.Background()
	actor := m.actors[2]
	actor.Nickname = nil
	m.actors[2] = actor
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); errorCode(err) != "PROFILE_INCOMPLETE" {
		t.Fatal("incomplete helper accepted")
	}
	actor.Nickname = valuePtr("Helper")
	m.actors[2] = actor
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(domain.RequestLifetime)
	if count, err := s.ExpireDue(ctx, 100); err != nil || count != 0 || len(m.entries) != 1 {
		t.Fatal("worker expired assigned work", err)
	}
	for key, r := range m.requests {
		if r.ID == id {
			r.Status = "disputed"
			r.DisputedFromStatus = valuePtr("in_progress")
			m.requests[key] = r
		}
	}
	for _, test := range []struct {
		actor  int64
		action domain.RequestAction
	}{{1, domain.CompleteRequest}, {1, domain.CancelRequest}, {2, domain.WithdrawRequest}, {2, domain.MarkRequestDone}, {2, domain.AcceptRequest}} {
		if _, err := s.Act(ctx, domain.Session{UserID: test.actor}, id, test.action); errorCode(err) != "REQUEST_DISPUTED" {
			t.Fatalf("disputed action %s: %v", test.action, err)
		}
	}
	if len(m.entries) != 1 || m.balances[1] != 40 || m.balances[2] != 50 {
		t.Fatal("dispute changed settlement")
	}
	actor.TokenVersion = 1
	m.actors[2] = actor
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone); errorCode(err) != "UNAUTHORIZED" {
		t.Fatal("revoked session reached lifecycle")
	}
	actor.TokenVersion = 0
	actor.Status = "suspended"
	m.actors[2] = actor
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone); errorCode(err) != "REQUEST_DISPUTED" {
		t.Fatal("suspended actor bypassed the dispute guard")
	}
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); errorCode(err) != "ACCOUNT_FORBIDDEN" {
		t.Fatal("suspended actor accepted work")
	}
}

func TestClosedRetryDoesNotReopenSettlementForLaterReport(t *testing.T) {
	s, m, id, _ := newLifecycleTest(t)
	ctx := context.Background()
	if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	m.blocked = map[int64]bool{id: true}
	if r, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil || r.Status != "completed" || len(m.entries) != 2 {
		t.Fatal("later report changed an existing settlement", err)
	}
}

func TestCancellationRefundsOnceFromEveryAllowedState(t *testing.T) {
	for _, status := range []string{"open", "in_progress", "awaiting_confirmation"} {
		t.Run(status, func(t *testing.T) {
			s, m, id, _ := newLifecycleTest(t)
			ctx := context.Background()
			if status != "open" {
				if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
					t.Fatal(err)
				}
			}
			if status == "awaiting_confirmation" {
				if _, err := s.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone); err != nil {
					t.Fatal(err)
				}
			}
			before := len(m.events)
			r, err := s.Act(ctx, domain.Session{UserID: 1}, id, domain.CancelRequest)
			if err != nil || r.Status != "cancelled" || r.ClosedAt == nil || r.CompletedAt != nil || m.balances[1] != 50 || m.balances[2] != 50 || len(m.entries) != 2 {
				t.Fatal("cancellation did not refund requester exactly once", err)
			}
			expected := before
			if status != "open" {
				expected++
				if m.assignmentFor(id).EndedAt == nil {
					t.Fatal("cancel retained an unended assignment")
				}
			}
			if len(m.events) != expected {
				t.Fatal("cancellation notified the wrong participant")
			}
			r, err = s.Act(ctx, domain.Session{UserID: 1}, id, domain.CancelRequest)
			if err != nil || len(m.entries) != 2 || len(m.events) != expected || m.balances[1] != 50 {
				t.Fatal("cancel retry repeated effects", err)
			}
			if _, err := s.Read(ctx, domain.Session{UserID: 3}, id); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
				t.Fatal("outsider read closed request")
			}
		})
	}
}
