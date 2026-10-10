package handlers

import (
	"encoding/json/v2"
	"net/http"

	"github.com/tjblackheart/tpg/tools"
)

func (h Handler) LoadScenarios(w http.ResponseWriter, r *http.Request) {
	b, err := json.Marshal(h.scenarios)
	if err != nil {
		log.Errorf("scenarios: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Write(b)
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

	if !h.sm.Abandon(body["token"]) {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
