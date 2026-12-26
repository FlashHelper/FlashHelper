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

type reportMemory struct {
	mu        sync.Mutex
	m         *requestMemory
	items     map[requestKey]domain.Report
	snapshots map[int64][]domain.EvidenceMessage
	messages  map[int64]domain.EvidenceMessage
	holds     map[int64]bool
	audits    []domain.ModerationAudit
	sequence  int64
	fail      string
}

func (q *reportMemory) PendingReports(context.Context, int64, int) ([]domain.PendingReport, error) {
	return nil, q.failure("pending")
}

type reportStateMemory struct {
	*requestMemory
	q *reportMemory
}

func (r reportStateMemory) SaveState(ctx context.Context, s domain.RequestState, now time.Time) error {
	if err := r.requestMemory.SaveState(ctx, s, now); err != nil {
		return err
	}
	r.q.holds[s.ID] = s.ModerationHold
	return nil
}

type reportLifecycleMemory struct {
	*requestMemory
	q *reportMemory
}

func (r reportLifecycleMemory) LockRequest(ctx context.Context, id int64) (domain.RequestState, error) {
	s, err := r.requestMemory.LockRequest(ctx, id)
	s.ModerationHold = r.q.holds[id]
	return s, err
}
func (r reportLifecycleMemory) HasBlockingReports(_ context.Context, id int64) (bool, error) {
	if r.q.holds[id] || r.blocked[id] {
		return true, nil
	}
	for _, p := range r.q.items {
		if p.RequestID == id && p.BlocksSettlement && (p.Status == "open" || p.Status == "under_review") {
			return true, nil
		}
	}
	return false, nil
}
func (q *reportMemory) failure(stage string) error {
	if q.fail == stage {
		return errors.New("injected " + stage)
	}
	return nil
}
func (q *reportMemory) WithinTransaction(ctx context.Context, fn func(Repositories) error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	items, snaps, holds, actors := maps.Clone(q.items), maps.Clone(q.snapshots), maps.Clone(q.holds), maps.Clone(q.m.actors)
	audits, seq := slices.Clone(q.audits), q.sequence
	err := q.m.WithinTransaction(ctx, func(repos Repositories) error {
		repos.Reports, repos.Moderation = q, q
		repos.Requests, repos.Lifecycle = reportStateMemory{q.m, q}, reportLifecycleMemory{q.m, q}
		if err := fn(repos); err != nil {
			return err
		}
		return q.failure("commit")
	})
	if err != nil {
		q.items, q.snapshots, q.holds, q.m.actors, q.audits, q.sequence = items, snaps, holds, actors, audits, seq
	}
	return err
}
func (q *reportMemory) LatestAssignment(_ context.Context, requestID, helper int64) (*domain.Assignment, error) {
	var found *domain.Assignment
	for _, a := range q.m.assignments {
		if a.RequestID == requestID && (helper == 0 || a.HelperID == helper) && (found == nil || a.AcceptedAt.After(found.AcceptedAt) || (a.AcceptedAt.Equal(found.AcceptedAt) && a.ID > found.ID)) {
			copy := a
			found = &copy
		}
	}
	return found, q.failure("assignment")
}
func (q *reportMemory) Evidence(_ context.Context, ids []int64) ([]domain.EvidenceMessage, error) {
	var result []domain.EvidenceMessage
	for _, id := range ids {
		if m, ok := q.messages[id]; ok {
			m.EndedAt = q.m.assignments[m.AssignmentID].EndedAt
			result = append(result, m)
		}
	}
	return result, q.failure("evidence")
}
func (q *reportMemory) FindByKey(_ context.Context, actor int64, key string) (domain.Report, bool, error) {
	v, found := q.items[requestKey{actor, key}]
	return v, found, q.failure("lookup")
}
func (q *reportMemory) Insert(_ context.Context, v domain.Report, key string, evidence []domain.EvidenceMessage) error {
	q.sequence++
	v.ID = q.sequence
	q.items[requestKey{v.ReporterID, key}] = v
	q.snapshots[v.ID] = slices.Clone(evidence)
	return q.failure("insert")
}
func (q *reportMemory) List(_ context.Context, id, actor int64, page domain.Page) (domain.ReportList, error) {
	items := []domain.Report{}
	for _, v := range q.items {
		if v.RequestID == id && v.ReporterID == actor {
			items = append(items, v)
		}
	}
	slices.SortFunc(items, func(a, b domain.Report) int {
		if a.ID > b.ID {
			return -1
		}
		return 1
	})
	start := min(page.Offset, len(items))
	end := min(start+page.Limit, len(items))
	return domain.ReportList{Items: items[start:end], Total: len(items)}, q.failure("list")
}
func (q *reportMemory) Lock(_ context.Context, id int64) (domain.Report, error) {
	for _, v := range q.items {
		if v.ID == id {
			return v, q.failure("report_lock")
		}
	}
	return domain.Report{}, domain.RequestNotFound()
}
func (q *reportMemory) Resolve(_ context.Context, id int64, status, resolution string, now time.Time) error {
	for k, v := range q.items {
		if v.ID == id {
			v.Status, v.Resolution, v.ResolvedAt = status, &resolution, &now
			q.items[k] = v
		}
	}
	return q.failure("resolve")
}
func (q *reportMemory) ReadEvidence(_ context.Context, id int64) ([]domain.EvidenceMessage, error) {
	return slices.Clone(q.snapshots[id]), q.failure("read_evidence")
}
func (q *reportMemory) Audit(_ context.Context, a domain.ModerationAudit) error {
	q.audits = append(q.audits, a)
	return q.failure("audit")
}
func (q *reportMemory) SetSuspension(_ context.Context, id int64, suspended bool, _ time.Time) error {
	u := q.m.actors[id]
	u.Status = "active"
	if suspended {
		u.Status = "suspended"
	}
	u.TokenVersion++
	q.m.actors[id] = u
	return q.failure("suspend")
}

