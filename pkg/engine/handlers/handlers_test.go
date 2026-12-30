package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kumitehq/engine/pkg/container"
	"github.com/kumitehq/engine/pkg/engine/middleware"
	"github.com/kumitehq/engine/pkg/env"
	"github.com/kumitehq/engine/pkg/scenario"
	"github.com/kumitehq/engine/pkg/session"
	"github.com/kumitehq/engine/pkg/utils"
	"github.com/kumitehq/engine/ui"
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
`)

	write("linux/free", "_meta.yaml", "name: Linux\ndescription: files and pipes\ndone: nice work\nnext: docker/free\n")
	write("docker/free", "_meta.yaml", "name: Docker\n")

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

	entryScenarioID, err := resolveEntryScenario(s, "")
	if err != nil {
		t.Fatalf("resolveEntryScenario: %v", err)
	}

	// real manager, no containers: Lookup misses cleanly, no docker touched
	return &Handler{
		manager:         session.NewManager(1),
		catalog:         scenario.NewCatalogFor(s),
		sealer:          utils.NewSealer([]byte("tower")),
		entryScenarioID: entryScenarioID,
		draining:        &drainState{},
	}
}

func TestRootRedirectsToApp(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)

	Handler{}.Root(w, r)

	if w.Code != http.StatusFound {
		t.Errorf("root = %d, want %d", w.Code, http.StatusFound)
	}
	if got := w.Header().Get("Location"); got != "/app" {
		t.Errorf("root location = %q, want /app", got)
	}
}

func TestCurrentScenarioIDUsesEntry(t *testing.T) {
	h := testHandler(t)
	h.entryScenarioID = "second"

	r := httptest.NewRequest(http.MethodGet, "/app", nil)
	if got := h.currentScenarioID(r); got != "second" {
		t.Errorf("currentScenarioID() = %q, want configured entry second", got)
	}

	r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: h.sealer.Seal("first")})
	if got := h.currentScenarioID(r); got != "first" {
		t.Errorf("currentScenarioID() = %q, want cookie first", got)
	}
}

func TestResolveEntryScenario(t *testing.T) {
	h := testHandler(t)

	tests := []struct {
		name       string
		configured string
		want       string
		wantErr    string
	}{
		{"unset uses lowest ID", "", "first", ""},
		{"configured scenario wins", "second", "second", ""},
		{"unknown scenario fails", "ghost", "", "KE_ENTRY_SCENARIO=\"ghost\""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveEntryScenario(h.scenarios(), tt.configured)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("resolveEntryScenario(%q) error = %v, want %q", tt.configured, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveEntryScenario(%q): %v", tt.configured, err)
			}
			if got != tt.want {
				t.Errorf("resolveEntryScenario(%q) = %q, want %q", tt.configured, got, tt.want)
			}
		})
	}
}

func TestNewFailsWithoutScenarios(t *testing.T) {
	root := t.TempDir()
	old, had := os.LookupEnv("KE_SCENARIOS_PATH")
	t.Setenv("KE_SCENARIOS_PATH", root)
	env.Setup()
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("KE_SCENARIOS_PATH", old)
		} else {
			_ = os.Unsetenv("KE_SCENARIOS_PATH")
		}
		env.Setup()
	})

	if _, err := New(); err == nil || !strings.Contains(err.Error(), "no scenarios under") {
		t.Fatalf("New() error = %v, want the no-scenarios message", err)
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
			r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: h.sealer.Seal(progress)})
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

	// the cookie picks the scenario: past the end and a scenario without hints 404
	for _, tc := range []struct{ n, progress string }{
		{"3", "first"},
		{"1", "second"},
	} {
		if w := request(tc.n, tc.progress); w.Code != 404 {
			t.Errorf("hint %s progress=%q = %d, want 404", tc.n, tc.progress, w.Code)
		}
	}

	// no cookie falls back to the lowest scenario ID, which has hints
	if w := request("1", ""); w.Code != 200 {
		t.Errorf("hint 1 without cookie = %d, want 200", w.Code)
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
		{"missing", "abcdef0123456789abcdef0123456789", 404}, // cookie names an unknown scenario
	}

	for _, tc := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/app/check", nil)
		if tc.progress != "" {
			r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: h.sealer.Seal(tc.progress)})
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

func TestSolvedHeaders(t *testing.T) {
	t.Cleanup(env.Setup)
	t.Setenv("KUMITE_SHARED_SECRET", "shared-secret-0123456789abcdef012345")
	env.Setup()

	h := testHandler(t)
	r := httptest.NewRequest(http.MethodPost, "/app/check", nil)
	r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: h.sealer.Seal("first")})
	w := httptest.NewRecorder()

	h.markSolved(w, r)

	if got := w.Header().Get(ScenarioHeader); got != "first" {
		t.Errorf("scenario = %q, want first", got)
	}
	if got, want := w.Header().Get(ScenarioSignatureHeader), signSolvedScenario(env.SharedSecret(), "first"); got != want {
		t.Errorf("signature = %q, want %q", got, want)
	}

	bare := hmac.New(sha256.New, []byte(env.SharedSecret()))
	bare.Write([]byte("first"))
	if got := w.Header().Get(ScenarioSignatureHeader); got == hex.EncodeToString(bare.Sum(nil)) {
		t.Error("signature must not match the progress-cookie MAC")
	}
}

func TestSolvedHeadersWithoutSharedSecret(t *testing.T) {
	t.Cleanup(env.Setup)
	t.Setenv("KUMITE_SHARED_SECRET", "")
	env.Setup()

	h := testHandler(t)
	r := httptest.NewRequest(http.MethodPost, "/app/check", nil)
	r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: h.sealer.Seal("first")})
	w := httptest.NewRecorder()

	h.markSolved(w, r)

	if got := w.Header().Get(ScenarioHeader); got != "" {
		t.Errorf("scenario = %q, want no header", got)
	}
	if got := w.Header().Get(ScenarioSignatureHeader); got != "" {
		t.Errorf("signature = %q, want no header", got)
	}
}

func TestVerdictShowsReferenceOnlyWhenSolved(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	render := func(data m) string {
		w := httptest.NewRecorder()
		renderPartial(w, "partials/verdict.gohtml", data)
		if w.Code != http.StatusOK {
			t.Fatalf("render verdict = %d", w.Code)
		}
		return w.Body.String()
	}

	solved := render(m{"valid": true, "reference": []string{"echo one", "echo two"}})
	for _, want := range []string{"Our reference", "echo one", "echo two"} {
		if !strings.Contains(solved, want) {
			t.Errorf("solved verdict missing %q: %s", want, solved)
		}
	}

	open := render(m{"valid": false, "reference": []string{"echo one"}, "failed": []string{"the copy source exists", "the container starts the script"}})
	if strings.Contains(open, "Our reference") || strings.Contains(open, "echo one") {
		t.Errorf("an open verdict must not reveal the reference: %s", open)
	}
	for _, want := range []string{"Still to fix", "the copy source exists", "the container starts the script"} {
		if !strings.Contains(open, want) {
			t.Errorf("open verdict missing %q: %s", want, open)
		}
	}

	hidden := render(m{"valid": true})
	if got := strings.Count(solved, `class="verdict-ref"`); got != 1 {
		t.Errorf("reference should be one code block, got %d", got)
	}

	if strings.Contains(hidden, "Our reference") {
		t.Errorf("a scenario without a reference must not render the block: %s", hidden)
	}
}

func TestAppShowsTrackMenu(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	w := httptest.NewRecorder()
	h.App(w, httptest.NewRequest(http.MethodGet, "/app", nil))

	body := w.Body.String()
	for _, want := range []string{
		`href="/app/linux/free"`,
		`href="/app/docker/free"`,
		">Linux<",
		">Docker<",
		"tasks",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("app page missing %q", want)
		}
	}
	if !strings.Contains(body, `class="active" aria-current="true"`) {
		t.Error("the current track should be marked active")
	}
}

func TestEnterRandom(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)
	scenarios := h.scenarios()
	for i := range scenarios {
		if scenarios[i].ID == "run" {
			scenarios[i].TrackListed = false
		}
	}

	pick := func() string {
		t.Helper()
		w := httptest.NewRecorder()
		h.EnterRandom(w, httptest.NewRequest(http.MethodGet, "/app/random", nil))
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/app" {
			t.Fatalf("random = %d %q, want 303 /app", w.Code, w.Header().Get("Location"))
		}
		for _, c := range w.Result().Cookies() {
			if c.Name != "kumite-progress" {
				continue
			}
			id, ok := h.sealer.Unseal(c.Value)
			if !ok {
				t.Fatalf("cookie %q is not a valid seal", c.Value)
			}
			return id
		}
		t.Fatal("random did not seal a scenario")
		return ""
	}

	// one listed candidate besides the current task
	h.entryScenarioID = "first"
	if got := pick(); got != "second" {
		t.Errorf("random from first = %q, want second", got)
	}
	h.entryScenarioID = "second"
	if got := pick(); got != "first" {
		t.Errorf("random from second = %q, want first", got)
	}

	// the only listed task is the one on screen: hand it back, do not dead-end
	scenarios = h.scenarios()
	for i := range scenarios {
		scenarios[i].TrackListed = scenarios[i].ID == "run"
	}
	h.entryScenarioID = "run"
	if got := pick(); got != "run" {
		t.Errorf("random with a single listed task = %q, want run", got)
	}
}

func TestCompletePage(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	r := httptest.NewRequest(http.MethodGet, "/app/complete", nil)
	r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: h.sealer.Seal("second")})

	w := httptest.NewRecorder()
	h.Complete(w, r)

	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("complete = %d", w.Code)
	}
	for _, want := range []string{"Track complete", "Linux", "nice work", "Continue with Docker", `href="/app/docker/free"`, `href="/app/random"`, "Back to the terminal"} {
		if !strings.Contains(body, want) {
			t.Errorf("complete page missing %q", want)
		}
	}
	if strings.Contains(body, "kumite.dev") && !strings.Contains(body, "<title>kumite.dev</title>") {
		t.Error("the page must not advertise kumite.dev while already on it")
	}

	// Mid-track the URL must bounce back instead of announcing a finish.
	r = httptest.NewRequest(http.MethodGet, "/app/complete", nil)
	r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: h.sealer.Seal("first")})
	w = httptest.NewRecorder()
	h.Complete(w, r)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/app" {
		t.Errorf("complete mid-track = %d %q, want 303 /app", w.Code, w.Header().Get("Location"))
	}
}

func TestEnterTrack(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	enter := func(trackPath, collection string) (*httptest.ResponseRecorder, string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/app/"+trackPath+"/"+collection, nil)
		r.SetPathValue("path", trackPath)
		r.SetPathValue("collection", collection)
		w := httptest.NewRecorder()
		h.EnterTrack(w, r)

		var got string
		for _, c := range w.Result().Cookies() {
			if c.Name != "kumite-progress" {
				continue
			}
			id, ok := h.sealer.Unseal(c.Value)
			if !ok {
				t.Fatalf("cookie %q is not a valid seal", c.Value)
			}
			got = id
		}
		return w, got
	}

	for _, tc := range []struct{ path, collection, want string }{
		{"linux", "free", "first"},
		{"linux", "", "first"},
		{"docker", "free", "run"},
	} {
		w, id := enter(tc.path, tc.collection)
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/app" {
			t.Errorf("%s/%s = %d %q, want 303 /app",
				tc.path, tc.collection, w.Code, w.Header().Get("Location"))
		}
		if id != tc.want {
			t.Errorf("%s/%s sealed %q, want %q", tc.path, tc.collection, id, tc.want)
		}
	}

	for _, tc := range []struct{ path, collection string }{
		{"nope", "free"},
		{"linux", "nope"},
	} {
		w, _ := enter(tc.path, tc.collection)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s/%s = %d, want 404", tc.path, tc.collection, w.Code)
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
			if c.Name != "kumite-progress" {
				continue
			}
			id, ok := sealer.Unseal(c.Value)
			if !ok {
				t.Fatalf("response cookie is not a valid seal: %q", c.Value)
			}
			return id
		}
		t.Fatal("response carried no kumite-progress cookie")
		return ""
	}

	// On "second" (linux, order 2): reset must seal the first linux scenario.
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/app/progress/reset", strings.NewReader(`{"token":"abcdef0123456789abcdef0123456789"}`))
	r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: sealer.Seal("second")})
	h.ResetProgress(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("reset progress = %d, want 204 (%s)", w.Code, w.Body.String())
	}
	if got := sealed(w); got != "first" {
		t.Errorf("reset progress sealed %q, want %q (first in path)", got, "first")
	}

	// No cookie uses the lowest scenario ID, then rewinds its track.
	w = httptest.NewRecorder()
	r = httptest.NewRequest("POST", "/app/progress/reset", strings.NewReader(`{"token":"abcdef0123456789abcdef0123456789"}`))
	h.ResetProgress(w, r)

	if got := sealed(w); got != "first" {
		t.Errorf("reset progress without cookie sealed %q, want %q", got, "first")
	}

	// A malformed token is refused before touching anything.
	w = httptest.NewRecorder()
	r = httptest.NewRequest("POST", "/app/progress/reset", strings.NewReader(`{"token":"!!!"}`))
	h.ResetProgress(w, r)

	if w.Code != http.StatusBadRequest {
		t.Errorf("reset progress bad token = %d, want 400", w.Code)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Error("reset progress with a bad token must not set a cookie")
	}
}

// Jump is dev-only: it reseals the progress cookie toward the chosen scenario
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
		if c.Name == "kumite-progress" {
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

// App renders the scenario carried by the sealed kumite-progress cookie. The seal
// is the whole point: a client that edits the cookie must not skip ahead, it
// silently falls back to the lowest scenario ID.
func TestAppScenarioFromProgressCookie(t *testing.T) {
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
		{"no cookie renders the lowest scenario ID", "", http.StatusOK, "First"},
		{"sealed cookie renders that scenario", h.sealer.Seal("second"), http.StatusOK, "Second"},
		{"tampered cookie falls back to the lowest scenario ID", "not-a-seal", http.StatusOK, "First"},
		{"well-formed seal for an unknown id 404s", h.sealer.Seal("ghost"), http.StatusNotFound, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/app", nil)
			if tc.cookie != "" {
				r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: tc.cookie})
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

	// A truncated seal must not resolve to the scenario it names: that is the
	// difference between unchecked progress and a signed one.
	sealed := h.sealer.Seal("second")
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/app", nil)
	r.AddCookie(&http.Cookie{Name: "kumite-progress", Value: sealed[:len(sealed)-1]})

	h.App(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("truncated seal = %d, want 200 with the lowest scenario ID", w.Code)
	}
	if !strings.Contains(w.Body.String(), "First") {
		t.Errorf("truncated seal must fall back to the lowest scenario ID, got %q", w.Body.String())
	}
}

func TestAppFragmentForClient(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	h := testHandler(t)

	t.Run("direct request gets the document", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.App(w, httptest.NewRequest(http.MethodGet, "/app", nil))

		if body := w.Body.String(); !strings.Contains(body, "<!DOCTYPE html>") {
			t.Errorf("direct request should render the document, got %q", body)
		}
	})

	t.Run("verified client gets the fragment", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/app", nil)
		r = r.WithContext(context.WithValue(r.Context(), middleware.Key("client"), "web"))

		h.App(w, r)
		body := w.Body.String()

		for _, banned := range []string{"<!DOCTYPE", "<html", "<head", "<body", "stylesheet"} {
			if strings.Contains(body, banned) {
				t.Errorf("fragment must not contain %q, got %q", banned, body)
			}
		}
		for _, want := range []string{`id="terminal"`, `<script type="module" src="/app/assets/`} {
			if !strings.Contains(body, want) {
				t.Errorf("fragment missing %q, got %q", want, body)
			}
		}
	})
}

