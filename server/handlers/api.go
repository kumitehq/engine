package handlers

import (
	"encoding/json/v2"
	"net/http"
)

func (h Handler) Scenarios(w http.ResponseWriter, r *http.Request) {
	b, err := json.Marshal(h.scenarios)
	if err != nil {
		log.Errorf("handle scenarios: %s", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write(b)
}
