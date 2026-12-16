package domain

import (
	"strings"
	"testing"
)

func TestReportNormalizationAndCanonicalHash(t *testing.T) {
	a, err := (ReportInput{Reason: " To\u0300a\r\n H2 ", ReasonCode: "other", MessageIDs: []int64{4, 2}}).Normalize()
	b, otherErr := (ReportInput{Reason: "Tòa\n H2", ReasonCode: "other", MessageIDs: []int64{2, 4}}).Normalize()
	id := int64(1)
	if err != nil || otherErr != nil || a.Reason != "Tòa\n H2" || a.Hash(1, &id) != b.Hash(1, &id) {
		t.Fatal("canonical reason/evidence set differ", err, otherErr)
	}
	for _, input := range []ReportInput{{Reason: " ", ReasonCode: "other"}, {Reason: "valid", ReasonCode: "bad"},
		{Reason: "bad\x00text", ReasonCode: "other"}, {Reason: string([]byte{0xff}), ReasonCode: "other"},
		{Reason: strings.Repeat("ế", 1001), ReasonCode: "other"}, {Reason: "valid", ReasonCode: "other", MessageIDs: []int64{1, 1}},
		{Reason: "valid", ReasonCode: "other", MessageIDs: []int64{0}}, {Reason: "valid", ReasonCode: "other", MessageIDs: []int64{MaxID + 1}},
		{Reason: "valid", ReasonCode: "other", MessageIDs: make([]int64, 21)}} {
		if _, err := input.Normalize(); err == nil {
			t.Fatalf("invalid report accepted: %+v", input)
		}
	}
	a, _ = (ReportInput{Reason: "valid", ReasonCode: "other"}).Normalize()
	b, _ = (ReportInput{Reason: "valid", ReasonCode: "other", MessageIDs: []int64{}}).Normalize()
	if a.Hash(1, nil) != b.Hash(1, nil) || a.Hash(1, nil) == a.Hash(1, &id) || a.Hash(1, nil) == a.Hash(2, nil) {
		t.Fatal("report hash does not bind request/assignment/default evidence")
	}
}

func TestReportBlockingMatrixAndDisputedOrigin(t *testing.T) {
	a := &Assignment{ID: 3, RequestID: 1, HelperID: 2}
	old := int64(9)
	for _, test := range []struct {
		status, reason string
		actor          int64
		selected       *int64
		want           bool
	}{{"in_progress", "no_show", 1, &a.ID, true}, {"in_progress", "no_show", 2, &a.ID, true},
		{"in_progress", "other", 1, &a.ID, false}, {"awaiting_confirmation", "missing_confirmation", 2, &a.ID, true},
		{"awaiting_confirmation", "missing_confirmation", 1, &a.ID, false}, {"awaiting_confirmation", "no_show", 2, &a.ID, false},
		{"completed", "no_show", 1, &a.ID, false}, {"cancelled", "no_show", 2, &a.ID, false},
		{"in_progress", "no_show", 2, &old, false}, {"in_progress", "no_show", 4, &a.ID, false}, {"open", "no_show", 1, nil, false}} {
		r := RequestState{ID: 1, RequesterID: 1, Status: test.status, PointState: "held"}
		if got := r.ReportBlocks(test.actor, a, test.selected, test.reason); got != test.want {
			t.Fatalf("%+v got=%v", test, got)
		}
		if test.want {
			r, err := r.Dispute()
			if err != nil || r.DisputedFromStatus == nil || *r.DisputedFromStatus != test.status || !r.ReportBlocks(test.actor, a, test.selected, test.reason) {
				t.Fatal("dispute lost original status", err)
			}
			r, err = r.Dispute()
			if err != nil || *r.DisputedFromStatus != test.status || r.RestoreIfUnblocked(true).Status != "disputed" || r.RestoreIfUnblocked(false).Status != test.status {
				t.Fatal("repeat dispute/restoration bypassed blockers", err)
			}
		}
	}
}

func TestModerationHoldRequiresReasonAndDoesNotRestoreTerminal(t *testing.T) {
	for _, c := range []ModerationCommand{{Action: "hold"}, {Action: "release-hold", Reason: " "}, {Action: "complete"}, {Action: "unknown"}, {Action: "hold", Reason: "why", ReportID: 1}} {
		if _, err := c.Normalize(); err == nil {
			t.Fatalf("invalid moderator command accepted: %+v", c)
		}
	}
	for _, action := range []string{"hold", "release-hold", "dismiss", "resolve", "complete", "cancel"} {
		c := ModerationCommand{Action: action, Reason: " valid "}
		if action != "hold" && action != "release-hold" {
			c.ReportID = 1
		}
		if normalized, err := c.Normalize(); err != nil || normalized.Reason != "valid" {
			t.Fatal("valid moderator command rejected", err)
		}
	}
	r := RequestState{Status: "completed", PointState: "paid"}
	if _, err := r.Dispute(); err == nil || r.RestoreIfUnblocked(false).Status != "completed" {
		t.Fatal("terminal settlement reopened")
	}
}