func TestProgressCookieSecure(t *testing.T) {
	h := Handler{sealer: utils.NewSealer([]byte("test"))}

	tests := []struct {
		name string
		tls  bool
		xfp  string
		want bool
	}{
		{"direct tls", true, "", true},
		{"forwarded https", false, "https", true},
		{"forwarded http", false, "http", false},
		{"missing", false, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cookie *http.Cookie
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				cookie = h.progressCookie(r, "first")
			})

			r := httptest.NewRequest(http.MethodGet, "/app", nil)
			if tt.tls {
				r.TLS = &tls.ConnectionState{}
			}
			if tt.xfp != "" {
				r.Header.Set("X-Forwarded-Proto", tt.xfp)
			}

			middleware.SetSecure(next).ServeHTTP(httptest.NewRecorder(), r)

			if cookie == nil {
				t.Fatal("progressCookie returned nil")
			}
			if cookie.Secure != tt.want {
				t.Errorf("Secure = %t, want %t", cookie.Secure, tt.want)
			}
		})
	}
}

func TestReadyz(t *testing.T) {
	h := testHandler(t)

	rec := httptest.NewRecorder()
	h.Readyz(rec, httptest.NewRequest(http.MethodGet, "/_/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz = %d, want 200", rec.Code)
	}

	h.Drain()

	rec = httptest.NewRecorder()
	h.Readyz(rec, httptest.NewRequest(http.MethodGet, "/_/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("readyz while draining = %d, want 503", rec.Code)
	}
}

func TestWSRequiresUpgrade(t *testing.T) {
	h := testHandler(t)

	rec := httptest.NewRecorder()
	h.WS(rec, httptest.NewRequest(http.MethodGet, "/ws", nil))

	if rec.Code != http.StatusUpgradeRequired {
		t.Errorf("ws without upgrade = %d, want 426", rec.Code)
	}
	if got := rec.Header().Get("Upgrade"); got != "websocket" {
		t.Errorf("ws Upgrade header = %q, want websocket", got)
	}
}

func TestWSRejectsNonGet(t *testing.T) {
	h := testHandler(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/ws", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	h.WS(rec, req)

	if rec.Code != http.StatusUpgradeRequired {
		t.Errorf("POST ws = %d, want 426", rec.Code)
	}
}

func TestWSDrainRefusesNewSession(t *testing.T) {
	h := testHandler(t)
	h.Drain()

	rec := httptest.NewRecorder()
	h.WS(rec, httptest.NewRequest(http.MethodGet, "/ws", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("ws while draining = %d, want 503", rec.Code)
	}
}

func TestWaitIdleWithoutSessions(t *testing.T) {
	h := testHandler(t)

	if !h.WaitIdle(time.Second) {
		t.Error("WaitIdle = false without sessions")
	}
}

func TestSpecDiffers(t *testing.T) {
	base := &session.Session{Container: &container.Container{Spec: container.DefaultSpec()}}
	devops := &scenario.Scenario{TrackImage: "kumite/devops:1", TrackMemory: "256m", TrackCPUs: ".5"}

	tests := []struct {
		name string
		sess *session.Session
		sc   *scenario.Scenario
		want bool
	}{
		{"default scenario in a default box", base, &scenario.Scenario{}, false},
		{"explicit defaults match", base, &scenario.Scenario{TrackImage: "kumite/base:latest", TrackMemory: "64m", TrackCPUs: ".25"}, false},
		{"devops set in a base box", base, devops, true},
		{"base set in a devops box", &session.Session{Container: &container.Container{Spec: container.Spec{Image: "kumite/devops:1", Memory: "256m", CPUs: ".5"}}}, &scenario.Scenario{}, true},
		{"no container yet", &session.Session{}, devops, false},
	}
	for _, tt := range tests {
		if got := specDiffers(tt.sess, tt.sc); got != tt.want {
			t.Errorf("%s: specDiffers = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestHandlerSeesContentFromAnotherRoot(t *testing.T) {
	if err := ui.ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	write := func(root, dir, name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	first := t.TempDir()
	write(first, "linux/core", "a.yaml", "a:\n  title: Alpha\n  instructions: first\n  order: 1\n  checks: [{run: [ls]}]\n")
	second := t.TempDir()

	s, err := scenario.Load(first, second)
	if err != nil {
		t.Fatal(err)
	}

	c := scenario.NewCatalogFor(s, first, second)
	stop := c.Watch(10 * time.Millisecond)
	defer stop()

	h := &Handler{
		catalog:         c,
		sealer:          utils.NewSealer([]byte("tower")),
		entryScenarioID: "a",
	}
	page := func() string {
		t.Helper()
		w := httptest.NewRecorder()
		h.App(w, httptest.NewRequest(http.MethodGet, "/app", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("app = %d", w.Code)
		}
		return w.Body.String()
	}

	if body := page(); strings.Contains(body, "Extra") {
		t.Fatal("second root content appeared before it existed")
	}

	write(second, "extra/core", "_meta.yaml", "name: Extra\n")
	write(second, "extra/core", "b.yaml", "b:\n  title: Beta\n  instructions: second\n  order: 1\n  checks: [{run: [ls]}]\n")

	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(page(), "Extra") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if body := page(); !strings.Contains(body, "Extra") {
		t.Fatal("second root content did not appear after reload")
	}
}

func TestStatus(t *testing.T) {
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.Status(rec, httptest.NewRequest(http.MethodGet, "/_/status", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	if ct := rec.Header().Get("content-type"); ct != "application/json" {
		t.Errorf("content-type = %q, want application/json", ct)
	}

	var got struct {
		Live     int              `json:"live"`
		Attached int              `json:"attached"`
		Detached int              `json:"detached"`
		Sessions []jsontext.Value `json:"sessions"`
		Limits   struct {
			GraceSeconds       int `json:"grace_seconds"`
			SweepSeconds       int `json:"sweep_seconds"`
			IdleTimeoutSeconds int `json:"idle_timeout_seconds"`
			MaxLifetimeSeconds int `json:"max_lifetime_seconds"`
		} `json:"limits"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body is not JSON: %v (%s)", err, rec.Body.String())
	}

	if got.Live != 0 || got.Attached != 0 || got.Detached != 0 {
		t.Errorf("counts = %+v, want zeros", got)
	}

	if got.Sessions == nil || len(got.Sessions) != 0 {
		t.Errorf("sessions = %v, want [] (not null)", got.Sessions)
	}

	if got.Limits.GraceSeconds != 300 || got.Limits.SweepSeconds != 30 ||
		got.Limits.IdleTimeoutSeconds != 900 || got.Limits.MaxLifetimeSeconds != 7200 {
		t.Errorf("limits = %+v, want 300/30/900/7200", got.Limits)
	}
}
