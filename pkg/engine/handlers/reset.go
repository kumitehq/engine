package handlers

import (
	"encoding/json/v2"
	"net/http"

	"github.com/tjblackheart/tpg/pkg/utils"
)

// ResetSession destroys the caller's session and container. The body token is
// the session id and capability; unknown ids 404.
func (h Handler) ResetSession(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("sessions: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sessionID := body["token"]
	if !utils.ValidSessionID(sessionID) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !h.manager.Abandon(sessionID) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ResetProgress rewinds the caller's track to its first drill. The head comes
// from the cookie, so a client cannot name a track.
func (h Handler) ResetProgress(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("progress: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sessionID := body["token"]
	if !utils.ValidSessionID(sessionID) {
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

	log.Debugf("progress: reset %s -> %s", cur, head.ID)
	http.SetCookie(w, h.progressCookie(head.ID))
	h.manager.Abandon(sessionID)

	w.WriteHeader(http.StatusNoContent)
}
