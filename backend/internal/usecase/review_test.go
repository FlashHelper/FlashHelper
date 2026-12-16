package usecase

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type reviewMemory struct {
	mu       sync.Mutex
	m        *requestMemory
	items    map[requestKey]domain.Review
	sequence int64
	fail     string
	lookups  int
	lists    int
}

func (q *reviewMemory) WithinTransaction(ctx context.Context, fn func(Repositories) error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	before, sequence := maps.Clone(q.items), q.sequence
	err := q.m.WithinTransaction(ctx, func(repos Repositories) error { repos.Reviews = q; return fn(repos) })
	if err != nil {
		q.items, q.sequence = before, sequence
	}
	return err
}

func (q *reviewMemory) view(v domain.Review) domain.Review {
	v.Reviewer = domain.PublicUser{ID: v.ReviewerID, DisplayName: q.m.actors[v.ReviewerID].DisplayName()}
	v.Reviewee = domain.PublicUser{ID: v.RevieweeID, DisplayName: q.m.actors[v.RevieweeID].DisplayName()}
	return v
}

func (q *reviewMemory) List(_ context.Context, assignmentID int64) (domain.ReviewList, error) {
	q.lists++
	if q.fail == "list" {
		return domain.ReviewList{}, errors.New("review list failed")
	}
	result := domain.ReviewList{Items: make([]domain.Review, 0)}
	for _, v := range q.items {
		if v.AssignmentID == assignmentID {
			result.Items = append(result.Items, q.view(v))
		}
	}
	slices.SortFunc(result.Items, func(a, b domain.Review) int {
		if a.CreatedAt.After(b.CreatedAt) || (a.CreatedAt.Equal(b.CreatedAt) && a.ID > b.ID) {
			return -1
		}
		return 1
	})
	result.Total = len(result.Items)
	return result, nil
}

func (q *reviewMemory) FindByKey(_ context.Context, actor int64, key string) (domain.Review, bool, error) {
	q.lookups++
	v, found := q.items[requestKey{actor, key}]
	if q.fail == "lookup" || (found && q.fail == "read_after_insert") {
		return domain.Review{}, false, errors.New("review lookup failed")
	}
	return q.view(v), found, nil
}

func (q *reviewMemory) Exists(_ context.Context, assignmentID, actor int64) (bool, error) {
	if q.fail == "exists" {
		return false, errors.New("review existence lookup failed")
	}
	for _, v := range q.items {
		if v.AssignmentID == assignmentID && v.ReviewerID == actor {
			return true, nil
		}
	}
	return false, nil
}

func (q *reviewMemory) Insert(_ context.Context, v domain.Review, key string) error {
	q.sequence++
	v.ID = q.sequence
	q.items[requestKey{v.ReviewerID, key}] = v
	if q.fail == "insert" {
		return errors.New("review insert failed")
	}
	return nil
}

func newReviewTest(t *testing.T) (*Reviews, *Lifecycle, *reviewMemory, int64, *time.Time) {
	t.Helper()
	life, m, id, now := newLifecycleTest(t)
	for _, step := range []struct {
		actor  int64
		action domain.RequestAction
	}{{2, domain.AcceptRequest}, {1, domain.CompleteRequest}} {
		if _, err := life.Act(context.Background(), domain.Session{UserID: step.actor}, id, step.action); err != nil {
			t.Fatal(err)
		}
	}
	q := &reviewMemory{m: m, items: make(map[requestKey]domain.Review)}
	return NewReviews(NewLifecycle(m, q, func() time.Time { return *now })), life, q, id, now
}

func TestReviewsListOnlyFinalParticipants(t *testing.T) {
	s, _, q, id, now := newReviewTest(t)
	a := q.m.assignmentFor(id)
	q.items[requestKey{1, "review-key-000001"}] = domain.Review{ID: 1, RequestID: id, AssignmentID: a.ID, ReviewerID: 1, RevieweeID: 2, Input: domain.ReviewInput{Rating: 5, FeedbackText: "Private feedback"}, CreatedAt: *now}
	q.items[requestKey{3, "review-key-000002"}] = domain.Review{ID: 2, RequestID: id + 1, AssignmentID: a.ID + 1, ReviewerID: 3, RevieweeID: 4}
	for _, actor := range []int64{1, 2} {
		result, err := s.List(context.Background(), domain.Session{UserID: actor}, id)
		if err != nil || result.Total != 1 || len(result.Items) != 1 || result.Items[0].Input.FeedbackText != "Private feedback" {
			t.Fatalf("participant %d list: %+v %v", actor, result, err)
		}
	}
	before := q.lists
	if _, err := s.List(context.Background(), domain.Session{UserID: 3}, id); errorCode(err) != "PARTICIPANT_FORBIDDEN" || q.lists != before {
		t.Fatal("outsider reached private feedback", err)
	}
	if _, err := s.List(context.Background(), domain.Session{UserID: 1}, id+100); errorCode(err) != "NOT_FOUND" {
		t.Fatal("missing request not distinguished from forbidden", err)
	}
}

