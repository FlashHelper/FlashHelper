package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"FlashHelper/internal/config"
	httpdelivery "FlashHelper/internal/delivery/http"

	"github.com/gin-gonic/gin"
)

func TestRouterServesContractWithoutLegacyUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := httpdelivery.NewRouter(&config.Config{}, httpdelivery.NewAuthHandler(nil, time.Now), httpdelivery.NewProfileHandler(nil), httpdelivery.NewRequestHandler(nil), httpdelivery.NewLifecycleHandler(nil), httpdelivery.NewQueryHandler(nil), httpdelivery.NewChatHandler(nil), httpdelivery.NewNotificationHandler(nil), httpdelivery.NewReviewHandler(nil), httpdelivery.NewReportHandler(nil), httpdelivery.NewAccountHandler(nil), nil, nil)
	document := httptest.NewRecorder()
	router.ServeHTTP(document, httptest.NewRequest(http.MethodGet, "/api/docs/doc.json", nil))
	if document.Code != http.StatusOK {
		t.Fatalf("Swagger document returned %d", document.Code)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(document.Body.Bytes(), &spec); err != nil || len(spec.Paths) == 0 {
		t.Fatalf("invalid Swagger contract: %v", err)
	}
	for _, route := range router.Routes() {
		if route.Path == "/api/docs" || strings.HasPrefix(route.Path, "/api/docs/") || route.Path == "/health" {
			continue
		}
		segments := strings.Split(strings.TrimPrefix(route.Path, "/api/v1"), "/")
		for i, segment := range segments {
			if strings.HasPrefix(segment, ":") {
				segments[i] = "{" + strings.TrimPrefix(segment, ":") + "}"
			}
		}
		if _, exists := spec.Paths[strings.Join(segments, "/")][strings.ToLower(route.Method)]; !exists {
			t.Errorf("route outside OpenAPI contract: %s %s", route.Method, route.Path)
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/users/"},
		{http.MethodGet, "/api/users/"},
		{http.MethodGet, "/api/users/1"},
		{http.MethodPut, "/api/users/1"},
		{http.MethodDelete, "/api/users/1"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(route.method, route.path, nil))
		if response.Code != http.StatusNotFound {
			t.Errorf("legacy route %s %s returned %d", route.method, route.path, response.Code)
		}
	}
}
