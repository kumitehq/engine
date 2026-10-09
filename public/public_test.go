package public

import (
	"strings"
	"testing"
)

func TestIndexRendersWorkstation(t *testing.T) {
	p, err := GetPage("index")
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}

	var b strings.Builder
	if err := p.ExecuteTemplate(&b, "base", nil); err != nil {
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
