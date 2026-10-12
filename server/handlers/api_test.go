package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tjblackheart/tpg/scenario"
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

	return &Handler{scenarios: s}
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
