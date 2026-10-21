package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tjblackheart/tpg/pkg/engine/middleware"
	"github.com/tjblackheart/tpg/pkg/session"
	"github.com/tjblackheart/tpg/pkg/utils"
	"github.com/tjblackheart/tpg/ui"
)

func testHandler(t *testing.T) *Handler {
	t.Helper()
	root := t.TempDir()
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("linux/free", "a.yaml", `
first:
  title: "First"
  instructions: "do a"
  hints: ["hint one", "hint two"]
  required_commands: ["cd"]
  checks: [{run: [ls]}]
  order: 1
second:
  title: "Second"
  instructions: "do b"
  hints: []
  checks: [{run: [ls]}]
  order: 2
linux-1:
  title: "Default Drill"
  instructions: "do the default drill"
  hints: []
  checks: [{run: [ls]}]
  order: 3
`)

	write("docker/free", "b.yaml", `
run:
  title: "Run"
  instructions: "do c"
  checks: [{run: [ls]}]
  order: 1
`)

	s, err := loadScenarios(root)
	if err != nil {
		t.Fatalf("loadScenarios: %v", err)
	}

	// real manager, no containers: Lookup misses cleanly, no docker touched
	return &Handler{
		manager:   session.NewManager(1),
		scenarios: s,
		sealer:    utils.NewSealer([]byte("tower")),
	}
}

func TestLoadScenariosEmptyRoot(t *testing.T) {
	root := t.TempDir()

	_, err := loadScenarios(root)
	if err == nil {
		t.Fatal("loadScenarios(empty) = nil error, want error")
	}
	for _, want := range []string{"no scenarios under", "docs/AUTHORING.md"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
}

func TestLoadScenariosMissingRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")

	_, err := loadScenarios(root)
	if err == nil {
		t.Fatal("loadScenarios(missing) = nil error, want error")
	}
	if !strings.Contains(err.Error(), "no scenarios under") {
		t.Errorf("error = %q, want the no-scenarios message", err)
	}
}

