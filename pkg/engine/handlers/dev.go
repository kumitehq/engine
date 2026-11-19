package handlers

import (
	"net/http"
)

// Jump gives you a direct path to a scenario of your choice.
// Meant to be a debug tool for dev mode.
func (h Handler) Jump(w http.ResponseWriter, r *http.Request) {
	sessionID := sessionIDFromCtx(r.Context())
	if !sessionID.IsValid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	to := r.FormValue("to")
	if to == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	nextScenario, err := h.scenarios().Get(to)
	if err != nil {
		log.Errorf("jump: invalid scenario: %s", err)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	log.Debug("jump", "from", h.currentScenarioID(r), "to", nextScenario.ID)
	h.manager.Abandon(sessionID)

	http.SetCookie(w, h.progressCookie(r, nextScenario.ID))
	http.Redirect(w, r, "/app", http.StatusSeeOther)
}
