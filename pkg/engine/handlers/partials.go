package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/tjblackheart/kumite-engine/pkg/env"
)

const (
	ScenarioHeader          = "X-Kumite-Scenario"
	ScenarioSignatureHeader = "X-Kumite-Scenario-Signature"
)

func (h Handler) AdvancePartial(w http.ResponseWriter, r *http.Request) {
	result, status := h.verdict(r)
	if !result.solved {
		w.WriteHeader(status)
		return
	}

	h.markSolved(w, r)

	currentScenarioID := h.currentScenarioID(r)
	nextScenario := h.scenarios().NextInPath(currentScenarioID)
	if nextScenario == nil {
		log.Debug("advance: last in path", "id", currentScenarioID)
		w.WriteHeader(http.StatusConflict)
		return
	}

	log.Debug("advance", "from", currentScenarioID, "to", nextScenario.ID)
	sessionID := sessionIDFromCtx(r.Context())

	// Seed before the reload so the next connect starts clean.
	if sess, ok := h.manager.Lookup(sessionID); ok && sess.Container != nil {
		if err := nextScenario.Apply(sess.Container, sessionID.String()); err != nil {
			log.Errorf("advance: seed %s: %v", nextScenario.ID, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		h.manager.SetScenario(sessionID, nextScenario.ID)
		if sess.Master != nil {
			// Suspend a foreground program (vim, less) and emit a prompt: the
			// new scenario must not leave the old screen in charge.
			_, _ = sess.Master.Write([]byte("\x1a\n"))
		}
	} else {
		log.Debug("advance: no live session", "session", sessionID, "scenario", nextScenario.ID)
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
		h.markSolved(w, r)
		if s := h.scenarios().NextInPath(h.currentScenarioID(r)); s != nil {
			nextScenarioID = s.ID
		}
	}

	data := m{
		"valid":     result.solved,
		"failed":    result.failed,
		"missing":   result.missing,
		"reference": result.reference,
		"nextID":    nextScenarioID,
	}

	if result.solved && nextScenarioID == "" {
		id := h.currentScenarioID(r)
		meta := h.trackLabel(id)
		data["trackName"], data["trackDesc"], data["trackDone"], data["trackTotal"] = meta.Name, meta.Description, meta.Done, meta.Count
		data["nextName"], data["nextHref"] = h.nextTrack(id)
	}

	renderPartial(w, "partials/verdict.gohtml", data)
}

func (h Handler) markSolved(w http.ResponseWriter, r *http.Request) {
	secret := env.SharedSecret()
	if secret == "" {
		return
	}

	id := h.currentScenarioID(r)
	w.Header().Set(ScenarioHeader, id)
	w.Header().Set(ScenarioSignatureHeader, signSolvedScenario(secret, id))
}

func signSolvedScenario(secret, scenarioID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("solve\n" + scenarioID))
	return hex.EncodeToString(mac.Sum(nil))
}
