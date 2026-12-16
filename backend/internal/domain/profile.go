package domain

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const CampusDongHoa = "donghoa"

type Location struct {
	ID                 int64
	Code, Campus, Name string
	Position           Point
	Active             bool
}

func InvalidProfile(message string) error {
	return &Error{Kind: InvalidInput, Code: "INVALID_INPUT", Message: message}
}

func (l Location) Validate() error {
	if strings.TrimSpace(l.Code) == "" || l.Campus != CampusDongHoa ||
		strings.TrimSpace(l.Name) == "" || utf8.RuneCountInString(l.Name) > 150 ||
		strings.ContainsRune(l.Code, 0) || strings.ContainsRune(l.Name, 0) {
		return InvalidProfile("Catalog requires a unique nonempty code, campus donghoa and a name of 1..150 characters.")
	}
	if math.IsNaN(l.Position.Latitude) || math.IsInf(l.Position.Latitude, 0) ||
		math.IsNaN(l.Position.Longitude) || math.IsInf(l.Position.Longitude, 0) ||
		l.Position.Latitude < -90 || l.Position.Latitude > 90 || l.Position.Longitude < -180 || l.Position.Longitude > 180 {
		return InvalidProfile("Catalog coordinates must be finite latitude/longitude within valid ranges.")
	}
	return nil
}

// LocationSupplied distinguishes omission from an explicit null location.
type ProfilePatch struct {
	Nickname, RealName, DisplayIdentity, HomeCampus                 *string
	ShareApproximateLocation, NotificationsEnabled, AvailableToHelp *bool
	LocationSupplied                                                bool
	LocationID                                                      *int64
}

func (p ProfilePatch) Validate() error {
	if p.Nickname == nil && p.RealName == nil && p.DisplayIdentity == nil && p.HomeCampus == nil &&
		p.ShareApproximateLocation == nil && p.NotificationsEnabled == nil && p.AvailableToHelp == nil && !p.LocationSupplied {
		return InvalidProfile("Supply at least one profile field.")
	}
	for _, field := range []struct {
		value *string
		max   int
	}{{p.Nickname, 50}, {p.RealName, 100}} {
		if field.value != nil && (strings.TrimSpace(*field.value) == "" || utf8.RuneCountInString(*field.value) > field.max || strings.ContainsRune(*field.value, 0)) {
			return InvalidProfile("Names must be nonempty; nickname allows 50 characters and real_name allows 100.")
		}
	}
	if p.DisplayIdentity != nil && *p.DisplayIdentity != "nickname" && *p.DisplayIdentity != "real_name" {
		return InvalidProfile("display_identity must be nickname or real_name.")
	}
	if p.HomeCampus != nil && *p.HomeCampus != CampusDongHoa {
		return InvalidProfile("home_campus must be donghoa.")
	}
	if p.LocationID != nil && (!p.LocationSupplied || *p.LocationID < 1 || *p.LocationID > MaxID) {
		return InvalidProfile("available_location_id must be a positive safe integer or null.")
	}
	return nil
}

func (u AuthUser) DisplayName() string {
	if u.Status == "deleted" {
		return "Tài khoản đã xóa"
	}
	if u.DisplayIdentity == "real_name" {
		if u.RealName != nil {
			return *u.RealName
		}
		return ""
	}
	if u.Nickname != nil {
		return *u.Nickname
	}
	return ""
}

// PatchProfile applies only supplied fields. Location validation is performed
// against the catalog in the same transaction before persisting the result.
func (u AuthUser) PatchProfile(p ProfilePatch, now time.Time) (AuthUser, error) {
	if err := p.Validate(); err != nil {
		return AuthUser{}, err
	}
	if p.Nickname != nil {
		u.Nickname = p.Nickname
	}
	if p.RealName != nil {
		u.RealName = p.RealName
	}
	if p.DisplayIdentity != nil {
		u.DisplayIdentity = *p.DisplayIdentity
	}
	if p.HomeCampus != nil {
		u.HomeCampus = p.HomeCampus
	}
	if u.DisplayIdentity == "real_name" && (u.RealName == nil || strings.TrimSpace(*u.RealName) == "") {
		return AuthUser{}, InvalidProfile("real_name is required for real-name display.")
	}
	if p.ShareApproximateLocation != nil {
		u.ShareApproximateLocation = *p.ShareApproximateLocation
	}
	if p.NotificationsEnabled != nil {
		u.NotificationsEnabled = *p.NotificationsEnabled
	}
	if p.AvailableToHelp != nil {
		u.AvailableToHelp = *p.AvailableToHelp
	}
	if p.AvailableToHelp != nil && *p.AvailableToHelp && !u.ShareApproximateLocation {
		return AuthUser{}, InvalidProfile("Availability requires sharing consent.")
	}
	if !u.ShareApproximateLocation {
		u.AvailableToHelp = false
	}
	if p.LocationSupplied {
		if p.LocationID != nil && (!u.ShareApproximateLocation || !u.AvailableToHelp) {
			return AuthUser{}, InvalidProfile("Selecting a location requires sharing consent and availability.")
		}
		u.AvailableLocationID = p.LocationID
		if p.LocationID != nil {
			utc := now.UTC()
			u.LocationUpdatedAt = &utc
		}
	}
	if !u.AvailableToHelp || !u.ShareApproximateLocation {
		u.AvailableLocationID, u.LocationUpdatedAt, u.ApproximateLocation = nil, nil, nil
	} else if u.AvailableLocationID == nil {
		return AuthUser{}, InvalidProfile("Availability requires a selected active catalog location.")
	}
	return u, nil
}