func newReportTest(t *testing.T) (*Reports, *Moderation, *Lifecycle, *reportMemory, int64, *time.Time) {
	t.Helper()
	_, m, id, now := newLifecycleTest(t)
	u := m.actors[4]
	u.Role = "moderator"
	m.actors[4] = u
	q := &reportMemory{m: m, items: map[requestKey]domain.Report{}, snapshots: map[int64][]domain.EvidenceMessage{}, messages: map[int64]domain.EvidenceMessage{}, holds: map[int64]bool{}}
	life := NewLifecycle(m, q, func() time.Time { return *now })
	if _, err := life.Act(context.Background(), domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	return NewReports(life), NewModeration(life), life, q, id, now
}

type reportSnapshotReader struct {
	LifecycleReader
	afterRead func() error
}

func (r *reportSnapshotReader) Participants(ctx context.Context, id int64) (domain.Participants, error) {
	p, err := r.LifecycleReader.Participants(ctx, id)
	if err == nil && r.afterRead != nil {
		afterRead := r.afterRead
		r.afterRead = nil
		err = afterRead()
	}
	return p, err
}

func TestUnassignedRequestCannotBeReportedEvenByRequester(t *testing.T) {
	_, m, id, now := newLifecycleTest(t)
	q := &reportMemory{m: m, items: map[requestKey]domain.Report{}, snapshots: map[int64][]domain.EvidenceMessage{}, messages: map[int64]domain.EvidenceMessage{}, holds: map[int64]bool{}}
	life := NewLifecycle(m, q, func() time.Time { return *now })
	s := NewReports(life)
	ctx := context.Background()
	input := domain.ReportInput{Reason: "why", ReasonCode: "other"}
	for _, actor := range []int64{1, 2} {
		if _, err := s.Create(ctx, domain.Session{UserID: actor}, id, "unassigned-report01", input); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
			t.Fatalf("actor %d reported unassigned request: %v", actor, err)
		}
		if _, err := s.List(ctx, domain.Session{UserID: actor}, id, domain.Page{Limit: 20}); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
			t.Fatalf("actor %d listed unassigned request reports: %v", actor, err)
		}
	}
	if len(q.items) != 0 {
		t.Fatal("unassigned report persisted")
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	created, err := s.Create(ctx, domain.Session{UserID: 1}, id, "after-withdrawn-001", input)
	if err != nil || created.AssignmentID == nil || created.BlocksSettlement {
		t.Fatal("requester could not report prior withdrawn assignment", created, err)
	}
}

