package handlers

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"

	"github.com/tjblackheart/tpg/scenario"
	"github.com/tjblackheart/tpg/tools"
)

// GetTask returns one task.
func (h Handler) GetTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	s, err := h.scenarios.Get(id)
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		log.Errorf("scenario %q: not found", id)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	writeJSON(w, s.Task(), http.StatusOK)
}

// ListTasks returns cheat-free summaries of all scenarios, path-then-order
// stable. Full task bodies (instructions) come from GetTask per id.
func (h Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	if p := r.URL.Query().Get("path"); p != "" {
		out := make([]scenario.Summary, 0)
		for _, s := range h.scenarios.ByPath(p) {
			out = append(out, s.Summary())
		}
		writeJSON(w, out, http.StatusOK)
		return
	}
	writeJSON(w, h.scenarios.Summaries(), http.StatusOK)
}

// ListPaths returns path metadata derived from loaded scenarios.
func (h Handler) ListPaths(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, h.scenarios.Paths(), http.StatusOK)
}

// GetPath returns one path with its ordered task summaries.
func (h Handler) GetPath(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	summaries := make([]scenario.Summary, 0)
	for _, s := range h.scenarios.ByPath(id) {
		summaries = append(summaries, s.Summary())
	}
	if len(summaries) == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"id": id, "tasks": summaries}, http.StatusOK)
}

// GetHint returns a single numbered hint (1-indexed). Past-the-end 404s,
// which is how the client learns the count. Hints stay out of every other
// response so they can't be read ahead.
func (h Handler) GetHint(w http.ResponseWriter, r *http.Request) {
	s, err := h.scenarios.Get(r.PathValue("id"))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 || n > len(s.Hints) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	writeJSON(w, scenario.Hint{N: n, Text: s.Hints[n-1], Total: len(s.Hints)}, http.StatusOK)
}

// FinishTask validates the current state against the scenario solution.
// It looks up the caller's *existing* session (never creates one —
// checks must run where the user worked, and creating per check would
// leak sessions past the pool cap) and runs read-only probes inside its
// container. No shell is involved: every probe is a single binary
// invocation, so there is nothing to inject through.
func (h Handler) FinishTask(w http.ResponseWriter, r *http.Request) {
	s, err := h.scenarios.Get(r.PathValue("id"))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	token := r.URL.Query().Get("token")
	if !tools.ValidToken(token) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sess, ok := h.manager.Lookup(token)
	if !ok || sess.Container == nil {
		// Session gone (expired, reset, never existed): nothing to check
		// against. Frontend treats this like "reconnect first".
		w.WriteHeader(http.StatusNotFound)
		return
	}

	type verdict struct {
		Valid bool `json:"valid"`
	}

	valid := true
	for _, fc := range s.WorkspaceCheck {
		if sess.Container.Exec(nil, "test", "-e", fc.Path).Run() != nil {
			valid = false
			break
		}

		if fc.Contains != "" && sess.Container.Exec(nil, "grep", "-qF", fc.Contains, fc.Path).Run() != nil {
			valid = false
			break
		}
	}

	writeJSON(w, verdict{Valid: valid}, http.StatusOK)
}

// ResetSession immediately destroys the caller's session: shell killed,
// master closed, container discarded (not pooled — a wedged shell's
// processes survive shell death). The token doubles as the capability:
// only its holder can abandon it. Unknown tokens 404, which the frontend
// treats like success (already gone == same outcome).
func (h Handler) ResetSession(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("sessions: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !tools.ValidToken(body["token"]) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !h.manager.Abandon(body["token"]) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, data any, code int) {
	var b []byte
	var err error

	switch d := data.(type) {
	case []byte:
		b = d
	case string:
		b = []byte(d)
	case nil:
	default:
		b, err = json.Marshal(d)
		if err != nil {
			log.Errorf("writeJSON: %s", err)
			code = http.StatusInternalServerError
			http.Error(w, http.StatusText(code), code)
			return
		}
	}

	w.WriteHeader(code)
	if b != nil {
		w.Write(b)
	}
}
