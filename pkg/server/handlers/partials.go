package handlers

import (
	"net/http"
)

func (h Handler) AdvanceProgress(w http.ResponseWriter, r *http.Request) {
	result, status := h.verdict(r)
	if !result.solved {
		w.WriteHeader(status)
		return
	}

	cur := r.PathValue("id")
	next := h.scenarios.NextInPath(cur)
	if next == nil {
		// end of path
		w.WriteHeader(http.StatusConflict)
		return
	}

	c := &http.Cookie{
		Name:     "tpg-progress",
		Path:     "/",
		Value:    h.sealer.Seal(next.ID),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400 * 7, // 1 week
	}

	http.SetCookie(w, c)

	// Advance: drop the drill's captured commands so the next drill's
	// solve note starts from its own typing.
	h.resetLines(r)

	w.Header().Set("HX-Redirect", "/app")
	w.WriteHeader(http.StatusNoContent)
}

func (h Handler) GetHintPartial(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("id")
	s, n, ok := h.lookup(taskID, r.PathValue("n"))
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.Header().Set("content-type", "text/html")
	renderPartial(w, "partials/hint.gohtml", m{
		"hint":    s.Hints[n-1],
		"taskID":  taskID,
		"next":    n + 1,
		"hasNext": n < len(s.Hints),
		"shown":   n,
		"total":   len(s.Hints),
	})
}

func (h Handler) CheckTaskPartial(w http.ResponseWriter, r *http.Request) {
	result, code := h.verdict(r)
	if code != http.StatusOK {
		w.WriteHeader(code)
		return
	}

	var nextID string
	if result.solved {
		if n := h.scenarios.NextInPath(r.PathValue("id")); n != nil {
			nextID = n.ID
		}
	}

	w.Header().Set("content-type", "text/html")
	renderPartial(w, "partials/verdict.gohtml", m{
		"valid":   result.solved,
		"missing": result.missing,
		"nextID":  nextID,
		"taskID":  r.PathValue("id"),
	})
}
