package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
)

func TestIntegrationReviewsReadFinalAssignmentAndCurrentAggregates(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, step := range []struct {
		actor  int64
		action domain.RequestAction
	}{{2, domain.AcceptRequest}, {2, domain.WithdrawRequest}, {3, domain.AcceptRequest}, {1, domain.CompleteRequest}} {
		if _, err := life.Act(ctx, domain.Session{UserID: step.actor}, id, step.action); err != nil {
			t.Fatal(err)
		}
	}
	s := usecase.NewReviews(life)
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "review-key-000001", domain.ReviewInput{Rating: 5, FeedbackText: "Private feedback"}); err != nil {
		t.Fatal(err)
	}
	// Review access is independent of the chat/meeting-details 24-hour deadline.
	*now = now.Add(48 * time.Hour)
	for _, actor := range []int64{1, 3} {
		result, err := s.List(ctx, domain.Session{UserID: actor}, id)
		if err != nil || result.Total != 1 || len(result.Items) != 1 {
			t.Fatalf("participant %d: %+v %v", actor, result, err)
		}
		v := result.Items[0]
		if v.Input.FeedbackText != "Private feedback" || v.RequestID != id || v.Reviewer.ID != 1 || v.Reviewee.ID != 3 || v.Reviewee.RatingAverage == nil || *v.Reviewee.RatingAverage != 5 || v.Reviewee.RatingCount != 1 {
			t.Fatalf("review/aggregate mapping: %+v", v)
		}
	}
	for _, actor := range []int64{2, 4} {
		if _, err := s.List(ctx, domain.Session{UserID: actor}, id); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
			t.Fatal("withdrawn helper or outsider accessed private feedback", err)
		}
	}
	_, err := pool.Exec(ctx, `UPDATE users SET nickname='Current nickname',display_identity='nickname',real_name='Private real name' WHERE id=3`)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.List(ctx, domain.Session{UserID: 1}, id)
	if err != nil || result.Items[0].Reviewee.DisplayName != "Current nickname" {
		t.Fatal("review cached private or stale identity", err)
	}
	// Aggregates must use only retained rows, rather than a cached score.
	if _, err := pool.Exec(ctx, `DELETE FROM reviews WHERE reviewer_id=1`); err != nil {
		t.Fatal(err)
	}
	result, err = s.List(ctx, domain.Session{UserID: 1}, id)
	if err != nil || result.Total != 0 || result.Items == nil || len(result.Items) != 0 {
		t.Fatal("removed review remained in history", err)
	}
	view, err := life.Read(ctx, domain.Session{UserID: 1}, id)
	if err != nil || view.Helper == nil || view.Helper.RatingAverage != nil || view.Helper.RatingCount != 0 {
		t.Fatal("removed review remained in public aggregate", err)
	}
}

