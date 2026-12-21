package http

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	"FlashHelper/internal/domain"
)

type accountStub struct {
	calls   int
	session domain.Session
	token   string
	err     error
}

func (s *accountStub) Delete(_ context.Context, session domain.Session, token string) error {
	s.calls++
	s.session, s.token = session, token
	return s.err
}
func TestAccountDeletionHTTPValidationAndStatus(t *testing.T) {
	s := &accountStub{}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1, TokenVersion: 2}}, time.Now), NewProfileHandler(nil), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(s), nil, nil)
	if w := profileRequest(router, "DELETE", "/api/v1/me", `{"id_token":"fresh"}`, false); w.Code != 401 {
		t.Fatal("anonymous deletion")
	}
	for _, body := range []string{`{}`, `null`, `[]`, `{"id_token":null}`, `{"id_token":5}`, `{"id_token":" "}`, `{"Id_token":"fresh"}`, `{"id_token":"a","id_token":"b"}`, `{"id_token":"a","user_id":2}`, `{"id_token":"a","confirm":true}`} {
		if w := profileRequest(router, "DELETE", "/api/v1/me", body, true); w.Code != 400 {
			t.Fatal("invalid body accepted", body, w.Code)
		}
	}
	if w := profileRequest(router, "DELETE", "/api/v1/me?user_id=2", `{"id_token":"a"}`, true); w.Code != 400 || s.calls != 0 {
		t.Fatal("query reached deletion service")
	}
	if w := profileRequest(router, "DELETE", "/api/v1/me", `{"id_token":"fresh-proof"}`, true); w.Code != 204 || w.Body.Len() != 0 || s.token != "fresh-proof" || s.session != (domain.Session{UserID: 1, TokenVersion: 2}) {
		t.Fatal("deletion success mapping", w.Code, w.Body.String())
	}
	for _, test := range []struct {
		err    error
		status int
	}{{domain.InvalidToken(), 401}, {domain.AccountForbidden(), 403}, {domain.RecentlyDeleted(), 409}, {errors.New("private SQL/token"), 500}} {
		s.err = test.err
		w := profileRequest(router, "DELETE", "/api/v1/me", `{"id_token":"fresh"}`, true)
		if w.Code != test.status || strings.Contains(w.Body.String(), "SQL") || strings.Contains(w.Body.String(), "fresh") {
			t.Fatal("deletion error leak", w.Code, w.Body.String())
		}
	}
	view := publicUserView(domain.PublicUser{ID: 1, DisplayName: "Stale private name", Deleted: true})
	if view.IsVerified || view.DisplayName != "Tài khoản đã xóa" {
		t.Fatal("deleted public identity leaked")
	}
}
