package usecase

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"FlashHelper/internal/domain"
)

type ModerationRepository interface {
	PendingReports(context.Context, int64, int) ([]domain.PendingReport, error)
	Audit(context.Context, domain.ModerationAudit) error
	SetSuspension(context.Context, int64, bool, time.Time) error
}

func (s *Moderation) Pending(ctx context.Context, session domain.Session, limit int) ([]domain.PendingReport, error) {
	if limit < 1 || limit > 100 {
		return nil, domain.InvalidProfile("Queue limit must be 1..100.")
	}
	var result []domain.PendingReport
	err := s.lifecycle.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		actor, err := repos.Users.LockByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkActiveSession(actor, session); err != nil {
			return err
		}
		if actor.Role != "moderator" {
			return domain.ModeratorForbidden()
		}
		result, err = repos.Moderation.PendingReports(ctx, actor.ID, limit)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type Moderation struct{ lifecycle *Lifecycle }

func NewModeration(lifecycle *Lifecycle) *Moderation { return &Moderation{lifecycle: lifecycle} }

func independentModerator(ctx context.Context, repos Repositories, actor domain.AuthUser, state domain.RequestState) error {
	if actor.Status != "active" || actor.Role != "moderator" || actor.ID == state.RequesterID {
		return domain.ModeratorForbidden()
	}
	a, err := repos.Reports.LatestAssignment(ctx, state.ID, actor.ID)
	if err != nil {
		return err
	}
	if a != nil {
		return domain.ModeratorForbidden()
	}
	return nil
}

func (s *Moderation) Act(ctx context.Context, session domain.Session, requestID int64, command domain.ModerationCommand) error {
	command, err := command.Normalize()
	if err != nil {
		return err
	}
	return s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, now time.Time) error {
		if err := independentModerator(ctx, repos, actor, state); err != nil {
			return err
		}
		if command.Action == "hold" || command.Action == "release-hold" {
			if state.IsTerminal() {
				return domain.LifecycleConflict()
			}
			if command.Action == "hold" {
				if state.ModerationHold {
					return requestConflict("HOLD_EXISTS", "This request already has an active moderator hold.")
				}
				var err error
				state, err = state.Dispute()
				if err != nil {
					return err
				}
				state.ModerationHold = true
			} else {
				if !state.ModerationHold {
					return requestConflict("HOLD_NOT_FOUND", "This request has no active moderator hold.")
				}
				state.ModerationHold = false
			}
			// Save the flag before querying the union of hold and report blockers.
			if err := repos.Requests.SaveState(ctx, state, now); err != nil {
				return err
			}
		} else {
			report, err := repos.Reports.Lock(ctx, command.ReportID)
			if err != nil {
				return err
			}
			if report.RequestID != requestID || report.ReporterID == actor.ID {
				return domain.ModeratorForbidden()
			}
			closed := report.Status == "resolved" || report.Status == "dismissed"
			priorDecision := ""
			if report.Resolution != nil {
				priorDecision = strings.SplitN(*report.Resolution, "\n", 2)[0]
			}
			// A report may be resolved now and settlement decided later. Preserve
			// its original resolution/evidence deadline during the later settlement.
			deferredSettlement := closed && priorDecision == "resolve" && (command.Action == "complete" || command.Action == "cancel")
			if closed && !deferredSettlement {
				if priorDecision == command.Action {
					return nil // Retried decision cannot settle or notify twice.
				}
				return requestConflict("REPORT_STATE_CONFLICT", "The report already has a different decision.")
			}
			status := "resolved"
			if command.Action == "dismiss" {
				status = "dismissed"
			}
			resolution := command.Action
			if command.Reason != "" {
				resolution += "\n" + command.Reason
			}
			if !closed {
				if err := repos.Reports.Resolve(ctx, report.ID, status, resolution, now); err != nil {
					return err
				}
			}
			if command.Action == "complete" || command.Action == "cancel" {
				blocked, err := repos.Lifecycle.HasBlockingReports(ctx, requestID)
				if err != nil {
					return err
				}
				if blocked {
					return requestConflict("REQUEST_DISPUTED", "Other report blockers or a moderator hold still prevent settlement.")
				}
				if state.IsTerminal() {
					if (command.Action == "complete" && state.Status != "completed") || (command.Action == "cancel" && state.Status == "completed") {
						return domain.LifecycleConflict()
					}
					if deferredSettlement {
						return nil
					}
				} else {
					state = state.RestoreIfUnblocked(false)
					action := domain.CompleteRequest
					if command.Action == "cancel" {
						action = domain.CancelRequest
					}
					plan, err := state.Plan(action, domain.AuthUser{ID: state.RequesterID}, a, false, now)
					if err != nil {
						return err
					}
					if plan.EndAssignment {
						if err := repos.Lifecycle.EndAssignment(ctx, a.ID, false, now); err != nil {
							return err
						}
					}
					state = plan.State
					if err := repos.Requests.SaveState(ctx, state, now); err != nil {
						return err
					}
					if plan.CreditUserID != 0 {
						if err := creditRequest(ctx, repos, plan.CreditUserID, requestID, plan.LedgerType, now); err != nil {
							return err
						}
					}
					if err := writeLifecycleNotifications(ctx, repos.Notifications, action, state, a, now); err != nil {
						return err
					}
				}
			}
			if !closed {
				n := domain.Notification{UserID: report.ReporterID, RequestID: &requestID, Type: "report_updated", Title: "Report status updated",
					EventKey: fmt.Sprintf("report:%d:%s", report.ID, status), CreatedAt: now}
				if _, err := repos.Notifications.Create(ctx, n); err != nil {
					return err
				}
			}
		}
		blocked, err := repos.Lifecycle.HasBlockingReports(ctx, requestID)
		if err != nil {
			return err
		}
		state = state.RestoreIfUnblocked(blocked)
		if err := repos.Requests.SaveState(ctx, state, now); err != nil {
			return err
		}
		return repos.Moderation.Audit(ctx, domain.ModerationAudit{ActorID: actor.ID, RequestID: requestID, ReportID: command.ReportID,
			Action: command.Action, Reason: command.Reason, CreatedAt: now})
	})
}

