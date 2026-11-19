package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tjblackheart/kumite-engine/pkg/scenario"
	"github.com/tjblackheart/kumite-engine/pkg/utils"
	"github.com/tjblackheart/kumite-engine/ui"
)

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