func TestReviewsListFailuresDoNotReturnFeedback(t *testing.T) {
	for _, stage := range []string{"lock_users", "lock_request", "lock_assignment", "list", "commit"} {
		s, _, q, id, _ := newReviewTest(t)
		if stage == "list" {
			q.fail = stage
		} else {
			q.m.failAt = stage
		}
		result, err := s.List(context.Background(), domain.Session{UserID: 1}, id)
		if err == nil || len(result.Items) != 0 || result.Total != 0 {
			t.Fatalf("%s failure returned data: %+v %v", stage, result, err)
		}
	}
}

func TestReviewsCreateCanonicalReplayAndCounterpart(t *testing.T) {
	s, _, q, id, now := newReviewTest(t)
	ctx := context.Background()
	key := "review-key-000001"
	input := domain.ReviewInput{Rating: 5, FeedbackText: "  To\u0300a H2\r\nCảm  ơn  "}
	entries, events := len(q.m.entries), len(q.m.events)
	first, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, input)
	if err != nil || first.ID == 0 || first.ReviewerID != 1 || first.RevieweeID != 2 || first.Input.FeedbackText != "Tòa H2\nCảm  ơn" || !first.CreatedAt.Equal(*now) || first.CreatedAt.Location() != time.UTC {
		t.Fatalf("create: %+v %v", first, err)
	}
	*now = now.Add(48 * time.Hour)
	actor := q.m.actors[2]
	actor.Nickname = valuePtr("Current name")
	q.m.actors[2] = actor
	second, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, domain.ReviewInput{Rating: 5, FeedbackText: "Tòa H2\nCảm  ơn"})
	if err != nil || second.ID != first.ID || !second.CreatedAt.Equal(first.CreatedAt) || second.Reviewee.DisplayName != "Current name" || len(q.items) != 1 {
		t.Fatalf("canonical replay/current identity: %+v %v", second, err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, domain.ReviewInput{Rating: 4, FeedbackText: input.FeedbackText}); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("changed rating reused key", err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, domain.ReviewInput{Rating: 5, FeedbackText: "changed"}); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("changed feedback reused key", err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "another-review-key", input); errorCode(err) != "REVIEW_ALREADY_EXISTS" {
		t.Fatal("second review was accepted", err)
	}
	other, err := s.Create(ctx, domain.Session{UserID: 2}, id, key, domain.ReviewInput{Rating: 4})
	if err != nil || other.ReviewerID != 2 || other.RevieweeID != 1 || other.Input.FeedbackText != "" || len(q.items) != 2 {
		t.Fatalf("reverse review: %+v %v", other, err)
	}
	result, err := s.List(ctx, domain.Session{UserID: 1}, id)
	if err != nil || result.Total != 2 || result.Items[0].ID != other.ID {
		t.Fatal("both reviews not visible newest first", err)
	}
	if len(q.m.entries) != entries || len(q.m.events) != events || q.m.balances[1] != 40 || q.m.balances[2] != 60 {
		t.Fatal("review changed points or emitted an unspecified notification")
	}
}

func TestReviewsKeyCannotMoveToAnotherRequest(t *testing.T) {
	s, _, q, id, _ := newReviewTest(t)
	ctx := context.Background()
	input := domain.ReviewInput{Rating: 5}
	key := "review-key-000001"
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, input); err != nil {
		t.Fatal(err)
	}
	var copy domain.HelpRequest
	for _, r := range q.m.requests {
		if r.ID == id {
			copy = r
		}
	}
	copy.ID = id + 1
	q.m.requests[requestKey{1, "other-request-key"}] = copy
	a := *q.m.assignmentFor(id)
	a.ID, a.RequestID = a.ID+1, copy.ID
	q.m.assignments[a.ID] = a
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, copy.ID, key, input); errorCode(err) != "IDEMPOTENCY_CONFLICT" || len(q.items) != 1 {
		t.Fatal("review key moved to another request", err)
	}
}

