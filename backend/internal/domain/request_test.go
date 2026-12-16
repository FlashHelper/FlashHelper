package domain

import (
	"strings"
	"testing"
	"time"
)

func TestRequestNormalizationAndHash(t *testing.T) {
	input := CreateRequestInput{Title: "  To\u0300a H2  ", Description: " a\r\nb\rc ", Category: "small_task", EstimatedMinutes: 10, LocationID: 1, MeetingDetails: " lobby "}
	canonical, err := input.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if canonical.Title != "Tòa H2" || canonical.Description != "a\nb\nc" || canonical.MeetingDetails != "lobby" {
		t.Fatalf("normalization: %+v", canonical)
	}
	same := input
	same.Title = "Tòa H2"
	same.Description = "a\nb\nc"
	same.MeetingDetails = "lobby"
	same, err = same.Normalize()
	if err != nil || canonical.Hash() != same.Hash() {
		t.Fatal("equivalent business input hashed differently")
	}
	same.MeetingDetails = "elsewhere"
	if canonical.Hash() == same.Hash() {
		t.Fatal("private instructions omitted from hash")
	}
	for _, bad := range []CreateRequestInput{
		{Title: " ", Category: "small_task", EstimatedMinutes: 10, LocationID: 1, MeetingDetails: "lobby"},
		{Title: strings.Repeat("Đ", 151), Category: "small_task", EstimatedMinutes: 10, LocationID: 1, MeetingDetails: "lobby"},
		{Title: "valid", Category: "small_task", EstimatedMinutes: 0, LocationID: 1, MeetingDetails: "lobby"},
		{Title: "valid", Category: "small_task", EstimatedMinutes: 1441, LocationID: 1, MeetingDetails: "lobby"},
		{Title: "valid", Category: "small_task", EstimatedMinutes: 10, LocationID: MaxID + 1, MeetingDetails: "lobby"},
		{Title: "valid", Category: "small_task", EstimatedMinutes: 10, LocationID: 1, MeetingDetails: "bad\x00text"},
	} {
		if _, err := bad.Normalize(); err == nil {
			t.Fatalf("accepted invalid input: %+v", bad)
		}
	}
	for _, key := range []string{"", strings.Repeat("a", 15), strings.Repeat("a", 65), "key with spaces xyz", "tiếng-việt-123456789"} {
		if err := ValidateIdempotencyKey(key); err == nil {
			t.Fatalf("accepted key %q", key)
		}
	}
}

func TestRequestPrivateRetentionBoundary(t *testing.T) {
	closed := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	private := "Private room"
	r := HelpRequest{MeetingDetails: &private, ClosedAt: &closed}
	for _, test := range []struct {
		delta   time.Duration
		visible bool
	}{{PrivateRequestLifetime - time.Nanosecond, true}, {PrivateRequestLifetime, false}, {PrivateRequestLifetime + time.Nanosecond, false}} {
		view := r.ForRequester(closed.Add(test.delta))
		if (view.MeetingDetails != nil) != test.visible {
			t.Fatal("private retention boundary incorrect")
		}
	}
}
