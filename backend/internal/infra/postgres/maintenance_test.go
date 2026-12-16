package postgres

import (
	"context"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
)

func TestIntegrationAssignmentRetentionIndependentOfActiveRequest(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	chat, reports := usecase.NewChat(life), usecase.NewReports(life)
	oldMessage, err := chat.Send(ctx, domain.Session{UserID: 2}, id, "old-assignment-01", "Old private message")
	if err != nil {
		t.Fatal(err)
	}
	firstReport, err := reports.Create(ctx, domain.Session{UserID: 1}, id, "old-evidence-0001", domain.ReportInput{Reason: "evidence", ReasonCode: "other", MessageIDs: []int64{oldMessage.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE requests SET meeting_details='New assignment location' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	if _, err := life.Act(ctx, domain.Session{UserID: 3}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	newMessage, err := chat.Send(ctx, domain.Session{UserID: 3}, id, "new-assignment-01", "Current private message")
	if err != nil {
		t.Fatal(err)
	}
	unresolved, err := reports.Create(ctx, domain.Session{UserID: 1}, id, "new-evidence-0001", domain.ReportInput{Reason: "pending", ReasonCode: "other", MessageIDs: []int64{newMessage.ID}})
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(24*time.Hour - time.Minute)
	visible, err := chat.List(ctx, domain.Session{UserID: 1}, id, domain.Page{Limit: 20})
	if err != nil || visible.Total != 1 || visible.Items[0].ID != newMessage.ID || requestScalar(t, pool, `SELECT count(*) FROM chat_messages`) != 2 {
		t.Fatal("API did not gate old assignment before purge", visible, err)
	}
	if _, err := reports.Create(ctx, domain.Session{UserID: 1}, id, "expired-evidence01", domain.ReportInput{Reason: "late", ReasonCode: "other", MessageIDs: []int64{oldMessage.ID}}); queryCode(err) != "CHAT_EXPIRED" {
		t.Fatal("expired old assignment snapshot accepted", err)
	}
	maintenance := usecase.NewMaintenance(NewTransactions(pool), func() time.Time { return *now })
	stats, err := maintenance.Run(ctx, 100)
	if err != nil || stats.Messages != 1 || stats.Assignments != 1 || stats.RequestDetails != 0 || stats.Evidence != 0 {
		t.Fatal("assignment maintenance counts", stats, err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM request_assignments WHERE withdrawn_at IS NOT NULL AND meeting_details IS NULL AND private_purged_at IS NOT NULL`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM request_assignments WHERE withdrawn_at IS NULL AND meeting_details='New assignment location'`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM requests WHERE meeting_details='New assignment location'`) != 1 {
		t.Fatal("old assignment purge damaged active details")
	}
	if stats, err := maintenance.Run(ctx, 100); err != nil || stats != (usecase.MaintenanceStats{}) {
		t.Fatal("maintenance rerun changed retained rows", stats, err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(24 * time.Hour)
	stats, err = maintenance.Run(ctx, 100)
	if err != nil || stats.Messages != 1 || stats.Assignments != 1 || stats.RequestDetails != 1 || requestScalar(t, pool, `SELECT count(*) FROM reports WHERE evidence_snapshot IS NOT NULL`) != 2 {
		t.Fatal("request purge lost evidence/metadata", stats, err)
	}
	mod := usecase.NewModeration(life)
	if err := mod.Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "resolve", ReportID: firstReport.ID}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(domain.EvidenceRetention)
	stats, err = maintenance.Run(ctx, 100)
	if err != nil || stats.Evidence != 1 || requestScalar(t, pool, `SELECT count(*) FROM reports`) != 2 || requestScalar(t, pool, `SELECT count(*) FROM reports WHERE status='open' AND evidence_snapshot IS NOT NULL`) != 1 {
		t.Fatal("evidence purge altered unresolved report", stats, err)
	}
	pending, err := mod.Pending(ctx, domain.Session{UserID: 4}, 50)
	if err != nil || len(pending) != 1 || pending[0].ID != unresolved.ID {
		t.Fatal("moderator pending review queue", pending, err)
	}
	if _, err := mod.Evidence(ctx, domain.Session{UserID: 4}, id, firstReport.ID, "expired"); queryCode(err) != "EVIDENCE_EXPIRED" {
		t.Fatal("purged evidence exposed", err)
	}
}

func TestIntegrationMaintenanceRollbackAndEvidenceSnapshotRace(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	m, err := usecase.NewChat(life).Send(ctx, domain.Session{UserID: 1}, id, "maintenance-msg01", "Selected content")
	if err != nil {
		t.Fatal(err)
	}
	reports := usecase.NewReports(life)
	r, err := reports.Create(ctx, domain.Session{UserID: 1}, id, "maintenance-rep01", domain.ReportInput{Reason: "why", ReasonCode: "other", MessageIDs: []int64{m.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(24 * time.Hour)
	maintenance := usecase.NewMaintenance(NewTransactions(pool), func() time.Time { return *now })
	run, reportResult := make(chan error, 1), make(chan error, 1)
	go func() { _, err := maintenance.Run(ctx, 100); run <- err }()
	go func() {
		_, err := reports.Create(ctx, domain.Session{UserID: 1}, id, "expired-report-01", domain.ReportInput{Reason: "too late", ReasonCode: "other", MessageIDs: []int64{m.ID}})
		reportResult <- err
	}()
	if err := <-run; err != nil {
		t.Fatal(err)
	}
	if err := <-reportResult; queryCode(err) != "CHAT_EXPIRED" {
		t.Fatal("snapshot raced past retention/purge", err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM reports`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM reports WHERE evidence_snapshot IS NOT NULL`) != 1 {
		t.Fatal("race lost or recaptured evidence")
	}
	if err := usecase.NewModeration(life).Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "resolve", ReportID: r.ID}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(domain.EvidenceRetention)
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_evidence_purge() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test purge failure'; END; $$;
		CREATE TRIGGER fail_evidence_purge BEFORE UPDATE OF evidence_snapshot ON reports FOR EACH ROW EXECUTE FUNCTION fail_evidence_purge()`)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := maintenance.Run(ctx, 100)
	if err == nil || stats.Evidence != 0 || requestScalar(t, pool, `SELECT count(*) FROM reports WHERE evidence_snapshot IS NOT NULL`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM reports WHERE status='resolved'`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 2 {
		t.Fatal("failed purge changed metadata/ledger or counted uncommitted work", stats, err)
	}
}

func TestIntegrationMaintenanceTTLHMACAndNoNotificationRetention(t *testing.T) {
	pool, _, _, now := requestFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE users SET location_updated_at=$1 WHERE id=2`, now.Add(-domain.HelperLocationLifetime)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET status='deleted',deleted_at=$1,email=NULL,nickname=NULL,real_name=NULL,home_campus=NULL,role='user' WHERE id=3`, now.Add(-domain.SubjectRetention)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO notifications(user_id,type,title,body,event_key,created_at) VALUES(1,'new_message','History','','old-history',$1)`, now.Add(-40*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	s := usecase.NewMaintenance(NewTransactions(pool), func() time.Time { return *now })
	stats, err := s.Run(ctx, 100)
	if err != nil || stats.Locations != 1 || stats.SubjectHMACs != 1 || requestScalar(t, pool, `SELECT count(*) FROM users WHERE id=2 AND available_location_id IS NULL AND location_updated_at IS NULL AND NOT available_to_help`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM users WHERE id=3 AND status='deleted' AND google_subject_hash IS NULL`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM notifications`) != 1 {
		t.Fatal("TTL/HMAC/notification retention", stats, err)
	}
}

func TestIntegrationMaintenanceRequestPurgeRollback(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=4`); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	m, err := usecase.NewChat(life).Send(ctx, domain.Session{UserID: 1}, id, "purge-rollback-01", "Retain on rollback")
	if err != nil {
		t.Fatal(err)
	}
	r, err := usecase.NewReports(life).Create(ctx, domain.Session{UserID: 1}, id, "purge-rollback-02", domain.ReportInput{Reason: "Review", ReasonCode: "other", MessageIDs: []int64{m.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	if err := usecase.NewModeration(life).Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "resolve", ReportID: r.ID}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(domain.EvidenceRetention)
	if _, err := pool.Exec(ctx, `CREATE FUNCTION fail_private_purge() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test purge failure'; END; $$;
		CREATE TRIGGER fail_private_purge BEFORE UPDATE OF evidence_snapshot ON reports FOR EACH ROW EXECUTE FUNCTION fail_private_purge()`); err != nil {
		t.Fatal(err)
	}
	stats, err := usecase.NewMaintenance(NewTransactions(pool), func() time.Time { return *now }).Run(ctx, 100)
	if err == nil || stats.Messages != 0 || stats.Assignments != 0 || stats.RequestDetails != 0 || stats.Evidence != 0 {
		t.Fatal("failed resource counted uncommitted changes", stats, err)
	}
	if requestScalar(t, pool, `SELECT count(*) FROM chat_messages`) != 1 ||
		requestScalar(t, pool, `SELECT count(*) FROM request_assignments WHERE meeting_details IS NOT NULL AND private_purged_at IS NULL`) != 1 ||
		requestScalar(t, pool, `SELECT count(*) FROM requests WHERE meeting_details IS NOT NULL AND chat_purged_at IS NULL`) != 1 ||
		requestScalar(t, pool, `SELECT count(*) FROM reports WHERE evidence_snapshot IS NOT NULL AND status='resolved'`) != 1 ||
		requestScalar(t, pool, `SELECT count(*) FROM point_transactions`) != 2 {
		t.Fatal("request maintenance did not roll back earlier child changes")
	}
}

func TestIntegrationMaintenanceUnassignedRequestDetailsDeadline(t *testing.T) {
	pool, life, id, now := lifecycleFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CancelRequest); err != nil {
		t.Fatal(err)
	}
	maintenance := usecase.NewMaintenance(NewTransactions(pool), func() time.Time { return *now })
	*now = now.Add(domain.PrivateRequestLifetime - time.Microsecond)
	view, err := life.Read(ctx, domain.Session{UserID: 1}, id)
	if err != nil || view.MeetingDetails == nil {
		t.Fatal("unassigned source expired early", view, err)
	}
	stats, err := maintenance.Run(ctx, 100)
	if err != nil || stats.RequestDetails != 0 {
		t.Fatal("unassigned source purged early", stats, err)
	}
	*now = now.Add(time.Microsecond)
	view, err = life.Read(ctx, domain.Session{UserID: 1}, id)
	if err != nil || view.MeetingDetails != nil {
		t.Fatal("unassigned source visible at deadline before purge", view, err)
	}
	stats, err = maintenance.Run(ctx, 100)
	if err != nil || stats.RequestDetails != 1 || stats.Assignments != 0 || requestScalar(t, pool, `SELECT count(*) FROM requests WHERE meeting_details IS NULL`) != 1 || requestScalar(t, pool, `SELECT count(*) FROM request_assignments`) != 0 {
		t.Fatal("unassigned request purge", stats, err)
	}
}