func TestIntegrationReviewsConcurrentReplayAndBothSides(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	entries := requestScalar(t, pool, `SELECT count(*) FROM point_transactions`)
	events := requestScalar(t, pool, `SELECT count(*) FROM notifications`)
	points := requestScalar(t, pool, `SELECT sum(point_balance) FROM users`)
	s := usecase.NewReviews(life)
	key := "review-key-000001"
	results := make(chan domain.Review, 12)
	failures := make(chan error, 12)
	for i := range 12 {
		text := "Tòa H2\nCảm ơn"
		if i%2 == 0 {
			text = "  To\u0300a H2\r\nCảm ơn  "
		}
		go func() {
			v, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, domain.ReviewInput{Rating: 5, FeedbackText: text})
			results <- v
			failures <- err
		}()
	}
	var first int64
	for range 12 {
		v := <-results
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
		if v.Reviewer.ID != 1 || v.Reviewee.ID != 2 || v.Input.FeedbackText != "Tòa H2\nCảm ơn" || (first != 0 && v.ID != first) || v.Reviewee.RatingAverage == nil || *v.Reviewee.RatingAverage != 5 || v.Reviewee.RatingCount != 1 {
			t.Fatalf("concurrent canonical replay: %+v", v)
		}
		first = v.ID
	}
	if requestScalar(t, pool, `SELECT count(*) FROM reviews`) != 1 {
		t.Fatal("concurrent replay duplicated review")
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, domain.ReviewInput{Rating: 4}); queryCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("changed input reused review key", err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "different-review-key", domain.ReviewInput{Rating: 5}); queryCode(err) != "REVIEW_ALREADY_EXISTS" {
		t.Fatal("new key created a second review", err)
	}
	other, err := s.Create(ctx, domain.Session{UserID: 2}, id, key, domain.ReviewInput{Rating: 4})
	if err != nil || other.RevieweeID != 1 || other.Reviewer.RatingCount != 1 || other.Reviewer.RatingAverage == nil || *other.Reviewer.RatingAverage != 5 {
		t.Fatalf("helper reverse review: %+v %v", other, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET nickname='Current requester',real_name='Private real name',display_identity='nickname' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(48 * time.Hour)
	replay, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, domain.ReviewInput{Rating: 5, FeedbackText: "Tòa H2\nCảm ơn"})
	if err != nil || replay.ID != first || replay.Reviewer.DisplayName != "Current requester" || replay.Reviewer.RatingAverage == nil || *replay.Reviewer.RatingAverage != 4 || replay.Reviewer.RatingCount != 1 {
		t.Fatalf("late replay did not read current public aggregates/identity: %+v %v", replay, err)
	}
	result, err := s.List(ctx, domain.Session{UserID: 2}, id)
	if err != nil || result.Total != 2 || result.Items[0].ID != other.ID {
		t.Fatal("both retained reviews not returned newest first", err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != entries || requestScalar(t, pool, `SELECT count(*) FROM notifications`) != events || requestScalar(t, pool, `SELECT sum(point_balance) FROM users`) != points {
		t.Fatal("review changed points or emitted unspecified notifications")
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET token_version=token_version+1,status='suspended' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, key, domain.ReviewInput{Rating: 5}); queryCode(err) != "UNAUTHORIZED" {
		t.Fatal("revoked session reached review replay", err)
	}
	if _, err := s.List(ctx, domain.Session{UserID: 1, TokenVersion: 1}, id); err != nil {
		t.Fatal("suspended participant could not read retained feedback", err)
	}
}

func TestIntegrationReviewsSameActorKeyAcrossRequestsAndNewKeyRace(t *testing.T) {
	for _, mode := range []string{"same_key_different_requests", "different_keys_same_assignment"} {
		t.Run(mode, func(t *testing.T) {
			f := newQueryFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			first := f.request(t, 1, 10, "review-request-key01", "small_task")
			second := f.request(t, 1, 11, "review-request-key02", "small_task")
			for i, requestID := range []int64{first.ID, second.ID} {
				if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: int64(i + 2)}, requestID, domain.AcceptRequest); err != nil {
					t.Fatal(err)
				}
				if _, err := f.lifecycle.Act(ctx, domain.Session{UserID: 1}, requestID, domain.CompleteRequest); err != nil {
					t.Fatal(err)
				}
			}
			s := usecase.NewReviews(f.lifecycle)
			results := make(chan error, 2)
			for i, requestID := range []int64{first.ID, second.ID} {
				key := "review-shared-key01"
				if mode == "different_keys_same_assignment" {
					requestID = first.ID
					key = fmt.Sprintf("review-distinct-key-%d", i)
				}
				go func() {
					_, err := s.Create(ctx, domain.Session{UserID: 1}, requestID, key, domain.ReviewInput{Rating: 5})
					results <- err
				}()
			}
			var successes, conflicts int
			for range 2 {
				err := <-results
				want := "IDEMPOTENCY_CONFLICT"
				if mode == "different_keys_same_assignment" {
					want = "REVIEW_ALREADY_EXISTS"
				}
				if err == nil {
					successes++
				} else if queryCode(err) == want {
					conflicts++
				} else {
					t.Fatal("unexpected concurrent review error", err)
				}
			}
			if successes != 1 || conflicts != 1 || requestScalar(t, f.pool, `SELECT count(*) FROM reviews`) != 1 {
				t.Fatal("review uniqueness was not enforced atomically")
			}
		})
	}
}

func TestIntegrationReviewsInsertAndCommitFailuresRollBack(t *testing.T) {
	for _, stage := range []string{"insert", "commit"} {
		t.Run(stage, func(t *testing.T) {
			pool, life, id, _ := lifecycleFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
			if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
				t.Fatal(err)
			}
			_, err := pool.Exec(ctx, `CREATE FUNCTION fail_review_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test review failure'; END; $$`)
			if err != nil {
				t.Fatal(err)
			}
			trigger := `CREATE TRIGGER fail_review_write BEFORE INSERT ON reviews FOR EACH ROW EXECUTE FUNCTION fail_review_write()`
			if stage == "commit" {
				trigger = `CREATE CONSTRAINT TRIGGER fail_review_write AFTER INSERT ON reviews DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fail_review_write()`
			}
			if _, err := pool.Exec(ctx, trigger); err != nil {
				t.Fatal(err)
			}
			s := usecase.NewReviews(life)
			v, err := s.Create(ctx, domain.Session{UserID: 1}, id, "review-key-000001", domain.ReviewInput{Rating: 5})
			if err == nil || v.ID != 0 || requestScalar(t, pool, `SELECT count(*) FROM reviews`) != 0 {
				t.Fatal("failed review write returned/committed a review", err)
			}
			view, err := life.Read(ctx, domain.Session{UserID: 1}, id)
			if err != nil || view.Helper == nil || view.Helper.RatingAverage != nil || view.Helper.RatingCount != 0 {
				t.Fatal("failed review leaked into rating aggregate", err)
			}
		})
	}
}
