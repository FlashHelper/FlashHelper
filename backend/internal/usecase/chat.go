package usecase

import (
	"context"
	"fmt"
	"time"

	"FlashHelper/internal/domain"
)

type MessageRepository interface {
	List(context.Context, domain.MessageScope, domain.Page) (domain.MessageList, error)
	FindByKey(context.Context, int64, string) (domain.Message, bool, error)
	Insert(context.Context, int64, int64, string, string, string, time.Time) (int64, error)
}
type Chat struct{ lifecycle *Lifecycle }

func NewChat(lifecycle *Lifecycle) *Chat { return &Chat{lifecycle: lifecycle} }

func (s *Chat) List(ctx context.Context, session domain.Session, requestID int64, page domain.Page) (domain.MessageList, error) {
	if err := page.Validate(); err != nil {
		return domain.MessageList{}, err
	}
	result := domain.MessageList{Items: make([]domain.Message, 0)}
	err := s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, now time.Time) error {
		if err := state.AuthorizeChat(actor.ID, a); err != nil {
			return err
		}
		if a.ChatExpired(now) {
			return nil
		}
		scope := domain.MessageScope{RequestID: requestID, Now: now}
		if actor.ID != state.RequesterID {
			scope.AssignmentID = &a.ID
		}
		var err error
		result, err = repos.Messages.List(ctx, scope, page)
		return err
	})
	if err != nil {
		return domain.MessageList{}, err
	}
	return result, nil
}

func (s *Chat) Send(ctx context.Context, session domain.Session, requestID int64, key, text string) (domain.Message, error) {
	if err := domain.ValidateIdempotencyKey(key); err != nil {
		return domain.Message{}, err
	}
	if err := domain.ValidateMessageText(text); err != nil {
		return domain.Message{}, err
	}
	var result domain.Message
	err := s.lifecycle.locked(ctx, session, requestID, func(repos Repositories, actor domain.AuthUser, state domain.RequestState, a *domain.Assignment, now time.Time) error {
		if err := state.AuthorizeChat(actor.ID, a); err != nil {
			return err
		}
		if a.ChatExpired(now) {
			return requestConflict("CHAT_EXPIRED", "Chat content is no longer available after the retention deadline.")
		}
		hash := domain.MessageInputHash(requestID, a.ID, text)
		existing, found, err := repos.Messages.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if found {
			if existing.RequestID != requestID || existing.AssignmentID != a.ID || existing.InputHash != hash {
				return requestConflict("IDEMPOTENCY_CONFLICT", "Idempotency-Key was already used for another message input or assignment.")
			}
			result = existing
			return nil // Accessible replay is read-only, including after closure/dispute.
		}
		blocked, err := repos.Lifecycle.HasBlockingReports(ctx, requestID)
		if err != nil {
			return err
		}
		if !state.CanSendChat(a, blocked) {
			return requestConflict("CHAT_READ_ONLY", "New messages require an in-progress or awaiting-confirmation request.")
		}
		id, err := repos.Messages.Insert(ctx, a.ID, actor.ID, key, hash, text, now)
		if err != nil {
			return err
		}
		recipient := state.RequesterID
		if actor.ID == state.RequesterID {
			recipient = a.HelperID
		}
		n := domain.Notification{UserID: recipient, RequestID: &requestID, Type: "new_message", Title: "Bạn có tin nhắn mới", EventKey: fmt.Sprintf("message:%d:new", id), CreatedAt: now}
		if err := n.Validate(); err != nil {
			return err
		}
		if _, err := repos.Notifications.Create(ctx, n); err != nil {
			return err
		}
		created, found, err := repos.Messages.FindByKey(ctx, actor.ID, key)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("created message could not be read")
		}
		result = created
		return nil
	})
	if err != nil {
		return domain.Message{}, err
	}
	return result, nil
}
