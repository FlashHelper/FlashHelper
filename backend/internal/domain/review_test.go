package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestReviewInputNormalizationAndValidation(t *testing.T) {
	for _, test := range []struct{ raw, want string }{
		{"  To\u0300a H2\r\n  Ca\u0309m  ơn\rA  ", "Tòa H2\n  Cảm  ơn\nA"},
		{"\t\r\n ", ""},
		{"", ""},
		{strings.Repeat("e\u0301", 1000), strings.Repeat("é", 1000)},
	} {
		got, err := (ReviewInput{Rating: 5, FeedbackText: test.raw}).Normalize()
		if err != nil || got.FeedbackText != test.want || got.Rating != 5 {
			t.Fatalf("normalize: %+v %v", got, err)
		}
	}
	for _, input := range []ReviewInput{{Rating: 0}, {Rating: 6}, {Rating: -1},
		{Rating: 5, FeedbackText: "bad\x00text"}, {Rating: 5, FeedbackText: string([]byte{0xff})},
		{Rating: 5, FeedbackText: strings.Repeat("ế", 1001)}} {
		if _, err := input.Normalize(); err == nil {
			t.Fatalf("accepted invalid review: %+v", input)
		}
	}
}

func TestReviewInputHashBindsCanonicalInputAndAssignment(t *testing.T) {
	a, _ := (ReviewInput{Rating: 4, FeedbackText: "  To\u0300a\r\nH2 "}).Normalize()
	b, _ := (ReviewInput{Rating: 4, FeedbackText: "Tòa\nH2"}).Normalize()
	base := a.Hash(1, 2)
	if len(base) != 64 || base != b.Hash(1, 2) {
		t.Fatal("equivalent feedback did not produce the same SHA-256 hash")
	}
	for _, hash := range []string{a.Hash(2, 2), a.Hash(1, 3),
		(ReviewInput{Rating: 5, FeedbackText: a.FeedbackText}).Hash(1, 2),
		(ReviewInput{Rating: 4, FeedbackText: "tòa\nH2"}).Hash(1, 2),
		(ReviewInput{Rating: 4, FeedbackText: "Tòa\n H2"}).Hash(1, 2)} {
		if base == hash {
			t.Fatal("changed request/assignment/rating/case/inner whitespace reused hash")
		}
	}
}

func TestRevieweeRequiresCompletedFinalAssignment(t *testing.T) {
	now := time.Now()
	final := &Assignment{ID: 4, RequestID: 1, HelperID: 3, EndedAt: &now}
	withdrawn := *final
	withdrawn.WithdrawnAt = &now
	wrongRequest := *final
	wrongRequest.RequestID = 2
	for _, test := range []struct {
		name   string
		actor  int64
		status string
		a      *Assignment
		want   int64
		kind   ErrorKind
	}{
		{"requester", 2, "completed", final, 3, 0},
		{"helper", 3, "completed", final, 2, 0},
		{"outsider", 5, "completed", final, 0, Forbidden},
		{"withdrawn_helper", 3, "completed", &withdrawn, 0, Forbidden},
		{"wrong_assignment", 3, "completed", &wrongRequest, 0, Forbidden},
		{"no_helper", 2, "completed", nil, 0, Forbidden},
		{"open_requester", 2, "open", nil, 0, Conflict},
		{"open_outsider", 5, "open", nil, 0, Forbidden},
		{"in_progress", 3, "in_progress", final, 0, Conflict},
		{"awaiting_confirmation", 2, "awaiting_confirmation", final, 0, Conflict},
		{"cancelled", 3, "cancelled", final, 0, Conflict},
		{"expired", 2, "expired", nil, 0, Conflict},
		{"disputed", 3, "disputed", final, 0, Conflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := RequestState{ID: 1, RequesterID: 2, Status: test.status}
			got, err := state.Reviewee(test.actor, test.a)
			if got != test.want {
				t.Fatalf("reviewee=%d want=%d", got, test.want)
			}
			if test.kind == 0 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var business *Error
			if !errors.As(err, &business) || business.Kind != test.kind {
				t.Fatalf("error=%v want kind=%d", err, test.kind)
			}
		})
	}
}
