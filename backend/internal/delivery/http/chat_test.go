package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
)

type chatStub struct {
	calls     int
	text, key string
	page      domain.Page
	err       error
	result    domain.MessageList
}

func (s *chatStub) List(_ context.Context, _ domain.Session, _ int64, page domain.Page) (domain.MessageList, error) {
	s.calls++
	s.page = page
	return s.result, s.err
}
func (s *chatStub) Send(_ context.Context, session domain.Session, id int64, key, text string) (domain.Message, error) {
	s.calls++
	s.key, s.text = key, text
	return domain.Message{ID: 7, RequestID: id, SenderID: session.UserID, Sender: domain.PublicUser{ID: session.UserID, DisplayName: "Chosen nickname"}, AssignmentID: 8, Text: text, InputHash: "private hash", CreatedAt: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)}, s.err
}

func chatPost(router http.Handler, path, body string, keys ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer access")
	for _, key := range keys {
		r.Header.Add("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestChatHTTPValidationAndMessageDTO(t *testing.T) {
	stub := &chatStub{}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1}}, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(stub), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	path := "/api/v1/requests/123/messages"
	key := "message-key-000001"
	for _, method := range []string{"GET", "POST"} {
		if w := profileRequest(router, method, path, `{"text":"hello"}`, false); w.Code != 401 {
			t.Fatal("anonymous chat allowed")
		}
	}
	for _, query := range []string{"limit=0", "limit=101", "offset=-1", "limit=1&limit=2", "assignment_id=1", "sender_id=1", "limit=%zz"} {
		if w := profileRequest(router, "GET", path+"?"+query, "", true); w.Code != 400 {
			t.Fatal("invalid chat query reached service")
		}
	}
	for _, body := range []string{`{}`, `null`, `{"text":null}`, `{"text":1}`, `{"text":" "}`, `{"text":"bad\u0000text"}`, `{"Text":"hello"}`, `{"text":"a","text":"b"}`, `{"text":"hello","sender_id":9}`, `{"text":"hello","assignment_id":9}`, `{"text":"hello","created_at":"forged"}`} {
		if w := chatPost(router, path, body, key); w.Code != 400 {
			t.Fatalf("accepted invalid chat body %s: %d", body, w.Code)
		}
	}
	for _, keys := range [][]string{nil, {"short"}, {key, key}, {"message key with spaces"}} {
		if w := chatPost(router, path, `{"text":"hello"}`, keys...); w.Code != 400 {
			t.Fatal("invalid message key accepted")
		}
	}
	if stub.calls != 0 {
		t.Fatal("invalid chat input reached service")
	}
	w := chatPost(router, path, `{ "text": "  hello\r\n  " }`, key)
	var message map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &message); err != nil {
		t.Fatal(err)
	}
	if w.Code != 201 || stub.text != "  hello\r\n  " || len(message) != 5 || message["request_id"] != float64(123) || message["created_at"] != "2026-12-14T10:00:00Z" {
		t.Fatalf("message text/DTO shape: %d %s", w.Code, w.Body.String())
	}
	sender := message["sender"].(map[string]any)
	if len(sender) != 5 || sender["display_name"] != "Chosen nickname" {
		t.Fatal("sender did not use PublicUser")
	}
	for _, field := range []string{"assignment_id", "sender_id", "input_hash", "client_key", "email", "real_name"} {
		if _, ok := message[field]; ok {
			t.Fatalf("internal field %s exposed", field)
		}
	}
	w = profileRequest(router, "GET", path, "", true)
	if w.Code != 200 || w.Body.String() != `{"items":[],"total":0}` || stub.page.Limit != 20 {
		t.Fatal("empty message list/default pagination incorrect", w.Body.String())
	}
	stub.result.Total = 9
	w = profileRequest(router, "GET", path+"?offset=100", "", true)
	if !strings.Contains(w.Body.String(), `"total":9`) {
		t.Fatal("empty page lost authorized total")
	}
	for _, test := range []struct {
		err    error
		status int
	}{{domain.ParticipantForbidden(), 403}, {domain.RequestNotFound(), 404}, {&domain.Error{Kind: domain.Conflict, Code: "CHAT_EXPIRED", Message: "Expired."}, 409}, {errors.New("private message/SQL/password"), 500}} {
		stub.err = test.err
		w = chatPost(router, path, `{"text":"hello"}`, key)
		if w.Code != test.status || strings.Contains(w.Body.String(), "password") {
			t.Fatalf("chat error response: %d %s", w.Code, w.Body.String())
		}
	}
}
