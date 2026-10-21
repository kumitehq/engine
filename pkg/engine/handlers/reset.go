package handlers

import (
	"encoding/json/v2"
	"net/http"

	"github.com/tjblackheart/tpg/pkg/session"
)

// ResetSession destroys the caller's session and container.
func (h Handler) ResetSession(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("sessions: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	id := session.ID(body["token"])
	if !id.Valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !h.manager.Abandon(id) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// ResetProgress rewinds the caller's track to its first drill.
// The cookie is authority so the client cannot name a track.
func (h Handler) ResetProgress(w http.ResponseWriter, r *http.Request) {
	body := make(map[string]string)
	if err := json.UnmarshalRead(r.Body, &body); err != nil {
		log.Errorf("progress: reset: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	id := session.ID(body["token"])
	if !id.Valid() {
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
	h.manager.Abandon(id)

	w.WriteHeader(http.StatusNoContent)
}
