package usecase

import (
	"context"
	"strings"
	"time"

	"FlashHelper/internal/domain"
)

type AccountRepository interface {
	HasActiveRequests(context.Context, int64) (bool, error)
	Delete(context.Context, int64, time.Time) error
}

type Accounts struct {
	google       GoogleVerifier
	transactions Transactor
	now          func() time.Time
}

func NewAccounts(google GoogleVerifier, transactions Transactor, now func() time.Time) *Accounts {
	return &Accounts{google: google, transactions: transactions, now: now}
}

func (s *Accounts) Delete(ctx context.Context, session domain.Session, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return domain.InvalidProfile("id_token is required.")
	}
	identity, err := s.google.Verify(ctx, raw)
	if err != nil {
		return err
	}
	return s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		// This exclusive user lock conflicts with create/accept and recipient
		// key-share locks, so no new work or notification can slip past deletion.
		u, err := repos.Users.LockByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkSession(u, session); err != nil {
			return err
		}
		now := s.now().UTC()
		if err := u.AuthorizeDeletion(identity, now); err != nil {
			return err
		}
		active, err := repos.Accounts.HasActiveRequests(ctx, u.ID)
		if err != nil {
			return err
		}
		if active {
			return requestConflict("ACTIVE_REQUESTS_EXIST", "Finish or cancel your active requests before deleting the account; contact support if this is not possible.")
		}
		return repos.Accounts.Delete(ctx, u.ID, now)
	})
}
