package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFrontendAPIStubsPreserveAuthenticationAndDisabledStates(t *testing.T) {
	mux := http.NewServeMux()
	registerFrontendAPIStubs(mux, nil, &sessions{})
	for _, test := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/v1/teacher/homework", http.StatusUnauthorized},
		{"GET", "/api/v1/teacher/students/1/settings", http.StatusUnauthorized},
		{"POST", "/api/v1/me/password", http.StatusUnauthorized},
		{"GET", "/api/v1/auth/telegram/config", http.StatusOK},
		{"POST", "/api/v1/auth/telegram", http.StatusServiceUnavailable},
		{"POST", "/api/v1/auth/password/reset/request", http.StatusServiceUnavailable},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != test.status || response.Header().Get("X-EdTech-Placeholder") != "1" {
				t.Fatalf("unexpected placeholder response: %d %s", response.Code, response.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if test.status == http.StatusOK && (body["enabled"] != false || body["bot_username"] != "") {
				t.Fatalf("Telegram must be disabled, got %v", body)
			}
			if test.status >= 400 && body["error"] == nil {
				t.Fatalf("missing error message: %v", body)
			}
		})
	}
}
