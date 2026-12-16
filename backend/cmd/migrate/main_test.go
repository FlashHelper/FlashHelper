package main

import (
	"os"
	"strings"
	"testing"
)

func TestDatabaseURLRejectsInvalidEnvironmentFile(t *testing.T) {
	for _, name := range []string{"malformed", "unreadable"} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("MIGRATION_DATABASE_URL", "postgres://localhost/disposable")
			if name == "malformed" {
				if err := os.WriteFile(".env", []byte("PASSWORD='private-secret\n"), 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(".env", 0700); err != nil {
				t.Fatal(err)
			}
			dsn, err := databaseURL()
			if err == nil || dsn != "" || !strings.Contains(err.Error(), "read .env") || strings.Contains(err.Error(), "private-secret") {
				t.Fatalf("invalid configuration was ignored or exposed: %q %v", dsn, err)
			}
		})
	}
}

func TestDatabaseURLAllowsMissingEnvironmentFileAndPreservesEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	const configured = "postgres://localhost/operator_database"
	t.Setenv("MIGRATION_DATABASE_URL", configured)
	if dsn, err := databaseURL(); err != nil || dsn != configured {
		t.Fatalf("missing optional .env rejected: %q %v", dsn, err)
	}
	if err := os.WriteFile(".env", []byte("MIGRATION_DATABASE_URL=postgres://localhost/file_database\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if dsn, err := databaseURL(); err != nil || dsn != configured {
		t.Fatalf(".env overrode the operator environment: %q %v", dsn, err)
	}
}
