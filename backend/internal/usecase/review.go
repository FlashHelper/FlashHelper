package usecase

import (
	"context"
	"fmt"
	"time"

	"FlashHelper/internal/domain"
)

type ReviewRepository interface {
	List(context.Context, int64) (domain.ReviewList, error)
	FindByKey(context.Context, int64, string) (domain.Review, bool, error)
	Exists(context.Context, int64, int64) (bool, error)
	Insert(context.Context, domain.Review, string) error
}

type Reviews struct{ lifecycle *Lifecycle }

func NewReviews(lifecycle *Lifecycle) *Reviews { return &Reviews{lifecycle: lifecycle} }

func (s *Reviews) List(ctx context.Context, session domain.Session, requestID int64) (domain.ReviewList, error) {
	var result domain.ReviewList
	err := s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, _ time.Time) error {
		if _, err := state.Reviewee(actor.ID, a); err != nil {
			return err
		}
		var err error
		result, err = repos.Reviews.List(ctx, a.ID)
		return err
	})
	if err != nil {
		return domain.ReviewList{}, err
	}
	return result, nil
}

func (s *Reviews) Create(ctx context.Context, session domain.Session, requestID int64, key string, input domain.ReviewInput) (domain.Review, error) {
	if err := domain.ValidateIdempotencyKey(key); err != nil {
		return domain.Review{}, err
	}
	input, err := input.Normalize()
	if err != nil {
		return domain.Review{}, err
	}
	var result domain.Review
	err = s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, now time.Time) error {
		if err := checkActiveSession(actor, session); err != nil {
			return err
		}
		reviewee, err := state.Reviewee(actor.ID, a)
		if err != nil {
			return err
		}
		hash := input.Hash(requestID, a.ID)
		existing, found, err := repos.Reviews.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if found {
			if existing.RequestID != requestID || existing.AssignmentID != a.ID || existing.RevieweeID != reviewee || existing.InputHash != hash {
				return requestConflict("IDEMPOTENCY_CONFLICT", "Idempotency-Key was already used for another review input or assignment.")
			}
			result = existing
			return nil
		}
		alreadyReviewed, err := repos.Reviews.Exists(ctx, a.ID, actor.ID)
		if err != nil {
			return err
		}
		if alreadyReviewed {
			return requestConflict("REVIEW_ALREADY_EXISTS", "This participant has already reviewed the assignment.")
		}
		v := domain.Review{RequestID: requestID, AssignmentID: a.ID, ReviewerID: actor.ID, RevieweeID: reviewee, Input: input, InputHash: hash, CreatedAt: now}
		if err := repos.Reviews.Insert(ctx, v, key); err != nil {
			return err
		}
		created, found, err := repos.Reviews.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("created review could not be read")
		}
		result = created
		return nil
	})
	if err != nil {
		return domain.Review{}, err
	}
	return result, nil
}
