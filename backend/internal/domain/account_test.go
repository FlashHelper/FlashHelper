package domain

import (
	"errors"
	"testing"
	"time"
)

func TestDeletionReauthenticationAndDeletedIdentity(t *testing.T) {
	now := time.Date(2026, 12, 15, 5, 0, 0, 0, time.UTC)
	hash := "verified-hmac"
	u := AuthUser{ID: 1, Status: "active", SubjectHash: &hash}
	for _, delta := range []time.Duration{0, 5 * time.Minute} {
		if err := u.AuthorizeDeletion(GoogleIdentity{SubjectHash: hash, IssuedAt: now.Add(-delta)}, now); err != nil {
			t.Fatal("valid reauthentication", err)
		}
	}
	for _, identity := range []GoogleIdentity{{SubjectHash: hash}, {SubjectHash: "other", IssuedAt: now}, {SubjectHash: hash, IssuedAt: now.Add(time.Second)}, {SubjectHash: hash, IssuedAt: now.Add(-5*time.Minute - time.Nanosecond)}} {
		var business *Error
		if err := u.AuthorizeDeletion(identity, now); !errors.As(err, &business) || business.Kind != Unauthorized {
			t.Fatal("invalid reauthentication accepted", err)
		}
	}
	name := "old private name"
	u.Status = "deleted"
	u.RealName = &name
	u.Nickname = &name
	u.DisplayIdentity = "real_name"
	if u.DisplayName() != "Tài khoản đã xóa" || u.ProfileCompleted() {
		t.Fatal("deleted identity leaked or appeared complete")
	}
}

func TestLocationReadExpiryBoundary(t *testing.T) {
	now := time.Date(2026, 12, 15, 5, 0, 0, 0, time.UTC)
	id := int64(1)
	for _, age := range []time.Duration{HelperLocationLifetime - time.Nanosecond, HelperLocationLifetime, HelperLocationLifetime + time.Second, -time.Second} {
		updated := now.Add(-age)
		u := AuthUser{AvailableLocationID: &id, LocationUpdatedAt: &updated, AvailableToHelp: true, ApproximateLocation: &Point{Latitude: 1}}
		view := u.WithoutExpiredLocation(now)
		if age >= 0 && age < HelperLocationLifetime {
			if view.AvailableLocationID == nil {
				t.Fatal("fresh location hidden")
			}
		} else if view.AvailableLocationID != nil || view.LocationUpdatedAt != nil || view.ApproximateLocation != nil || view.AvailableToHelp {
			t.Fatal("expired/future location leaked")
		}
		if u.AvailableLocationID == nil {
			t.Fatal("read mutated stored location")
		}
	}
}

func TestMeetingDetailsUseOwnedSnapshotAndIndependentDeadlines(t *testing.T) {
	now := time.Date(2026, 12, 15, 5, 0, 0, 0, time.UTC)
	root, snapshot := "request source", "assignment snapshot"
	ended := now.Add(-24 * time.Hour)
	closed := now.Add(-23 * time.Hour)
	r := HelpRequest{RequesterID: 1, Helper: &PublicUser{ID: 2}, Status: "completed", MeetingDetails: &root, HelperMeetingDetails: &snapshot, AssignmentEndedAt: &ended, ClosedAt: &closed}
	requester, err := r.ForActor(1, now)
	if err != nil || requester.MeetingDetails == nil || *requester.MeetingDetails != root {
		t.Fatal("requester lost unexpired request copy", err)
	}
	helper, err := r.ForActor(2, now)
	if err != nil || helper.MeetingDetails != nil || helper.HelperMeetingDetails != nil {
		t.Fatal("helper recovered request copy after assignment expiry", err)
	}
	r.AssignmentEndedAt = nil
	helper, err = r.ForActor(2, now)
	if err != nil || helper.MeetingDetails == nil || *helper.MeetingDetails != snapshot {
		t.Fatal("helper did not receive owned snapshot", err)
	}
	if !(&Assignment{EndedAt: &ended}).ChatExpired(now) {
		t.Fatal("assignment deadline not inclusive")
	}
}
