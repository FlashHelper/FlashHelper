package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type pingStub struct{ err error }

func (s pingStub) Ping(context.Context) error { return s.err }

type reportedFailure struct {
	method, route string
	status        int
	cause         error
}

type reporterStub struct{ calls []reportedFailure }

func (s *reporterStub) Report(method, route string, status int, cause error) {
	s.calls = append(s.calls, reportedFailure{method, route, status, cause})
}

func newOperationsRouter(health HealthChecker, reporter ErrorReporter) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := NewRouter(&config.Config{}, NewAuthHandler(nil, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), health, reporter)
	router.GET("/test/panic", func(*gin.Context) { panic("secret@hcmut.edu.vn private panic value") })
	router.GET("/test/internal", func(c *gin.Context) {
		WriteError(c, errors.New("pq: duplicate key value (secret@hcmut.edu.vn)"))
	})
	router.GET("/test/business", func(c *gin.Context) { WriteError(c, domain.ParticipantForbidden()) })
	return router
}

func TestHealthReportsDatabaseAvailability(t *testing.T) {
	for _, test := range []struct {
		name   string
		health HealthChecker
		status int
		body   string
	}{
		{"database reachable", pingStub{}, http.StatusOK, `{"status":"ok"}`},
		{"database unreachable", pingStub{err: errors.New("dial tcp 10.0.0.5:5432: password=secret")}, http.StatusServiceUnavailable, `{"status":"unavailable"}`},
		{"no checker configured", nil, http.StatusServiceUnavailable, `{"status":"unavailable"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			newOperationsRouter(test.health, nil).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
			if response.Code != test.status || strings.TrimSpace(response.Body.String()) != test.body {
				t.Fatalf("GET /health = %d %q, want %d %q", response.Code, response.Body.String(), test.status, test.body)
			}
		})
	}
}

func TestServerFailuresAreReportedWithoutPrivateData(t *testing.T) {
	reporter := &reporterStub{}
	router := newOperationsRouter(pingStub{}, reporter)

	for _, test := range []struct{ path string }{{"/test/panic"}, {"/test/internal"}} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path+"?token=secret", nil))
		if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "secret") {
			t.Fatalf("%s returned %d %q", test.path, response.Code, response.Body.String())
		}
	}
	if len(reporter.calls) != 2 {
		t.Fatalf("reported %d failures, want 2: %+v", len(reporter.calls), reporter.calls)
	}
	for i, route := range []string{"/test/panic", "/test/internal"} {
		call := reporter.calls[i]
		if call.method != http.MethodGet || call.route != route || call.status != http.StatusInternalServerError {
			t.Errorf("unexpected report %+v", call)
		}
		if strings.Contains(call.cause.Error(), "secret") || strings.Contains(call.cause.Error(), "token") {
			t.Errorf("report leaks private data: %q", call.cause)
		}
	}

	reporter.calls = nil
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/test/business", nil))
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if len(reporter.calls) != 0 {
		t.Fatalf("non-5xx responses were reported: %+v", reporter.calls)
	}
}