func TestReportRetriesAfterWithdrawalChangesParticipantSnapshot(t *testing.T) {
	_, _, life, q, id, now := newReportTest(t)
	ctx := context.Background()
	reader := &reportSnapshotReader{LifecycleReader: q.m, afterRead: func() error {
		_, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest)
		return err
	}}
	s := NewReports(NewLifecycle(reader, q, func() time.Time { return *now }))
	input := domain.ReportInput{Reason: "no show", ReasonCode: "no_show"}
	if _, err := s.Create(ctx, domain.Session{UserID: 2}, id, "report-race-retry1", input); errorCode(err) != "REQUEST_CHANGED" {
		t.Fatal("stale snapshot did not return the documented conflict", err)
	}
	if len(q.items) != 0 || len(q.snapshots) != 0 || len(q.m.entries) != 1 {
		t.Fatal("stale report partially committed")
	}
	created, err := s.Create(ctx, domain.Session{UserID: 2}, id, "report-race-retry1", input)
	if err != nil || created.BlocksSettlement || created.AssignmentID == nil {
		t.Fatal("withdrawn helper could not retry a nonblocking report", created, err)
	}
	if replay, err := s.Create(ctx, domain.Session{UserID: 2}, id, "report-race-retry1", input); err != nil || replay.ID != created.ID {
		t.Fatal("retried report was not idempotent", err)
	}
	state, err := q.m.LockRequest(ctx, id)
	if err != nil || state.Status != "open" || state.PointState != "held" || len(q.items) != 1 || len(q.snapshots) != 1 || len(q.m.entries) != 1 {
		t.Fatal("report retry changed the request or ledger", state, err)
	}
}

func TestReportsBlockOnceReplayAndHistoricalParticipant(t *testing.T) {
	s, mod, life, q, id, now := newReportTest(t)
	ctx := context.Background()
	input := domain.ReportInput{Reason: " To\u0300a H2 ", ReasonCode: "no_show"}
	v, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", input)
	if err != nil || !v.BlocksSettlement || v.AssignmentID == nil || len(q.m.entries) != 1 {
		t.Fatal("blocking report", v, err)
	}
	state, _ := q.m.LockRequest(ctx, id)
	if state.Status != "disputed" || state.DisputedFromStatus == nil || *state.DisputedFromStatus != "in_progress" {
		t.Fatal("origin lost", state)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); errorCode(err) != "REQUEST_DISPUTED" {
		t.Fatal("blocked complete", err)
	}
	if r, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "Tòa H2", ReasonCode: "no_show"}); err != nil || r.ID != v.ID || len(q.items) != 1 {
		t.Fatal("replay duplicated", err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "changed", ReasonCode: "other"}); errorCode(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal("changed input replay", err)
	}
	if err := mod.Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "dismiss", ReportID: v.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	if _, err := life.Act(ctx, domain.Session{UserID: 3}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	old, err := s.Create(ctx, domain.Session{UserID: 2}, id, "report-key-old-002", input)
	if err != nil || old.BlocksSettlement || *old.AssignmentID != *v.AssignmentID {
		t.Fatal("old participant blocked new helper", old, err)
	}
	list, err := s.List(ctx, domain.Session{UserID: 2}, id, domain.Page{Limit: 20})
	if err != nil || list.Total != 1 || list.Items[0].ID != old.ID {
		t.Fatal("own-only reports", list, err)
	}
	if _, err := s.List(ctx, domain.Session{UserID: 4}, id, domain.Page{Limit: 20}); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("outsider report access", err)
	}
}

