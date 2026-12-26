package postgres

import (
	"context"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
)

func TestIntegrationReportsHoldEvidenceAndResolution(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	chat := usecase.NewChat(life)
	m, err := chat.Send(ctx, domain.Session{UserID: 2}, id, "report-message-key1", "Selected secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chat.Send(ctx, domain.Session{UserID: 2}, id, "report-message-key2", "Unselected secret"); err != nil {
		t.Fatal(err)
	}
	s, mod := usecase.NewReports(life), usecase.NewModeration(life)
	first, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "first", ReasonCode: "no_show", MessageIDs: []int64{m.ID}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Create(ctx, domain.Session{UserID: 2}, id, "report-key-000002", domain.ReportInput{Reason: "second", ReasonCode: "no_show"})
	if err != nil {
		t.Fatal(err)
	}
	replays := make(chan error, 8)
	for range 8 {
		go func() {
			v, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: " first ", ReasonCode: "no_show", MessageIDs: []int64{m.ID}})
			if err == nil && v.ID != first.ID {
				err = domain.LifecycleConflict()
			}
			replays <- err
		}()
	}
	for range 8 {
		if err := <-replays; err != nil {
			t.Fatal("concurrent report replay", err)
		}
	}
	if requestScalar(t, pool, `SELECT count(*) FROM reports`) != 2 {
		t.Fatal("concurrent report replay duplicated reports")
	}
	if !first.BlocksSettlement || !second.BlocksSettlement || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1 {
		t.Fatal("report altered points or failed to block")
	}
	for _, actor := range []int64{1, 2} {
		list, err := s.List(ctx, domain.Session{UserID: actor}, id, domain.Page{Limit: 1, Offset: 99})
		if err != nil || list.Total != 1 || list.Items == nil || len(list.Items) != 0 {
			t.Fatal("own total/empty page", err)
		}
	}
	if _, err := s.List(ctx, domain.Session{UserID: 4}, id, domain.Page{Limit: 20}); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("moderator used public endpoint to read other reports", err)
	}
	admin := domain.Session{UserID: 4}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "hold", Reason: "investigate"}); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "complete", ReportID: first.ID}); queryCode(err) != "REQUEST_DISPUTED" {
		t.Fatal("settlement ignored other blockers", err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "dismiss", ReportID: first.ID}); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "resolve", ReportID: second.ID}); err != nil {
		t.Fatal(err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM requests WHERE status='disputed' AND moderation_hold AND disputed_from_status='in_progress'`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1 {
		t.Fatal("report resolution removed hold or settled")
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "release-hold", Reason: "investigation completed"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "complete", ReportID: second.ID}); err != nil {
			t.Fatal("deferred moderator settlement", err)
		}
	}
	*now = now.Add(24 * time.Hour)
	if _, err := pool.Exec(ctx, `DELETE FROM chat_messages`); err != nil {
		t.Fatal(err)
	}
	evidence, err := mod.Evidence(ctx, admin, id, first.ID, "review preserved evidence")
	if err != nil || len(evidence) != 1 || evidence[0].Text != "Selected secret" || evidence[0].ID != m.ID {
		t.Fatal("selected evidence was lost or broadened", evidence, err)
	}
	if replay, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "first", ReasonCode: "no_show", MessageIDs: []int64{m.ID}}); err != nil || replay.ID != first.ID || replay.Status != "dismissed" {
		t.Fatal("report replay recaptured expired chat", err)
	}
	late, err := s.Create(ctx, domain.Session{UserID: 2}, id, "terminal-report-001", domain.ReportInput{Reason: "late", ReasonCode: "no_show"})
	if err != nil || late.BlocksSettlement {
		t.Fatal("terminal report reopened settlement", err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "cancel", ReportID: late.ID}); queryCode(err) != "REQUEST_STATE_CONFLICT" {
		t.Fatal("terminal points reversed", err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 2 || requestScalar(t, pool, `SELECT count(*) FROM moderation_actions WHERE action='read_evidence'`) != 1 {
		t.Fatal("wrong ledger or missing evidence audit")
	}
	*now = now.Add(179 * 24 * time.Hour)
	if _, err := mod.Evidence(ctx, admin, id, first.ID, "expired"); queryCode(err) != "EVIDENCE_EXPIRED" {
		t.Fatal("evidence deadline not enforced", err)
	}
}

func TestIntegrationReportLifecycleAndModeratorRaces(t *testing.T) {
	for _, action := range []domain.RequestAction{domain.CompleteRequest, domain.CancelRequest, domain.WithdrawRequest} {
		t.Run(string(action), func(t *testing.T) {
			pool, life, id, _ := lifecycleFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
				t.Fatal(err)
			}
			s := usecase.NewReports(life)
			reports := make(chan error, 1)
			actions := make(chan error, 1)
			go func() {
				_, err := s.Create(ctx, domain.Session{UserID: 2}, id, "racing-report-key1", domain.ReportInput{Reason: "no show", ReasonCode: "no_show"})
				reports <- err
			}()
			actor := int64(1)
			if action == domain.WithdrawRequest {
				actor = 2
			}
			go func() { _, err := life.Act(ctx, domain.Session{UserID: actor}, id, action); actions <- err }()
			reportErr, actionErr := <-reports, <-actions
			if reportErr != nil {
				if action != domain.WithdrawRequest || queryCode(reportErr) != "REQUEST_CHANGED" || actionErr != nil {
					t.Fatal("report race", reportErr, actionErr)
				}
				// Withdrawal may invalidate the participant snapshot before the
				// report acquires its locks. Retry after that action has finished.
				if _, err := s.Create(ctx, domain.Session{UserID: 2}, id, "racing-report-key1", domain.ReportInput{Reason: "no show", ReasonCode: "no_show"}); err != nil {
					t.Fatal("report retry after withdrawal", err)
				}
			}
			if actionErr != nil && queryCode(actionErr) != "REQUEST_DISPUTED" {
				t.Fatal("lifecycle race", actionErr)
			}
			if requestScalar(t, pool, `SELECT count(*) FROM reports`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM requests WHERE (status='disputed' AND point_state='held') OR (status='completed' AND point_state='paid') OR (status='cancelled' AND point_state='refunded') OR (status='open' AND point_state='held')`) != 1 {
				t.Fatal("inconsistent dispute/settlement race")
			}
			if requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1+requestScalar(t, pool, `SELECT count(*) FROM requests WHERE point_state IN ('paid','refunded')`) {
				t.Fatal("report race duplicated or lost settlement")
			}
		})
	}
	t.Run("two_moderators", func(t *testing.T) {
		pool, life, id, _ := lifecycleFixture(t)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id IN(3,4)`); err != nil {
			t.Fatal(err)
		}
		if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
			t.Fatal(err)
		}
		r, err := usecase.NewReports(life).Create(ctx, domain.Session{UserID: 1}, id, "racing-report-key1", domain.ReportInput{Reason: "no show", ReasonCode: "no_show"})
		if err != nil {
			t.Fatal(err)
		}
		mod := usecase.NewModeration(life)
		results := make(chan error, 2)
		for i, action := range []string{"complete", "cancel"} {
			go func() {
				results <- mod.Act(ctx, domain.Session{UserID: int64(i + 3)}, id, domain.ModerationCommand{Action: action, ReportID: r.ID})
			}()
		}
		var wins, conflicts int
		for range 2 {
			err := <-results
			if err == nil {
				wins++
			} else if queryCode(err) == "REPORT_STATE_CONFLICT" {
				conflicts++
			} else {
				t.Fatal(err)
			}
		}
		if wins != 1 || conflicts != 1 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 2 || requestScalar(t, pool, `SELECT count(*) FROM moderation_actions`) != 1 {
			t.Fatal("moderators settled twice")
		}
	})
}

func TestIntegrationModerationAuditRollbackAndRestrictedSuspension(t *testing.T) {
	pool, life, id, _ := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	s, mod := usecase.NewReports(life), usecase.NewModeration(life)
	r, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "why", ReasonCode: "no_show"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_moderation_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test audit failure'; END; $$;
		CREATE TRIGGER fail_moderation_audit BEFORE INSERT ON moderation_actions FOR EACH ROW EXECUTE FUNCTION fail_moderation_audit()`)
	if err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "cancel", ReportID: r.ID}); err == nil {
		t.Fatal("audit failure ignored")
	}
	if requestScalar(t, pool, `SELECT count(*) FROM reports WHERE status='open'`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM requests WHERE status='disputed'`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1 {
		t.Fatal("audit failure partially committed")
	}
	if _, err := pool.Exec(ctx, `DROP TRIGGER fail_moderation_audit ON moderation_actions`); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "dismiss", ReportID: r.ID}); err != nil {
		t.Fatal(err)
	}
	if err := mod.Suspend(ctx, domain.Session{UserID: 4}, 2, true, "confirmed violation"); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone); queryCode(err) != "UNAUTHORIZED" {
		t.Fatal("old session survived suspension", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2, TokenVersion: 1}, id, domain.MarkRequestDone); err != nil {
		t.Fatal("suspended current helper cannot finish", err)
	}
	if err := mod.Suspend(ctx, domain.Session{UserID: 4}, 2, false, "appeal"); err != nil {
		t.Fatal(err)
	}
	if requestScalar(t, pool, `SELECT token_version FROM users WHERE id=2`) != 2 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 1 {
		t.Fatal("suspension settled points/restored sessions")
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET role='user' WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "hold", Reason: "revoked role"}); queryCode(err) != "MODERATOR_FORBIDDEN" {
		t.Fatal("stale moderator role accepted", err)
	}
}

func TestIntegrationRequesterReportWithoutAssignmentAndNearbySuspension(t *testing.T) {
	f := newQueryFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r := f.request(t, 1, 10, "unassigned-report01", "small_task")
	s := usecase.NewReports(f.lifecycle)
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, r.ID, "unassigned-report01", domain.ReportInput{Reason: "why", ReasonCode: "no_show"}); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("requester reported unassigned request", err)
	}
	if _, err := s.List(ctx, domain.Session{UserID: 1}, r.ID, domain.Page{Limit: 20}); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("requester listed unassigned request reports", err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 2}, r.ID, "unassigned-report02", domain.ReportInput{Reason: "why", ReasonCode: "other"}); queryCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("nonparticipant report", err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE users SET status='suspended' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	list, err := f.queries.List(ctx, domain.Session{UserID: 2}, domain.RequestFilter{Scope: "nearby", Campus: domain.CampusDongHoa, LocationID: 10, Page: domain.Page{Limit: 20}})
	if err != nil || list.Total != 0 {
		t.Fatal("suspended owner remained nearby", err)
	}
	if _, err := f.queries.List(ctx, domain.Session{UserID: 1}, domain.RequestFilter{Scope: "nearby", Campus: domain.CampusDongHoa, LocationID: 10, Page: domain.Page{Limit: 20}}); queryCode(err) != "ACCOUNT_FORBIDDEN" {
		t.Fatal("suspended browsed nearby", err)
	}
	if list, err := f.queries.List(ctx, domain.Session{UserID: 1}, domain.RequestFilter{Scope: "requested", Page: domain.Page{Limit: 20}}); err != nil || list.Total != 1 {
		t.Fatal("suspended history denied", err)
	}
}
