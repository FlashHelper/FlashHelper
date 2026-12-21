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

type requestStub struct {
	input domain.CreateRequestInput
	key   string
	calls int
	err   error
}

func (s *requestStub) Create(_ context.Context, _ domain.Session, key string, input domain.CreateRequestInput) (domain.HelpRequest, error) {
	s.input, s.key = input, key
	s.calls++
	input, _ = input.Normalize()
	details := input.MeetingDetails
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	return domain.HelpRequest{ID: 1, RequesterID: 1, Input: input, Status: "open", CreatedAt: now, ExpiresAt: now.Add(30 * time.Minute),
		MeetingDetails: &details, Location: domain.Location{ID: input.LocationID, Campus: domain.CampusDongHoa, Name: "Tòa H2", Position: domain.Point{Latitude: 10.880698, Longitude: 106.805107}},
		Requester: domain.PublicUser{ID: 1, DisplayName: "Nickname"}}, s.err
}

func requestPost(router http.Handler, body string, keys ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1/requests", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer access")
	for _, key := range keys {
		r.Header.Add("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestCreateRequestHTTPValidationAndDefaults(t *testing.T) {
	stub := &requestStub{}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1}}, time.Now), NewProfileHandler(nil), NewRequestHandler(stub), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	valid := `{"title":"Borrow a calculator","location":{"location_id":10,"meeting_details":"Lobby"}}`
	key := "request-key-000001"
	for _, body := range []string{
		`{}`, `null`, `[]`, `{"title":"valid"}`, `{"title":null,"location":{"location_id":10,"meeting_details":"Lobby"}}`,
		`{"title":"valid","location":null}`, `{"title":"valid","location":{"location_id":null,"meeting_details":"Lobby"}}`,
		`{"title":"valid","location":{"location_id":10,"meeting_details":null}}`,
		strings.Replace(valid, `"location_id":10`, `"location_id":1.5`, 1), strings.Replace(valid, `"location_id":10`, `"location_id":0`, 1),
		strings.Replace(valid, `"title":`, `"Title":`, 1), strings.Replace(valid, `"title":`, `"status":"completed","title":`, 1),
		strings.Replace(valid, `"title":`, `"requester_id":9,"title":`, 1), strings.Replace(valid, `"title":`, `"reward_points":0,"title":`, 1),
		strings.Replace(valid, `"title":`, `"description":null,"title":`, 1), strings.Replace(valid, `"title":`, `"category":null,"title":`, 1),
		strings.Replace(valid, `"title":`, `"estimated_minutes":0,"title":`, 1), strings.Replace(valid, `"title":`, `"estimated_minutes":null,"title":`, 1),
		strings.Replace(valid, `"location_id":10`, `"latitude":10,"location_id":10`, 1),
		strings.Replace(valid, `"location_id":10`, `"location_id":10,"location_id":11`, 1),
		strings.Replace(valid, `"title":`, `"title":"Other","title":`, 1), valid + ` {}`,
		strings.Replace(valid, "Borrow", string([]byte{255}), 1),
	} {
		if w := requestPost(router, body, key); w.Code != 400 {
			t.Fatalf("accepted %s: %d %s", body, w.Code, w.Body.String())
		}
	}
	for _, keys := range [][]string{nil, {"short"}, {key, key}, {"request key with spaces"}, {strings.Repeat("a", 65)}} {
		if w := requestPost(router, valid, keys...); w.Code != 400 {
			t.Fatalf("invalid key headers: %d", w.Code)
		}
	}
	if stub.calls != 0 {
		t.Fatal("invalid requests reached use case")
	}
	w := requestPost(router, valid, key)
	if w.Code != 201 || stub.input.Category != "small_task" || stub.input.EstimatedMinutes != 10 || stub.input.Description != "" || stub.key != key {
		t.Fatalf("defaults/header: %d %+v", w.Code, stub.input)
	}
	first, _ := stub.input.Normalize()
	w = requestPost(router, `{ "estimated_minutes":10,"category":"small_task","description":"", "location":{"meeting_details":" Lobby ","location_id":10},"title":" Borrow a calculator "}`, key)
	second, _ := stub.input.Normalize()
	if w.Code != 201 || first.Hash() != second.Hash() {
		t.Fatal("JSON ordering/defaults/outer whitespace changed canonical input")
	}
	var resource map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resource); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"helper", "accepted_at", "helper_done_at", "completed_at", "closed_at", "disputed_from_status"} {
		if value, ok := resource[field]; !ok || value != nil {
			t.Fatalf("required nullable field %s", field)
		}
	}
	requester := resource["requester"].(map[string]any)
	if len(requester) != 5 || requester["display_name"] != "Nickname" || resource["reward_points"] != float64(10) {
		t.Fatal("invalid public projection")
	}
	for _, private := range []string{"input_hash", "client_key", "point_state", "requester_id"} {
		if _, ok := resource[private]; ok {
			t.Fatal("internal field exposed")
		}
	}
	for _, test := range []struct {
		err    error
		status int
	}{
		{&domain.Error{Kind: domain.Forbidden, Code: "PROFILE_INCOMPLETE", Message: "Incomplete."}, 403},
		{&domain.Error{Kind: domain.Conflict, Code: "ACTIVE_REQUEST_LIMIT", Message: "Limit."}, 409},
		{&domain.Error{Kind: domain.InvalidInput, Code: "ACADEMIC_CONTENT_PROHIBITED", Message: "Prohibited."}, 400},
		{errors.New("private body and database credential"), 500},
	} {
		stub.err = test.err
		w = requestPost(router, valid, key)
		if w.Code != test.status || strings.Contains(w.Body.String(), "credential") {
			t.Fatalf("error response: %s", w.Body.String())
		}
	}
	if w := profileRequest(router, "POST", "/api/v1/requests", valid, false); w.Code != 401 {
		t.Fatal("anonymous request accepted")
	}
}