func TestReviewsAccessAndSessionAreCheckedBeforeReplay(t *testing.T) {
	for _, action := range []string{"list", "create"} {
		for _, mode := range []string{"outsider", "withdrawn", "revoked", "suspended", "deleted", "changed", "open", "in_progress", "awaiting_confirmation", "disputed", "cancelled", "expired"} {
			t.Run(action+"_"+mode, func(t *testing.T) {
				s, _, q, id, now := newReviewTest(t)
				ctx := context.Background()
				key, input := "review-key-000001", domain.ReviewInput{Rating: 5}
				if _, err := s.Create(ctx, domain.Session{UserID: 2}, id, key, input); err != nil {
					t.Fatal(err)
				}
				session, want := domain.Session{UserID: 2}, "REQUEST_STATE_CONFLICT"
				switch mode {
				case "outsider":
					session.UserID, want = 3, "PARTICIPANT_FORBIDDEN"
				case "withdrawn":
					a := *q.m.assignmentFor(id)
					a.WithdrawnAt = now
					q.m.assignments[a.ID] = a
					want = "PARTICIPANT_FORBIDDEN"
				case "changed":
					q.m.changedSnapshot, want = true, "REQUEST_CHANGED"
				case "revoked", "suspended", "deleted":
					u := q.m.actors[2]
					if mode == "revoked" {
						u.TokenVersion++
						want = "UNAUTHORIZED"
					} else {
						u.Status, want = mode, "ACCOUNT_FORBIDDEN"
					}
					q.m.actors[2] = u
				default:
					for k, r := range q.m.requests {
						r.Status = mode
						q.m.requests[k] = r
					}
				}
				lookups, lists := q.lookups, q.lists
				var err error
				if action == "list" {
					_, err = s.List(ctx, session, id)
				} else {
					_, err = s.Create(ctx, session, id, key, input)
				}
				if mode == "suspended" && action == "list" {
					if err != nil || q.lists != lists+1 {
						t.Fatal("suspended participant cannot read retained reviews", err)
					}
					return
				}
				if errorCode(err) != want || q.lookups != lookups || q.lists != lists || len(q.items) != 1 {
					t.Fatalf("access guard/replay: %v want=%s", err, want)
				}
			})
		}
	}
}

func TestReviewsInvalidInputAndFailuresRollBack(t *testing.T) {
	for _, stage := range []string{"lock_users", "lock_request", "lock_assignment", "lookup", "exists", "insert", "read_after_insert", "commit"} {
		s, _, q, id, _ := newReviewTest(t)
		if slices.Contains([]string{"lookup", "exists", "insert", "read_after_insert"}, stage) {
			q.fail = stage
		} else {
			q.m.failAt = stage
		}
		result, err := s.Create(context.Background(), domain.Session{UserID: 1}, id, "review-key-000001", domain.ReviewInput{Rating: 5})
		if err == nil || result.ID != 0 || len(q.items) != 0 {
			t.Fatalf("%s failure returned/committed review: %+v %v", stage, result, err)
		}
	}
	s, _, q, id, _ := newReviewTest(t)
	for _, test := range []struct {
		key   string
		input domain.ReviewInput
	}{{"short", domain.ReviewInput{Rating: 5}}, {"review-key-000001", domain.ReviewInput{Rating: 0}}, {"review-key-000001", domain.ReviewInput{Rating: 5, FeedbackText: "bad\x00text"}}} {
		if _, err := s.Create(context.Background(), domain.Session{UserID: 1}, id, test.key, test.input); errorCode(err) != "INVALID_INPUT" || q.lookups != 0 {
			t.Fatal("invalid input reached repository", err)
		}
	}
}

func TestReviewsConcurrentReplayCreatesOneReview(t *testing.T) {
	s, _, q, id, _ := newReviewTest(t)
	results := make(chan error, 8)
	for range 8 {
		go func() {
			_, err := s.Create(context.Background(), domain.Session{UserID: 1}, id, "review-key-000001", domain.ReviewInput{Rating: 5})
			results <- err
		}()
	}
	for range 8 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if len(q.items) != 1 {
		t.Fatal("concurrent replay duplicated review")
	}
}
