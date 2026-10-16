package public

import (
	"strings"
	"testing"

	"github.com/tjblackheart/tpg/pkg/scenario"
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
		taskID     string
		want       []string
		wantAbsent []string
	}{
		{"solved with next", true, "linux-2", "linux-1",
			[]string{"verdict solved", "Solved", `hx-swap-oob="true"`, "Next stage", `id="check-btn-next"`, `hx-post="/app/task/linux-1/next"`},
			nil},
		{"solved at end of path", true, "", "linux-1",
			[]string{"verdict solved", "Solved", `hx-swap-oob="true"`, "Path complete", `id="check-btn-done"`},
			[]string{"Next stage", "check-btn-next"}},
		{"unsolved keeps button", false, "", "linux-1",
			[]string{"verdict open", "Not yet"},
			[]string{"check-btn", "Next stage"}},
	} {
		var b strings.Builder
		m := map[string]any{"valid": tc.valid, "nextID": tc.nextID, "taskID": tc.taskID}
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
	for _, want := range []string{`id="verdict"`, `id="check-btn-main"`, `hx-post="/app/task/linux-1/check"`, `hx-target="#verdict"`, `hx-sync="this:drop"`} {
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
