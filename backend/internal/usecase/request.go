package usecase

import (
	"context"
	"fmt"
	"time"

	"FlashHelper/internal/domain"
)

type RequestRepository interface {
	LockActor(context.Context, int64) (domain.AuthUser, error)
	FindByKey(context.Context, int64, string) (domain.HelpRequest, bool, error)
	LockExpiredUnclaimed(context.Context, int64, time.Time) ([]domain.RequestState, error)
	SaveState(context.Context, domain.RequestState, time.Time) error
	CountActive(context.Context, int64) (int, error)
	Insert(context.Context, int64, string, string, domain.CreateRequestInput, time.Time) (int64, error)
	SetNotifiedCount(context.Context, int64, int) error
}

type RequestWallet interface {
	Balance(context.Context, int64) (int, error)
	Adjust(context.Context, int64, int, time.Time) error
	Record(context.Context, domain.PointEntry) error
}

type NearbyNotificationWriter interface {
	CreateNearby(context.Context, domain.NearbyNotification) (int, error)
}

type Requests struct {
	transactions Transactor
	policy       *domain.AcademicPolicy
	now          func() time.Time
}

func NewRequests(transactions Transactor, policy *domain.AcademicPolicy, now func() time.Time) *Requests {
	return &Requests{transactions: transactions, policy: policy, now: now}
}

func requestConflict(code, message string) error {
	return &domain.Error{Kind: domain.Conflict, Code: code, Message: message}
}

func (s *Requests) Create(ctx context.Context, session domain.Session, key string, input domain.CreateRequestInput) (domain.HelpRequest, error) {
	if err := domain.ValidateIdempotencyKey(key); err != nil {
		return domain.HelpRequest{}, err
	}
	input, err := input.Normalize()
	if err != nil {
		return domain.HelpRequest{}, err
	}
	hash := input.Hash()
	var result domain.HelpRequest
	err = s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		// NO KEY UPDATE serializes a requester's wallet/count/idempotency writes
		// while allowing FK key-share locks for nearby recipients.
		actor, err := repos.Requests.LockActor(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkActiveSession(actor, session); err != nil {
			return err
		}
		now := s.now().UTC()
		existing, found, err := repos.Requests.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if found && existing.InputHash != hash {
			return requestConflict("IDEMPOTENCY_CONFLICT", "Idempotency-Key was already used with different input.")
		}
		if _, err := ExpireRequesterOpen(ctx, repos, actor.ID, now); err != nil {
			return err
		}
		if found {
			current, exists, err := repos.Requests.FindByKey(ctx, actor.ID, key)
			if err != nil {
				return err
			}
			if !exists {
				return fmt.Errorf("request disappeared while requester was locked")
			}
			result = current.ForRequester(now)
			return nil
		}
		if !actor.ProfileCompleted() {
			return &domain.Error{Kind: domain.Forbidden, Code: "PROFILE_INCOMPLETE", Message: "Complete your profile before creating a request."}
		}
		if err := s.policy.Check(input.Title, input.Description, input.MeetingDetails); err != nil {
			return err
		}
		location, err := repos.Catalog.FindActiveByID(ctx, input.LocationID)
		if err != nil {
			return err
		}
		count, err := repos.Requests.CountActive(ctx, actor.ID)
		if err != nil {
			return err
		}
		if count >= domain.MaxActiveRequests {
			return requestConflict("ACTIVE_REQUEST_LIMIT", "You may have at most 3 active requests.")
		}
		balance, err := repos.Wallets.Balance(ctx, actor.ID)
		if err != nil {
			return err
		}
		if balance < domain.RequestPoints {
			return requestConflict("INSUFFICIENT_POINTS", "At least 10 points are required to create a request.")
		}
		id, err := repos.Requests.Insert(ctx, actor.ID, key, hash, input, now)
		if err != nil {
			return err
		}
		if err := repos.Wallets.Adjust(ctx, actor.ID, -domain.RequestPoints, now); err != nil {
			return err
		}
		if err := repos.Wallets.Record(ctx, domain.PointEntry{UserID: actor.ID, RequestID: id, Type: "request_created", Amount: -domain.RequestPoints, CreatedAt: now}); err != nil {
			return err
		}
		notification := domain.Notification{RequestID: &id, Type: "nearby_request", Title: "Có yêu cầu hỗ trợ gần bạn", EventKey: fmt.Sprintf("request:%d:nearby", id), CreatedAt: now}
		count, err = repos.NearbyNotifications.CreateNearby(ctx, domain.NearbyNotification{Notification: notification, RequesterID: actor.ID,
			Location: location, FreshAfter: now.Add(-domain.HelperLocationLifetime), RadiusMeters: domain.NearbyRadiusMeters})
		if err != nil {
			return err
		}
		if err := repos.Requests.SetNotifiedCount(ctx, id, count); err != nil {
			return err
		}
		current, exists, err := repos.Requests.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("created request could not be read")
		}
		result = current.ForRequester(now)
		return nil
	})
	if err != nil {
		return domain.HelpRequest{}, err
	}
	return result, nil
}

// ExpireRequesterOpen joins the caller's transaction and requires its requester
// row to be locked first. Later lifecycle/read/job use cases can reuse it.
func ExpireRequesterOpen(ctx context.Context, repos Repositories, userID int64, now time.Time) (int, error) {
	states, err := repos.Requests.LockExpiredUnclaimed(ctx, userID, now)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, state := range states {
		_, changed, err := ExpireLockedRequest(ctx, repos, state, nil, now)
		if err != nil {
			return 0, err
		}
		if changed {
			count++
		}
	}
	return count, nil
}
