package handlers

// report.go serves the full result of a run: every check, the captured input
// lines and the reference. It is a generic run report, not a page.

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/tjblackheart/kumite-engine/pkg/scenario"
)

type reportResponse struct {
	Scenario  string                 `json:"scenario"`
	Solved    bool                   `json:"solved"`
	Checks    []scenario.CheckResult `json:"checks"`
	Lines     []string               `json:"lines"`
	Reference []string               `json:"reference,omitempty"`
}

// Report runs every check in the caller's container and returns the full
// result. Training uses the short HTML verdict; this is for a run report.
func (h Handler) Report(w http.ResponseWriter, r *http.Request) {
	s, err := h.scenarios.Get(h.currentScenarioID(r))
	if err != nil {
		if errors.Is(err, scenario.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	sess, ok := h.manager.Lookup(sessionIDFromCtx(r.Context()))
	if !ok || sess.Container == nil {
		http.NotFound(w, r)
		return
	}

	checks := s.Report(sess.Container)
	solved := true
	for _, check := range checks {
		if !check.Passed {
			solved = false
			break
		}
	}

	lines := sess.Lines()
	if raw, err := sess.Container.ExecNoninteractive("cat", "/tmp/.kumite-history").Output(); err == nil {
		lines = commandLines(string(raw))
	}

	out := reportResponse{
		Scenario: s.ID,
		Solved:   solved,
		Checks:   checks,
		Lines:    lines,
	}
	if s.ShouldShowReference() {
		out.Reference = s.Reference
	}

	w.Header().Set("content-type", "application/json")
	if err := json.NewEncoder(w).Encode(out); err != nil {
		log.Errorf("report: encode: %v", err)
	}
}

// commandLines turns a shell history file into the commands shown in a report.
func commandLines(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
