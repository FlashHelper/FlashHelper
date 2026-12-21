package http

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
)

type queryStub struct {
	filter   domain.RequestFilter
	page     domain.Page
	calls    int
	err      error
	list     domain.RequestList
	wallet   domain.PointsWallet
	contacts domain.ContactList
}

func (s *queryStub) Detail(context.Context, domain.Session, int64) (domain.HelpRequest, error) {
	s.calls++
	return domain.HelpRequest{ID: 1, Status: "open"}, s.err
}
func (s *queryStub) List(_ context.Context, _ domain.Session, f domain.RequestFilter) (domain.RequestList, error) {
	s.calls++
	s.filter = f
	return s.list, s.err
}
func (s *queryStub) Wallet(_ context.Context, _ domain.Session, p domain.Page) (domain.PointsWallet, error) {
	s.calls++
	s.page = p
	return s.wallet, s.err
}
func (s *queryStub) Contacts(_ context.Context, _ domain.Session, p domain.Page) (domain.ContactList, error) {
	s.calls++
	s.page = p
	return s.contacts, s.err
}

func TestQueryHTTPValidationAndDefaults(t *testing.T) {
	stub := &queryStub{}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1}}, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(stub), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	for _, path := range []string{"/api/v1/requests?campus=donghoa&location_id=10", "/api/v1/requests/1", "/api/v1/me/points", "/api/v1/me/contacts"} {
		if w := profileRequest(router, "GET", path, "", false); w.Code != 401 {
			t.Fatal("anonymous read permitted")
		}
	}
	for _, query := range []string{"", "scope=nearby", "scope=unknown", "campus=di_an&location_id=10", "campus=donghoa&location_id=0", "campus=donghoa&location_id=1.5",
		"campus=donghoa&location_id=10&status=completed", "scope=requested&location_id=10", "scope=requested&category=all", "scope=helped&status=bogus",
		"scope=requested&limit=0", "scope=requested&limit=101", "scope=requested&offset=-1", "scope=requested&scope=helped", "scope=requested&latitude=10", "scope=", "scope=requested&status=", "scope=requested&limit=1&limit=2", "scope=requested&category=%zz"} {
		if w := profileRequest(router, "GET", "/api/v1/requests?"+query, "", true); w.Code != 400 {
			t.Fatalf("bad request filter accepted: %s: %d", query, w.Code)
		}
	}
	for _, path := range []string{"/api/v1/me/points?offset=-1", "/api/v1/me/points?scope=requested", "/api/v1/me/contacts?limit=0", "/api/v1/me/contacts?limit=1&limit=2", "/api/v1/requests/0", "/api/v1/requests/9007199254740992", "/api/v1/requests/1?private=true"} {
		if w := profileRequest(router, "GET", path, "", true); w.Code != 400 {
			t.Fatalf("invalid query accepted: %s", path)
		}
	}
	if stub.calls != 0 {
		t.Fatal("invalid query reached use case")
	}
	w := profileRequest(router, "GET", "/api/v1/requests?campus=donghoa&location_id=10", "", true)
	if w.Code != 200 || stub.filter.Scope != "nearby" || stub.filter.Page.Limit != 20 || stub.filter.LocationID != 10 || w.Body.String() != `{"items":[],"total":0}` {
		t.Fatal("nearby defaults/empty array incorrect", w.Body.String())
	}
	stub.list.Total = 15
	w = profileRequest(router, "GET", "/api/v1/requests?scope=requested&status=expired&limit=1&offset=99", "", true)
	if w.Code != 200 || stub.filter.Status != "expired" || stub.filter.Page.Offset != 99 || !strings.Contains(w.Body.String(), `"total":15`) {
		t.Fatal("out-of-range page lost total")
	}
	stub.err = errors.New("SQL private password")
	w = profileRequest(router, "GET", "/api/v1/me/contacts", "", true)
	if w.Code != 500 || strings.Contains(w.Body.String(), "password") {
		t.Fatal("query error leaked private data")
	}
}

func TestQueryHTTPWalletContactsAndDistanceShape(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	distance := 0.0
	stub := &queryStub{list: domain.RequestList{Total: 1, Items: []domain.HelpRequest{{ID: 1, Status: "open", DistanceMeters: &distance}}},
		wallet:   domain.PointsWallet{Balance: 50, HelpedCount: 4, RequestedCount: 6, TotalTransactions: 20, Transactions: []domain.PointTransaction{{ID: 3, Type: "request_created", Amount: -10, Description: "Request created", CreatedAt: now}}},
		contacts: domain.ContactList{Total: 1, Items: []domain.PublicUser{{ID: 2, DisplayName: "Nickname"}}}}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1}}, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(stub), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	w := profileRequest(router, "GET", "/api/v1/requests?campus=donghoa&location_id=10", "", true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"distance_m":0`) || strings.Contains(w.Body.String(), `"notified_helper_count"`) || strings.Contains(w.Body.String(), `"meeting_details"`) {
		t.Fatal("public distance/privacy shape incorrect", w.Body.String())
	}
	w = profileRequest(router, "GET", "/api/v1/me/points?limit=1&offset=2", "", true)
	var wallet map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &wallet); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || wallet["balance"] != float64(50) || wallet["total_transactions"] != float64(20) || wallet["requested_count"] != float64(6) || wallet["helped_count"] != float64(4) || wallet["request_cost"] != float64(10) || stub.page.Offset != 2 {
		t.Fatal("wallet global fields incorrect")
	}
	entry := wallet["transactions"].([]any)[0].(map[string]any)
	if len(entry) != 6 || entry["request_id"] != nil || entry["amount"] != float64(-10) || entry["created_at"] != "2026-12-14T10:00:00Z" {
		t.Fatal("ledger null ID/amount/UTC shape incorrect")
	}
	w = profileRequest(router, "GET", "/api/v1/me/contacts", "", true)
	var contacts struct {
		Items []map[string]any
		Total int
	}
	if err := json.Unmarshal(w.Body.Bytes(), &contacts); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || contacts.Total != 1 || len(contacts.Items[0]) != 5 || contacts.Items[0]["display_name"] != "Nickname" {
		t.Fatal("contacts did not use PublicUser")
	}
	for _, field := range []string{"email", "real_name", "nickname", "home_campus", "meeting_details", "available_location_id"} {
		if _, ok := contacts.Items[0][field]; ok {
			t.Fatalf("contact exposed %s", field)
		}
	}
	stub.wallet.Transactions = nil
	w = profileRequest(router, "GET", "/api/v1/me/points?offset=99", "", true)
	if !strings.Contains(w.Body.String(), `"transactions":[]`) || !strings.Contains(w.Body.String(), `"total_transactions":20`) {
		t.Fatal("empty wallet page lost totals")
	}
}
