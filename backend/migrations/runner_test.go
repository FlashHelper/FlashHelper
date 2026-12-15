package migrations

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestLoadHistory(t *testing.T) {
	all, err := load(scripts)
	if err != nil || len(all) != 4 {
		t.Fatalf("embedded history: count=%d, err=%v", len(all), err)
	}
	lf, err := load(fstest.MapFS{"0001_init.sql": {Data: []byte("SELECT 1;\n")}})
	if err != nil {
		t.Fatal(err)
	}
	crlf, err := load(fstest.MapFS{"0001_init.sql": {Data: []byte("SELECT 1;\r\n")}})
	if err != nil || lf[0].checksum != crlf[0].checksum {
		t.Fatalf("checksums must survive Git newline conversion: %v", err)
	}
	for _, files := range []fstest.MapFS{
		{},
		{"0001_bad-name.sql": {Data: []byte("SELECT 1")}},
		{"0001_empty.sql": {Data: []byte(" \n")}},
		{"0002_gap.sql": {Data: []byte("SELECT 1")}},
		{"0001_a.sql": {Data: []byte("SELECT 1")}, "0001_b.sql": {Data: []byte("SELECT 2")}},
	} {
		if _, err := load(files); err == nil {
			t.Errorf("accepted invalid migration history: %v", files)
		}
	}
}

// Integration tests use only a uniquely named schema, never public or existing
// application data. The role must be able to CREATE SCHEMA in a disposable DB.
func integrationDB(t *testing.T) (context.Context, *pgx.Conn) {
	t.Helper()
	dsn := os.Getenv("MIGRATION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MIGRATION_TEST_DATABASE_URL to run PostgreSQL migration integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := pgx.Identifier{fmt.Sprintf("migration_test_%d", time.Now().UnixNano())}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = conn.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, err := conn.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE")
		if err != nil {
			t.Error(err)
		}
		_ = conn.Close(cleanup)
	})
	if _, err := conn.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	return ctx, conn
}

func execSQL(t *testing.T, ctx context.Context, conn *pgx.Conn, sql string) {
	t.Helper()
	if _, err := conn.Exec(ctx, sql); err != nil {
		t.Fatalf("SQL failed: %v\n%s", err, sql)
	}
}