func TestReportEvidenceScopeSnapshotAndReplayAfterChatExpiry(t *testing.T) {
	s, mod, life, q, id, now := newReportTest(t)
	ctx := context.Background()
	a := q.m.assignmentFor(id)
	q.messages[1] = domain.EvidenceMessage{ID: 1, RequestID: id, AssignmentID: a.ID, SenderID: 2, Text: "Selected secret", CreatedAt: *now}
	q.messages[2] = domain.EvidenceMessage{ID: 2, RequestID: id, AssignmentID: a.ID, SenderID: 1, Text: "Not selected", CreatedAt: *now}
	input := domain.ReportInput{Reason: "why", ReasonCode: "other", MessageIDs: []int64{1}}
	v, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-evidence-001", input)
	if err != nil || len(q.snapshots[v.ID]) != 1 || q.snapshots[v.ID][0].Text != "Selected secret" {
		t.Fatal("evidence snapshot", err)
	}
	for _, ids := range [][]int64{{999}, {1, 2, 999}} {
		input.MessageIDs = ids
		if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-invalid-001", input); errorCode(err) != "NOT_FOUND" {
			t.Fatal("missing message", err)
		}
	}
	foreign := q.messages[2]
	foreign.RequestID = id + 1
	q.messages[2] = foreign
	input.MessageIDs = []int64{2}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-invalid-001", input); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("foreign evidence", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CompleteRequest); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(24 * time.Hour)
	q.messages = map[int64]domain.EvidenceMessage{}
	input.MessageIDs = []int64{1}
	if replay, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-evidence-001", input); err != nil || replay.ID != v.ID {
		t.Fatal("report replay restored or required old chat", err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-expired-001", input); errorCode(err) != "CHAT_EXPIRED" {
		t.Fatal("expired evidence accepted", err)
	}
	if evidence, err := mod.Evidence(ctx, domain.Session{UserID: 4}, id, v.ID, "investigation"); err != nil || len(evidence) != 1 || len(q.audits) != 1 {
		t.Fatal("audited evidence", err)
	}
	if _, err := mod.Evidence(ctx, domain.Session{UserID: 1}, id, v.ID, "self"); errorCode(err) != "MODERATOR_FORBIDDEN" {
		t.Fatal("participant read snapshot", err)
	}
	if err := mod.Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "resolve", ReportID: v.ID}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(180 * 24 * time.Hour)
	if _, err := mod.Evidence(ctx, domain.Session{UserID: 4}, id, v.ID, "expired"); errorCode(err) != "EVIDENCE_EXPIRED" {
		t.Fatal("expired snapshot exposed", err)
	}
}

func TestReportAuthorizesEntireEvidenceSelectionBeforeTTL(t *testing.T) {
	for _, test := range []struct {
		name    string
		foreign bool
		expired bool
		mixed   bool
		code    string
	}{
		{"foreign_readable", true, false, false, "PARTICIPANT_FORBIDDEN"},
		{"foreign_expired", true, true, false, "PARTICIPANT_FORBIDDEN"},
		{"own_expired", false, true, false, "CHAT_EXPIRED"},
		{"expired_before_mixed_assignment", false, true, true, "PARTICIPANT_FORBIDDEN"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, _, _, q, id, now := newReportTest(t)
			current := q.m.assignmentFor(id)
			ended := now.Add(-domain.PrivateRequestLifetime)
			if !test.expired {
				ended = now.Add(-time.Hour)
			}
			old := domain.Assignment{ID: current.ID + 100, RequestID: id, HelperID: 2, WithdrawnAt: &ended, EndedAt: &ended}
			if test.foreign {
				old.RequestID++
			}
			q.m.assignments[old.ID] = old
			q.messages[1] = domain.EvidenceMessage{ID: 1, RequestID: old.RequestID, AssignmentID: old.ID, SenderID: 2, Text: "Retained text", CreatedAt: ended}
			ids := []int64{1}
			if test.mixed {
				q.messages[2] = domain.EvidenceMessage{ID: 2, RequestID: id, AssignmentID: current.ID, SenderID: 2, Text: "Current text", CreatedAt: *now}
				ids = append(ids, 2)
			}
			_, err := s.Create(context.Background(), domain.Session{UserID: 1}, id, "evidence-order-key", domain.ReportInput{Reason: "why", ReasonCode: "other", MessageIDs: ids})
			if errorCode(err) != test.code {
				t.Fatalf("expected %s, got %v", test.code, err)
			}
			if len(q.items) != 0 || len(q.snapshots) != 0 || len(q.m.entries) != 1 {
				t.Fatal("rejected evidence created a report, snapshot or ledger entry")
			}
		})
	}
}

