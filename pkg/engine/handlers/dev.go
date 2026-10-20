package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/pkg/utils"
)

// Jump gives you a direct path to a scenario/task of your choice.
// Dev mode only.
func (h Handler) Jump(w http.ResponseWriter, r *http.Request) {
	sessionID := getSessionID(r)
	if !utils.ValidSessionID(sessionID) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	to := r.FormValue("to")
	if to == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	next, err := h.scenarios.Get(to)
	if err != nil {
		log.Errorf("jump: invalid scenario: %s", err)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// drop session, force reload.
	log.Debugf("jump: %s -> %s", h.currentTaskID(r), next.ID)
	h.manager.Abandon(sessionID)
	http.SetCookie(w, h.progressCookie(next.ID))
	http.Redirect(w, r, "/app", http.StatusSeeOther)
}
