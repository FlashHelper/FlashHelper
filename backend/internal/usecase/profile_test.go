package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

func valuePtr[T any](v T) *T { return &v }

type profileMemory struct {
	user                 domain.AuthUser
	locations            map[int64]domain.Location
	failSave, failCommit bool
	transactions         int
}

func (m *profileMemory) FindByID(context.Context, int64) (domain.AuthUser, error) { return m.user, nil }
func (m *profileMemory) LockByID(context.Context, int64) (domain.AuthUser, error) { return m.user, nil }
func (m *profileMemory) Save(_ context.Context, u domain.AuthUser, _ time.Time) error {
	if m.failSave {
		return errors.New("save failed")
	}
	m.user = u
	return nil
}
func (m *profileMemory) WithinTransaction(_ context.Context, fn func(Repositories) error) error {
	m.transactions++
	before := m.user
	err := fn(Repositories{Profiles: m, Catalog: m})
	if err == nil && m.failCommit {
		err = errors.New("commit failed")
	}
	if err != nil {
		m.user = before
	}
	return err
}
func (m *profileMemory) FindActiveByID(_ context.Context, id int64) (domain.Location, error) {
	l, ok := m.locations[id]
	if !ok || !l.Active {
		return domain.Location{}, domain.InvalidProfile("inactive location")
	}
	return l, nil
}
func (m *profileMemory) ListActive(_ context.Context, campus, query string) ([]domain.Location, error) {
	return []domain.Location{}, nil
}
func (m *profileMemory) LockForImport(context.Context) error                        { return nil }
func (m *profileMemory) Upsert(context.Context, domain.Location, time.Time) error   { return nil }
func (m *profileMemory) ClearInactiveAvailability(context.Context, time.Time) error { return nil }

func TestProfilesSessionCatalogAndRollback(t *testing.T) {
	ctx := context.Background()
	stamp := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name                                                              string
		inactive, missing, revoked, suspended, saveFailure, commitFailure bool
	}{
		{name: "active"}, {name: "inactive", inactive: true}, {name: "missing", missing: true},
		{name: "revoked", revoked: true}, {name: "suspended", suspended: true}, {name: "save_rollback", saveFailure: true}, {name: "commit_failure", commitFailure: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := &profileMemory{user: domain.AuthUser{ID: 1, Status: "active", DisplayIdentity: "nickname"},
				locations: map[int64]domain.Location{10: {ID: 10, Campus: domain.CampusDongHoa, Position: domain.Point{Latitude: 10, Longitude: 106}, Active: !test.inactive}}, failSave: test.saveFailure, failCommit: test.commitFailure}
			if test.missing {
				delete(m.locations, 10)
			}
			if test.revoked {
				m.user.TokenVersion = 1
			}
			if test.suspended {
				m.user.Status = "suspended"
			}
			s := NewProfiles(m, m, m, func() time.Time { return stamp })
			u, err := s.Patch(ctx, domain.Session{UserID: 1}, domain.ProfilePatch{Nickname: valuePtr("New"), HomeCampus: valuePtr(domain.CampusDongHoa),
				ShareApproximateLocation: valuePtr(true), AvailableToHelp: valuePtr(true), LocationSupplied: true, LocationID: valuePtr(int64(10))})
			invalid := test.inactive || test.missing || test.revoked || test.suspended || test.saveFailure || test.commitFailure
			if (err != nil) != invalid {
				t.Fatalf("unexpected error: %v", err)
			}
			if invalid {
				if m.user.Nickname != nil || u.ID != 0 {
					t.Fatal("failed transaction leaked updated profile")
				}
				return
			}
			if !u.ProfileCompleted() || u.ApproximateLocation == nil || u.ApproximateLocation.Latitude != 10 || !u.LocationUpdatedAt.Equal(stamp) {
				t.Fatal("missing profile or catalog projection")
			}
			u, err = s.Get(ctx, domain.Session{UserID: 1})
			if err != nil || u.ID != 1 {
				t.Fatal("get profile failed")
			}
		})
	}
	m := &profileMemory{}
	s := NewProfiles(m, m, m, time.Now)
	if _, err := s.Patch(ctx, domain.Session{}, domain.ProfilePatch{}); err == nil || m.transactions != 0 {
		t.Fatal("invalid patch opened transaction")
	}
	for _, campus := range []string{"", "di_an", "ly_thuong_kiet"} {
		if _, err := s.Locations(ctx, campus, ""); err == nil {
			t.Fatal("unsupported campus accepted")
		}
	}
}

func TestCatalogRejectsInvalidBatchBeforeTransaction(t *testing.T) {
	m := &profileMemory{}
	s := NewCatalog(m, time.Now)
	l := domain.Location{Code: "H2", Campus: domain.CampusDongHoa, Name: "H2", Position: domain.Point{Latitude: 10, Longitude: 106}}
	for _, entries := range [][]domain.Location{nil, {l, l}, {l, {Code: "bad"}}} {
		if err := s.Import(context.Background(), entries); err == nil || m.transactions != 0 {
			t.Fatal("invalid catalog reached transaction")
		}
	}
}
