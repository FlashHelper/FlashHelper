package usecase

import (
	"context"
	"time"

	"FlashHelper/internal/domain"
)

type GoogleVerifier interface {
	Verify(context.Context, string) (domain.GoogleIdentity, error)
}
type AccessTokens interface {
	Issue(domain.Session) (string, error)
	Verify(string) (domain.Session, error)
}
type UserReader interface {
	FindByID(context.Context, int64) (domain.AuthUser, error)
}
type AuthUsers interface {
	FindOrCreateGoogle(context.Context, domain.GoogleIdentity, time.Time) (domain.AuthUser, bool, error)
	UpdateEmail(context.Context, int64, string, time.Time) error
	GrantWelcome(context.Context, int64, time.Time) error
	LockByID(context.Context, int64) (domain.AuthUser, error)
	RevokeSessions(context.Context, int64, time.Time) error
}

type Auth struct {
	google       GoogleVerifier
	tokens       AccessTokens
	users        UserReader
	transactions Transactor
	now          func() time.Time
}

func NewAuth(google GoogleVerifier, tokens AccessTokens, users UserReader, transactions Transactor, now func() time.Time) *Auth {
	return &Auth{google: google, tokens: tokens, users: users, transactions: transactions, now: now}
}

type AuthSession struct {
	AccessToken string
	User        domain.AuthUser
}

func (a *Auth) SignIn(ctx context.Context, raw string) (AuthSession, error) {
	identity, err := a.google.Verify(ctx, raw)
	if err != nil {
		return AuthSession{}, err
	}
	var result AuthSession
	err = a.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		now := a.now().UTC()
		user, created, err := repos.Users.FindOrCreateGoogle(ctx, identity, now)
		if err != nil {
			return err
		}
		if user.Status == "deleted" {
			return domain.RecentlyDeleted()
		}
		if user.Status != "active" && user.Status != "suspended" {
			return domain.AccountForbidden()
		}
		if created {
			if err := repos.Users.GrantWelcome(ctx, user.ID, now); err != nil {
				return err
			}
		}
		if user.Email != identity.Email {
			if err := repos.Users.UpdateEmail(ctx, user.ID, identity.Email, now); err != nil {
				return err
			}
			user.Email = identity.Email
		}
		token, err := a.tokens.Issue(domain.Session{UserID: user.ID, TokenVersion: user.TokenVersion})
		if err != nil {
			return err
		}
		result = AuthSession{AccessToken: token, User: user.WithoutExpiredLocation(now)}
		return nil
	})
	if err != nil {
		return AuthSession{}, err
	}
	return result, nil
}

func (a *Auth) Authenticate(ctx context.Context, raw string) (domain.Session, error) {
	session, err := a.tokens.Verify(raw)
	if err != nil {
		return domain.Session{}, err
	}
	user, err := a.users.FindByID(ctx, session.UserID)
	if err != nil {
		return domain.Session{}, err
	}
	if err := checkSession(user, session); err != nil {
		return domain.Session{}, err
	}
	return session, nil
}

func (a *Auth) Logout(ctx context.Context, session domain.Session) error {
	return a.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		user, err := repos.Users.LockByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkSession(user, session); err != nil {
			return err
		}
		return repos.Users.RevokeSessions(ctx, user.ID, a.now().UTC())
	})
}

func checkSession(user domain.AuthUser, session domain.Session) error {
	if user.ID != session.UserID || user.TokenVersion != session.TokenVersion {
		return domain.InvalidToken()
	}
	if user.Status != "active" && user.Status != "suspended" {
		return domain.AccountForbidden()
	}
	return nil
}

func checkActiveSession(user domain.AuthUser, session domain.Session) error {
	if err := checkSession(user, session); err != nil {
		return err
	}
	if user.Status != "active" {
		return domain.AccountForbidden()
	}
	return nil
}
