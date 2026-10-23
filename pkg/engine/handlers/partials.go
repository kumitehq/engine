package handlers

import "net/http"

func (h Handler) AdvancePartial(w http.ResponseWriter, r *http.Request) {
	result, status := h.verdict(r)
	if !result.solved {
		w.WriteHeader(status)
		return
	}

	currentScenarioID := h.currentScenarioID(r)
	nextScenario := h.scenarios.NextInPath(currentScenarioID)
	if nextScenario == nil {
		// end of path
		log.Debugf("advance: %s is the last in path", currentScenarioID)
		w.WriteHeader(http.StatusConflict)
		return
	}

	log.Debugf("advance: %s -> %s", currentScenarioID, nextScenario.ID)
	sessionID := sessionIDFromCtx(r.Context())

	// seed the next scenario before the reload
	if sess, ok := h.manager.Lookup(sessionID); ok && sess.Container != nil {
		if err := nextScenario.Apply(sess.Container, sessionID.String()); err != nil {
			log.Errorf("advance: seed %s: %v", nextScenario.ID, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	} else {
		log.Debugf("advance: no live session for %s, not seeding %s", sessionID, nextScenario.ID)
	}

	http.SetCookie(w, h.progressCookie(r, nextScenario.ID))

	h.resetLines(r)

	w.Header().Set("HX-Redirect", "/app")
	w.WriteHeader(http.StatusNoContent)
}

func (h Handler) GetHintPartial(w http.ResponseWriter, r *http.Request) {
	s, hintNumber, ok := h.lookupScenario(h.currentScenarioID(r), r.PathValue("n"))
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	renderPartial(w, "partials/hint.gohtml", m{
		"hint":    s.Hints[hintNumber-1],
		"next":    hintNumber + 1,
		"hasNext": hintNumber < len(s.Hints),
		"shown":   hintNumber,
		"total":   len(s.Hints),
	})
}

func (h Handler) CheckTaskPartial(w http.ResponseWriter, r *http.Request) {
	result, code := h.verdict(r)
	if code != http.StatusOK {
		w.WriteHeader(code)
		return
	}

	var nextScenarioID string
	if result.solved {
		if s := h.scenarios.NextInPath(h.currentScenarioID(r)); s != nil {
			nextScenarioID = s.ID
		}
	}

	renderPartial(w, "partials/verdict.gohtml", m{
		"valid":   result.solved,
		"missing": result.missing,
		"nextID":  nextScenarioID,
	})
}
