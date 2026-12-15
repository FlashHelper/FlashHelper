package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

type ModerationCommand struct {
	Action   string
	ReportID int64
	Reason   string
}

func (c ModerationCommand) Normalize() (ModerationCommand, error) {
	if !utf8.ValidString(c.Reason) {
		return c, InvalidProfile("Moderation reason must be valid UTF-8.")
	}
	c.Reason = NormalizeRequestText(c.Reason)
	if strings.ContainsRune(c.Reason, 0) || utf8.RuneCountInString(c.Reason) > 1000 {
		return c, InvalidProfile("Moderation reason must be at most 1000 characters without NUL.")
	}
	switch c.Action {
	case "hold", "release-hold":
		if c.Reason == "" || c.ReportID != 0 {
			return c, InvalidProfile("hold/release-hold require a reason and no report ID.")
		}
	case "dismiss", "resolve", "complete", "cancel":
		if c.ReportID < 1 || c.ReportID > MaxID {
			return c, InvalidProfile("Report resolution requires a positive safe report ID.")
		}
	default:
		return c, InvalidProfile("Unknown moderation action.")
	}
	return c, nil
}

type ModerationAudit struct {
	ActorID, TargetUserID, RequestID, ReportID int64
	Action, Reason                             string
	CreatedAt                                  time.Time
}

type PendingReport struct {
	ID, RequestID    int64
	Status           string
	BlocksSettlement bool
	CreatedAt        time.Time
}

func ModeratorForbidden() error {
	return &Error{Kind: Forbidden, Code: "MODERATOR_FORBIDDEN", Message: "An active, independent moderator is required."}
}

func (r RequestState) RestoreIfUnblocked(blocked bool) RequestState {
	if r.Status == "disputed" && !blocked && r.PointState == "held" && r.DisputedFromStatus != nil {
		r.Status, r.DisputedFromStatus = *r.DisputedFromStatus, nil
	}
	return r
}
