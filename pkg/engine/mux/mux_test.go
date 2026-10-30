package mux

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tjblackheart/kumite-engine/pkg/engine/handlers"
)

func TestEngineRouteTable(t *testing.T) {
	m := newMux(&handlers.Handler{})

	tests := []struct {
		name     string
		method   string
		path     string
		want     int
		location string
	}{
		{"root redirect", http.MethodGet, "/", http.StatusFound, "/app"},
		{"app asset", http.MethodGet, "/app/assets/brand/favicon.ico", http.StatusOK, ""},
		{"manifest stays private", http.MethodGet, "/app/assets/manifest.json", http.StatusNotFound, ""},
		{"old assets are gone", http.MethodGet, "/assets/brand/favicon.ico", http.StatusNotFound, ""},
		{"old session reset is gone", http.MethodPost, "/api/v1/sessions/reset", http.StatusNotFound, ""},
		{"old progress reset is gone", http.MethodPost, "/api/v1/progress/reset", http.StatusNotFound, ""},
		{"session reset", http.MethodPost, "/app/session/reset", http.StatusBadRequest, ""},
		{"progress reset", http.MethodPost, "/app/progress/reset", http.StatusBadRequest, ""},
		{"health is internal", http.MethodGet, "/_/healthz", http.StatusOK, ""},
		{"ready accepts", http.MethodGet, "/_/readyz", http.StatusOK, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tt.method, tt.path, nil)
			m.ServeHTTP(w, r)

			if w.Code != tt.want {
				t.Fatalf("%s %s = %d, want %d", tt.method, tt.path, w.Code, tt.want)
			}
			if got := w.Header().Get("Location"); got != tt.location {
				t.Errorf("%s %s location = %q, want %q", tt.method, tt.path, got, tt.location)
			}
		})
	}
}
