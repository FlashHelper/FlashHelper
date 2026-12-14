package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type catalogMemory struct {
	entries                                  map[string]domain.Location
	failCode                                 string
	failCleanup, failCommit, locked, cleaned bool
}

func (m *catalogMemory) WithinTransaction(_ context.Context, fn func(Repositories) error) error {
	before := make(map[string]domain.Location, len(m.entries))
	for code, entry := range m.entries {
		before[code] = entry
	}
	err := fn(Repositories{Catalog: m})
	if err == nil && m.failCommit {
		err = errors.New("commit failed")
	}
	if err != nil {
		m.entries = before
		m.cleaned = false
	}
	return err
}
func (m *catalogMemory) FindActiveByID(context.Context, int64) (domain.Location, error) {
	panic("unused")
}
func (m *catalogMemory) LockForImport(context.Context) error { m.locked = true; return nil }
func (m *catalogMemory) Upsert(_ context.Context, l domain.Location, _ time.Time) error {
	if !m.locked {
		return errors.New("write before lock")
	}
	if l.Code == m.failCode {
		return errors.New("write failed")
	}
	if old, ok := m.entries[l.Code]; ok {
		l.ID = old.ID
	}
	m.entries[l.Code] = l
	return nil
}
func (m *catalogMemory) ClearInactiveAvailability(context.Context, time.Time) error {
	if m.failCleanup {
		return errors.New("cleanup failed")
	}
	m.cleaned = true
	return nil
}

func TestCatalogImportAtomicBatch(t *testing.T) {
	for _, test := range []struct {
		name, failCode          string
		failCleanup, failCommit bool
	}{
		{name: "success"}, {name: "second_entry_failure", failCode: "H3"}, {name: "cleanup_failure", failCleanup: true}, {name: "commit_failure", failCommit: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			old := domain.Location{ID: 42, Code: "H2", Campus: domain.CampusDongHoa, Name: "Old H2", Active: true}
			m := &catalogMemory{entries: map[string]domain.Location{"H2": old}, failCode: test.failCode, failCleanup: test.failCleanup, failCommit: test.failCommit}
			entries := []domain.Location{
				{Code: "H2", Campus: domain.CampusDongHoa, Name: "New H2", Position: domain.Point{Latitude: 10, Longitude: 106}, Active: false},
				{Code: "H3", Campus: domain.CampusDongHoa, Name: "H3", Position: domain.Point{Latitude: 10, Longitude: 106}, Active: true},
			}
			err := NewCatalog(m, time.Now).Import(context.Background(), entries)
			failed := test.failCode != "" || test.failCleanup || test.failCommit
			if (err != nil) != failed {
				t.Fatalf("unexpected import result: %v", err)
			}
			if failed {
				if len(m.entries) != 1 || m.entries["H2"] != old || m.cleaned {
					t.Fatal("failed import partially committed")
				}
			} else if len(m.entries) != 2 || m.entries["H2"].ID != 42 || m.entries["H2"].Active || !m.cleaned {
				t.Fatal("import lost stable IDs or cleanup")
			}
		})
	}
}