func TestModeratorIndependentHoldMultipleBlockersAndSettlementOnce(t *testing.T) {
	s, mod, life, q, id, _ := newReportTest(t)
	ctx := context.Background()
	admin := domain.Session{UserID: 4}
	first, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "first", ReasonCode: "no_show"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Create(ctx, domain.Session{UserID: 2}, id, "report-key-000002", domain.ReportInput{Reason: "second", ReasonCode: "no_show"})
	if err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "hold", Reason: "investigate"}); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "hold", Reason: "another"}); errorCode(err) != "HOLD_EXISTS" {
		t.Fatal("multiple holds", err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "complete", ReportID: first.ID}); errorCode(err) != "REQUEST_DISPUTED" {
		t.Fatal("settled through blockers", err)
	}
	stored, _ := q.Lock(ctx, first.ID)
	if stored.Status != "open" {
		t.Fatal("failed settlement resolved report")
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "dismiss", ReportID: first.ID}); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "release-hold", Reason: "finished"}); err != nil {
		t.Fatal(err)
	}
	state, _ := q.m.LockRequest(ctx, id)
	if state.Status != "disputed" || q.holds[id] {
		t.Fatal("release ignored remaining report")
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "complete", ReportID: second.ID}); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "complete", ReportID: second.ID}); err != nil {
		t.Fatal(err)
	}
	if q.m.balances[2] != 60 || q.m.balances[1] != 40 || len(q.m.entries) != 2 {
		t.Fatal("settlement repeated or incorrect")
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 1}, id, domain.CancelRequest); errorCode(err) != "REQUEST_STATE_CONFLICT" {
		t.Fatal("terminal reopened", err)
	}
	if len(q.audits) != 4 {
		t.Fatal("audit count", len(q.audits))
	}
}

func TestModerationRollbackPermissionsAndSuspension(t *testing.T) {
	for _, stage := range []string{"resolve", "audit", "commit", "state", "adjust", "ledger", "notification", "end_assignment"} {
		s, mod, _, q, id, _ := newReportTest(t)
		ctx := context.Background()
		v, err := s.Create(ctx, domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "why", ReasonCode: "no_show"})
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains([]string{"resolve", "audit", "commit"}, stage) {
			q.fail = stage
		} else {
			q.m.failAt = stage
		}
		if err := mod.Act(ctx, domain.Session{UserID: 4}, id, domain.ModerationCommand{Action: "cancel", ReportID: v.ID}); err == nil {
			t.Fatal("injected failure ignored")
		}
		stored, _ := q.Lock(ctx, v.ID)
		state, _ := q.m.LockRequest(ctx, id)
		if stored.Status != "open" || state.Status != "disputed" || q.m.balances[1] != 40 || len(q.m.entries) != 1 || len(q.audits) != 0 {
			t.Fatal("moderation partially committed", stage)
		}
	}
	s, mod, life, q, id, _ := newReportTest(t)
	ctx := context.Background()
	u := q.m.actors[1]
	u.Role = "moderator"
	q.m.actors[1] = u
	if err := mod.Act(ctx, domain.Session{UserID: 1}, id, domain.ModerationCommand{Action: "hold", Reason: "self"}); errorCode(err) != "MODERATOR_FORBIDDEN" {
		t.Fatal("self moderation", err)
	}
	if err := mod.Suspend(ctx, domain.Session{UserID: 4}, 2, true, "confirmed violation"); err != nil {
		t.Fatal(err)
	}
	if q.m.actors[2].TokenVersion != 1 || q.m.actors[2].Status != "suspended" || len(q.m.entries) != 1 {
		t.Fatal("suspension changed settlement or did not revoke")
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.MarkRequestDone); errorCode(err) != "UNAUTHORIZED" {
		t.Fatal("old session", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2, TokenVersion: 1}, id, domain.AcceptRequest); errorCode(err) != "ACCOUNT_FORBIDDEN" {
		t.Fatal("suspended accepted", err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 2, TokenVersion: 1}, id, domain.MarkRequestDone); err != nil {
		t.Fatal("suspended cannot finish work", err)
	}
	if _, err := s.Create(ctx, domain.Session{UserID: 2, TokenVersion: 1}, id, "suspended-report01", domain.ReportInput{Reason: "why", ReasonCode: "missing_confirmation"}); err != nil {
		t.Fatal("suspended cannot report", err)
	}
	if err := mod.Suspend(ctx, domain.Session{UserID: 4}, 2, false, "appeal accepted"); err != nil || q.m.actors[2].TokenVersion != 2 {
		t.Fatal("unsuspend restored old sessions", err)
	}
}

