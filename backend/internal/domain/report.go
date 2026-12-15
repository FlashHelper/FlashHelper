package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const EvidenceRetention = 180 * 24 * time.Hour

type ReportInput struct {
	Reason, ReasonCode string
	MessageIDs         []int64
}

func (input ReportInput) Normalize() (ReportInput, error) {
	if !utf8.ValidString(input.Reason) {
		return input, InvalidProfile("reason must be valid UTF-8.")
	}
	input.Reason = NormalizeRequestText(input.Reason)
	if input.Reason == "" || strings.ContainsRune(input.Reason, 0) || utf8.RuneCountInString(input.Reason) > 1000 || len(input.MessageIDs) > 20 {
		return input, InvalidProfile("reason must contain 1..1000 characters without NUL; at most 20 distinct message_ids are accepted.")
	}
	switch input.ReasonCode {
	case "no_show", "missing_confirmation", "harassment", "academic_integrity", "other":
	default:
		return input, InvalidProfile("Invalid reason_code.")
	}
	input.MessageIDs = append([]int64{}, input.MessageIDs...)
	slices.Sort(input.MessageIDs)
	for i, id := range input.MessageIDs {
		if id < 1 || id > MaxID || (i > 0 && id == input.MessageIDs[i-1]) {
			return input, InvalidProfile("message_ids must be distinct positive safe integers.")
		}
	}
	return input, nil
}

func (input ReportInput) Hash(requestID int64, assignmentID *int64) string {
	canonical := struct {
		RequestID    int64   `json:"request_id"`
		AssignmentID *int64  `json:"assignment_id"`
		ReasonCode   string  `json:"reason_code"`
		Reason       string  `json:"reason"`
		MessageIDs   []int64 `json:"message_ids"`
	}{requestID, assignmentID, input.ReasonCode, input.Reason, input.MessageIDs}
	encoded, _ := json.Marshal(canonical) // Validated values cannot fail.
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

type Report struct {
	ID, RequestID, ReporterID int64
	AssignmentID              *int64
	Input                     ReportInput
	InputHash, Status         string
	BlocksSettlement          bool
	CreatedAt                 time.Time
	ResolvedAt                *time.Time
	Resolution                *string
}

type ReportList struct {
	Items []Report
	Total int
}

// Evidence contains only selected message content and pseudonymous identifiers.
// JSON here is an internal evidence document, never a user-facing HTTP DTO.
type EvidenceMessage struct {
	EndedAt      *time.Time `json:"-"`
	ID           int64      `json:"id"`
	RequestID    int64      `json:"-"`
	AssignmentID int64      `json:"assignment_id"`
	SenderID     int64      `json:"sender_id"`
	Text         string     `json:"text"`
	CreatedAt    time.Time  `json:"created_at"`
}

func (r RequestState) IsTerminal() bool {
	return r.Status == "completed" || r.Status == "cancelled" || r.Status == "expired"
}

func (r RequestState) ReportBlocks(actor int64, a *Assignment, selected *int64, reasonCode string) bool {
	if r.IsTerminal() || a == nil || selected == nil || *selected != a.ID || a.WithdrawnAt != nil ||
		(actor != r.RequesterID && actor != a.HelperID) {
		return false
	}
	status := r.Status
	if status == "disputed" && r.DisputedFromStatus != nil {
		status = *r.DisputedFromStatus
	}
	return (reasonCode == "no_show" && status == "in_progress") ||
		(reasonCode == "missing_confirmation" && status == "awaiting_confirmation" && actor == a.HelperID)
}

func (r RequestState) Dispute() (RequestState, error) {
	if r.IsTerminal() || r.PointState != "held" {
		return r, LifecycleConflict()
	}
	if r.Status != "disputed" {
		previous := r.Status
		r.Status, r.DisputedFromStatus = "disputed", &previous
	}
	return r, nil
}
