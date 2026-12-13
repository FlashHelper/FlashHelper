package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
	"FlashHelper/migrations"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("BACKEND_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set BACKEND_TEST_DATABASE_URL for PostgreSQL adapter integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("connect integration database failed")
	}
	schema := fmt.Sprintf("backend_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		_ = admin.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
		_ = admin.Close(cleanup)
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid integration database settings")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("create integration pool failed")
	}
	t.Cleanup(pool.Close)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = migrations.Run(ctx, conn.Conn(), true)
	conn.Release()
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO users (id,google_subject_hash,email,notifications_enabled,status) VALUES
		(1,'one','one@hcmut.edu.vn',true,'active'),
		(2,'two','two@hcmut.edu.vn',false,'active'),
		(3,'three','three@hcmut.edu.vn',true,'suspended');
		SELECT setval(pg_get_serial_sequence('users','id'),(SELECT max(id) FROM users));`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestIntegrationNotificationsAtomicAndConcurrent(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	transactions := NewTransactions(pool)
	service := usecase.NewNotifications(transactions, time.Now)
	first := domain.Notification{UserID: 1, Type: "new_message", Title: "New message", EventKey: "message:one"}
	second, disabled, suspended := first, first, first
	second.EventKey = "message:two"
	disabled.UserID, suspended.UserID = 2, 3
	count, err := service.Publish(ctx, []domain.Notification{first, first, disabled, suspended})
	if err != nil || count != 1 {
		t.Fatalf("eligible/deduplicated notifications: %d %v", count, err)
	}
	invalid := second
	missingRequest := int64(999)
	invalid.RequestID = &missingRequest
	invalid.EventKey = "missing-request"
	if count, err := service.Publish(ctx, []domain.Notification{second, invalid}); err == nil || count != 0 {
		t.Fatal("FK failure must abort batch")
	}
	assertNotificationCount(t, pool, 1)
	abort := errors.New("abort outer business transaction")
	err = transactions.WithinTransaction(ctx, func(repos usecase.Repositories) error {
		if _, err := service.Write(ctx, repos.Notifications, []domain.Notification{second}); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("outer transaction error: %v", err)
	}
	assertNotificationCount(t, pool, 1)
	canceled, stop := context.WithCancel(ctx)
	err = transactions.WithinTransaction(canceled, func(repos usecase.Repositories) error {
		if _, err := service.Write(canceled, repos.Notifications, []domain.Notification{second}); err != nil {
			return err
		}
		stop()
		return canceled.Err()
	})
	stop()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled transaction: %v", err)
	}
	assertNotificationCount(t, pool, 1)
	results := make(chan error, 8)
	for range 8 {
		go func() { _, err := service.Publish(ctx, []domain.Notification{second}); results <- err }()
	}
	for range 8 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	assertNotificationCount(t, pool, 2)
}

func assertNotificationCount(t *testing.T, pool *pgxpool.Pool, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM notifications").Scan(&count); err != nil || count != want {
		t.Fatalf("notification count=%d want=%d err=%v", count, want, err)
	}
}
