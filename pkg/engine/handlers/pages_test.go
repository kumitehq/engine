package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tjblackheart/tpg/pkg/utils"
	"github.com/tjblackheart/tpg/public"
)

// App renders the drill carried by the sealed tpg-progress cookie. The seal
// is the whole point: a client that edits the cookie must not skip ahead, it
// silently falls back to the first drill of the path.
func TestAppDrillFromProgressCookie(t *testing.T) {
	if err := public.ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	h := testHandler(t)
	h.sealer = utils.NewSealer([]byte("tower"))

	cases := []struct {
		name   string
		cookie string
		code   int
		want   string
	}{
		{"no cookie renders the default drill", "", http.StatusOK, "Default Drill"},
		{"sealed cookie renders that drill", h.sealer.Seal("second"), http.StatusOK, "Second"},
		{"tampered cookie falls back to the default", "not-a-seal", http.StatusOK, "Default Drill"},
		{"well-formed seal for an unknown id 404s", h.sealer.Seal("ghost"), http.StatusNotFound, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/app", nil)
			if tc.cookie != "" {
				r.AddCookie(&http.Cookie{Name: "tpg-progress", Value: tc.cookie})
			}

			h.App(w, r)

			if w.Code != tc.code {
				t.Fatalf("App = %d, want %d (%q)", w.Code, tc.code, w.Body.String())
			}
			if tc.want != "" && !strings.Contains(w.Body.String(), tc.want) {
				t.Errorf("App body missing %q, got %q", tc.want, w.Body.String())
			}
		})
	}

	// A truncated seal must not resolve to the drill it names: that is the
	// difference between unchecked progress and a signed one.
	sealed := h.sealer.Seal("second")
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/app", nil)
	r.AddCookie(&http.Cookie{Name: "tpg-progress", Value: sealed[:len(sealed)-1]})

	h.App(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("truncated seal = %d, want 200 with the default drill", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Default Drill") {
		t.Errorf("truncated seal must fall back to the default drill, got %q", w.Body.String())
	}
}
