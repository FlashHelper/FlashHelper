package domain

import (
	"math"
	"strings"
	"testing"
	"time"
)

func profilePtr[T any](v T) *T { return &v }

func TestProfilePatchRules(t *testing.T) {
	stamp := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	now := stamp.Add(time.Minute).In(time.FixedZone("local", 7*3600))
	base := AuthUser{ID: 1, Email: "private@hcmut.edu.vn", Nickname: profilePtr("Nickname"), RealName: profilePtr("Private Name"),
		HomeCampus: profilePtr(CampusDongHoa), DisplayIdentity: "nickname", NotificationsEnabled: true,
		ShareApproximateLocation: true, AvailableToHelp: true, AvailableLocationID: profilePtr(int64(10)),
		LocationUpdatedAt: &stamp, ApproximateLocation: &Point{Latitude: 10, Longitude: 106}}
	for _, test := range []struct {
		name                    string
		patch                   ProfilePatch
		invalid, clear, refresh bool
	}{
		{name: "one_field", patch: ProfilePatch{Nickname: profilePtr("New nickname")}},
		{name: "false_notification", patch: ProfilePatch{NotificationsEnabled: profilePtr(false)}},
		{name: "consent_off", patch: ProfilePatch{ShareApproximateLocation: profilePtr(false)}, clear: true},
		{name: "availability_off", patch: ProfilePatch{AvailableToHelp: profilePtr(false)}, clear: true},
		{name: "explicit_clear_when_disabled", patch: ProfilePatch{AvailableToHelp: profilePtr(false), LocationSupplied: true}, clear: true},
		{name: "refresh_same_location", patch: ProfilePatch{LocationSupplied: true, LocationID: profilePtr(int64(10))}, refresh: true},
		{name: "clear_while_available", patch: ProfilePatch{LocationSupplied: true}, invalid: true},
		{name: "conflicting_location", patch: ProfilePatch{ShareApproximateLocation: profilePtr(false), LocationSupplied: true, LocationID: profilePtr(int64(10))}, invalid: true},
		{name: "enable_without_consent", patch: ProfilePatch{ShareApproximateLocation: profilePtr(false), AvailableToHelp: profilePtr(true)}, invalid: true},
		{name: "empty", invalid: true},
		{name: "empty_name", patch: ProfilePatch{Nickname: profilePtr(" \t")}, invalid: true},
		{name: "unicode_length", patch: ProfilePatch{Nickname: profilePtr(strings.Repeat("Đ", 50))}},
		{name: "long_name", patch: ProfilePatch{Nickname: profilePtr(strings.Repeat("Đ", 51))}, invalid: true},
		{name: "bad_identity", patch: ProfilePatch{DisplayIdentity: profilePtr("email")}, invalid: true},
		{name: "old_campus", patch: ProfilePatch{HomeCampus: profilePtr("di_an")}, invalid: true},
		{name: "invalid_id", patch: ProfilePatch{LocationSupplied: true, LocationID: profilePtr(int64(0))}, invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			u, err := base.PatchProfile(test.patch, now)
			if (err != nil) != test.invalid {
				t.Fatalf("unexpected error: %v", err)
			}
			if test.invalid {
				return
			}
			if u.Email != base.Email || u.ID != base.ID || u.RealName != base.RealName || u.HomeCampus != base.HomeCampus {
				t.Fatal("patch overwrote omitted or protected fields")
			}
			if test.clear {
				if u.AvailableToHelp || u.AvailableLocationID != nil || u.LocationUpdatedAt != nil || u.ApproximateLocation != nil {
					t.Fatal("disabled sharing retained location")
				}
			} else if test.refresh {
				if u.LocationUpdatedAt == nil || !u.LocationUpdatedAt.Equal(now) || u.LocationUpdatedAt.Location() != time.UTC {
					t.Fatal("location refresh must use server UTC")
				}
			} else if u.LocationUpdatedAt != base.LocationUpdatedAt {
				t.Fatal("unrelated patch refreshed location")
			}
			if test.patch.NotificationsEnabled != nil && u.NotificationsEnabled != *test.patch.NotificationsEnabled {
				t.Fatal("false notification value ignored")
			}
		})
	}
	if !base.ProfileCompleted() || base.DisplayName() != "Nickname" {
		t.Fatal("valid nickname profile incomplete")
	}
	base.RealName = nil
	if _, err := base.PatchProfile(ProfilePatch{DisplayIdentity: profilePtr("real_name")}, now); err == nil {
		t.Fatal("real-name display without real name")
	}
	base.ShareApproximateLocation = false
	base.AvailableToHelp = false
	base.AvailableLocationID = nil
	if _, err := base.PatchProfile(ProfilePatch{ShareApproximateLocation: profilePtr(true), AvailableToHelp: profilePtr(true)}, now); err == nil {
		t.Fatal("availability without location")
	}
	u, err := base.PatchProfile(ProfilePatch{ShareApproximateLocation: profilePtr(true), AvailableToHelp: profilePtr(true), LocationSupplied: true, LocationID: profilePtr(int64(10))}, now)
	if err != nil || !u.AvailableToHelp || !u.ShareApproximateLocation {
		t.Fatalf("enable with location: %v", err)
	}
	u, err = base.PatchProfile(ProfilePatch{DisplayIdentity: profilePtr("real_name"), RealName: profilePtr("Chosen Name")}, now)
	if err != nil || u.DisplayName() != "Chosen Name" || !u.ProfileCompleted() {
		t.Fatalf("complete real-name profile: %v", err)
	}
}

func TestCatalogValidation(t *testing.T) {
	base := Location{Code: "H2", Campus: CampusDongHoa, Name: "Tòa H2", Position: Point{Latitude: 10.880698, Longitude: 106.805107}, Active: true}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), 91, -91} {
		invalid := base
		invalid.Position.Latitude = value
		if err := invalid.Validate(); err == nil {
			t.Fatalf("accepted invalid latitude %v", value)
		}
	}
	invalid := base
	invalid.Position.Longitude = 181
	if err := invalid.Validate(); err == nil {
		t.Fatal("invalid longitude")
	}
}
