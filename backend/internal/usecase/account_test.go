package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type accountMemory struct {
	authMemory
	active                                     bool
	fail                                       string
	deleted, notificationRows, authoredReviews int
	balance                                    int
}

func (m *accountMemory) WithinTransaction(ctx context.Context, fn func(Repositories) error) error {
	u, deleted, n, r := m.user, m.deleted, m.notificationRows, m.authoredReviews
	err := fn(Repositories{Users: m, Accounts: m})
	if err == nil && m.fail == "commit" {
		err = errors.New("commit failed")
	}
	if err != nil {
		m.user, m.deleted, m.notificationRows, m.authoredReviews = u, deleted, n, r
	}
	return err
}
func (m *accountMemory) HasActiveRequests(context.Context, int64) (bool, error) {
	if m.fail == "active" {
		return false, errors.New("query failed")
	}
	return m.active, nil
}
func (m *accountMemory) Delete(_ context.Context, _ int64, now time.Time) error {
	m.deleted++
	m.notificationRows, m.authoredReviews = 0, 0
	m.user.Status = "deleted"
	m.user.DeletedAt = &now
	m.user.TokenVersion++
	m.user.Email = ""
	m.user.Nickname = nil
	m.user.RealName = nil
	m.user.HomeCampus = nil
	m.user.Role = "user"
	m.user.AvailableLocationID = nil
	m.user.LocationUpdatedAt = nil
	m.user.ApproximateLocation = nil
	if m.fail == "delete" {
		return errors.New("delete failed")
	}
	return nil
}
func TestAccountDeletionReauthTransactionAndFrozenBalance(t *testing.T) {
	now := time.Date(2026, 12, 15, 5, 0, 0, 0, time.UTC)
	hash := "subject-hmac"
	for _, test := range []struct {
		name         string
		active       bool
		fail, status string
		version      int64
		identity     domain.GoogleIdentity
		want         string
	}{
		{name: "success", identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now.Add(-time.Minute)}},
		{name: "suspended", status: "suspended", identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now}},
		{name: "active request", active: true, identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now}, want: "ACTIVE_REQUESTS_EXIST"},
		{name: "wrong subject", identity: domain.GoogleIdentity{SubjectHash: "other", IssuedAt: now}, want: "REAUTHENTICATION_REQUIRED"},
		{name: "stale proof", identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now.Add(-6 * time.Minute)}, want: "REAUTHENTICATION_REQUIRED"},
		{name: "revoked", version: 1, identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now}, want: "UNAUTHORIZED"},
		{name: "deleted", status: "deleted", identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now}, want: "ACCOUNT_FORBIDDEN"},
		{name: "active query failure", fail: "active", identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now}, want: "internal"},
		{name: "write rollback", fail: "delete", identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now}, want: "internal"},
		{name: "commit rollback", fail: "commit", identity: domain.GoogleIdentity{SubjectHash: hash, IssuedAt: now}, want: "internal"},
	} {
		t.Run(test.name, func(t *testing.T) {
			status := test.status
			if status == "" {
				status = "active"
			}
			m := &accountMemory{authMemory: authMemory{user: domain.AuthUser{ID: 1, Status: status, SubjectHash: &hash, TokenVersion: test.version, Role: "moderator", Email: "private@hcmut.edu.vn"}}, active: test.active, fail: test.fail, notificationRows: 2, authoredReviews: 3, balance: 45}
			service := NewAccounts(&fixedGoogle{identity: test.identity}, m, func() time.Time { return now })
			err := service.Delete(context.Background(), domain.Session{UserID: 1}, "signed-google-token")
			if test.want == "" {
				if err != nil || m.deleted != 1 || m.user.TokenVersion != test.version+1 || m.user.Status != "deleted" || m.user.Role != "user" || m.notificationRows != 0 || m.authoredReviews != 0 || m.user.SubjectHash == nil || m.balance != 45 {
					t.Fatal("deletion state", m.user, err)
				}
			} else {
				if err == nil || (test.want != "internal" && errorCode(err) != test.want) || m.deleted != 0 || m.notificationRows != 2 || m.authoredReviews != 3 || m.user.Status != status {
					t.Fatal("failed deletion partially committed", err)
				}
			}
		})
	}
	m := &accountMemory{}
	for _, err := range []error{domain.InvalidToken(), errors.New("Google unavailable")} {
		if got := NewAccounts(&fixedGoogle{err: err}, m, time.Now).Delete(context.Background(), domain.Session{UserID: 1}, "token"); !errors.Is(got, err) || m.deleted != 0 {
			t.Fatal("Google failure masked", got)
		}
	}
}
