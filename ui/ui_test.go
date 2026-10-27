package ui

import (
	"strings"
	"testing"

	"github.com/tjblackheart/kumite-engine/pkg/scenario"
)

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

func TestBaseUsesAppAssetPrefix(t *testing.T) {
	if err := ParseTemplates(); err != nil {
		t.Fatal(err)
	}

	p, err := GetPage("pages/app/app.gohtml")
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}

	var b strings.Builder
	err = p.ExecuteTemplate(&b, "base", map[string]any{
		"task":      scenario.Task{ID: "linux-1", Title: "First Steps"},
		"hintTotal": 0,
		"script":    "app.ts",
	})
	if err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}

	out := b.String()
	for _, want := range []string{
		`href="/app/assets/brand/mark.svg"`,
		`href="/app/assets/style-`,
		`src="/app/assets/app-`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("base missing %q, got %q", want, out)
		}
	}
	if strings.Contains(out, `href="/assets/`) || strings.Contains(out, `src="/assets/`) {
		t.Errorf("base still uses the old asset prefix: %q", out)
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

	for _, want := range []string{"First Steps", `<code>cd</code>`, `/app/hints/1`, `hx-sync="this:drop"`} {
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
		{
			"solved with next", true, "linux-2",
			[]string{"verdict solved", "Solved", `hx-swap-oob="true"`, "Next scenario", `id="check-btn-next"`, `hx-post="/app/next"`},
			nil,
		},
		{
			"solved at end of path", true, "",
			[]string{"verdict solved", "Solved", `hx-swap-oob="true"`, "Path complete", `id="check-btn-done"`},
			[]string{"Next scenario", "check-btn-next"},
		},
		{
			"unsolved keeps button", false, "",
			[]string{"verdict open", "Not yet"},
			[]string{"check-btn", "Next scenario"},
		},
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
	if !strings.Contains(out, "cp, mv, rm") {
		t.Errorf("solve hint missing/wrong, got %q", out)
	}

	// solved clean: no note at all
	out = render(t, map[string]any{"valid": true})
	if strings.Contains(out, "without") {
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

func TestBundledFontLicenses(t *testing.T) {
	// Every bundled font has its licence text next to it, and the notices name
	// the font. Keep the list honest when the font set changes.
	want := map[string]string{
		"assets/dist/licenses/OFL-JetBrains-Mono.txt":  "SIL OPEN FONT LICENSE",
		"assets/dist/licenses/THIRD_PARTY_NOTICES.md": "JetBrains Mono",
	}

	for name, marker := range want {
		b, err := Assets.ReadFile(name)
		if err != nil {
			t.Errorf("bundled license missing %s: %v", name, err)
			continue
		}
		if !strings.Contains(string(b), marker) {
			t.Errorf("bundled license %s does not contain %q", name, marker)
		}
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

	// button + verdict mount, htmx double-click guard
	var b strings.Builder
	m := map[string]any{
		"task": scenario.Task{ID: "linux-1", Title: "First", Instructions: "do a"},
	}

	if err := p.ExecuteTemplate(&b, "runbook", m); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}

	for _, want := range []string{
		`id="verdict"`,
		`id="check-btn-main"`,
		`hx-post="/app/check"`,
		`hx-target="#verdict"`,
		`hx-sync="this:drop"`,
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("runbook missing %q, got %q", want, b.String())
		}
	}
}
