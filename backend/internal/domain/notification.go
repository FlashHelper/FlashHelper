package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

type Notification struct {
	UserID    int64
	RequestID *int64
	Type      string
	Title     string
	Body      string
	EventKey  string
	CreatedAt time.Time
}

func (n Notification) Validate() error {
	validType := false
	switch n.Type {
	case "nearby_request", "request_accepted", "new_message", "helper_done",
		"request_completed", "points_received", "request_cancelled", "helper_withdrew", "report_updated":
		validType = true
	}
	if !validType || n.UserID < 1 || n.UserID > MaxID ||
		(n.RequestID != nil && (*n.RequestID < 1 || *n.RequestID > MaxID)) ||
		strings.TrimSpace(n.Title) == "" || utf8.RuneCountInString(n.Title) > 150 ||
		utf8.RuneCountInString(n.Body) > 300 || strings.TrimSpace(n.EventKey) == "" {
		return &Error{Kind: InvalidInput, Code: "INVALID_INPUT", Message: "Invalid notification."}
	}
	return nil
}
