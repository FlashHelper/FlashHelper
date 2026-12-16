package usecase

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type maintenanceMemory struct {
	authMemory
	users, requests      []int64
	pending              map[int64]bool
	transactions, failAt int
	locks                []int64
}
type maintenanceLifecycle struct {
	*requestMemory
	q *maintenanceMemory
}

func (l maintenanceLifecycle) LockRequest(_ context.Context, id int64) (domain.RequestState, error) {
	l.q.locks = append(l.q.locks, id)
	return domain.RequestState{ID: id}, nil
}
func (m *maintenanceMemory) WithinTransaction(ctx context.Context, fn func(Repositories) error) error {
	m.transactions++
	before := maps.Clone(m.pending)
	err := fn(Repositories{Users: m, Maintenance: m, Lifecycle: maintenanceLifecycle{q: m}})
	if err == nil && m.transactions == m.failAt {
		err = errors.New("commit failed")
	}
	if err != nil {
		m.pending = before
	}
	return err
}
func (m *maintenanceMemory) LockByID(_ context.Context, id int64) (domain.AuthUser, error) {
	m.locks = append(m.locks, id)
	return domain.AuthUser{ID: id, Status: "deleted"}, nil
}
func (m *maintenanceMemory) UserCandidates(context.Context, time.Time, int) ([]int64, error) {
	return m.users, nil
}
func (m *maintenanceMemory) RequestCandidates(context.Context, time.Time, int) ([]int64, error) {
	return m.requests, nil
}
func (m *maintenanceMemory) PurgeUser(ctx context.Context, id int64, now time.Time) (MaintenanceStats, error) {
	if ctx.Err() != nil {
		return MaintenanceStats{}, ctx.Err()
	}
	if now.Location() != time.UTC {
		return MaintenanceStats{}, errors.New("non-UTC")
	}
	if !m.pending[id] {
		return MaintenanceStats{}, nil
	}
	m.pending[id] = false
	return MaintenanceStats{Locations: 1, SubjectHMACs: 1}, nil
}
func (m *maintenanceMemory) PurgeRequest(ctx context.Context, id int64, _ time.Time) (MaintenanceStats, error) {
	if ctx.Err() != nil {
		return MaintenanceStats{}, ctx.Err()
	}
	if !m.pending[id] {
		return MaintenanceStats{}, nil
	}
	m.pending[id] = false
	return MaintenanceStats{Messages: 2, Assignments: 1, RequestDetails: 1, Evidence: 1}, nil
}
func TestMaintenanceCountsOnlyCommittedResourcesAndCanRerun(t *testing.T) {
	for _, fail := range []int{0, 2, 3, 4} {
		m := &maintenanceMemory{users: []int64{1, 2}, requests: []int64{3}, pending: map[int64]bool{1: true, 2: true, 3: true}, failAt: fail}
		s := NewMaintenance(m, func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.FixedZone("local", 7*3600)) })
		stats, err := s.Run(context.Background(), 100)
		if fail == 0 {
			if err != nil || stats.Locations != 2 || stats.Messages != 2 || stats.Evidence != 1 {
				t.Fatal("maintenance counts", stats, err)
			}
			again, err := s.Run(context.Background(), 100)
			if err != nil || again != (MaintenanceStats{}) {
				t.Fatal("rerun was not idempotent", again, err)
			}
		} else {
			if err == nil || stats.Locations != min(fail-2, 2) || stats.Messages != 0 {
				t.Fatal("failed/uncommitted resource counted", fail, stats, err)
			}
			failedID := int64(fail - 1)
			if !m.pending[failedID] {
				t.Fatal("failed resource mutation did not roll back")
			}
		}
	}
	if _, err := NewMaintenance(&maintenanceMemory{}, time.Now).Run(context.Background(), 0); err == nil {
		t.Fatal("unbounded batch accepted")
	}
}