func scalar(t *testing.T, ctx context.Context, conn *pgx.Conn, sql string) int {
	t.Helper()
	var result int
	if err := conn.QueryRow(ctx, sql).Scan(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func rejected(t *testing.T, ctx context.Context, conn *pgx.Conn, code, sql string) {
	t.Helper()
	_, err := conn.Exec(ctx, sql)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("expected SQLSTATE %s, got %v\n%s", code, err, sql)
	}
}

func TestIntegrationFreshAndConstraints(t *testing.T) {
	ctx, conn := integrationDB(t)
	statuses, err := Run(ctx, conn, false)
	if err != nil || len(statuses) != 4 || statuses[0].Applied {
		t.Fatalf("fresh status: %v, %v", statuses, err)
	}
	if scalar(t, ctx, conn, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema()`) != 0 {
		t.Fatal("status mutated the database")
	}
	if _, err := Run(ctx, conn, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(ctx, conn, true); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
	if scalar(t, ctx, conn, `SELECT count(*) FROM schema_migrations`) != 4 ||
		scalar(t, ctx, conn, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema()`) != 11 ||
		scalar(t, ctx, conn, `SELECT count(*) FROM locations`) != 0 ||
		scalar(t, ctx, conn, `SELECT count(*) FROM users`) != 0 {
		t.Fatal("unexpected schema, history, or seed data")
	}
	execSQL(t, ctx, conn, `
		INSERT INTO locations (id, code, campus, name, latitude, longitude) VALUES (1, 'test', 'donghoa', 'Test', 10, 106);
		INSERT INTO users (id, google_subject_hash, email) VALUES
			(1, 'subject1', 'one@hcmut.edu.vn'), (2, 'subject2', 'two@hcmut.edu.vn'), (3, 'subject3', 'three@hcmut.edu.vn');
		UPDATE users SET home_campus = 'donghoa' WHERE id = 1;
		INSERT INTO requests (id, requester_id, location_id, title, meeting_details, client_key, input_hash) VALUES
			(1, 1, 1, 'Test', 'Private', 'r1', 'hash1'), (2, 1, 1, 'Test 2', 'Private', 'r2', 'hash2');
		INSERT INTO request_assignments (id, request_id, helper_id, meeting_details) VALUES (1, 1, 2, 'Private');
		INSERT INTO point_transactions (user_id, type, amount) VALUES (1, 'welcome_bonus', 50);
		INSERT INTO point_transactions (user_id, request_id, type, amount) VALUES (1, 1, 'request_created', -10);
		INSERT INTO notifications (user_id, request_id, type, title, body, event_key)
			VALUES (1, 1, 'request_accepted', 'Accepted', '', 'assignment:1:accepted');
		INSERT INTO chat_messages (assignment_id, sender_id, text, client_key, input_hash) VALUES (1, 1, 'Hello', 'm1', 'hash');
	`)
	for _, test := range []struct{ code, sql string }{
		{"23514", `UPDATE users SET point_balance = -1 WHERE id = 1`},
		{"23514", `UPDATE users SET email = 'One@hcmut.edu.vn' WHERE id = 1`},
		{"23514", `UPDATE users SET email = 'one@sub.hcmut.edu.vn' WHERE id = 1`},
		{"23514", `UPDATE users SET available_to_help = true WHERE id = 1`},
		{"23514", `UPDATE users SET status='deleted',deleted_at=now(),email=NULL,role='moderator' WHERE id=3`},
		{"23514", `UPDATE locations SET latitude = 91 WHERE id = 1`},
		{"23514", `UPDATE locations SET campus = 'ly_thuong_kiet' WHERE id = 1`},
		{"23514", `UPDATE locations SET campus = 'di_an' WHERE id = 1`},
		{"23514", `UPDATE users SET home_campus = 'ly_thuong_kiet' WHERE id = 1`},
		{"23514", `UPDATE users SET home_campus = 'di_an' WHERE id = 1`},
		{"23514", `UPDATE requests SET status = 'completed' WHERE id = 1`},
		{"23514", `UPDATE requests SET status = 'completed', point_state = 'paid' WHERE id = 1`},
		{"23514", `UPDATE requests SET status = 'disputed' WHERE id = 1`},
		{"23514", `UPDATE requests SET moderation_hold = true WHERE id = 1`},
		{"23514", `UPDATE requests SET meeting_details = NULL WHERE id = 1`},
		{"23514", `UPDATE requests SET expires_at = expires_at + interval '1 minute' WHERE id = 1`},
		{"23505", `INSERT INTO request_assignments (request_id, helper_id, meeting_details) VALUES (1, 3, 'Private')`},
		{"23514", `INSERT INTO request_assignments (request_id, helper_id) VALUES (2, 3)`},
		{"23514", `UPDATE request_assignments SET private_purged_at=now(),meeting_details=NULL WHERE id=1`},
		{"23505", `INSERT INTO point_transactions (user_id, type, amount) VALUES (1, 'welcome_bonus', 50)`},
		{"23514", `INSERT INTO point_transactions (user_id, type, amount) VALUES (1, 'request_created', -10)`},
		{"23514", `INSERT INTO point_transactions (user_id, request_id, type, amount) VALUES (1, 2, 'request_created', -9)`},
		{"23505", `INSERT INTO point_transactions (user_id, request_id, type, amount) VALUES (1, 1, 'request_created', -10)`},
		{"23505", `INSERT INTO chat_messages (assignment_id, sender_id, text, client_key, input_hash) VALUES (1, 1, 'Retry', 'm1', 'hash')`},
		{"23514", `INSERT INTO chat_messages (assignment_id, sender_id, text, client_key, input_hash) VALUES (1, 1, ' ', 'm2', 'hash')`},
		{"23503", `INSERT INTO reports (request_id, assignment_id, reporter_id, reason_code, reason, client_key, input_hash)
			VALUES (2, 1, 1, 'no_show', 'Details', 'report1', 'hash')`},
		{"23514", `INSERT INTO reviews (assignment_id, reviewer_id, reviewee_id, rating, client_key, input_hash) VALUES (1, 1, 1, 5, 'review1', 'hash')`},
		{"23514", `INSERT INTO reviews (assignment_id, reviewer_id, reviewee_id, rating, client_key, input_hash) VALUES (1, 1, 2, 6, 'review1', 'hash')`},
		{"23503", `DELETE FROM users WHERE id = 1`},
		{"23503", `DELETE FROM locations WHERE id = 1`},
	} {
		rejected(t, ctx, conn, test.code, test.sql)
	}
	// Withdrawal releases the unique slot, even when the same helper accepts again.
	execSQL(t, ctx, conn, `UPDATE requests SET status='disputed',disputed_from_status='open',moderation_hold=true WHERE id=2`)
	if scalar(t, ctx, conn, `SELECT count(*) FROM requests WHERE id=2 AND moderation_hold AND disputed_from_status='open'`) != 1 {
		t.Fatal("open-request moderator hold was not retained")
	}
	rejected(t, ctx, conn, "23514", `UPDATE requests SET status='open',disputed_from_status=NULL WHERE id=2`)
	execSQL(t, ctx, conn, `UPDATE requests SET status='open',disputed_from_status=NULL,moderation_hold=false WHERE id=2`)
	execSQL(t, ctx, conn, `
		UPDATE request_assignments SET withdrawn_at = now(), ended_at = now() WHERE id = 1;
		INSERT INTO request_assignments (id, request_id, helper_id, meeting_details) VALUES (2, 1, 2, 'Private');
		INSERT INTO point_transactions (user_id, request_id, type, amount) VALUES (1, 1, 'request_refunded', 10);
		INSERT INTO reviews (assignment_id, reviewer_id, reviewee_id, rating, client_key, input_hash) VALUES (2, 1, 2, 5, 'review1', 'hash');
		INSERT INTO reports (id, request_id, assignment_id, reporter_id, reason_code, reason, client_key, input_hash)
			VALUES (1, 1, 2, 1, 'no_show', 'Details', 'report1', 'hash');
		INSERT INTO moderation_actions (actor_id, target_user_id, actor_kind, request_id, report_id, action, reason_code)
			VALUES (3, 2, 'moderator', 1, 1, 'dismiss', 'other');
	`)
	rejected(t, ctx, conn, "23505", `INSERT INTO point_transactions (user_id, request_id, type, amount) VALUES (2, 1, 'help_completed', 10)`)
	rejected(t, ctx, conn, "23505", `INSERT INTO reviews (assignment_id, reviewer_id, reviewee_id, rating, client_key, input_hash) VALUES (2, 1, 2, 4, 'review2', 'hash')`)
	rejected(t, ctx, conn, "23514", `UPDATE reports SET status = 'resolved' WHERE id = 1`)
	// Retention must null ledger/notification/audit references without deleting history.
	execSQL(t, ctx, conn, `
		DELETE FROM chat_messages;
		DELETE FROM reviews;
		DELETE FROM reports;
		DELETE FROM request_assignments;
		DELETE FROM requests WHERE id = 1;
	`)
	if scalar(t, ctx, conn, `SELECT count(*) FROM point_transactions WHERE request_id IS NULL`) != 3 ||
		scalar(t, ctx, conn, `SELECT count(*) FROM notifications WHERE request_id IS NULL`) != 1 ||
		scalar(t, ctx, conn, `SELECT count(*) FROM moderation_actions WHERE request_id IS NULL AND report_id IS NULL`) != 1 {
		t.Fatal("purge lost history or failed to detach foreign keys")
	}
}

func TestIntegrationExistingSchemaIsNotOverwritten(t *testing.T) {
	ctx, conn := integrationDB(t)
	execSQL(t, ctx, conn, `
		CREATE TABLE users (id bigint PRIMARY KEY, marker text NOT NULL);
		INSERT INTO users VALUES (1, 'preserve-me');
	`)
	_, err := Run(ctx, conn, true)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42P07" {
		t.Fatalf("expected existing table conflict, got %v", err)
	}
	if scalar(t, ctx, conn, `SELECT count(*) FROM users WHERE marker = 'preserve-me'`) != 1 ||
		scalar(t, ctx, conn, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema()`) != 1 {
		t.Fatal("failed initialization changed existing data or partially committed DDL")
	}
}

func TestIntegrationHistoryAndAtomicFailure(t *testing.T) {
	ctx, conn := integrationDB(t)
	if _, err := Run(ctx, conn, true); err != nil {
		t.Fatal(err)
	}
	// A failed new migration must roll back earlier pending DDL and history.
	files := fstest.MapFS{}
	entries, _ := fs.ReadDir(scripts, ".")
	for _, entry := range entries {
		data, err := scripts.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = &fstest.MapFile{Data: data}
	}
	files["0005_test.sql"] = &fstest.MapFile{Data: []byte(`CREATE TABLE should_rollback (id bigint);`)}
	files["0006_failure.sql"] = &fstest.MapFile{Data: []byte(`SELECT 1 / 0;`)}
	if _, err := run(ctx, conn, files, true); err == nil {
		t.Fatal("accepted a failing migration")
	}
	if scalar(t, ctx, conn, `SELECT count(*) FROM schema_migrations`) != 4 ||
		scalar(t, ctx, conn, `SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'should_rollback'`) != 0 {
		t.Fatal("failed upgrade was partially committed")
	}
	execSQL(t, ctx, conn, `UPDATE schema_migrations SET checksum = repeat('0', 64) WHERE version = 1`)
	if _, err := Run(ctx, conn, true); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("did not refuse checksum drift: %v", err)
	}
	all, _ := load(scripts)
	if _, err := conn.Exec(ctx, `UPDATE schema_migrations SET checksum = $1 WHERE version = 1`, all[0].checksum); err != nil {
		t.Fatal(err)
	}
	execSQL(t, ctx, conn, `DELETE FROM schema_migrations WHERE version = 2`)
	if _, err := Run(ctx, conn, true); err == nil || !strings.Contains(err.Error(), "not a prefix") {
		t.Fatalf("did not refuse missing history: %v", err)
	}
}

func TestIntegrationConcurrentRunners(t *testing.T) {
	ctx, conn := integrationDB(t)
	var schema string
	if err := conn.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	second, err := pgx.Connect(ctx, os.Getenv("MIGRATION_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close(ctx) }()
	execSQL(t, ctx, second, "SET search_path TO "+pgx.Identifier{schema}.Sanitize())
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, connection := range []*pgx.Conn{conn, second} {
		go func() {
			<-start
			_, err := Run(ctx, connection, true)
			results <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Errorf("concurrent runner failed: %v", err)
		}
	}
	if scalar(t, ctx, conn, `SELECT count(*) FROM schema_migrations`) != 4 {
		t.Fatal("concurrent migrations changed history")
	}
}
