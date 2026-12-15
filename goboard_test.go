package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	goboardbackend "github.com/dguihal/goboard/internal/backend"
	"go.etcd.io/bbolt"
)

func performFormRequest(router http.Handler, path string, values url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		req.AddCookie(cookie)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	return response
}

func TestFunctionalUserPostFlow(t *testing.T) {
	db, err := bbolt.Open(filepath.Join(t.TempDir(), "functional.db"), 0600, nil)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	router := setupRouter(db, &Config{
		BackendTimeZone: "UTC",
		MaxHistorySize:  10,
		CookieDuration:  30,
		AdminToken:      "test-admin-token",
	})

	credentials := url.Values{
		"login":    {"alice"},
		"password": {"secret"},
	}
	registerResponse := performFormRequest(router, "/user/add", credentials, nil)
	if registerResponse.Code != http.StatusCreated {
		t.Fatalf("register: got %d: %s", registerResponse.Code, registerResponse.Body.String())
	}

	var session *http.Cookie
	for _, cookie := range registerResponse.Result().Cookies() {
		if cookie.Name == "goboard_id" {
			session = &http.Cookie{Name: cookie.Name, Value: cookie.Value}
			break
		}
	}
	if session == nil {
		t.Fatal("register: session cookie is missing")
	}

	whoamiRequest := httptest.NewRequest(http.MethodGet, "/user/whoami", nil)
	whoamiRequest.AddCookie(session)
	whoamiResponse := httptest.NewRecorder()
	router.ServeHTTP(whoamiResponse, whoamiRequest)
	if whoamiResponse.Code != http.StatusOK {
		t.Fatalf("whoami: got %d: %s", whoamiResponse.Code, whoamiResponse.Body.String())
	}

	postResponse := performFormRequest(router, "/post", url.Values{"message": {"hello"}}, session)
	if postResponse.Code != http.StatusNoContent {
		t.Fatalf("post: got %d: %s", postResponse.Code, postResponse.Body.String())
	}

	backendRequest := httptest.NewRequest(http.MethodGet, "/backend/json", nil)
	backendResponse := httptest.NewRecorder()
	router.ServeHTTP(backendResponse, backendRequest)
	if backendResponse.Code != http.StatusOK {
		t.Fatalf("backend: got %d: %s", backendResponse.Code, backendResponse.Body.String())
	}

	var board goboardbackend.Board
	if err := json.Unmarshal(backendResponse.Body.Bytes(), &board); err != nil {
		t.Fatalf("decode backend: %v", err)
	}
	if len(board.Posts) != 1 {
		t.Fatalf("expected one post, got %d", len(board.Posts))
	}
	if board.Posts[0].Login != "alice" || board.Posts[0].Message != "hello" {
		t.Errorf("unexpected post: %+v", board.Posts[0])
	}
}
