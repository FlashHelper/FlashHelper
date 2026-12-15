package usecase

import (
	"context"
	"fmt"
	"slices"
	"time"

	"FlashHelper/internal/domain"
)

type LifecycleReader interface {
	Participants(context.Context, int64) (domain.Participants, error)
	DueRequesterIDs(context.Context, time.Time, int) ([]int64, error)
}

type LifecycleRepository interface {
	LockUsers(context.Context, []int64) ([]domain.AuthUser, error)
	LockRequest(context.Context, int64) (domain.RequestState, error)
	LockAssignment(context.Context, int64) (*domain.Assignment, error)
	HasBlockingReports(context.Context, int64) (bool, error)
	CreateAssignment(context.Context, int64, int64, time.Time) (domain.Assignment, error)
	EndAssignment(context.Context, int64, bool, time.Time) error
	View(context.Context, int64) (domain.HelpRequest, error)
}

type Lifecycle struct {
	reader       LifecycleReader
	transactions Transactor
	now          func() time.Time
}

func NewLifecycle(reader LifecycleReader, transactions Transactor, now func() time.Time) *Lifecycle {
	return &Lifecycle{reader: reader, transactions: transactions, now: now}
}

func creditRequest(ctx context.Context, repos Repositories, userID, requestID int64, kind string, now time.Time) error {
	if err := repos.Wallets.Adjust(ctx, userID, domain.RequestPoints, now); err != nil {
		return err
	}
	return repos.Wallets.Record(ctx, domain.PointEntry{UserID: userID, RequestID: requestID, Type: kind, Amount: domain.RequestPoints, CreatedAt: now})
}

// Callers hold the requester row before request/assignment rows and exclude
// active settlement blockers before invoking expiry.
func ExpireLockedRequest(ctx context.Context, repos Repositories, state domain.RequestState, a *domain.Assignment, now time.Time) (domain.RequestState, bool, error) {
	next, changed := state.Expire(a, now)
	if !changed {
		return state, false, nil
	}
	if err := repos.Requests.SaveState(ctx, next, now); err != nil {
		return state, false, err
	}
	if err := creditRequest(ctx, repos, state.RequesterID, state.ID, "request_refunded", now); err != nil {
		return state, false, err
	}
	return next, true, nil
}

func (s *Lifecycle) locked(ctx context.Context, session domain.Session, id int64, fn func(Repositories, domain.AuthUser, domain.RequestState, *domain.Assignment, time.Time) error) error {
	if session.UserID < 1 || session.UserID > domain.MaxID {
		return domain.InvalidToken()
	}
	if id < 1 || id > domain.MaxID {
		return domain.InvalidProfile("Request ID must be a positive safe integer.")
	}
	observed, err := s.reader.Participants(ctx, id)
	if err != nil {
		return err
	}
	ids := []int64{session.UserID, observed.RequesterID}
	if observed.HelperID != 0 {
		ids = append(ids, observed.HelperID)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	return s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		users, err := repos.Lifecycle.LockUsers(ctx, ids)
		if err != nil {
			return err
		}
		var actor domain.AuthUser
		for _, user := range users {
			if user.ID == session.UserID {
				actor = user
			}
		}
		if err := checkSession(actor, session); err != nil {
			return err
		}
		if len(users) != len(ids) {
			return fmt.Errorf("request participant no longer exists")
		}
		state, err := repos.Lifecycle.LockRequest(ctx, id)
		if err != nil {
			return err
		}
		assignment, err := repos.Lifecycle.LockAssignment(ctx, id)
		if err != nil {
			return err
		}
		current := domain.Participants{RequesterID: state.RequesterID}
		if assignment != nil {
			current.AssignmentID, current.HelperID = assignment.ID, assignment.HelperID
		}
		if current != observed {
			return requestConflict("REQUEST_CHANGED", "Request participants changed; reload before retrying.")
		}
		return fn(repos, actor, state, assignment, s.now().UTC())
	})
}

