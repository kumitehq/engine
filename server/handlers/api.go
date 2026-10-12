package handlers

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"strings"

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

// CheckTask validates the current state against the scenario solution.
func (h Handler) CheckTask(w http.ResponseWriter, r *http.Request) {
	s, err := h.scenarios.Get(r.PathValue("id"))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	token := r.URL.Query().Get("token")
	if !tools.ValidToken(token) {
		log.Error("checktask: invalid session token")
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sess, ok := h.manager.Lookup(token)
	if !ok || sess.Container == nil {
		log.Errorf("checktask: no container for token %q", token)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	valid := true
	for _, check := range s.Checks {
		// log.Infof("running check: '%s'", strings.Join(check.Run, " "))
		out, err := sess.Container.ExecNoninteractive(check.Run...).CombinedOutput()
		if err != nil {
			log.Errorf("check failed: %v", err)
			valid = false
			break
		}

		if check.Equals != "" {
			// log.Infof("running check: equals '%s'", check.Equals)
			out = []byte(strings.Trim(string(out), " \n"))
			if !bytes.Equal([]byte(check.Equals), out) {
				log.Errorf("failed: got %v, want %v", err, check.Equals)
				valid = false
				break
			}
		}
	}

	writeJSON(w, scenario.Verdict{Valid: valid}, http.StatusOK)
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
