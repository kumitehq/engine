package handlers

import (
	"encoding/json/v2"
	"errors"
	"net/http"

	"github.com/tjblackheart/tpg/pkg/scenario"
	"github.com/tjblackheart/tpg/pkg/utils"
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
	s, n, ok := h.lookup(r.PathValue("id"), r.PathValue("n"))
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	writeJSON(w, scenario.Hint{N: n, Text: s.Hints[n-1], Total: len(s.Hints)}, http.StatusOK)
}

// CheckTask validates the current state against the scenario solution.
func (h Handler) CheckTask(w http.ResponseWriter, r *http.Request) {
	result, code := h.verdict(r)
	if code != http.StatusOK {
		w.WriteHeader(code)
		return
	}

	writeJSON(w, scenario.Verdict{Valid: result.solved}, http.StatusOK)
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

	if !utils.ValidToken(body["token"]) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !h.manager.Abandon(body["token"]) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ResetProgress rewinds the caller's track to its first drill: the signed
// progress cookie is re-sealed with the path head, and the session is
// abandoned so the reconnect seeds a clean container on that first drill.
// Restore (ResetSession) is the narrower sibling: it rebuilds the current
// drill and never touches progress.
//
// The head comes from the cookie's current drill, so a client cannot name a
// track; the most it can do is ask to go back to the start of the one it is
// already on. A missing session is not an error (already gone == same
// outcome); the cookie is still rewound.
func (h Handler) ResetProgress(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("progress: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !utils.ValidToken(body["token"]) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	cur := h.currentTaskID(r)
	head := h.scenarios.FirstInPath(cur)
	if head == nil {
		log.Errorf("progress: reset: no head for %q", cur)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, h.progressCookie(head.ID))
	h.manager.Abandon(body["token"])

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
