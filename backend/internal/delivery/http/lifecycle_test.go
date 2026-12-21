package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
)

type lifecycleStub struct {
	calls  int
	action domain.RequestAction
	id     int64
	err    error
}

func (s *lifecycleStub) Act(_ context.Context, session domain.Session, id int64, action domain.RequestAction) (domain.HelpRequest, error) {
	s.calls++
	s.action, s.id = action, id
	details := "Private meeting details"
	r := domain.HelpRequest{ID: id, RequesterID: 1, Status: "in_progress", Location: domain.Location{ID: 10, Campus: domain.CampusDongHoa},
		Requester: domain.PublicUser{ID: 1}, Helper: &domain.PublicUser{ID: 2}, MeetingDetails: &details, NotifiedHelperCount: 7}
	r, _ = r.ForActor(session.UserID, time.Now())
	return r, s.err
}

func TestLifecycleHTTPActionsAndErrors(t *testing.T) {
	stub := &lifecycleStub{}
	auth := &authStub{session: domain.Session{UserID: 2}}
	router := NewRouter(&config.Config{}, NewAuthHandler(auth, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(stub), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	for _, action := range []domain.RequestAction{domain.AcceptRequest, domain.WithdrawRequest, domain.MarkRequestDone, domain.CompleteRequest, domain.CancelRequest} {
		path := "/api/v1/requests/123/" + string(action)
		w := profileRequest(router, "POST", path, "", false)
		if w.Code != 401 {
			t.Fatal("anonymous lifecycle action permitted")
		}
		for _, body := range []string{`{}`, `null`, `{"helper_id":3}`, `{"amount":100}`, " "} {
			if w := profileRequest(router, "POST", path, body, true); w.Code != 400 {
				t.Fatalf("action payload accepted: %d", w.Code)
			}
		}
		for _, id := range []string{"0", "-1", "9007199254740992", "bad"} {
			if w := profileRequest(router, "POST", fmt.Sprintf("/api/v1/requests/%s/%s", id, action), "", true); w.Code != 400 {
				t.Fatal("invalid request ID accepted")
			}
		}
		before := stub.calls
		w = profileRequest(router, "POST", path, "", true)
		expected := 200
		if action == domain.WithdrawRequest {
			expected = 204
		}
		if w.Code != expected || stub.calls != before+1 || stub.action != action || stub.id != 123 {
			t.Fatalf("action dispatch: %d %s", w.Code, w.Body.String())
		}
		if expected == 204 {
			if w.Body.Len() != 0 {
				t.Fatal("withdraw returned a private response")
			}
			continue
		}
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if _, ok := body["notified_helper_count"]; ok {
			t.Fatal("requester-only notification count exposed to helper")
		}
	}
	for _, test := range []struct {
		err    error
		status int
	}{
		{domain.RequestNotFound(), 404}, {domain.ParticipantForbidden(), 403}, {domain.LifecycleConflict(), 409},
		{domain.InvalidToken(), 401}, {errors.New("private SQL/password/token"), 500},
	} {
		stub.err = test.err
		w := profileRequest(router, "POST", "/api/v1/requests/123/complete", "", true)
		if w.Code != test.status || strings.Contains(w.Body.String(), "password") {
			t.Fatalf("lifecycle error: %d %s", w.Code, w.Body.String())
		}
	}
	stub.err = nil
	auth.session.UserID = 1
	w := profileRequest(router, "POST", "/api/v1/requests/123/complete", "", true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"notified_helper_count":7`) {
		t.Fatal("requester notification count missing")
	}
}

func TestLifecycleRejectsMissingBearerBeforeService(t *testing.T) {
	stub := &lifecycleStub{}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{}, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(stub), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	r := httptest.NewRequest("POST", "/api/v1/requests/1/accept", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 401 || stub.calls != 0 {
		t.Fatal("missing bearer reached lifecycle")
	}
}
