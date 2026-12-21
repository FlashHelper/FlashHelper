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

type reviewStub struct {
	calls     int
	session   domain.Session
	requestID int64
	key       string
	input     domain.ReviewInput
	result    domain.ReviewList
	err       error
}

func (s *reviewStub) List(_ context.Context, session domain.Session, id int64) (domain.ReviewList, error) {
	s.calls++
	s.session, s.requestID = session, id
	return s.result, s.err
}

func (s *reviewStub) Create(_ context.Context, session domain.Session, id int64, key string, input domain.ReviewInput) (domain.Review, error) {
	s.calls++
	s.session, s.requestID, s.key, s.input = session, id, key, input
	return domain.Review{ID: 7, RequestID: id, AssignmentID: 8, ReviewerID: session.UserID, RevieweeID: 2,
		Reviewer: domain.PublicUser{ID: session.UserID, DisplayName: "Reviewer nickname"}, Reviewee: domain.PublicUser{ID: 2, DisplayName: "Helper nickname"},
		Input: input, InputHash: "private hash", CreatedAt: time.Date(2026, 12, 15, 12, 0, 0, 0, time.FixedZone("local", 7*60*60))}, s.err
}

func reviewRouter(stub *reviewStub, auth *authStub) http.Handler {
	return NewRouter(&config.Config{}, NewAuthHandler(auth, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(stub), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
}

func reviewPost(router http.Handler, path, body string, keys ...string) *httptest.ResponseRecorder {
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

func TestReviewHTTPValidationAndAuthentication(t *testing.T) {
	stub := &reviewStub{}
	router := reviewRouter(stub, &authStub{session: domain.Session{UserID: 1}})
	path, key := "/api/v1/requests/123/reviews", "review-key-000001"
	for _, method := range []string{"GET", "POST"} {
		if w := profileRequest(router, method, path, `{"rating":5}`, false); w.Code != 401 {
			t.Fatal("anonymous review access allowed")
		}
		for _, id := range []string{"0", "-1", "abc", "9007199254740992"} {
			if w := profileRequest(router, method, "/api/v1/requests/"+id+"/reviews", `{"rating":5}`, true); w.Code != 400 {
				t.Fatalf("invalid ID %s returned %d", id, w.Code)
			}
		}
		for _, query := range []string{"limit=1", "offset=0", "reviewer_id=1", "assignment_id=1", "a=1&a=2", "a=", "a=%zz"} {
			if w := profileRequest(router, method, path+"?"+query, `{"rating":5}`, true); w.Code != 400 {
				t.Fatalf("unexpected query %s returned %d", query, w.Code)
			}
		}
	}
	for _, body := range []string{`{}`, `null`, `[]`, `{"rating":null}`, `{"rating":"5"}`, `{"rating":1.5}`, `{"rating":0}`, `{"rating":6}`,
		`{"Rating":5}`, `{"rating":5,"feedback_text":null}`, `{"rating":5,"feedback_text":1}`, `{"rating":5,"feedback_text":"bad\u0000text"}`,
		`{"rating":4,"rating":5}`, `{"rating":5,"feedback_text":"a","feedback_text":"b"}`, `{"rating":5} {}`,
		`{"rating":5,"reviewer_id":1}`, `{"rating":5,"reviewee_id":2}`, `{"rating":5,"assignment_id":8}`, `{"rating":5,"created_at":"forged"}`,
		`{"rating":5,"feedback_text":"` + strings.Repeat("ế", 1001) + `"}`,
		`{"rating":5,"feedback_text":"` + string([]byte{0xff}) + `"}`} {
		if w := reviewPost(router, path, body, key); w.Code != 400 {
			t.Fatalf("invalid body %q returned %d", body, w.Code)
		}
	}
	for _, keys := range [][]string{nil, {"short"}, {key, key}, {"review key with spaces"}, {strings.Repeat("a", 65)}} {
		if w := reviewPost(router, path, `{"rating":5}`, keys...); w.Code != 400 {
			t.Fatal("invalid review key accepted")
		}
	}
	r := httptest.NewRequest("POST", path, strings.NewReader(`{"rating":5}`))
	r.Header.Set("Authorization", "Bearer access")
	r.Header.Set("Idempotency-Key", key)
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 400 || stub.calls != 0 {
		t.Fatal("invalid input reached review service")
	}
}

func TestReviewHTTPCreateCanonicalInputAndDTO(t *testing.T) {
	stub := &reviewStub{}
	router := reviewRouter(stub, &authStub{session: domain.Session{UserID: 1, TokenVersion: 3}})
	path, key := "/api/v1/requests/123/reviews", "review-key-000001"
	w := reviewPost(router, path, `{"rating":5,"feedback_text":"  To\u0300a H2\r\n Cảm  ơn  "}`, key)
	var result map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 201 || stub.input.FeedbackText != "Tòa H2\n Cảm  ơn" || stub.input.Rating != 5 || stub.key != key || stub.requestID != 123 || stub.session != (domain.Session{UserID: 1, TokenVersion: 3}) {
		t.Fatalf("create input/session: %d %s", w.Code, w.Body.String())
	}
	if len(result) != 7 || result["request_id"] != float64(123) || result["created_at"] != "2026-12-15T05:00:00Z" || result["feedback_text"] != stub.input.FeedbackText {
		t.Fatalf("review response leaked internal fields or changed shape: %v", result)
	}
	for _, name := range []string{"reviewer", "reviewee"} {
		user := result[name].(map[string]any)
		if len(user) != 5 || user["display_name"] == "" || user["rating_average"] != nil || user["rating_count"] != float64(0) {
			t.Fatalf("review participant did not use PublicUser: %v", user)
		}
	}
	for _, body := range []string{`{"rating":1}`, `{"rating":1,"feedback_text":""}`, `{"rating":1,"feedback_text":" \t\r\n "}`} {
		if w := reviewPost(router, path, body, key); w.Code != 201 || stub.input.FeedbackText != "" {
			t.Fatal("optional/empty feedback default incorrect", w.Code)
		}
	}
}

func TestReviewHTTPListAndErrors(t *testing.T) {
	stub := &reviewStub{}
	auth := &authStub{session: domain.Session{UserID: 1}}
	router := reviewRouter(stub, auth)
	path := "/api/v1/requests/123/reviews"
	w := profileRequest(router, "GET", path, "", true)
	if w.Code != 200 || w.Body.String() != `{"items":[],"total":0}` {
		t.Fatalf("empty review list: %d %s", w.Code, w.Body.String())
	}
	v, _ := stub.Create(context.Background(), domain.Session{UserID: 1}, 123, "review-key-000001", domain.ReviewInput{Rating: 5, FeedbackText: "Private feedback"})
	stub.result = domain.ReviewList{Items: []domain.Review{v}, Total: 1}
	w = profileRequest(router, "GET", path, "", true)
	var result struct {
		Items []reviewResponse `json:"items"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || result.Total != 1 || len(result.Items) != 1 || result.Items[0].FeedbackText != "Private feedback" {
		t.Fatalf("review list mapping: %d %s %v", w.Code, w.Body.String(), err)
	}
	for _, method := range []string{"GET", "POST"} {
		for _, test := range []struct {
			err  error
			want int
		}{{domain.InvalidProfile("Invalid input."), 400}, {domain.InvalidToken(), 401}, {domain.ParticipantForbidden(), 403},
			{domain.RequestNotFound(), 404}, {domain.LifecycleConflict(), 409}, {errors.New("private SQL failure"), 500}} {
			stub.err = test.err
			var w *httptest.ResponseRecorder
			if method == "POST" {
				w = reviewPost(router, path, `{"rating":5}`, "review-key-000001")
			} else {
				w = profileRequest(router, method, path, "", true)
			}
			if w.Code != test.want || strings.Contains(w.Body.String(), "SQL") || strings.Contains(w.Body.String(), "feedback_text") {
				t.Fatalf("error mapping/leak: %d %s", w.Code, w.Body.String())
			}
		}
		for _, err := range []error{domain.InvalidToken(), domain.AccountForbidden(), errors.New("authentication DB failed")} {
			auth.err = err
			before := stub.calls
			w := profileRequest(router, method, path, `{"rating":5}`, true)
			if (w.Code != 401 && w.Code != 403 && w.Code != 500) || stub.calls != before {
				t.Fatal("authentication failure reached review service")
			}
		}
		auth.err = nil
	}
}