func (s *Moderation) Evidence(ctx context.Context, session domain.Session, requestID, reportID int64, reason string) ([]domain.EvidenceMessage, error) {
	if reportID < 1 || reportID > domain.MaxID {
		return nil, domain.InvalidProfile("Report ID must be a positive safe integer.")
	}
	input, err := (domain.ModerationCommand{Action: "hold", Reason: reason}).Normalize()
	if err != nil {
		return nil, err
	}
	var result []domain.EvidenceMessage
	err = s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, _ *domain.Assignment, now time.Time) error {
		if err := independentModerator(ctx, repos, actor, state); err != nil {
			return err
		}
		r, err := repos.Reports.Lock(ctx, reportID)
		if err != nil {
			return err
		}
		if r.RequestID != requestID || r.ReporterID == actor.ID {
			return domain.ModeratorForbidden()
		}
		if r.ResolvedAt != nil && !now.Before(r.ResolvedAt.Add(domain.EvidenceRetention)) {
			return requestConflict("EVIDENCE_EXPIRED", "Evidence retention has ended.")
		}
		result, err = repos.Reports.ReadEvidence(ctx, reportID)
		if err != nil {
			return err
		}
		return repos.Moderation.Audit(ctx, domain.ModerationAudit{ActorID: actor.ID, RequestID: requestID, ReportID: reportID,
			Action: "read_evidence", Reason: input.Reason, CreatedAt: now})
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Moderation) Suspend(ctx context.Context, session domain.Session, targetID int64, suspended bool, reason string) error {
	if targetID < 1 || targetID > domain.MaxID || session.UserID < 1 || session.UserID > domain.MaxID {
		return domain.InvalidProfile("User IDs must be positive safe integers.")
	}
	input, err := (domain.ModerationCommand{Action: "hold", Reason: reason}).Normalize()
	if err != nil {
		return err
	}
	ids := []int64{session.UserID, targetID}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	return s.lifecycle.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		users, err := repos.Lifecycle.LockUsers(ctx, ids)
		if err != nil {
			return err
		}
		var actor, target domain.AuthUser
		for _, u := range users {
			if u.ID == session.UserID {
				actor = u
			}
			if u.ID == targetID {
				target = u
			}
		}
		if err := checkActiveSession(actor, session); err != nil {
			return err
		}
		if actor.Role != "moderator" || actor.ID == targetID {
			return domain.ModeratorForbidden()
		}
		if target.ID == 0 {
			return &domain.Error{Kind: domain.NotFound, Code: "NOT_FOUND", Message: "User not found."}
		}
		if target.Status == "deleted" {
			return domain.AccountForbidden()
		}
		if (target.Status == "suspended") == suspended {
			return nil
		}
		now := s.lifecycle.now().UTC()
		if err := repos.Moderation.SetSuspension(ctx, targetID, suspended, now); err != nil {
			return err
		}
		action := "unsuspend"
		if suspended {
			action = "suspend"
		}
		return repos.Moderation.Audit(ctx, domain.ModerationAudit{ActorID: actor.ID, TargetUserID: targetID, Action: action, Reason: input.Reason, CreatedAt: now})
	})
}
