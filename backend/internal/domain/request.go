package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	RequestPoints          = 10
	MaxActiveRequests      = 3
	RequestLifetime        = 30 * time.Minute
	HelperLocationLifetime = 15 * time.Minute
	NearbyRadiusMeters     = 300.0
	PrivateRequestLifetime = 24 * time.Hour
)

type CreateRequestInput struct {
	Title            string `json:"title"`
	Description      string `json:"description"`
	Category         string `json:"category"`
	EstimatedMinutes int    `json:"estimated_minutes"`
	LocationID       int64  `json:"location_id"`
	MeetingDetails   string `json:"meeting_details"`
}

func NormalizeRequestText(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return norm.NFC.String(strings.TrimSpace(text))
}

func (input CreateRequestInput) Normalize() (CreateRequestInput, error) {
	input.Title = NormalizeRequestText(input.Title)
	input.Description = NormalizeRequestText(input.Description)
	input.MeetingDetails = NormalizeRequestText(input.MeetingDetails)
	for _, field := range []struct {
		value    string
		min, max int
	}{{input.Title, 1, 150}, {input.Description, 0, 2000}, {input.MeetingDetails, 1, 300}} {
		n := utf8.RuneCountInString(field.value)
		if !utf8.ValidString(field.value) || strings.ContainsRune(field.value, 0) || n < field.min || n > field.max {
			return input, InvalidProfile("Request title, description or meeting_details has an invalid length or text value.")
		}
	}
	if input.Category != "borrow_item" && input.Category != "directions" && input.Category != "small_task" {
		return input, InvalidProfile("category must be borrow_item, directions or small_task.")
	}
	if input.EstimatedMinutes < 1 || input.EstimatedMinutes > 1440 || input.LocationID < 1 || input.LocationID > MaxID {
		return input, InvalidProfile("Use estimated_minutes 1..1440 and a positive safe catalog location_id.")
	}
	return input, nil
}

func ValidateIdempotencyKey(key string) error {
	if len(key) < 16 || len(key) > 64 {
		return InvalidProfile("Idempotency-Key must contain 16..64 visible ASCII characters.")
	}
	for _, r := range key {
		if r < 33 || r > 126 {
			return InvalidProfile("Idempotency-Key must contain 16..64 visible ASCII characters.")
		}
	}
	return nil
}

func (input CreateRequestInput) Hash() string {
	encoded, _ := json.Marshal(input) // All fields are validated scalar values.
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

type PublicUser struct {
	Deleted       bool
	ID            int64
	DisplayName   string
	RatingAverage *float64
	RatingCount   int
}

type HelpRequest struct {
	ID, RequesterID                                 int64
	Input                                           CreateRequestInput
	InputHash, ClientKey, Status                    string
	Location                                        Location
	Requester                                       PublicUser
	Helper                                          *PublicUser
	MeetingDetails                                  *string
	HelperMeetingDetails                            *string
	AssignmentEndedAt                               *time.Time
	CreatedAt, ExpiresAt                            time.Time
	AcceptedAt, HelperDoneAt, CompletedAt, ClosedAt *time.Time
	DisputedFromStatus                              *string
	NotifiedHelperCount                             int
	ShowNotifiedHelperCount                         bool
	DistanceMeters                                  *float64
}

func (r HelpRequest) ForRequester(now time.Time) HelpRequest {
	r.HelperMeetingDetails = nil
	r.ShowNotifiedHelperCount = true
	if r.ClosedAt != nil && !now.Before(r.ClosedAt.Add(PrivateRequestLifetime)) {
		r.MeetingDetails = nil
	}
	// Private input is never part of a response or a retry cache.
	r.Input.MeetingDetails = ""
	return r
}

func (r HelpRequest) ForActor(actorID int64, now time.Time) (HelpRequest, error) {
	if actorID == r.RequesterID {
		return r.ForRequester(now), nil
	}
	r.ShowNotifiedHelperCount = false
	r.Input.MeetingDetails = ""
	if r.Helper != nil && r.Helper.ID == actorID {
		r.MeetingDetails, r.HelperMeetingDetails = r.HelperMeetingDetails, nil
		if r.AssignmentEndedAt != nil && !now.Before(r.AssignmentEndedAt.Add(PrivateRequestLifetime)) {
			r.MeetingDetails = nil
		}
		return r, nil
	}
	if r.Status == "open" && now.Before(r.ExpiresAt) {
		r.MeetingDetails = nil
		r.HelperMeetingDetails = nil
		return r, nil
	}
	return HelpRequest{}, ParticipantForbidden()
}

type PointEntry struct {
	UserID, RequestID int64
	Type              string
	Amount            int
	CreatedAt         time.Time
}

type NearbyNotification struct {
	Notification Notification
	RequesterID  int64
	Location     Location
	FreshAfter   time.Time
	RadiusMeters float64
}
