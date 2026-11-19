package handlers

import (
	"math/rand/v2"
	"net/http"
)

// EnterRandom points the progress cookie at a random listed scenario.
func (h Handler) EnterRandom(w http.ResponseWriter, r *http.Request) {
	current := h.currentScenarioID(r)
	scenarios := h.scenarios()

	var candidates []int
	for i := range scenarios {
		s := &scenarios[i]
		if !s.TrackListed || s.ID == current {
			continue
		}
		candidates = append(candidates, i)
	}
	if len(candidates) == 0 {
		for i := range scenarios {
			if scenarios[i].TrackListed {
				candidates = append(candidates, i)
			}
		}
	}
	if len(candidates) == 0 {
		h.NotFound(w, r)
		return
	}

	next := scenarios[candidates[rand.IntN(len(candidates))]]
	log.Debug("random", "from", current, "to", next.ID)

	if id := sessionIDFromCtx(r.Context()); id.IsValid() {
		h.manager.Abandon(id)
	}

	h.resetLines(r)
	http.SetCookie(w, h.progressCookie(r, next.ID))
	http.Redirect(w, r, "/app", http.StatusSeeOther)
}
