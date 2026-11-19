package handlers

import (
	"encoding/json/v2"
	"net/http"

	"github.com/tjblackheart/kumite-engine/pkg/session"
)

// ResetSession destroys the caller's session and container.
func (h Handler) ResetSession(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("sessions: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sessionID := session.ID(body["token"])
	if !sessionID.IsValid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !h.manager.Abandon(sessionID) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ResetProgress rewinds the caller's track to its first scenario.
// The cookie is authority so the client cannot name a track.
func (h Handler) ResetProgress(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("progress: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sessionID := session.ID(body["token"])
	if !sessionID.IsValid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	currentScenarioID := h.currentScenarioID(r)
	firstScenario := h.scenarios().FirstInPath(currentScenarioID)
	if firstScenario == nil {
		log.Errorf("progress: reset: no first scenario for %q", currentScenarioID)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	log.Debug("progress: reset", "from", currentScenarioID, "to", firstScenario.ID)
	http.SetCookie(w, h.progressCookie(r, firstScenario.ID))
	h.manager.Abandon(sessionID)

	w.WriteHeader(http.StatusNoContent)
}
