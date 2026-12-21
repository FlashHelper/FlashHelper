package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
)

type notificationStub struct {
	calls   int
	session domain.Session
	page    domain.Page
	ids     []int64
	result  domain.NotificationList
	err     error
}

func (s *notificationStub) List(_ context.Context, session domain.Session, page domain.Page) (domain.NotificationList, error) {
	s.calls++
	s.session, s.page = session, page
	return s.result, s.err
}

func (s *notificationStub) MarkRead(_ context.Context, session domain.Session, ids []int64) error {
	s.calls++
	s.session, s.ids = session, ids
	return s.err
}

func notificationRouter(stub *notificationStub, auth *authStub) http.Handler {
	return NewRouter(&config.Config{}, NewAuthHandler(auth, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(stub), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
}

func TestNotificationHTTPValidationAndAuthentication(t *testing.T) {
	stub := &notificationStub{}
	router := notificationRouter(stub, &authStub{session: domain.Session{UserID: 7, TokenVersion: 2}})
	for _, endpoint := range []struct{ method, path string }{{"GET", "/api/v1/notifications"}, {"PATCH", "/api/v1/notifications/read"}} {
		if w := profileRequest(router, endpoint.method, endpoint.path, `{"ids":[1]}`, false); w.Code != 401 {
			t.Fatalf("anonymous notifications allowed: %d", w.Code)
		}
	}
	for _, query := range []string{"limit=0", "limit=101", "offset=-1", "limit=1&limit=2", "offset=", "limit=%zz", "user_id=2", "read_at=now"} {
		if w := profileRequest(router, "GET", "/api/v1/notifications?"+query, "", true); w.Code != 400 {
			t.Fatalf("invalid query %s returned %d", query, w.Code)
		}
	}
	for _, body := range []string{
		`{}`, `null`, `[]`, `{"ids":null}`, `{"ids":[null]}`, `{"ids":[0]}`, `{"ids":[-1]}`,
		`{"ids":[9007199254740992]}`, `{"ids":[1.5]}`, `{"ids":["1"]}`, `{"ids":1}`, `{"ids":{}}`,
		`{"Ids":[1]}`, `{"ids":[1],"ids":[2]}`, `{"ids":[1],"user_id":7}`, `{"ids":[1],"read_at":"forged"}`,
		`{"ids":[1]} {}`, string([]byte{'{', '"', 'i', 'd', 's', '"', ':', '[', '"', 0xff, '"', ']', '}'}),
	} {
		if w := profileRequest(router, "PATCH", "/api/v1/notifications/read", body, true); w.Code != 400 {
			t.Fatalf("invalid body %q returned %d", body, w.Code)
		}
	}
	if w := profileRequest(router, "PATCH", "/api/v1/notifications/read?user_id=7", `{"ids":[1]}`, true); w.Code != 400 {
		t.Fatal("unexpected query accepted")
	}
	r := httptest.NewRequest("PATCH", "/api/v1/notifications/read", strings.NewReader(`{"ids":[1]}`))
	r.Header.Set("Authorization", "Bearer access")
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 400 || stub.calls != 0 {
		t.Fatal("invalid input reached service")
	}
	for _, body := range []string{`{"ids":[1,1,9007199254740991]}`, `{"ids":[]}`} {
		w := profileRequest(router, "PATCH", "/api/v1/notifications/read", body, true)
		if w.Code != 204 || w.Body.Len() != 0 || stub.session.UserID != 7 || stub.session.TokenVersion != 2 {
			t.Fatalf("valid mark-read: %d %s", w.Code, w.Body.String())
		}
		if body != `{"ids":[]}` && !slices.Equal(stub.ids, []int64{1, 1, domain.MaxID}) {
			t.Fatal("IDs changed in delivery")
		}
	}
}

func TestNotificationHTTPListDTOAndPagination(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.FixedZone("local", 7*60*60))
	requestID := int64(8)
	stub := &notificationStub{result: domain.NotificationList{
		Items: []domain.Notification{{ID: 3, UserID: 7, RequestID: &requestID, Type: "new_message", Title: "New message", EventKey: "private-key", ReadAt: &now, CreatedAt: now}},
		Total: 10, UnreadCount: 8,
	}}
	router := notificationRouter(stub, &authStub{session: domain.Session{UserID: 7}})
	w := profileRequest(router, "GET", "/api/v1/notifications?limit=1&offset=4", "", true)
	var result struct {
		Items       []map[string]any `json:"items"`
		Total       int              `json:"total"`
		UnreadCount int              `json:"unread_count"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || stub.page != (domain.Page{Limit: 1, Offset: 4}) || stub.session.UserID != 7 || result.Total != 10 || result.UnreadCount != 8 || len(result.Items) != 1 {
		t.Fatalf("notification page: %d %s", w.Code, w.Body.String())
	}
	n := result.Items[0]
	if len(n) != 7 || n["id"] != float64(3) || n["body"] != "" || n["request_id"] != float64(8) || n["read_at"] != "2026-12-15T05:00:00Z" || n["created_at"] != "2026-12-15T05:00:00Z" {
		t.Fatalf("notification DTO leaked internal fields or changed shape: %v", n)
	}
	stub.result.Items[0].RequestID, stub.result.Items[0].ReadAt = nil, nil
	w = profileRequest(router, "GET", "/api/v1/notifications", "", true)
	if w.Code != 200 || stub.page != (domain.Page{Limit: 20}) || !strings.Contains(w.Body.String(), `"request_id":null`) || !strings.Contains(w.Body.String(), `"read_at":null`) {
		t.Fatal("nullable fields/default pagination", w.Body.String())
	}
	stub.result = domain.NotificationList{}
	w = profileRequest(router, "GET", "/api/v1/notifications", "", true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"items":[]`) || !strings.Contains(w.Body.String(), `"unread_count":0`) {
		t.Fatal("empty inbox must be an array", w.Body.String())
	}
}

func TestNotificationHTTPErrors(t *testing.T) {
	for _, endpoint := range []struct{ method, path string }{{"GET", "/api/v1/notifications"}, {"PATCH", "/api/v1/notifications/read"}} {
		for _, test := range []struct {
			err  error
			want int
		}{{domain.InvalidToken(), 401}, {domain.AccountForbidden(), 403}, {&domain.Error{Kind: domain.Forbidden, Code: "NOTIFICATION_FORBIDDEN", Message: "Forbidden."}, 403}, {errors.New("private SQL error"), 500}} {
			stub := &notificationStub{err: test.err}
			router := notificationRouter(stub, &authStub{session: domain.Session{UserID: 7}})
			w := profileRequest(router, endpoint.method, endpoint.path, `{"ids":[1]}`, true)
			if w.Code != test.want || strings.Contains(w.Body.String(), "SQL") {
				t.Fatalf("error mapping: %d %s", w.Code, w.Body.String())
			}
			// Failures in authentication must stop before inbox access.
			stub.err, stub.calls = nil, 0
			router = notificationRouter(stub, &authStub{err: test.err})
			w = profileRequest(router, endpoint.method, endpoint.path, `{"ids":[1]}`, true)
			if w.Code != test.want || stub.calls != 0 {
				t.Fatal("authentication error reached inbox")
			}
		}
	}
}
