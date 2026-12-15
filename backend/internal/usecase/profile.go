package usecase

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"FlashHelper/internal/domain"
)

type ProfileUsers interface {
	LockByID(context.Context, int64) (domain.AuthUser, error)
	Save(context.Context, domain.AuthUser, time.Time) error
}

type LocationReader interface {
	ListActive(context.Context, string, string) ([]domain.Location, error)
}

type CatalogRepository interface {
	FindActiveByID(context.Context, int64) (domain.Location, error)
	LockForImport(context.Context) error
	Upsert(context.Context, domain.Location, time.Time) error
	ClearInactiveAvailability(context.Context, time.Time) error
}

type Profiles struct {
	users        UserReader
	locations    LocationReader
	transactions Transactor
	now          func() time.Time
}

func NewProfiles(users UserReader, locations LocationReader, transactions Transactor, now func() time.Time) *Profiles {
	return &Profiles{users: users, locations: locations, transactions: transactions, now: now}
}

func (s *Profiles) Get(ctx context.Context, session domain.Session) (domain.AuthUser, error) {
	u, err := s.users.FindByID(ctx, session.UserID)
	if err != nil {
		return domain.AuthUser{}, err
	}
	if err := checkSession(u, session); err != nil {
		return domain.AuthUser{}, err
	}
	return u.WithoutExpiredLocation(s.now().UTC()), nil
}

func (s *Profiles) Patch(ctx context.Context, session domain.Session, patch domain.ProfilePatch) (domain.AuthUser, error) {
	if err := patch.Validate(); err != nil {
		return domain.AuthUser{}, err
	}
	var result domain.AuthUser
	err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		u, err := repos.Profiles.LockByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := checkActiveSession(u, session); err != nil {
			return err
		}
		now := s.now().UTC()
		u = u.WithoutExpiredLocation(now)
		u, err = u.PatchProfile(patch, now)
		if err != nil {
			return err
		}
		if u.AvailableLocationID != nil {
			location, err := repos.Catalog.FindActiveByID(ctx, *u.AvailableLocationID)
			if err != nil {
				return err
			}
			u.ApproximateLocation = &location.Position
		}
		if err := repos.Profiles.Save(ctx, u, now); err != nil {
			return err
		}
		result = u
		return nil
	})
	if err != nil {
		return domain.AuthUser{}, err
	}
	return result, nil
}

func (s *Profiles) Locations(ctx context.Context, campus, query string) ([]domain.Location, error) {
	if campus != domain.CampusDongHoa || utf8.RuneCountInString(query) > 150 || strings.ContainsRune(query, 0) {
		return nil, domain.InvalidProfile("campus must be donghoa and q must be at most 150 characters.")
	}
	return s.locations.ListActive(ctx, campus, query)
}
