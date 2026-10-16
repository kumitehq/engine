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
		"verdict",                        // check verdict mount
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

func TestVerdictPartialRenders(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPartial("partials/verdict.gohtml")
	if err != nil {
		t.Fatalf("GetPartial: %v", err)
	}

	for _, tc := range []struct {
		name       string
		valid      bool
		nextID     string
		want       []string
		wantAbsent []string
	}{
		{"solved with next", true, "linux-2",
			[]string{"verdict solved", "Solved", `hx-swap-oob="true"`, "Next stage", `href="/app?task=linux-2"`},
			nil},
		{"solved at end of path", true, "",
			[]string{"verdict solved", "Solved", `hx-swap-oob="true"`, "Path complete"},
			[]string{"Next stage", "href="}},
		{"unsolved keeps button", false, "",
			[]string{"verdict open", "Not yet"},
			[]string{"check-btn", "Next stage"}},
	} {
		var b strings.Builder
		m := map[string]any{"valid": tc.valid, "nextID": tc.nextID}
		if err := p.ExecuteTemplate(&b, "verdict", m); err != nil {
			t.Fatalf("%s: ExecuteTemplate: %v", tc.name, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(b.String(), want) {
				t.Errorf("%s: verdict missing %q, got %q", tc.name, want, b.String())
			}
		}
		for _, absent := range tc.wantAbsent {
			if strings.Contains(b.String(), absent) {
				t.Errorf("%s: verdict must not contain %q, got %q", tc.name, absent, b.String())
			}
		}
	}
}

func TestVerdictSolveNote(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPartial("partials/verdict.gohtml")
	if err != nil {
		t.Fatalf("GetPartial: %v", err)
	}

	render := func(t *testing.T, m map[string]any) string {
		t.Helper()
		var b strings.Builder
		if err := p.ExecuteTemplate(&b, "verdict", m); err != nil {
			t.Fatalf("ExecuteTemplate: %v", err)
		}
		return b.String()
	}

	// solved with skipped commands: the note names them, joined
	out := render(t, map[string]any{"valid": true, "missing": []string{"cp", "mv", "rm"}})
	if !strings.Contains(out, "This drill expects you to use cp, mv, rm; you got there without them.") {
		t.Errorf("solve note missing/wrong, got %q", out)
	}

	// solved clean: no note at all
	out = render(t, map[string]any{"valid": true})
	if strings.Contains(out, "got there without them") {
		t.Errorf("clean solve must not show a note, got %q", out)
	}

	// unsolved: generic reason, no command names
	out = render(t, map[string]any{"valid": false, "missing": []string{"rm"}})
	if !strings.Contains(out, "the expected result isn't in place yet") {
		t.Errorf("unsolved reason missing, got %q", out)
	}
	if strings.Contains(out, "got there without them") {
		t.Errorf("unsolved must not mention skipped commands, got %q", out)
	}
}

func TestRunbookCheckButton(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPartial("partials/runbook.gohtml")
	if err != nil {
		t.Fatalf("GetPartial: %v", err)
	}

	// checkable task: button + verdict mount, htmx double-click guard
	var b strings.Builder
	m := map[string]any{
		"task": scenario.Task{ID: "linux-1", Title: "First", Instructions: "do a", Checkable: true},
	}
	if err := p.ExecuteTemplate(&b, "runbook", m); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	for _, want := range []string{`id="verdict"`, `id="check-btn"`, `hx-post="/app/task/linux-1/check"`, `hx-target="#verdict"`, `hx-sync="this:drop"`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("runbook (checkable) missing %q, got %q", want, b.String())
		}
	}

	// uncheckable task: no button (would always read valid), mount stays
	b.Reset()
	m = map[string]any{
		"task": scenario.Task{ID: "plain", Title: "Plain", Instructions: "read me"},
	}
	if err := p.ExecuteTemplate(&b, "runbook", m); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	if strings.Contains(b.String(), "check-btn") {
		t.Errorf("runbook (uncheckable) must not render check button, got %q", b.String())
	}
	if !strings.Contains(b.String(), `id="verdict"`) {
		t.Errorf("runbook (uncheckable) missing verdict mount, got %q", b.String())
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
	out := b.String()

	for _, want := range []string{
		"LeetCode for", "DevOps interviews.", // headline (accent span splits it)
		`href="/app"`,                        // the one action, repeated
		"term-bar",                           // terminal mock window chrome
		"sorted.txt",                         // terminal mock transcript
		"wd\">notes",                         // prompt coloring spans
		"Free drills", "Real terminal", "No signup", // timeless stat strip
		"sheet",                           // sample screening report
		"paper-trail",                     // report cites a real drill
		"Free", "Packs", "Pro",            // pricing tiers
		"Live now", "personal onboarding", "Planned for v1.0", // honest badges
	} {
		if !strings.Contains(out, want) {
			t.Errorf("landing page missing %q", want)
		}
	}

	// no nav, no dead buy-links: every CTA resolves today
	// ("no checkout yet" is honest copy, not a dead link)
	for _, bad := range []string{"<nav", "buy now", "add to cart"} {
		if strings.Contains(strings.ToLower(out), bad) {
			t.Errorf("landing page must not contain %q", bad)
		}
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
