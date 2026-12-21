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

type profileStub struct {
	user  domain.AuthUser
	patch domain.ProfilePatch
	calls int
	err   error
	items []domain.Location
}

func (s *profileStub) Get(context.Context, domain.Session) (domain.AuthUser, error) {
	return s.user, s.err
}
func (s *profileStub) Patch(_ context.Context, _ domain.Session, p domain.ProfilePatch) (domain.AuthUser, error) {
	s.patch = p
	s.calls++
	return s.user, s.err
}
func (s *profileStub) Locations(context.Context, string, string) ([]domain.Location, error) {
	return s.items, s.err
}

func profileRequest(router http.Handler, method, path, body string, authenticated bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if authenticated {
		r.Header.Set("Authorization", "Bearer access")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}

func TestProfileHTTPPatchPresenceAndProtectedFields(t *testing.T) {
	stub := &profileStub{user: domain.AuthUser{ID: 1, Status: "active", DisplayIdentity: "nickname"}}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1}}, time.Now), NewProfileHandler(stub), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	for _, test := range []struct{ method, path string }{{"GET", "/api/v1/me"}, {"PATCH", "/api/v1/me"}, {"GET", "/api/v1/locations?campus=donghoa"}} {
		if w := profileRequest(router, test.method, test.path, `{"nickname":"Valid"}`, false); w.Code != 401 {
			t.Fatalf("anonymous profile/catalog access: %d", w.Code)
		}
	}
	for _, body := range []string{
		`{}`, `null`, `[]`, `{"nickname":null}`, `{"real_name":null}`, `{"home_campus":null}`, `{"available_to_help":null}`,
		`{"nickname":1}`, `{"nickname":"bad\u0000name"}`, `{"available_to_help":"false"}`, `{"available_location_id":1.5}`, `{"available_location_id":0}`,
		`{"nickname":" "}`, `{"home_campus":"ly_thuong_kiet"}`, `{"home_campus":"di_an"}`, `{"display_identity":"email"}`,
		`{"status":"active"}`, `{"role":"admin"}`, `{"balance":100}`, `{"point_balance":100}`, `{"is_verified":true}`,
		`{"email":"other@hcmut.edu.vn"}`, `{"latitude":10}`, `{"approximate_location":{"latitude":10,"longitude":106}}`,
		`{"location_updated_at":"2026-12-14T00:00:00Z"}`, `{"Nickname":"case"}`, `{"nickname":"Valid"} {}`,
	} {
		if w := profileRequest(router, "PATCH", "/api/v1/me", body, true); w.Code != 400 {
			t.Fatalf("accepted %s: %d %s", body, w.Code, w.Body.String())
		}
	}
	if stub.calls != 0 {
		t.Fatal("invalid request reached profile use case")
	}
	w := profileRequest(router, "PATCH", "/api/v1/me", `{"notifications_enabled":false,"available_to_help":false,"available_location_id":null}`, true)
	if w.Code != 200 || stub.patch.NotificationsEnabled == nil || *stub.patch.NotificationsEnabled ||
		!stub.patch.LocationSupplied || stub.patch.LocationID != nil || stub.patch.Nickname != nil {
		t.Fatalf("PATCH presence lost: %d %+v", w.Code, stub.patch)
	}
	w = profileRequest(router, "PATCH", "/api/v1/me", `{"nickname":"New"}`, true)
	if w.Code != 200 || stub.patch.LocationSupplied || stub.patch.AvailableToHelp != nil {
		t.Fatal("omitted fields became updates")
	}
	stub.err = errors.New("private database error token=secret")
	w = profileRequest(router, "GET", "/api/v1/me", "", true)
	if w.Code != 500 || strings.Contains(w.Body.String(), "secret") {
		t.Fatal("dependency error exposed")
	}
}

func TestProfileAndPublicDTOPrivacy(t *testing.T) {
	nickname, realName, campus := "Green Panda", "Private Real Name", domain.CampusDongHoa
	u := domain.AuthUser{ID: 1, Email: "private@hcmut.edu.vn", Nickname: &nickname, RealName: &realName, HomeCampus: &campus, DisplayIdentity: "nickname"}
	for _, identity := range []string{"nickname", "real_name"} {
		u.DisplayIdentity = identity
		data, err := json.Marshal(publicUserView(domain.PublicUser{ID: u.ID, DisplayName: u.DisplayName()}))
		if err != nil {
			t.Fatal(err)
		}
		var public map[string]any
		if err := json.Unmarshal(data, &public); err != nil {
			t.Fatal(err)
		}
		if len(public) != 5 || public["display_name"] != u.DisplayName() || public["rating_average"] != nil {
			t.Fatalf("unexpected PublicUser: %s", data)
		}
		for _, private := range []string{"email", "real_name", "nickname", "home_campus", "available_location_id", "approximate_location", "token_version"} {
			if _, ok := public[private]; ok {
				t.Fatalf("private field %s exposed", private)
			}
		}
		if strings.Contains(string(data), u.Email) || (identity == "nickname" && strings.Contains(string(data), realName)) {
			t.Fatal("unchosen identity exposed")
		}
	}
	stub := &profileStub{user: u}
	deleted := u
	deleted.Status = "deleted"
	if public := publicUserView(domain.PublicUser{ID: deleted.ID, DisplayName: u.DisplayName(), Deleted: true}); public.IsVerified || public.DisplayName != "Tài khoản đã xóa" {
		t.Fatal("deleted public profile retained verification or old identity", public)
	}
	router := NewRouter(&config.Config{}, NewAuthHandler(&authStub{session: domain.Session{UserID: 1}}, time.Now), NewProfileHandler(stub), NewRequestHandler(nil), NewLifecycleHandler(nil), NewQueryHandler(nil), NewChatHandler(nil), NewNotificationHandler(nil), NewReviewHandler(nil), NewReportHandler(nil), NewAccountHandler(nil), nil, nil)
	w := profileRequest(router, "GET", "/api/v1/me", "", true)
	var me map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || me["email"] != u.Email || me["real_name"] != realName || me["profile_completed"] != true {
		t.Fatal("own profile missing private fields")
	}
	w = profileRequest(router, "GET", "/api/v1/locations?campus=donghoa", "", true)
	if w.Code != 200 || w.Body.String() != `{"items":[]}` {
		t.Fatalf("empty catalog must be array: %s", w.Body.String())
	}
	stub.items = []domain.Location{{ID: 10, Code: "internal-code", Campus: campus, Name: "Tòa H2", Active: true, Position: domain.Point{Latitude: 10.880698, Longitude: 106.805107}}}
	w = profileRequest(router, "GET", "/api/v1/locations?campus=donghoa&q=H2", "", true)
	var response struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(response.Items) != 1 || len(response.Items[0]) != 4 || response.Items[0]["approximate_location"] == nil {
		t.Fatalf("invalid location DTO: %s", w.Body.String())
	}
	for _, query := range []string{"campus=donghoa&campus=donghoa", "campus=donghoa&q=H2&q=H3", "campus=donghoa&latitude=10", "campus=donghoa&q=%zz", "campus=donghoa&q=a;b"} {
		if w := profileRequest(router, "GET", "/api/v1/locations?"+query, "", true); w.Code != 400 {
			t.Fatal("ambiguous/unsupported catalog query accepted")
		}
	}
}
