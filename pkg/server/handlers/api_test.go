package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tjblackheart/tpg/pkg/scenario"
	"github.com/tjblackheart/tpg/pkg/session"
	"github.com/tjblackheart/tpg/public"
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
  workspace_check: [{path: /workspace/x, contains: y}]
  order: 1
second:
  title: "Second"
  instructions: "do b"
  hints: []
  order: 2
`)

	write("docker/free", "b.yaml", `
run:
  title: "Run"
  instructions: "do c"
  order: 1
`)

	s, err := scenario.Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// real manager, no containers: Lookup misses cleanly, no docker touched
	return &Handler{manager: session.NewManager(1), scenarios: s}
}

func TestListTasksLeaksNothing(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/task", nil)

	h := testHandler(t)
	h.ListTasks(w, r)

	body := w.Body.String()
	for _, leak := range []string{"hints", "required_commands", "workspace_check", "hint one", "\"cd\""} {
		if strings.Contains(body, leak) {
			t.Errorf("list response leaks %q", leak)
		}
	}

	for _, want := range []string{"first", "second", "run", "linux", "docker"} {
		if !strings.Contains(body, want) {
			t.Errorf("list response missing %q", want)
		}
	}

	// path filter
	w = httptest.NewRecorder()
	r = httptest.NewRequest("GET", "/api/v1/task?path=docker", nil)
	h.ListTasks(w, r)

	body = w.Body.String()
	if !strings.Contains(body, "run") || strings.Contains(body, "first") {
		t.Errorf("path filter broken: %s", body)
	}
}

func TestGetHintBounds(t *testing.T) {
	h := testHandler(t)

	cases := []struct {
		id, n string
		code  int
		want  string
	}{
		{"first", "1", 200, "hint one"},
		{"first", "2", 200, "hint two"},
		{"first", "3", 404, ""}, // past-the-end: how client learns the count
		{"first", "0", 404, ""},
		{"first", "x", 404, ""},
		{"missing", "1", 404, ""},
	}

	for _, tc := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/v1/task/"+tc.id+"/hints/"+tc.n, nil)
		r.SetPathValue("id", tc.id)
		r.SetPathValue("n", tc.n)
		h.GetHint(w, r)

		if w.Code != tc.code {
			t.Errorf("hint %s/%s = %d, want %d", tc.id, tc.n, w.Code, tc.code)
		}

		if tc.want != "" && !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("hint %s/%s body %q missing %q", tc.id, tc.n, w.Body.String(), tc.want)
		}
	}

	// total advertised so the client can render "n of total"
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/task/first/hints/1", nil)
	r.SetPathValue("id", "first")
	r.SetPathValue("n", "1")

	h.GetHint(w, r)
	if !strings.Contains(w.Body.String(), `"total":2`) {
		t.Errorf("hint response missing total: %s", w.Body.String())
	}
}

func TestGetHintHTMLFragment(t *testing.T) {
	if err := public.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	// valid hint renders an <li> fragment as html
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/app/task/first/hints/1", nil)
	r.SetPathValue("id", "first")
	r.SetPathValue("n", "1")
	h.GetHintPartial(w, r)

	body := w.Body.String()
	if w.Code != 200 {
		t.Fatalf("hint fragment = %d, want 200", w.Code)
	}
	for _, want := range []string{"<li>", "hint one", "</li>"} {
		if !strings.Contains(body, want) {
			t.Errorf("hint fragment missing %q: %s", want, body)
		}
	}
	if ct := w.Header().Get("content-type"); ct != "text/html" {
		t.Errorf("hint fragment content-type = %q, want text/html", ct)
	}

	// OOB continuation: mid-list fragment advances button + counter
	for _, want := range []string{
		`hx-get="/app/task/first/hints/2"`,
		`hx-swap-oob="true"`,
		`Hints 1/2`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("hint fragment missing continuation %q: %s", want, body)
		}
	}
	if strings.Contains(body, "disabled") {
		t.Errorf("hint fragment 1/2 must stay enabled: %s", body)
	}

	// last hint disables the button instead of advancing
	w = httptest.NewRecorder()
	r = httptest.NewRequest("GET", "/app/task/first/hints/2", nil)
	r.SetPathValue("id", "first")
	r.SetPathValue("n", "2")
	h.GetHintPartial(w, r)

	body = w.Body.String()
	if w.Code != 200 {
		t.Fatalf("last hint fragment = %d, want 200", w.Code)
	}
	for _, want := range []string{"disabled", "No more hints", `Hints 2/2`} {
		if !strings.Contains(body, want) {
			t.Errorf("last hint fragment missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "hx-get=") {
		t.Errorf("last hint fragment must not advance: %s", body)
	}

	// past-the-end, unknown ids, and garbage all 404 — same as JSON
	for _, tc := range [][2]string{{"first", "3"}, {"missing", "1"}, {"first", "x"}} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/app/task/x/hints/y", nil)
		r.SetPathValue("id", tc[0])
		r.SetPathValue("n", tc[1])
		h.GetHintPartial(w, r)
		if w.Code != 404 {
			t.Errorf("hint fragment %s/%s = %d, want 404", tc[0], tc[1], w.Code)
		}
	}
}

func TestCheckTaskHTMLErrors(t *testing.T) {
	if err := public.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	cases := []struct {
		id, token string
		code      int
	}{
		{"missing", "abcdef0123456789", 404}, // unknown id
		{"first", "!!!", 400},                // malformed token
		{"first", "", 400},                   // absent token
		{"first", "abcdef0123456789", 404},   // well-formed but no session/container
	}

	for _, tc := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/app/task/"+tc.id+"/check?token="+tc.token, nil)
		r.SetPathValue("id", tc.id)
		h.CheckTaskPartial(w, r)

		if w.Code != tc.code {
			t.Errorf("check fragment %s/token=%q = %d, want %d", tc.id, tc.token, w.Code, tc.code)
		}
		if ct := w.Header().Get("content-type"); ct == "text/html" {
			t.Errorf("check fragment %s/token=%q must not render HTML on error", tc.id, tc.token)
		}
	}
}

func TestAppTaskParam(t *testing.T) {
	if err := public.ParseTemplates(); err != nil {
		t.Fatal(err)
	}
	h := testHandler(t)

	// ?task= renders the requested drill's runbook…
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/app?task=second", nil)
	h.App(w, r)

	if w.Code != 200 || !strings.Contains(w.Body.String(), "Second") {
		t.Errorf("app ?task=second = %d, want 200 with Second runbook", w.Code)
	}

	// …unknown ids 404, and the default drill is untouched by the param
	w = httptest.NewRecorder()
	r = httptest.NewRequest("GET", "/app?task=nope", nil)
	h.App(w, r)
	if w.Code != 404 {
		t.Errorf("app ?task=nope = %d, want 404", w.Code)
	}
}

func TestGetPath(t *testing.T) {
	h := testHandler(t)

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/path/linux", nil)
	r.SetPathValue("id", "linux")
	h.GetPath(w, r)

	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "first") || !strings.Contains(body, "second") {
		t.Errorf("path linux = %d %s, want both tasks", w.Code, body)
	}
	if strings.Index(body, "first") > strings.Index(body, "second") {
		t.Errorf("path tasks not ordered: %s", body)
	}

	w = httptest.NewRecorder()
	r = httptest.NewRequest("GET", "/api/v1/path/nope", nil)
	r.SetPathValue("id", "nope")
	h.GetPath(w, r)
	if w.Code != 404 {
		t.Errorf("unknown path = %d, want 404", w.Code)
	}
}

func TestListPaths(t *testing.T) {
	h := testHandler(t)

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/path", nil)
	h.ListPaths(w, r)

	body := w.Body.String()
	if !strings.Contains(body, "linux") || !strings.Contains(body, "docker") {
		t.Errorf("paths = %s, want linux + docker", body)
	}
}
