package usecase

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
)

type fixedGoogle struct {
	identity domain.GoogleIdentity
	err      error
}

func (g *fixedGoogle) Verify(context.Context, string) (domain.GoogleIdentity, error) {
	return g.identity, g.err
}

type testTokens struct{ fail bool }

func (t *testTokens) Issue(s domain.Session) (string, error) {
	if t.fail {
		return "", errors.New("signing failed")
	}
	return fmt.Sprintf("%d:%d", s.UserID, s.TokenVersion), nil
}
func (t *testTokens) Verify(raw string) (domain.Session, error) {
	var s domain.Session
	if _, err := fmt.Sscanf(raw, "%d:%d", &s.UserID, &s.TokenVersion); err != nil {
		return s, domain.InvalidToken()
	}
	return s, nil
}

type authMemory struct {
	mu        sync.Mutex
	user      domain.AuthUser
	exists    bool
	awards    int
	failGrant bool
}

func (m *authMemory) WithinTransaction(_ context.Context, fn func(Repositories) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, exists, awards := m.user, m.exists, m.awards
	if err := fn(Repositories{Users: m}); err != nil {
		m.user, m.exists, m.awards = user, exists, awards
		return err
	}
	return nil
}
func (m *authMemory) FindOrCreateGoogle(_ context.Context, id domain.GoogleIdentity, _ time.Time) (domain.AuthUser, bool, error) {
	created := !m.exists
	if created {
		m.user = domain.AuthUser{ID: 1, Email: id.Email, Status: "active", DisplayIdentity: "nickname", NotificationsEnabled: true}
		m.exists = true
	}
	return m.user, created, nil
}
func (m *authMemory) UpdateEmail(_ context.Context, _ int64, email string, _ time.Time) error {
	m.user.Email = email
	return nil
}
func (m *authMemory) GrantWelcome(context.Context, int64, time.Time) error {
	if m.failGrant {
		return errors.New("ledger unavailable")
	}
	m.awards++
	return nil
}
func (m *authMemory) FindByID(context.Context, int64) (domain.AuthUser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.exists {
		return domain.AuthUser{}, domain.InvalidToken()
	}
	return m.user, nil
}
func (m *authMemory) LockByID(context.Context, int64) (domain.AuthUser, error) { return m.user, nil }
func (m *authMemory) RevokeSessions(context.Context, int64, time.Time) error {
	m.user.TokenVersion++
	return nil
}

func TestAuthSignInAndRevocation(t *testing.T) {
	ctx := context.Background()
	google := &fixedGoogle{identity: domain.GoogleIdentity{SubjectHash: "hash", Email: "one@hcmut.edu.vn"}}
	store := &authMemory{}
	tokens := &testTokens{}
	auth := NewAuth(google, tokens, store, store, time.Now)
	first, err := auth.SignIn(ctx, "verified-token")
	if err != nil || store.awards != 1 {
		t.Fatalf("registration: awards=%d err=%v", store.awards, err)
	}
	google.identity.Email = "changed@hcmut.edu.vn"
	second, err := auth.SignIn(ctx, "verified-token")
	if err != nil || first.User.ID != second.User.ID || second.User.Email != google.identity.Email || store.awards != 1 {
		t.Fatal("repeat login changed identity or welcome award")
	}
	session, err := auth.Authenticate(ctx, first.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.Logout(ctx, session); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Authenticate(ctx, first.AccessToken); err == nil {
		t.Fatal("old token survived logout")
	}
	if err := auth.Logout(ctx, session); err == nil {
		t.Fatal("stale logout session accepted")
	}
	third, err := auth.SignIn(ctx, "verified-token")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Authenticate(ctx, third.AccessToken); err != nil {
		t.Fatal("new session rejected")
	}
	store.user.Status = "suspended"
	if _, err := auth.SignIn(ctx, "token"); err != nil {
		t.Fatal("suspended account cannot obtain a restricted session", err)
	}
	if _, err := auth.Authenticate(ctx, third.AccessToken); err != nil {
		t.Fatal("suspended account cannot authenticate for retained work", err)
	}
	for _, status := range []string{"deleted"} {
		store.user.Status = status
		if _, err := auth.SignIn(ctx, "token"); err == nil {
			t.Fatalf("%s account signed in", status)
		}
		if _, err := auth.Authenticate(ctx, third.AccessToken); err == nil {
			t.Fatalf("%s account authenticated", status)
		}
	}
}

func TestAuthFailuresDoNotCommitRegistration(t *testing.T) {
	for _, stage := range []string{"google", "ledger", "signing"} {
		t.Run(stage, func(t *testing.T) {
			google := &fixedGoogle{identity: domain.GoogleIdentity{SubjectHash: "hash", Email: "one@hcmut.edu.vn"}}
			store := &authMemory{failGrant: stage == "ledger"}
			tokens := &testTokens{fail: stage == "signing"}
			if stage == "google" {
				google.err = errors.New("Google unavailable")
			}
			auth := NewAuth(google, tokens, store, store, time.Now)
			if result, err := auth.SignIn(context.Background(), "token"); err == nil || result.AccessToken != "" || store.exists || store.awards != 0 {
				t.Fatal("failed registration committed changes")
			}
		})
	}
}
