package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
	authinfra "FlashHelper/internal/infra/auth"
	"FlashHelper/internal/usecase"
)

type googleIdentity struct{ identity domain.GoogleIdentity }

func (g googleIdentity) Verify(context.Context, string) (domain.GoogleIdentity, error) {
	return g.identity, nil
}

type failingSigner struct{}

func (failingSigner) Issue(domain.Session) (string, error) {
	return "", errors.New("signing unavailable")
}
func (failingSigner) Verify(string) (domain.Session, error) {
	return domain.Session{}, domain.InvalidToken()
}

func TestIntegrationGoogleSignInAndLogout(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	transactions := NewTransactions(pool)
	users := NewUsers(pool)
	cfg := &config.Config{JWTSecret: strings.Repeat("x", 32), JWTIssuer: "test", JWTAudience: "test-mobile"}
	tokens := authinfra.NewTokens(cfg, time.Now)
	identity := domain.GoogleIdentity{SubjectHash: "new-google-subject", Email: "new@hcmut.edu.vn"}
	auth := usecase.NewAuth(googleIdentity{identity}, tokens, users, transactions, time.Now)
	results := make(chan usecase.AuthSession, 8)
	failures := make(chan error, 8)
	for range 8 {
		go func() {
			session, err := auth.SignIn(ctx, "verified-by-test-provider")
			results <- session
			failures <- err
		}()
	}
	var first usecase.AuthSession
	for range 8 {
		session := <-results
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
		if first.AccessToken == "" {
			first = session
		}
		if session.User.ID != first.User.ID {
			t.Fatal("same subject created multiple users")
		}
	}
	var balance, awards int
	if err := pool.QueryRow(ctx, `SELECT point_balance,(SELECT count(*) FROM point_transactions WHERE user_id=u.id AND type='welcome_bonus') FROM users u WHERE id=$1`, first.User.ID).Scan(&balance, &awards); err != nil {
		t.Fatal(err)
	}
	if balance != 50 || awards != 1 {
		t.Fatalf("welcome points: balance=%d awards=%d", balance, awards)
	}
	session, err := auth.Authenticate(ctx, first.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.Logout(ctx, session); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Authenticate(ctx, first.AccessToken); err == nil {
		t.Fatal("old token survived revocation")
	}
	identity.Email = "changed@hcmut.edu.vn"
	auth = usecase.NewAuth(googleIdentity{identity}, tokens, users, transactions, time.Now)
	changed, err := auth.SignIn(ctx, "verified")
	if err != nil || changed.User.ID != first.User.ID || changed.User.Email != identity.Email {
		t.Fatalf("email change created different account: %v", err)
	}
	conflicting := usecase.NewAuth(googleIdentity{domain.GoogleIdentity{SubjectHash: "another-subject", Email: identity.Email}}, tokens, users, transactions, time.Now)
	if _, err := conflicting.SignIn(ctx, "verified"); err == nil {
		t.Fatal("email was silently merged across Google subjects")
	} else {
		var failure *domain.Error
		if !errors.As(err, &failure) || failure.Kind != domain.Conflict {
			t.Fatalf("identity conflict: %v", err)
		}
	}
	for _, item := range []domain.GoogleIdentity{{SubjectHash: "three", Email: "three@hcmut.edu.vn"}, {SubjectHash: "deleted-subject", Email: "old@hcmut.edu.vn"}} {
		if item.SubjectHash == "deleted-subject" {
			if _, err := pool.Exec(ctx, `INSERT INTO users (google_subject_hash,status,deleted_at) VALUES ('deleted-subject','deleted',now())`); err != nil {
				t.Fatal(err)
			}
		}
		denied := usecase.NewAuth(googleIdentity{item}, tokens, users, transactions, time.Now)
		if item.SubjectHash == "three" {
			if _, err := denied.SignIn(ctx, "verified"); err != nil {
				t.Fatal("suspended account could not sign in for retained work", err)
			}
			continue
		}
		if _, err := denied.SignIn(ctx, "verified"); err == nil {
			t.Fatal("inactive account signed in")
		}
	}
	failed := usecase.NewAuth(googleIdentity{domain.GoogleIdentity{SubjectHash: "failed-registration", Email: "failed@hcmut.edu.vn"}}, failingSigner{}, users, transactions, time.Now)
	if _, err := failed.SignIn(ctx, "verified"); err == nil {
		t.Fatal("failed signer returned a session")
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE google_subject_hash='failed-registration'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed registration did not roll back")
	}
}
