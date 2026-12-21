package infra

import (
	"fmt"
	"time"

	"FlashHelper/internal/config"

	"github.com/getsentry/sentry-go"
)

// SentryReporter sends server-side failures to Sentry. With an empty DSN it does nothing.
type SentryReporter struct{ enabled bool }

// NewSentryReporter initializes Sentry when SENTRY_DSN is configured. Request bodies, headers,
// users and error texts are never attached; only the HTTP method, route pattern and stack trace are.
func NewSentryReporter(cfg *config.Config) (*SentryReporter, func(), error) {
	if cfg.SentryDSN == "" {
		return &SentryReporter{}, func() {}, nil
	}
	err := sentry.Init(sentry.ClientOptions{
		Dsn:              cfg.SentryDSN,
		AttachStacktrace: true,
		SendDefaultPII:   false,
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			event.Request = nil
			event.User = sentry.User{}
			return event
		},
	})
	if err != nil {
		// Parse errors may echo the DSN, which contains a secret key.
		return nil, nil, fmt.Errorf("initialize Sentry failed; check SENTRY_DSN")
	}
	return &SentryReporter{enabled: true}, func() { sentry.Flush(2 * time.Second) }, nil
}

// Report captures one server failure. cause must already be free of request or personal data.
func (r *SentryReporter) Report(method, route string, status int, cause error) {
	if r == nil || !r.enabled {
		return
	}
	hub := sentry.CurrentHub().Clone()
	hub.WithScope(func(scope *sentry.Scope) {
		scope.SetLevel(sentry.LevelError)
		scope.SetTag("http.method", method)
		scope.SetTag("http.route", route)
		scope.SetTag("http.status_code", fmt.Sprint(status))
		hub.CaptureException(cause)
	})
}
