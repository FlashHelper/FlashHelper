package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

type Message struct {
	ID, AssignmentID, RequestID, SenderID int64
	Sender                                PublicUser
	Text, InputHash                       string
	CreatedAt                             time.Time
}
type MessageList struct {
	Items []Message
	Total int
}
type MessageScope struct {
	Now          time.Time
	RequestID    int64
	AssignmentID *int64
}

func ValidateMessageText(text string) error {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) || strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 2000 {
		return InvalidProfile("text must contain non-whitespace text, at most 2000 Unicode characters, and no NUL.")
	}
	return nil
}

// Message text is deliberately not normalized or trimmed. JSON escaping and
// body formatting do not affect the decoded text, but text changes affect hash.
func MessageInputHash(requestID, assignmentID int64, text string) string {
	input := struct {
		RequestID    int64  `json:"request_id"`
		AssignmentID int64  `json:"assignment_id"`
		Text         string `json:"text"`
	}{requestID, assignmentID, text}
	encoded, _ := json.Marshal(input) // Validated integers and UTF-8 text cannot fail.
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func (r RequestState) AuthorizeChat(actor int64, a *Assignment) error {
	if a == nil || (actor != r.RequesterID && actor != a.HelperID) {
		return ParticipantForbidden()
	}
	return nil
}
func (a Assignment) ChatExpired(now time.Time) bool {
	return a.EndedAt != nil && !now.Before(a.EndedAt.Add(PrivateRequestLifetime))
}
func (r RequestState) CanSendChat(a *Assignment, blocked bool) bool {
	return !blocked && a != nil && a.EndedAt == nil && (r.Status == "in_progress" || r.Status == "awaiting_confirmation")
}
