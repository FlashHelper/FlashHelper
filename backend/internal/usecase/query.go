package usecase

import (
	"context"
	"slices"
	"time"

	"FlashHelper/internal/domain"
)

type QueryReader interface {
	Reference(context.Context, int64) (domain.Location, error)
	ExpiredOwners(context.Context, int64, domain.RequestFilter, domain.Location, time.Time) ([]int64, error)
}

type QueryRepository interface {
	ExpiredOwners(context.Context, int64, domain.RequestFilter, domain.Location, time.Time) ([]int64, error)
	ListRequests(context.Context, int64, domain.RequestFilter, domain.Location, time.Time) (domain.RequestList, error)
	Wallet(context.Context, int64, domain.Page) (domain.PointsWallet, error)
	Contacts(context.Context, int64, domain.Page) (domain.ContactList, error)
}

type Queries struct {
	reader       QueryReader
	transactions Transactor
	lifecycle    *Lifecycle
	now          func() time.Time
}

func NewQueries(reader QueryReader, transactions Transactor, lifecycle *Lifecycle, now func() time.Time) *Queries {
	return &Queries{reader: reader, transactions: transactions, lifecycle: lifecycle, now: now}
}

func (s *Queries) Detail(ctx context.Context, session domain.Session, id int64) (domain.HelpRequest, error) {
	return s.lifecycle.Read(ctx, session, id)
}

func (s *Queries) List(ctx context.Context, session domain.Session, filter domain.RequestFilter) (domain.RequestList, error) {
	if err := filter.Validate(); err != nil {
		return domain.RequestList{}, err
	}
	if session.UserID < 1 || session.UserID > domain.MaxID {
		return domain.RequestList{}, domain.InvalidToken()
	}
	var reference domain.Location
	if filter.Scope == "nearby" {
		var err error
		reference, err = s.reader.Reference(ctx, filter.LocationID)
		if err != nil {
			return domain.RequestList{}, err
		}
		if reference.Campus != filter.Campus {
			return domain.RequestList{}, domain.InvalidProfile("Reference location must belong to campus.")
		}
	}
	owners, err := s.reader.ExpiredOwners(ctx, session.UserID, filter, reference, s.now().UTC())
	if err != nil {
		return domain.RequestList{}, err
	}
	ids := append(append([]int64(nil), owners...), session.UserID)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	var result domain.RequestList
	err = s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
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
		if filter.Scope == "nearby" && actor.Status != "active" {
			return domain.AccountForbidden()
		}
		now := s.now().UTC()
		if filter.Scope == "nearby" {
			reference, err = repos.Catalog.FindActiveByID(ctx, filter.LocationID)
			if err != nil {
				return err
			}
			if reference.Campus != filter.Campus {
				return domain.InvalidProfile("Reference location must belong to campus.")
			}
		}
		current, err := repos.Queries.ExpiredOwners(ctx, actor.ID, filter, reference, now)
		if err != nil {
			return err
		}
		// Discovery never takes a new user lock after starting request locks.
		for _, id := range current {
			if !slices.Contains(ids, id) {
				return requestConflict("QUERY_CHANGED", "Requests changed while preparing the read; reload.")
			}
		}
		slices.Sort(current)
		current = slices.Compact(current)
		for _, id := range current {
			if _, err := ExpireRequesterOpen(ctx, repos, id, now); err != nil {
				return err
			}
		}
		result, err = repos.Queries.ListRequests(ctx, actor.ID, filter, reference, now)
		if err != nil {
			return err
		}
		for i, item := range result.Items {
			view, err := item.ForActor(actor.ID, now)
			if err != nil {
				return err
			}
			result.Items[i] = view
		}
		return nil
	})
	if err != nil {
		return domain.RequestList{}, err
	}
	return result, nil
}

func (s *Queries) Wallet(ctx context.Context, session domain.Session, page domain.Page) (domain.PointsWallet, error) {
	if err := page.Validate(); err != nil {
		return domain.PointsWallet{}, err
	}
	if session.UserID < 1 || session.UserID > domain.MaxID {
		return domain.PointsWallet{}, domain.InvalidToken()
	}
	var result domain.PointsWallet
	err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		actor, err := repos.Requests.LockActor(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkSession(actor, session); err != nil {
			return err
		}
		if _, err := ExpireRequesterOpen(ctx, repos, actor.ID, s.now().UTC()); err != nil {
			return err
		}
		result, err = repos.Queries.Wallet(ctx, actor.ID, page)
		if err != nil {
			return err
		}
		for i, entry := range result.Transactions {
			description, err := entry.Describe()
			if err != nil {
				return err
			}
			result.Transactions[i].Description = description
		}
		return nil
	})
	if err != nil {
		return domain.PointsWallet{}, err
	}
	return result, nil
}

func (s *Queries) Contacts(ctx context.Context, session domain.Session, page domain.Page) (domain.ContactList, error) {
	if err := page.Validate(); err != nil {
		return domain.ContactList{}, err
	}
	if session.UserID < 1 || session.UserID > domain.MaxID {
		return domain.ContactList{}, domain.InvalidToken()
	}
	var result domain.ContactList
	err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		actor, err := repos.Requests.LockActor(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkSession(actor, session); err != nil {
			return err
		}
		result, err = repos.Queries.Contacts(ctx, actor.ID, page)
		return err
	})
	if err != nil {
		return domain.ContactList{}, err
	}
	return result, nil
}
