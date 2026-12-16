package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
)

type deletionGoogle struct{ identity domain.GoogleIdentity }

func (g deletionGoogle) Verify(context.Context, string) (domain.GoogleIdentity, error) {
	return g.identity, nil
}

type deletionTokens struct{}

func (deletionTokens) Issue(s domain.Session) (string, error) {
	return fmt.Sprintf("session-%d", s.UserID), nil
}
func (deletionTokens) Verify(string) (domain.Session, error) {
	return domain.Session{}, domain.InvalidToken()
}

func TestIntegrationAccountDeletionTombstoneAndNewRegistration(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	reviews := usecase.NewReviews(life)
	for _, actor := range []int64{1, 2} {
		if _, err := reviews.Create(ctx, domain.Session{UserID: actor}, id, "retained-review-001", domain.ReviewInput{Rating: 5, FeedbackText: "Private feedback"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=1;
		SELECT setval(pg_get_serial_sequence('users','id'),(SELECT max(id) FROM users))`); err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return *now }
	tx := NewTransactions(pool)
	proof := deletionGoogle{domain.GoogleIdentity{SubjectHash: "one", Email: "one@hcmut.edu.vn", IssuedAt: *now}}
	accounts := usecase.NewAccounts(proof, tx, clock)
	if err := accounts.Delete(ctx, domain.Session{UserID: 1}, "verified-google-token"); err != nil {
		t.Fatal(err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM users WHERE id=1 AND status='deleted' AND deleted_at IS NOT NULL AND token_version=1 AND role='user' AND email IS NULL AND nickname IS NULL AND real_name IS NULL AND home_campus IS NULL AND google_subject_hash='one' AND point_balance=90`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE user_id=1`) != 0 || requestScalar(t, pool, `SELECT count(*) FROM reviews WHERE reviewer_id=1`) != 0 {
		t.Fatal("account was not anonymized atomically or balance was changed")
	}
	view, err := life.Read(ctx, domain.Session{UserID: 2}, id)
	if err != nil || view.Requester.DisplayName != "Tài khoản đã xóa" || !view.Requester.Deleted || view.Helper == nil || view.Helper.RatingAverage != nil || view.Helper.RatingCount != 0 {
		t.Fatal("deleted identity/aggregate mapping", view, err)
	}
	retained, err := reviews.List(ctx, domain.Session{UserID: 2}, id)
	if err != nil || retained.Total != 1 || !retained.Items[0].Reviewee.Deleted || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 2 {
		t.Fatal("other participant's review/ledger was removed", err)
	}
	auth := usecase.NewAuth(proof, deletionTokens{}, NewUsers(pool), tx, clock)
	if _, err := auth.SignIn(ctx, "verified-google-token"); queryCode(err) != "ACCOUNT_RECENTLY_DELETED" {
		t.Fatal("deleted subject registered inside cooldown", err)
	}
	*now = now.Add(domain.SubjectRetention - time.Microsecond)
	if _, err := auth.SignIn(ctx, "verified-google-token"); queryCode(err) != "ACCOUNT_RECENTLY_DELETED" {
		t.Fatal("cooldown ended early", err)
	}
	*now = now.Add(time.Microsecond)
	newSession, err := auth.SignIn(ctx, "verified-google-token")
	if err != nil || newSession.User.ID == 1 || newSession.User.Status != "active" || newSession.User.Role != "user" {
		t.Fatal("fresh registration restored tombstone", newSession, err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM users WHERE id=1 AND google_subject_hash IS NULL AND status='deleted' AND point_balance=90`) != 1 || requestScalar(t, pool, fmt.Sprintf(`SELECT point_balance FROM users WHERE id=%d`, newSession.User.ID)) != 50 {
		t.Fatal("new account inherited old points or HMAC was not retired")
	}
}

func TestIntegrationAccountDeletionRacesAndActiveRequestGuard(t *testing.T) {
	for _, mode := range []string{"create", "accept", "nearby_notification"} {
		t.Run(mode, func(t *testing.T) {
			pool, create, input, now := requestFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			actor, subject := int64(1), "one"
			var requestID int64
			if mode != "create" {
				actor, subject = 2, "two"
			}
			if mode == "accept" {
				r, err := create.Create(ctx, domain.Session{UserID: 1}, "accept-race-key01", input)
				if err != nil {
					t.Fatal(err)
				}
				requestID = r.ID
			}
			tx := NewTransactions(pool)
			accounts := usecase.NewAccounts(deletionGoogle{domain.GoogleIdentity{SubjectHash: subject, IssuedAt: *now}}, tx, func() time.Time { return *now })
			deletions, operations := make(chan error, 1), make(chan error, 1)
			go func() { deletions <- accounts.Delete(ctx, domain.Session{UserID: actor}, "verified") }()
			go func() {
				var err error
				if mode == "accept" {
					_, err = usecase.NewLifecycle(NewRequestLookup(pool), tx, func() time.Time { return *now }).Act(ctx, domain.Session{UserID: 2}, requestID, domain.AcceptRequest)
				} else {
					_, err = create.Create(ctx, domain.Session{UserID: 1}, "create-race-key01", input)
				}
				operations <- err
			}()
			deletionErr, operationErr := <-deletions, <-operations
			if deletionErr != nil && queryCode(deletionErr) != "ACTIVE_REQUESTS_EXIST" {
				t.Fatal("deletion race", deletionErr)
			}
			if operationErr != nil && queryCode(operationErr) != "UNAUTHORIZED" {
				t.Fatal("operation race", operationErr)
			}
			if mode == "nearby_notification" {
				if deletionErr != nil || operationErr != nil || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE user_id=2`) != 0 {
					t.Fatal("notification survived deletion", deletionErr, operationErr)
				}
			} else if (deletionErr == nil) == (operationErr == nil) {
				t.Fatal("create/accept and deletion both succeeded or both failed", deletionErr, operationErr)
			}
		})
	}
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, step := range []string{"open", "in_progress", "awaiting_confirmation", "disputed"} {
		if step == "in_progress" {
			if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
		}
		if step == "awaiting_confirmation" {
			if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone); err != nil {
				t.Fatal(err)
			}
		}
		if step == "disputed" {
			if _, err := usecase.NewReports(life).Create(ctx, domain.Session{UserID: 2}, id, "block-deletion-01", domain.ReportInput{Reason: "waiting", ReasonCode: "missing_confirmation"}); err != nil {
				t.Fatal(err)
			}
		}
		actors := []int64{1}
		if step != "open" {
			actors = append(actors, 2)
		}
		for _, actor := range actors {
			subject := "one"
			if actor == 2 {
				subject = "two"
			}
			service := usecase.NewAccounts(deletionGoogle{domain.GoogleIdentity{SubjectHash: subject, IssuedAt: *now}}, NewTransactions(pool), func() time.Time { return *now })
			if err := service.Delete(ctx, domain.Session{UserID: actor}, "verified"); queryCode(err) != "ACTIVE_REQUESTS_EXIST" {
				t.Fatal("active request deletion guard", step, actor, err)
			}
		}
	}
}

func TestIntegrationAccountDeletionRollback(t *testing.T) {
	for _, table := range []string{"notifications", "reviews", "users"} {
		t.Run(table, func(t *testing.T) {
			pool, life, id, now := lifecycleFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
			if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
				t.Fatal(err)
			}
			if _, err := usecase.NewReviews(life).Create(ctx, domain.Session{UserID: 1}, id, "rollback-review01", domain.ReviewInput{Rating: 5}); err != nil {
				t.Fatal(err)
			}
			baseline := requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE user_id=1`)
			if _, err := pool.Exec(ctx, `CREATE FUNCTION fail_deletion() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test deletion failure'; END; $$`); err != nil {
				t.Fatal(err)
			}
			event := "DELETE"
			if table == "users" {
				event = "UPDATE"
			}
			// table/event are fixed test constants, never client input.
			if _, err := pool.Exec(ctx, `CREATE TRIGGER fail_deletion BEFORE `+event+` ON `+table+` FOR EACH ROW EXECUTE FUNCTION fail_deletion()`); err != nil {
				t.Fatal(err)
			}
			s := usecase.NewAccounts(deletionGoogle{domain.GoogleIdentity{SubjectHash: "one", IssuedAt: *now}}, NewTransactions(pool), func() time.Time { return *now })
			if err := s.Delete(ctx, domain.Session{UserID: 1}, "verified"); err == nil {
				t.Fatal("deletion failure ignored")
			}
			if requestScalar(t, pool, `SELECT count(*) FROM users WHERE id=1 AND status='active' AND token_version=0 AND email IS NOT NULL`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM reviews WHERE reviewer_id=1`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM notifications WHERE user_id=1`) != baseline {
				t.Fatal("failed deletion partially committed")
			}
		})
	}
}
