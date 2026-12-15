package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

type ReviewInput struct {
	Rating       int
	FeedbackText string
}

func (input ReviewInput) Normalize() (ReviewInput, error) {
	if !utf8.ValidString(input.FeedbackText) {
		return input, InvalidProfile("feedback_text must be valid UTF-8.")
	}
	input.FeedbackText = NormalizeRequestText(input.FeedbackText)
	if input.Rating < 1 || input.Rating > 5 || strings.ContainsRune(input.FeedbackText, 0) || utf8.RuneCountInString(input.FeedbackText) > 1000 {
		return input, InvalidProfile("rating must be 1..5 and feedback_text at most 1000 Unicode characters without NUL.")
	}
	return input, nil
}

// Hash the normalized input and server-derived assignment in a stable order.
func (input ReviewInput) Hash(requestID, assignmentID int64) string {
	canonical := struct {
		RequestID    int64  `json:"request_id"`
		AssignmentID int64  `json:"assignment_id"`
		Rating       int    `json:"rating"`
		FeedbackText string `json:"feedback_text"`
	}{requestID, assignmentID, input.Rating, input.FeedbackText}
	encoded, _ := json.Marshal(canonical) // Validated integers and UTF-8 text cannot fail.
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

type Review struct {
	ID, RequestID, AssignmentID, ReviewerID, RevieweeID int64
	Reviewer, Reviewee                                  PublicUser
	Input                                               ReviewInput
	InputHash                                           string
	CreatedAt                                           time.Time
}

type ReviewList struct {
	Items []Review
	Total int
}

// Reviewee authorizes either side of the retained final assignment and derives
// the counterpart without accepting a client-supplied identity.
func (r RequestState) Reviewee(actor int64, a *Assignment) (int64, error) {
	retained := a != nil && a.RequestID == r.ID && a.WithdrawnAt == nil
	if actor != r.RequesterID && (!retained || actor != a.HelperID) {
		return 0, ParticipantForbidden()
	}
	if r.Status != "completed" {
		return 0, LifecycleConflict()
	}
	if !retained {
		return 0, ParticipantForbidden()
	}
	if actor == r.RequesterID {
		return a.HelperID, nil
	}
	return r.RequesterID, nil
}
