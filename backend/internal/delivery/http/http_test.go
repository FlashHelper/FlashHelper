package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

func TestStrictJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{`{"nickname":"Valid","role":"moderator"}`, `null`, `[]`, `{"nickname":"A"} {}`, `{"nickname":`, ``, `{"nickname":1}`} {
		t.Run(body, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPatch, "/me", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			var input struct {
				Nickname string `json:"nickname"`
			}
			if err := DecodeJSON(c, &input); err == nil {
				t.Fatal("invalid body accepted")
			}
		})
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPatch, "/me", strings.NewReader(` {"nickname":"Valid"} `))
	c.Request.Header.Set("Content-Type", "application/json; charset=utf-8")
	var input struct {
		Nickname string `json:"nickname"`
	}
	if err := DecodeJSON(c, &input); err != nil || input.Nickname != "Valid" {
		t.Fatalf("valid JSON: %v", err)
	}
}

func TestPaginationAndIDs(t *testing.T) {
	page, err := ParsePagination(url.Values{})
	if err != nil || page.Limit != 20 || page.Offset != 0 {
		t.Fatalf("default pagination: %v %v", page, err)
	}
	page, err = ParsePagination(url.Values{"limit": {"100"}, "offset": {"20"}})
	if err != nil || page.Limit != 100 || page.Offset != 20 {
		t.Fatalf("explicit pagination: %v %v", page, err)
	}
	for _, query := range []string{"limit=0", "limit=101", "offset=-1", "offset=no", "limit=", "limit=1&limit=2", "offset=9999999999999999999999"} {
		values, _ := url.ParseQuery(query)
		if _, err := ParsePagination(values); err == nil {
			t.Errorf("accepted %s", query)
		}
	}
	for _, id := range []string{"0", "-1", "abc", "9007199254740992", "999999999999999999999"} {
		if _, err := ParseID(id); err == nil {
			t.Errorf("accepted ID %s", id)
		}
	}
	if id, err := ParseID("9007199254740991"); err != nil || id != domain.MaxID {
		t.Fatalf("max ID: %v", err)
	}
}

func TestErrorResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("wrapped: %w", &domain.Error{Kind: domain.Conflict, Code: "CONFLICT", Message: "Conflict."}), 409, "CONFLICT"},
		{&domain.Error{Kind: domain.InvalidInput, Code: "INVALID_INPUT", Message: "Invalid."}, 400, "INVALID_INPUT"},
		{&domain.Error{Kind: domain.Unauthorized, Code: "UNAUTHORIZED", Message: "Unauthorized."}, 401, "UNAUTHORIZED"},
		{&domain.Error{Kind: domain.Forbidden, Code: "FORBIDDEN", Message: "Forbidden."}, 403, "FORBIDDEN"},
		{&domain.Error{Kind: domain.NotFound, Code: "NOT_FOUND", Message: "Not found."}, 404, "NOT_FOUND"},
		{&domain.Error{Kind: domain.RateLimited, Code: "RATE_LIMITED", Message: "Slow down."}, 429, "RATE_LIMITED"},
		{errors.New("private database credentials"), 500, "INTERNAL_ERROR"},
	} {
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		WriteError(c, test.err)
		var body ErrorResponse
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if response.Code != test.status || body.Code != test.code || strings.Contains(body.Message, "private") {
			t.Fatalf("unexpected error response: %d %s", response.Code, response.Body.String())
		}
	}
}

func TestRouterErrorsAndCORS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(&config.Config{CORSOrigins: []string{"http://localhost:5173"}}, NewAuthHandler(nil, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil))
	router.GET("/panic-test", func(c *gin.Context) { panic("private panic value") })
	for _, test := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/missing", 404}, {http.MethodPost, "/api/docs", 405}, {http.MethodGet, "/panic-test", 500},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		var body ErrorResponse
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != test.status || body.Code == "" || strings.Contains(response.Body.String(), "private") {
			t.Fatalf("route %s: %d %s", test.path, response.Code, response.Body.String())
		}
	}
	request := httptest.NewRequest(http.MethodOptions, "/api/v1/requests", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	request.Header.Set("Access-Control-Request-Method", "POST")
	request.Header.Set("Access-Control-Request-Headers", "Authorization,Content-Type,Idempotency-Key")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 204 || !strings.Contains(response.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Fatalf("idempotent request preflight rejected: %d", response.Code)
	}
	request.Header.Set("Origin", "https://untrusted.example")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatalf("untrusted origin accepted: %d", response.Code)
	}
}
