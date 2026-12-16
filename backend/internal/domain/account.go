package domain

import (
	"crypto/hmac"
	"time"
)

const SubjectRetention = 180 * 24 * time.Hour
const ReauthenticationLifetime = 5 * time.Minute

func RecentlyDeleted() error {
	return &Error{Kind: Conflict, Code: "ACCOUNT_RECENTLY_DELETED", Message: "This identity belongs to a recently deleted account. Registration is blocked during the retention period."}
}

func (u AuthUser) AuthorizeDeletion(identity GoogleIdentity, now time.Time) error {
	if u.SubjectHash == nil || !hmac.Equal([]byte(*u.SubjectHash), []byte(identity.SubjectHash)) || identity.IssuedAt.IsZero() ||
		identity.IssuedAt.After(now) || now.Sub(identity.IssuedAt) > ReauthenticationLifetime {
		return &Error{Kind: Unauthorized, Code: "REAUTHENTICATION_REQUIRED", Message: "Reauthenticate with a Google ID token for the same account issued within five minutes."}
	}
	return nil
}

// Availability expiry is enforced on reads as well as by maintenance.
func (u AuthUser) WithoutExpiredLocation(now time.Time) AuthUser {
	if u.LocationUpdatedAt == nil || !now.Before(u.LocationUpdatedAt.Add(HelperLocationLifetime)) || now.Before(*u.LocationUpdatedAt) {
		u.AvailableLocationID, u.LocationUpdatedAt, u.ApproximateLocation, u.AvailableToHelp = nil, nil, nil, false
	}
	return u
}