func TestReportCreationAndEvidenceAuditFailuresAreAtomic(t *testing.T) {
	for _, stage := range []string{"assignment", "lookup", "insert", "state", "commit"} {
		s, _, _, q, id, _ := newReportTest(t)
		if stage == "state" {
			q.m.failAt = stage
		} else {
			q.fail = stage
		}
		v, err := s.Create(context.Background(), domain.Session{UserID: 2}, id, "report-key-000001", domain.ReportInput{Reason: "why", ReasonCode: "no_show"})
		state, _ := q.m.LockRequest(context.Background(), id)
		if err == nil || v.ID != 0 || len(q.items) != 0 || len(q.snapshots) != 0 || state.Status != "in_progress" {
			t.Fatal("report failure partially committed", stage, err)
		}
	}
	for _, stage := range []string{"read_evidence", "audit", "commit"} {
		s, mod, _, q, id, now := newReportTest(t)
		a := q.m.assignmentFor(id)
		q.messages[1] = domain.EvidenceMessage{ID: 1, RequestID: id, AssignmentID: a.ID, Text: "private", CreatedAt: *now}
		v, err := s.Create(context.Background(), domain.Session{UserID: 1}, id, "report-key-000001", domain.ReportInput{Reason: "why", ReasonCode: "other", MessageIDs: []int64{1}})
		if err != nil {
			t.Fatal(err)
		}
		q.fail = stage
		evidence, err := mod.Evidence(context.Background(), domain.Session{UserID: 4}, id, v.ID, "investigation")
		if err == nil || len(evidence) != 0 || len(q.audits) != 0 {
			t.Fatal("unaudited evidence escaped transaction", stage, err)
		}
	}
}

func TestReportEvidenceCannotCrossAssignmentsOrRestoreWithdrawnAccess(t *testing.T) {
	s, _, life, q, id, now := newReportTest(t)
	ctx := context.Background()
	old := q.m.assignmentFor(id).ID
	q.messages[1] = domain.EvidenceMessage{ID: 1, RequestID: id, AssignmentID: old, SenderID: 2, Text: "Old selected text", CreatedAt: *now}
	if _, err := life.Act(ctx, domain.Session{UserID: 2}, id, domain.WithdrawRequest); err != nil {
		t.Fatal(err)
	}
	if _, err := life.Act(ctx, domain.Session{UserID: 3}, id, domain.AcceptRequest); err != nil {
		t.Fatal(err)
	}
	current := q.m.assignmentFor(id).ID
	q.messages[2] = domain.EvidenceMessage{ID: 2, RequestID: id, AssignmentID: current, SenderID: 3, Text: "Current text", CreatedAt: *now}
	input := domain.ReportInput{Reason: "old assignment", ReasonCode: "no_show", MessageIDs: []int64{1}}
	v, err := s.Create(ctx, domain.Session{UserID: 1}, id, "old-evidence-key01", input)
	if err != nil || v.AssignmentID == nil || *v.AssignmentID != old || v.BlocksSettlement {
		t.Fatal("old evidence froze the new helper", v, err)
	}
	for _, actor := range []int64{2, 3} {
		if _, err := s.Create(ctx, domain.Session{UserID: actor}, id, "invalid-evidence01", input); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
			t.Fatal("helper accessed another/withdrawn assignment", err)
		}
	}
	input.MessageIDs = []int64{1, 2}
	if _, err := s.Create(ctx, domain.Session{UserID: 1}, id, "mixed-evidence-key", input); errorCode(err) != "PARTICIPANT_FORBIDDEN" {
		t.Fatal("mixed evidence assignments accepted", err)
	}
}

func TestModeratorMaySettleLaterWithoutChangingResolutionDeadline(t *testing.T) {
	s, mod, _, q, id, now := newReportTest(t)
	ctx := context.Background()
	admin := domain.Session{UserID: 4}
	v, err := s.Create(ctx, domain.Session{UserID: 1}, id, "deferred-report-01", domain.ReportInput{Reason: "why", ReasonCode: "no_show"})
	if err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "hold", Reason: "investigate"}); err != nil {
		t.Fatal(err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "resolve", ReportID: v.ID, Reason: "report verified"}); err != nil {
		t.Fatal(err)
	}
	resolved, _ := q.Lock(ctx, v.ID)
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "complete", ReportID: v.ID}); errorCode(err) != "REQUEST_DISPUTED" {
		t.Fatal("deferred settlement ignored hold", err)
	}
	if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "release-hold", Reason: "ready"}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Hour)
	for range 2 {
		if err := mod.Act(ctx, admin, id, domain.ModerationCommand{Action: "complete", ReportID: v.ID}); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := q.Lock(ctx, v.ID)
	if !after.ResolvedAt.Equal(*resolved.ResolvedAt) || *after.Resolution != *resolved.Resolution || q.m.balances[2] != 60 || len(q.m.entries) != 2 || len(q.audits) != 4 {
		t.Fatal("later settlement repeated or rewrote report/evidence deadline")
	}
}
