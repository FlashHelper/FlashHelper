package domain

import "time"

type RequestAction string

const (
	AcceptRequest   RequestAction = "accept"
	WithdrawRequest RequestAction = "withdraw"
	MarkRequestDone RequestAction = "mark-done"
	CompleteRequest RequestAction = "complete"
	CancelRequest   RequestAction = "cancel"
)

type Participants struct{ RequesterID, AssignmentID, HelperID int64 }

type RequestState struct {
	ID, RequesterID                     int64
	Status, PointState                  string
	ExpiresAt                           time.Time
	HelperDoneAt, CompletedAt, ClosedAt *time.Time
	DisputedFromStatus                  *string
	ModerationHold                      bool
}

type Assignment struct {
	ID, RequestID, HelperID int64
	AcceptedAt              time.Time
	WithdrawnAt, EndedAt    *time.Time
}

type LifecyclePlan struct {
	State                                                     RequestState
	Changed, NewAssignment, EndAssignment, WithdrawAssignment bool
	CreditUserID                                              int64
	LedgerType                                                string
}

func LifecycleConflict() error {
	return &Error{Kind: Conflict, Code: "REQUEST_STATE_CONFLICT", Message: "The request cannot perform this action in its current state."}
}
func ParticipantForbidden() error {
	return &Error{Kind: Forbidden, Code: "PARTICIPANT_FORBIDDEN", Message: "This action is not available to this participant."}
}
func RequestNotFound() error {
	return &Error{Kind: NotFound, Code: "NOT_FOUND", Message: "Request not found."}
}

func (r RequestState) Authorize(action RequestAction, actorID int64, a *Assignment) error {
	switch action {
	case AcceptRequest:
		if actorID == r.RequesterID {
			return ParticipantForbidden()
		}
	case WithdrawRequest, MarkRequestDone:
		if a == nil || a.HelperID != actorID {
			return ParticipantForbidden()
		}
	case CompleteRequest, CancelRequest:
		if actorID != r.RequesterID {
			return ParticipantForbidden()
		}
	default:
		return InvalidProfile("Unknown request action.")
	}
	return nil
}

func (r RequestState) Expire(a *Assignment, now time.Time) (RequestState, bool) {
	if r.Status != "open" || a != nil || now.Before(r.ExpiresAt) {
		return r, false
	}
	r.Status, r.PointState, r.ClosedAt = "expired", "refunded", &now
	return r, true
}

func (r RequestState) Plan(action RequestAction, actor AuthUser, a *Assignment, blocked bool, now time.Time) (LifecyclePlan, error) {
	p := LifecyclePlan{State: r}
	if err := r.Authorize(action, actor.ID, a); err != nil {
		return p, err
	}
	if (action == CompleteRequest && r.Status == "completed") || (action == CancelRequest && r.Status == "cancelled") {
		return p, nil
	}
	if r.Status == "disputed" || blocked {
		return p, &Error{Kind: Conflict, Code: "REQUEST_DISPUTED", Message: "This request requires moderator resolution."}
	}
	switch action {
	case AcceptRequest:
		if r.Status == "in_progress" && a != nil && a.HelperID == actor.ID {
			return p, nil
		}
		if r.Status != "open" || a != nil || !now.Before(r.ExpiresAt) {
			return p, LifecycleConflict()
		}
		if !actor.ProfileCompleted() {
			return p, &Error{Kind: Forbidden, Code: "PROFILE_INCOMPLETE", Message: "Complete your profile before accepting a request."}
		}
		p.State.Status = "in_progress"
		p.NewAssignment = true
	case WithdrawRequest:
		if r.Status != "in_progress" || a.EndedAt != nil {
			return p, LifecycleConflict()
		}
		p.EndAssignment, p.WithdrawAssignment = true, true
		p.State.Status = "open"
		p.State.HelperDoneAt = nil
		if !now.Before(r.ExpiresAt) {
			p.State.Status, p.State.PointState, p.State.ClosedAt = "expired", "refunded", &now
			p.CreditUserID = r.RequesterID
			p.LedgerType = "request_refunded"
		}
	case MarkRequestDone:
		if r.Status == "awaiting_confirmation" && a.EndedAt == nil {
			return p, nil
		}
		if r.Status != "in_progress" || a.EndedAt != nil {
			return p, LifecycleConflict()
		}
		p.State.Status = "awaiting_confirmation"
		p.State.HelperDoneAt = &now
	case CompleteRequest:
		if (r.Status != "in_progress" && r.Status != "awaiting_confirmation") || a == nil || a.EndedAt != nil {
			return p, LifecycleConflict()
		}
		p.State.Status, p.State.PointState = "completed", "paid"
		p.State.CompletedAt, p.State.ClosedAt = &now, &now
		p.EndAssignment = true
		p.CreditUserID = a.HelperID
		p.LedgerType = "help_completed"
	case CancelRequest:
		if r.Status != "open" && r.Status != "in_progress" && r.Status != "awaiting_confirmation" {
			return p, LifecycleConflict()
		}
		p.State.Status, p.State.PointState, p.State.ClosedAt = "cancelled", "refunded", &now
		p.EndAssignment = a != nil
		p.CreditUserID = r.RequesterID
		p.LedgerType = "request_refunded"
	}
	if r.PointState != "held" {
		return p, LifecycleConflict()
	}
	p.Changed = true
	return p, nil
}