func (s *Lifecycle) Act(ctx context.Context, session domain.Session, id int64, action domain.RequestAction) (domain.HelpRequest, error) {
	var result domain.HelpRequest
	var outcome error
	err := s.locked(ctx, session, id, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, now time.Time) error {
		if action == domain.AcceptRequest {
			if err := checkActiveSession(actor, session); err != nil {
				return err
			}
		}
		if err := state.Authorize(action, actor.ID, a); err != nil {
			return err
		}
		blocked, err := repos.Lifecycle.HasBlockingReports(ctx, id)
		if err != nil {
			return err
		}
		// A blocker freezes settlement even if an inconsistent row still says open.
		if !blocked {
			var expired bool
			state, expired, err = ExpireLockedRequest(ctx, repos, state, a, now)
			if err != nil {
				return err
			}
			if expired {
				outcome = domain.LifecycleConflict()
				return nil
			}
		}
		plan, err := state.Plan(action, actor, a, blocked, now)
		if err != nil {
			return err
		}
		if plan.Changed {
			if plan.NewAssignment {
				created, err := repos.Lifecycle.CreateAssignment(ctx, id, actor.ID, now)
				if err != nil {
					return err
				}
				a = &created
			}
			if plan.EndAssignment {
				if err := repos.Lifecycle.EndAssignment(ctx, a.ID, plan.WithdrawAssignment, now); err != nil {
					return err
				}
			}
			if err := repos.Requests.SaveState(ctx, plan.State, now); err != nil {
				return err
			}
			if plan.CreditUserID != 0 {
				if err := creditRequest(ctx, repos, plan.CreditUserID, id, plan.LedgerType, now); err != nil {
					return err
				}
			}
			if err := writeLifecycleNotifications(ctx, repos.Notifications, action, plan.State, a, now); err != nil {
				return err
			}
		}
		if action == domain.WithdrawRequest {
			return nil
		}
		view, err := repos.Lifecycle.View(ctx, id)
		if err != nil {
			return err
		}
		result, err = view.ForActor(actor.ID, now)
		return err
	})
	if err != nil {
		return domain.HelpRequest{}, err
	}
	if outcome != nil {
		return domain.HelpRequest{}, outcome
	}
	return result, nil
}

// Read is shared by request readers; HTTP list/detail endpoints belong to STEP 07.
func (s *Lifecycle) Read(ctx context.Context, session domain.Session, id int64) (domain.HelpRequest, error) {
	var result domain.HelpRequest
	var outcome error
	err := s.locked(ctx, session, id, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, now time.Time) error {
		if actor.Status == "suspended" && actor.ID != state.RequesterID && (a == nil || a.HelperID != actor.ID) {
			return domain.ParticipantForbidden()
		}
		blocked, err := repos.Lifecycle.HasBlockingReports(ctx, id)
		if err != nil {
			return err
		}
		if !blocked {
			if _, _, err := ExpireLockedRequest(ctx, repos, state, a, now); err != nil {
				return err
			}
		}
		view, err := repos.Lifecycle.View(ctx, id)
		if err != nil {
			return err
		}
		result, outcome = view.ForActor(actor.ID, now)
		return nil // Commit expiry/refund even if the expired resource is now private.
	})
	if err != nil {
		return domain.HelpRequest{}, err
	}
	if outcome != nil {
		return domain.HelpRequest{}, outcome
	}
	return result, nil
}

func (s *Lifecycle) ExpireDue(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 1000 {
		return 0, domain.InvalidProfile("Expiry batch size must be 1..1000 requesters.")
	}
	ids, err := s.reader.DueRequesterIDs(ctx, s.now().UTC(), limit)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, id := range ids {
		count := 0
		err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
			if _, err := repos.Requests.LockActor(ctx, id); err != nil {
				return err
			}
			var err error
			count, err = ExpireRequesterOpen(ctx, repos, id, s.now().UTC())
			return err
		})
		if err != nil {
			return total, err
		}
		total += count
	}
	return total, nil
}

func writeLifecycleNotifications(ctx context.Context, writer NotificationWriter, action domain.RequestAction, state domain.RequestState, a *domain.Assignment, now time.Time) error {
	var events []domain.Notification
	add := func(userID int64, kind, title, key string) {
		events = append(events, domain.Notification{UserID: userID, RequestID: &state.ID, Type: kind, Title: title, EventKey: key, CreatedAt: now})
	}
	assignmentKey := func(kind string) string { return fmt.Sprintf("assignment:%d:%s", a.ID, kind) }
	switch action {
	case domain.AcceptRequest:
		add(state.RequesterID, "request_accepted", "Yêu cầu đã có người hỗ trợ", assignmentKey("accepted"))
	case domain.WithdrawRequest:
		add(state.RequesterID, "helper_withdrew", "Người hỗ trợ đã rút khỏi yêu cầu", assignmentKey("withdrew"))
	case domain.MarkRequestDone:
		add(state.RequesterID, "helper_done", "Người hỗ trợ đã báo hoàn thành", assignmentKey("done"))
	case domain.CompleteRequest:
		add(a.HelperID, "request_completed", "Yêu cầu hỗ trợ đã hoàn thành", fmt.Sprintf("request:%d:completed", state.ID))
		add(a.HelperID, "points_received", "Bạn đã nhận 10 điểm", fmt.Sprintf("request:%d:points", state.ID))
	case domain.CancelRequest:
		if a != nil {
			add(a.HelperID, "request_cancelled", "Yêu cầu hỗ trợ đã bị hủy", fmt.Sprintf("request:%d:cancelled", state.ID))
		}
	}
	for _, n := range events {
		if err := n.Validate(); err != nil {
			return err
		}
		if _, err := writer.Create(ctx, n); err != nil {
			return err
		}
	}
	return nil
}
