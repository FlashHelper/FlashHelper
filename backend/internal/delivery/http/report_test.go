package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
)

type reportStub struct {
	calls   int
	input   domain.ReportInput
	session domain.Session
	page    domain.Page
	result  domain.ReportList
	err     error
}

func (s *reportStub) List(_ context.Context, session domain.Session, _ int64, page domain.Page) (domain.ReportList, error) {
	s.calls++
	s.session, s.page = session, page
	return s.result, s.err
}
func (s *reportStub) Create(_ context.Context, session domain.Session, id int64, _ string, input domain.ReportInput) (domain.Report, error) {
	s.calls++
	s.session, s.input = session, input
	a := int64(8)
	return domain.Report{ID: 7, RequestID: id, ReporterID: session.UserID, AssignmentID: &a, Input: input, InputHash: "private hash", Status: "open", BlocksSettlement: true, CreatedAt: time.Date(2026, 12, 15, 5, 0, 0, 0, time.UTC)}, s.err
}
func reportRouter(s *reportStub) http.Handler {
	return NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1, TokenVersion: 2}}, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(s), NewAccountHandler(nil), nil, nil)
}
func TestReportHTTPStrictInputDTOAndErrors(t *testing.T) {
	s := &reportStub{}
	router := reportRouter(s)
	path := "/api/v1/requests/123/reports"
	key := "report-key-000001"
	for _, method := range []string{"GET", "POST"} {
		if w := profileRequest(router, method, path, `{}`, false); w.Code != 401 {
			t.Fatal("anonymous report access")
		}
		for _, bad := range []string{"/api/v1/requests/0/reports", path + "?reporter_id=9", path + "?limit=0", path + "?limit=1&limit=2"} {
			if w := profileRequest(router, method, bad, `{}`, true); w.Code != 400 {
				t.Fatal("invalid ID/query", w.Code)
			}
		}
	}
	for _, body := range []string{`{}`, `null`, `[]`, `{"reason":"why"}`, `{"reason":null,"reason_code":"other"}`, `{"reason":"why","reason_code":null}`,
		`{"reason":" ","reason_code":"other"}`, `{"reason":"why","reason_code":"bad"}`, `{"reason":"bad\u0000text","reason_code":"other"}`,
		`{"reason":"why","reason_code":"other","message_ids":null}`, `{"reason":"why","reason_code":"other","message_ids":[null]}`,
		`{"reason":"why","reason_code":"other","message_ids":[1,1]}`, `{"reason":"why","reason_code":"other","message_ids":[0]}`,
		`{"reason":"why","reason_code":"other","message_ids":[9007199254740992]}`, `{"reason":"why","reason_code":"other","reporter_id":2}`,
		`{"reason":"why","reason_code":"other","assignment_id":8}`, `{"reason":"why","reason_code":"other","blocks_settlement":true}`,
		`{"reason":"why","reason_code":"other","evidence_snapshot":{}}`, `{"reason":"why","reason":"changed","reason_code":"other"}`,
		`{"reason":"` + string([]byte{0xff}) + `","reason_code":"other"}`, `{"reason":"` + strings.Repeat("ế", 1001) + `","reason_code":"other"}`} {
		if w := reviewPost(router, path, body, key); w.Code != 400 {
			t.Fatalf("invalid body accepted: %s %d", body, w.Code)
		}
	}
	for _, keys := range [][]string{nil, {"short"}, {key, key}} {
		if w := reviewPost(router, path, `{"reason":"why","reason_code":"other"}`, keys...); w.Code != 400 {
			t.Fatal("invalid key accepted")
		}
	}
	if s.calls != 0 {
		t.Fatal("invalid input reached service")
	}
	w := reviewPost(router, path, `{"reason":" To\u0300a\r\nH2 ","reason_code":"other","message_ids":[2,1]}`, key)
	var v map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if w.Code != 201 || len(v) != 8 || v["created_at"] != "2026-12-15T05:00:00Z" || v["resolved_at"] != nil || v["resolution"] != nil || s.input.Reason != "Tòa\nH2" || s.input.MessageIDs[0] != 1 || s.session.TokenVersion != 2 {
		t.Fatal("report DTO/input", w.Code, v)
	}
	w = profileRequest(router, "GET", path, "", true)
	if w.Code != 200 || w.Body.String() != `{"items":[],"total":0}` || s.page != (domain.Page{Limit: 20}) {
		t.Fatal("empty report list", w.Body.String())
	}
	s.result = domain.ReportList{Items: []domain.Report{{ID: 1, RequestID: 123, ReporterID: 1, Input: domain.ReportInput{Reason: "Own report", ReasonCode: "other"}, Status: "open"}}, Total: 7}
	w = profileRequest(router, "GET", path+"?limit=1&offset=3", "", true)
	if w.Code != 200 || s.page != (domain.Page{Limit: 1, Offset: 3}) || !strings.Contains(w.Body.String(), `"total":7`) || strings.Contains(w.Body.String(), "reporter_id") {
		t.Fatal("report list page/DTO", w.Body.String())
	}
	for _, test := range []struct {
		err    error
		status int
	}{{domain.InvalidToken(), 401}, {domain.ParticipantForbidden(), 403}, {domain.RequestNotFound(), 404}, {domain.LifecycleConflict(), 409}, {errors.New("private SQL/evidence"), 500}} {
		s.err = test.err
		for _, method := range []string{"GET", "POST"} {
			var code int
			var body string
			if method == "GET" {
				w := profileRequest(router, method, path, "", true)
				code, body = w.Code, w.Body.String()
			} else {
				w := reviewPost(router, path, `{"reason":"why","reason_code":"other"}`, key)
				code, body = w.Code, w.Body.String()
			}
			if code != test.status || strings.Contains(body, "SQL") || strings.Contains(body, "evidence") {
				t.Fatal("error mapping/privacy", code, body)
			}
		}
	}
}