func TestGetHintPartial(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	request := func(n, progress string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/app/hints/"+n, nil)
		r.SetPathValue("n", n)
		if progress != "" {
			r.AddCookie(&http.Cookie{Name: "tpg-progress", Value: h.sealer.Seal(progress)})
		}
		h.GetHintPartial(w, r)
		return w
	}

	// valid hint renders an <li> fragment as html
	w := request("1", "first")
	body := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("hint fragment = %d, want 200", w.Code)
	}
	for _, want := range []string{"<li>", "hint one", "</li>"} {
		if !strings.Contains(body, want) {
			t.Errorf("hint fragment missing %q: %s", want, body)
		}
	}

	// OOB continuation: mid-list fragment advances button + counter
	for _, want := range []string{
		`hx-get="/app/hints/2"`,
		`hx-swap-oob="true"`,
		`Hints: 1/2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("hint fragment missing continuation %q: %s", want, body)
		}
	}
	if strings.Contains(body, "disabled") {
		t.Errorf("hint fragment 1/2 must stay enabled: %s", body)
	}

	// last hint disables the button instead of advancing
	w = request("2", "first")
	body = w.Body.String()
	if w.Code != 200 {
		t.Fatalf("last hint fragment = %d, want 200", w.Code)
	}
	for _, want := range []string{"disabled", "No more hints", `Hints: 2/2`} {
		if !strings.Contains(body, want) {
			t.Errorf("last hint fragment missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "hx-get=") {
		t.Errorf("last hint fragment must not advance: %s", body)
	}

	// the cookie picks the drill: past the end, a drill without hints, and
	// the no-cookie default (linux-1, which has none) all 404
	for _, tc := range []struct{ n, progress string }{
		{"3", "first"},
		{"1", "second"},
		{"1", ""},
	} {
		if w := request(tc.n, tc.progress); w.Code != 404 {
			t.Errorf("hint %s progress=%q = %d, want 404", tc.n, tc.progress, w.Code)
		}
	}
}

func TestCheckTaskPartial(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	cases := []struct {
		progress, token string
		code            int
	}{
		{"", "!!!", 400}, // malformed token
		{"", "", 400},    // absent token
		{"", "abcdef0123456789abcdef0123456789", 404},        // well-formed, no session/container
		{"missing", "abcdef0123456789abcdef0123456789", 404}, // cookie names an unknown drill
	}

	for _, tc := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/app/check", nil)
		if tc.progress != "" {
			r.AddCookie(&http.Cookie{Name: "tpg-progress", Value: h.sealer.Seal(tc.progress)})
		}
		// In production middleware.SessionID lifts ?token= into the request
		// context; this exercises the handler direct, so stub it here.
		r = r.WithContext(context.WithValue(r.Context(), middleware.Key("sessionID"), tc.token))
		h.CheckTaskPartial(w, r)

		if w.Code != tc.code {
			t.Errorf("check progress=%q token=%q = %d, want %d", tc.progress, tc.token, w.Code, tc.code)
		}
		if ct := w.Header().Get("content-type"); ct == "text/html" {
			t.Errorf("check progress=%q token=%q must not render HTML on error", tc.progress, tc.token)
		}
	}
}

func TestResetProgress(t *testing.T) {
	h := testHandler(t)
	sealer := utils.NewSealer([]byte("tower"))
	h.sealer = sealer

	sealed := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		for _, c := range w.Result().Cookies() {
			if c.Name != "tpg-progress" {
				continue
			}
			id, ok := sealer.Unseal(c.Value)
			if !ok {
				t.Fatalf("response cookie is not a valid seal: %q", c.Value)
			}
			return id
		}
		t.Fatal("response carried no tpg-progress cookie")
		return ""
	}

	// On "second" (linux, order 2): reset must seal the linux head ("first").
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/v1/progress/reset", strings.NewReader(`{"token":"abcdef0123456789abcdef0123456789"}`))
	r.AddCookie(&http.Cookie{Name: "tpg-progress", Value: sealer.Seal("second")})
	h.ResetProgress(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("reset progress = %d, want 204 (%s)", w.Code, w.Body.String())
	}
	if got := sealed(w); got != "first" {
		t.Errorf("reset progress sealed %q, want %q (path head)", got, "first")
	}

	// No cookie (default drill) still rewinds the default track's head.
	w = httptest.NewRecorder()
	r = httptest.NewRequest("POST", "/api/v1/progress/reset", strings.NewReader(`{"token":"abcdef0123456789abcdef0123456789"}`))
	h.ResetProgress(w, r)

	if got := sealed(w); got != "first" {
		t.Errorf("reset progress without cookie sealed %q, want %q", got, "first")
	}

	// A malformed token is refused before touching anything.
	w = httptest.NewRecorder()
	r = httptest.NewRequest("POST", "/api/v1/progress/reset", strings.NewReader(`{"token":"!!!"}`))
	h.ResetProgress(w, r)

	if w.Code != http.StatusBadRequest {
		t.Errorf("reset progress bad token = %d, want 400", w.Code)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Error("reset progress with a bad token must not set a cookie")
	}
}

// Jump is dev-only: it reseals the progress cookie toward the chosen drill
// and abandons the session, so the reload seeds the target from scratch.
func TestJump(t *testing.T) {
	h := testHandler(t)
	const token = "abcdef0123456789abcdef0123456789"

	jump := func(token, to string) *httptest.ResponseRecorder {
		t.Helper()
		form := url.Values{"token": {token}, "to": {to}}
		r := httptest.NewRequest(http.MethodPost, "/app/jump", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		middleware.SessionID(http.HandlerFunc(h.Jump)).ServeHTTP(w, r)
		return w
	}

	w := jump(token, "second")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("jump = %d, want 303", w.Code)
	}
	if got := w.Header().Get("Location"); got != "/app" {
		t.Errorf("jump location = %q, want /app", got)
	}

	var sealed string
	for _, c := range w.Result().Cookies() {
		if c.Name == "tpg-progress" {
			sealed = c.Value
		}
	}
	if id, ok := h.sealer.Unseal(sealed); !ok || id != "second" {
		t.Errorf("jump sealed %q (ok=%t), want second", id, ok)
	}

	for _, tc := range []struct {
		name, token, to string
		code            int
	}{
		{"invalid token", "nope", "second", http.StatusBadRequest},
		{"empty target", token, "", http.StatusBadRequest},
		{"unknown target", token, "ghost", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := jump(tc.token, tc.to)
			if w.Code != tc.code {
				t.Errorf("jump = %d, want %d", w.Code, tc.code)
			}
			if len(w.Result().Cookies()) != 0 {
				t.Error("rejected jump must not set a cookie")
			}
		})
	}
}

// App renders the drill carried by the sealed tpg-progress cookie. The seal
// is the whole point: a client that edits the cookie must not skip ahead, it
// silently falls back to the first drill of the path.
func TestAppDrillFromProgressCookie(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	h := testHandler(t)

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
