package infra

import (
	"errors"
	"strings"
	"testing"

	"FlashHelper/internal/config"
)

func TestSentryReporterIsDisabledWithoutDSN(t *testing.T) {
	reporter, flush, err := NewSentryReporter(&config.Config{})
	if err != nil || reporter == nil || flush == nil {
		t.Fatalf("NewSentryReporter() = %v, %v, %v", reporter, flush != nil, err)
	}
	flush()
	reporter.Report("GET", "/api/v1/me", 500, errors.New("HTTP 500 response"))
}

func TestSentryReporterRejectsInvalidDSNWithoutEchoingIt(t *testing.T) {
	const dsn = "https://private-key@not a valid host/1"
	_, _, err := NewSentryReporter(&config.Config{SentryDSN: dsn})
	if err == nil || strings.Contains(err.Error(), "private-key") {
		t.Fatalf("invalid DSN error = %v", err)
	}
}
