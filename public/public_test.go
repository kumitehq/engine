package public

import (
	"strings"
	"testing"

	"github.com/tjblackheart/tpg/pkg/scenario"
)

func TestAppRendersWorkstation(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPage("pages/app.gohtml")
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}

	m := map[string]any{
		"task":      scenario.Task{Title: "First Steps", Instructions: "Use cd to move"},
		"hintTotal": 3,
	}

	var b strings.Builder
	if err := p.ExecuteTemplate(&b, "base", m); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	out := b.String()

	for _, want := range []string{
		"topbar", "runbook", "statusbar", // layout regions
		"hint-btn", "Hints 0/3", // hints UI
		"/assets/app-", "/assets/style-", // resolved asset paths, not empty
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered page missing %q", want)
		}
	}

	// asset func must resolve, never render an empty src/href
	for _, bad := range []string{`src="/assets/"`, `href="/assets/"`} {
		if strings.Contains(out, bad) {
			t.Errorf("unresolved asset path %q in output", bad)
		}
	}
}

func TestMarkdown(t *testing.T) {
	out := string(markdown("Use `cd` to move"))

	for _, want := range []string{`<code>cd</code>`, "<p>"} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown missing %q, got %q", want, out)
		}
	}

	// converted html must stay raw — escaping is the template layer's job
	if strings.Contains(out, "&lt;code&gt;") {
		t.Errorf("markdown output double-escaped: %q", out)
	}
}

func TestRunbookPartialRenders(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPartial("partials/runbook.gohtml")
	if err != nil {
		t.Fatalf("GetPartial: %v", err)
	}

	m := map[string]any{
		"task": scenario.Task{ID: "linux-1", Title: "First Steps", Instructions: "Use `cd` to move"},
	}
	var b strings.Builder
	if err := p.ExecuteTemplate(&b, "runbook", m); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}

	for _, want := range []string{"First Steps", `<code>cd</code>`, `/app/task/linux-1/hints/1`, `hx-sync="this:drop"`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("runbook missing %q, got %q", want, b.String())
		}
	}
}

func TestLandingRenders(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPage("pages/index.gohtml")
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}

	var b strings.Builder
	if err := p.ExecuteTemplate(&b, "base", nil); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}

	if !strings.Contains(b.String(), "landing") {
		t.Errorf("landing page missing content, got %q", b.String())
	}
}

func TestErrorRenders(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPage("pages/error.gohtml")
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}

	m := map[string]any{"code": 404, "message": "Page not found"}
	var b strings.Builder
	if err := p.ExecuteTemplate(&b, "base", m); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}

	for _, want := range []string{"404", "Page not found"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("error page missing %q, got %q", want, b.String())
		}
	}
}
