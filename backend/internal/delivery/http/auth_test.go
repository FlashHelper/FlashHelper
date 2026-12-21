package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"

	"github.com/gin-gonic/gin"
)

type authStub struct {
	err     error
	calls   int
	session domain.Session
}

func (s *authStub) SignIn(context.Context, string) (usecase.AuthSession, error) {
	s.calls++
	return usecase.AuthSession{AccessToken: "access", User: domain.AuthUser{ID: 1, Email: "one@hcmut.edu.vn", Status: "active", DisplayIdentity: "nickname", NotificationsEnabled: true}}, s.err
}
func (s *authStub) Authenticate(context.Context, string) (domain.Session, error) {
	return s.session, s.err
}
func (s *authStub) Logout(context.Context, domain.Session) error { return s.err }

func authRequest(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestLoginContractAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &authStub{}
	router := NewRouter(&config.Config{}, NewAuthHandler(stub, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	for _, body := range []string{`{}`, `{"id_token":" "}`, `{"id_token":"token","email":"spoof@hcmut.edu.vn"}`, `null`} {
		if response := authRequest(router, "POST", "/api/v1/auth/google", body); response.Code != 400 {
			t.Fatalf("invalid body: %d", response.Code)
		}
	}
	if stub.calls != 0 {
		t.Fatal("invalid body reached auth use case")
	}
	response := authRequest(router, "POST", "/api/v1/auth/google", `{"id_token":"token"}`)
	var session struct {
		AccessToken string         `json:"access_token"`
		TokenType   string         `json:"token_type"`
		Expires     int            `json:"expires_in"`
		User        map[string]any `json:"user"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || session.AccessToken != "access" || session.TokenType != "Bearer" || session.Expires != 3600 || session.User["profile_completed"] != false {
		t.Fatalf("login response: %s", response.Body.String())
	}
	for _, field := range []string{"nickname", "real_name", "home_campus", "approximate_location", "location_updated_at", "available_location_id"} {
		if value, exists := session.User[field]; !exists || value != nil {
			t.Fatalf("required nullable field %s: %v", field, value)
		}
	}
	if _, exists := session.User["token_version"]; exists {
		t.Fatal("internal account state exposed in profile")
	}
	for _, test := range []struct {
		err    error
		status int
	}{
		{domain.InvalidToken(), 401}, {domain.AccountForbidden(), 403},
		{&domain.Error{Kind: domain.Conflict, Code: "IDENTITY_CONFLICT", Message: "Conflict."}, 409},
		{errors.New("private provider error token=secret"), 500},
	} {
		stub.err = test.err
		response := authRequest(router, "POST", "/api/v1/auth/google", `{"id_token":"token"}`)
		if response.Code != test.status || strings.Contains(response.Body.String(), "secret") {
			t.Fatalf("mapped error: %d %s", response.Code, response.Body.String())
		}
	}
}

func TestLoginRejectsCaseAliasesAndAmbiguousJSON(t *testing.T) {
	stub := &authStub{}
	router := NewRouter(&config.Config{}, NewAuthHandler(stub, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	for _, body := range []string{
		`{"ID_TOKEN":"token"}`, `{"Id_token":"token"}`, `{"id_Token":"token"}`,
		`{"id_token":"token","ID_TOKEN":"other"}`, `{"id_token":null}`, `{"id_token":123}`,
		`{"id_token":"token","\u0069d_token":"other"}`, `{"id_token":"token"} {}`,
	} {
		response := authRequest(router, "POST", "/api/v1/auth/google", body)
		var result ErrorResponse
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != 400 || result.Code != "INVALID_INPUT" {
			t.Fatalf("invalid login body accepted: %s: %d %s", body, response.Code, response.Body.String())
		}
	}
	if stub.calls != 0 {
		t.Fatal("invalid login body reached authentication")
	}
	if response := authRequest(router, "POST", "/api/v1/auth/google", `{"\u0069d_token":"token"}`); response.Code != 200 || stub.calls != 1 {
		t.Fatal("valid escaped property name rejected")
	}
}

func TestLogoutRequiresSession(t *testing.T) {
	stub := &authStub{session: domain.Session{UserID: 1}}
	router := NewRouter(&config.Config{}, NewAuthHandler(stub, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	if response := authRequest(router, "POST", "/api/v1/auth/logout", ""); response.Code != 401 {
		t.Fatal("anonymous logout accepted")
	}
	request := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	request.Header.Set("Authorization", "Bearer access")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 204 || response.Body.Len() != 0 {
		t.Fatalf("logout response: %d %s", response.Code, response.Body.String())
	}
	stub.err = domain.AccountForbidden()
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatal("inactive account accepted")
	}
}

func TestLoginRateLimitAndTrustedProxies(t *testing.T) {
	now := time.Now()
	for _, trusted := range []bool{false, true} {
		cfg := &config.Config{}
		if trusted {
			cfg.TrustedProxies = []string{"192.0.2.1"}
		}
		stub := &authStub{}
		router := NewRouter(cfg, NewAuthHandler(stub, func() time.Time { return now }), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
		for i := range 11 {
			request := httptest.NewRequest("POST", "/api/v1/auth/google", strings.NewReader(`{}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Forwarded-For", "203.0.113."+strconv.Itoa(i+1))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if i == 10 && !trusted {
				if response.Code != 429 || response.Header().Get("Retry-After") == "" {
					t.Fatal("spoofed headers bypassed rate limit")
				}
			} else if response.Code != 400 {
				t.Fatalf("unexpected rate response: %d", response.Code)
			}
		}
	}
	limiter := newLoginLimiter(func() time.Time { return now })
	var accepted atomic.Int32
	done := make(chan struct{}, 50)
	for range 50 {
		go func() {
			if ok, _ := limiter.allow("one-ip"); ok {
				accepted.Add(1)
			}
			done <- struct{}{}
		}()
	}
	for range 50 {
		<-done
	}
	if accepted.Load() != 10 {
		t.Fatalf("concurrent limit admitted %d", accepted.Load())
	}
	now = now.Add(time.Minute)
	if ok, _ := limiter.allow("one-ip"); !ok {
		t.Fatal("window did not reset")
	}
}
