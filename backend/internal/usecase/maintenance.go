package usecase

import (
	"context"
	"time"

	"FlashHelper/internal/domain"
)

type MaintenanceStats struct {
	Locations, SubjectHMACs, Messages, Assignments, RequestDetails, Evidence int
}

func (s *MaintenanceStats) Add(other MaintenanceStats) {
	s.Locations += other.Locations
	s.SubjectHMACs += other.SubjectHMACs
	s.Messages += other.Messages
	s.Assignments += other.Assignments
	s.RequestDetails += other.RequestDetails
	s.Evidence += other.Evidence
}

type MaintenanceRepository interface {
	UserCandidates(context.Context, time.Time, int) ([]int64, error)
	RequestCandidates(context.Context, time.Time, int) ([]int64, error)
	PurgeUser(context.Context, int64, time.Time) (MaintenanceStats, error)
	PurgeRequest(context.Context, int64, time.Time) (MaintenanceStats, error)
}

type Maintenance struct {
	transactions Transactor
	now          func() time.Time
}

func NewMaintenance(transactions Transactor, now func() time.Time) *Maintenance {
	return &Maintenance{transactions: transactions, now: now}
}

func (s *Maintenance) Run(ctx context.Context, limit int) (MaintenanceStats, error) {
	var total MaintenanceStats
	if limit < 1 || limit > 1000 {
		return total, domain.InvalidProfile("Maintenance batch size must be 1..1000.")
	}
	now := s.now().UTC()
	var users, requests []int64
	if err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
		var err error
		users, err = repos.Maintenance.UserCandidates(ctx, now, limit)
		if err != nil {
			return err
		}
		requests, err = repos.Maintenance.RequestCandidates(ctx, now, limit)
		return err
	}); err != nil {
		return total, err
	}
	for _, id := range users {
		var changed MaintenanceStats
		err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
			if _, err := repos.Users.LockByID(ctx, id); err != nil {
				return err
			}
			var err error
			changed, err = repos.Maintenance.PurgeUser(ctx, id, now)
			return err
		})
		if err != nil {
			return total, err
		}
		total.Add(changed)
	}
	for _, id := range requests {
		var changed MaintenanceStats
		err := s.transactions.WithinTransaction(ctx, func(repos Repositories) error {
			// Maintenance takes no user locks after this request lock. API flows
			// take users then this same request lock before reading/snapshotting.
			if _, err := repos.Lifecycle.LockRequest(ctx, id); err != nil {
				return err
			}
			var err error
			changed, err = repos.Maintenance.PurgeRequest(ctx, id, now)
			return err
		})
		if err != nil {
			return total, err
		}
		total.Add(changed)
	}
	return total, nil
}
