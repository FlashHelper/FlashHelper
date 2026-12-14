package domain

import (
	"strings"
	"time"
)

const WelcomePoints = 50

type GoogleIdentity struct{ SubjectHash, Email string }

type Point struct{ Latitude, Longitude float64 }

type AuthUser struct {
	ID                                                              int64
	Email                                                           string
	Nickname, RealName, HomeCampus                                  *string
	DisplayIdentity, Status                                         string
	TokenVersion                                                    int64
	ShareApproximateLocation, NotificationsEnabled, AvailableToHelp bool
	AvailableLocationID                                             *int64
	LocationUpdatedAt                                               *time.Time
	ApproximateLocation                                             *Point
}

func (u AuthUser) ProfileCompleted() bool {
	return u.Nickname != nil && strings.TrimSpace(*u.Nickname) != "" && u.HomeCampus != nil && *u.HomeCampus == CampusDongHoa &&
		(u.DisplayIdentity != "real_name" || (u.RealName != nil && strings.TrimSpace(*u.RealName) != ""))
}

type Session struct{ UserID, TokenVersion int64 }

func InvalidToken() error {
	return &Error{Kind: Unauthorized, Code: "UNAUTHORIZED", Message: "Invalid or revoked access token."}
}
func AccountForbidden() error {
	return &Error{Kind: Forbidden, Code: "ACCOUNT_FORBIDDEN", Message: "Account is not eligible for access."}
}
