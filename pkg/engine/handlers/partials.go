package handlers

import "net/http"

func (h Handler) AdvancePartial(w http.ResponseWriter, r *http.Request) {
	result, status := h.verdict(r)
	if !result.solved {
		w.WriteHeader(status)
		return
	}

	cur := h.currentTaskID(r)
	next := h.scenarios.NextInPath(cur)
	if next == nil {
		// end of path
		log.Debugf("advance: %s is the last in path", cur)
		w.WriteHeader(http.StatusConflict)
		return
	}

	log.Debugf("advance: %s -> %s", cur, next.ID)
	id := idFromRequest(r)

	// seed the next drill before the reload
	if sess, ok := h.manager.Lookup(id); ok && sess.Container != nil {
		if err := next.Apply(sess.Container, id.String()); err != nil {
			log.Errorf("advance: seed %s: %v", next.ID, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	} else {
		log.Debugf("advance: no live session for %s, not seeding %s", id, next.ID)
	}

	http.SetCookie(w, h.progressCookie(next.ID))

	h.resetLines(r)

	w.Header().Set("HX-Redirect", "/app")
	w.WriteHeader(http.StatusNoContent)
}

func (h Handler) GetHintPartial(w http.ResponseWriter, r *http.Request) {
	s, n, ok := h.lookup(h.currentTaskID(r), r.PathValue("n"))
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	renderPartial(w, "partials/hint.gohtml", m{
		"hint":    s.Hints[n-1],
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
		if s := h.scenarios.NextInPath(h.currentTaskID(r)); s != nil {
			nextID = s.ID
		}
	}

	renderPartial(w, "partials/verdict.gohtml", m{
		"valid":   result.solved,
		"missing": result.missing,
		"nextID":  nextID,
	})
}
