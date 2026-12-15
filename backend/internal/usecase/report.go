package usecase

import (
	"context"
	"fmt"
	"time"

	"FlashHelper/internal/domain"
)

type ReportRepository interface {
	LatestAssignment(context.Context, int64, int64) (*domain.Assignment, error)
	Evidence(context.Context, []int64) ([]domain.EvidenceMessage, error)
	FindByKey(context.Context, int64, string) (domain.Report, bool, error)
	Insert(context.Context, domain.Report, string, []domain.EvidenceMessage) error
	List(context.Context, int64, int64, domain.Page) (domain.ReportList, error)
	Lock(context.Context, int64) (domain.Report, error)
	Resolve(context.Context, int64, string, string, time.Time) error
	ReadEvidence(context.Context, int64) ([]domain.EvidenceMessage, error)
}

type Reports struct{ lifecycle *Lifecycle }

func NewReports(lifecycle *Lifecycle) *Reports { return &Reports{lifecycle: lifecycle} }

func reportAssignment(ctx context.Context, repos Repositories, actor int64, state domain.RequestState, current *domain.Assignment) (*domain.Assignment, error) {
	if actor == state.RequesterID && current != nil {
		return current, nil
	}
	helper := actor
	if actor == state.RequesterID {
		helper = 0 // Requester selects the latest assignment when none is retained.
	}
	a, err := repos.Reports.LatestAssignment(ctx, state.ID, helper)
	if err != nil {
		return nil, err
	}
	if actor != state.RequesterID && a == nil {
		return nil, domain.ParticipantForbidden()
	}
	return a, nil
}

func (s *Reports) List(ctx context.Context, session domain.Session, requestID int64, page domain.Page) (domain.ReportList, error) {
	if err := page.Validate(); err != nil {
		return domain.ReportList{}, err
	}
	var result domain.ReportList
	err := s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, _ time.Time) error {
		if _, err := reportAssignment(ctx, repos, actor.ID, state, a); err != nil {
			return err
		}
		var err error
		result, err = repos.Reports.List(ctx, requestID, actor.ID, page)
		return err
	})
	if err != nil {
		return domain.ReportList{}, err
	}
	return result, nil
}

func (s *Reports) Create(ctx context.Context, session domain.Session, requestID int64, key string, input domain.ReportInput) (domain.Report, error) {
	if err := domain.ValidateIdempotencyKey(key); err != nil {
		return domain.Report{}, err
	}
	input, err := input.Normalize()
	if err != nil {
		return domain.Report{}, err
	}
	var result domain.Report
	err = s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, current *domain.Assignment, now time.Time) error {
		selected, err := reportAssignment(ctx, repos, actor.ID, state, current)
		if err != nil {
			return err
		}
		existing, found, err := repos.Reports.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if found {
			// Replay reads the retained report, not the old chat. Evidence was
			// authorized and captured at creation; it must never be recaptured.
			if existing.RequestID != requestID || existing.InputHash != input.Hash(requestID, existing.AssignmentID) {
				return requestConflict("IDEMPOTENCY_CONFLICT", "Idempotency-Key was already used for another report input.")
			}
			result = existing
			return nil
		}
		var assignmentID *int64
		if selected != nil {
			assignmentID = &selected.ID
		}
		var evidence []domain.EvidenceMessage
		if len(input.MessageIDs) != 0 {
			if err := state.AuthorizeChat(actor.ID, current); err != nil {
				return err
			}
			if current.ChatExpired(now) {
				return requestConflict("CHAT_EXPIRED", "Selected chat messages are no longer readable.")
			}
			evidence, err = repos.Reports.Evidence(ctx, input.MessageIDs)
			if err != nil {
				return err
			}
			if len(evidence) != len(input.MessageIDs) {
				return &domain.Error{Kind: domain.NotFound, Code: "NOT_FOUND", Message: "A selected message was not found."}
			}
			first := evidence[0].AssignmentID
			for _, m := range evidence {
				if m.RequestID != requestID || m.AssignmentID != first || (actor.ID != state.RequesterID && m.AssignmentID != current.ID) {
					return domain.ParticipantForbidden()
				}
			}
			// Authorize the entire selection before revealing any message's deadline.
			for _, m := range evidence {
				if m.EndedAt != nil && !now.Before(m.EndedAt.Add(domain.PrivateRequestLifetime)) {
					return requestConflict("CHAT_EXPIRED", "Selected assignment messages are no longer readable.")
				}
			}
			assignmentID = &first
		}
		blocks := state.ReportBlocks(actor.ID, current, assignmentID, input.ReasonCode)
		v := domain.Report{RequestID: requestID, ReporterID: actor.ID, AssignmentID: assignmentID, Input: input,
			InputHash: input.Hash(requestID, assignmentID), Status: "open", BlocksSettlement: blocks, CreatedAt: now}
		if err := repos.Reports.Insert(ctx, v, key, evidence); err != nil {
			return err
		}
		if blocks {
			state, err = state.Dispute()
			if err != nil {
				return err
			}
			if err := repos.Requests.SaveState(ctx, state, now); err != nil {
				return err
			}
		}
		created, found, err := repos.Reports.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("created report could not be read")
		}
		result = created
		return nil
	})
	if err != nil {
		return domain.Report{}, err
	}
	return result, nil
}
