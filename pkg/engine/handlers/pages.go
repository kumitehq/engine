package handlers

import (
	"net/http"

	"github.com/tjblackheart/kumite-engine/pkg/env"
	"github.com/tjblackheart/kumite-engine/ui"
)

// Root redirects / to the app.
func (h Handler) Root(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/app", http.StatusFound)
}

func (h Handler) App(w http.ResponseWriter, r *http.Request) {
	scenarioID := h.currentScenarioID(r)
	sc, err := h.scenarios.Get(scenarioID)
	if err != nil {
		h.NotFound(w, r)
		return
	}

	data := m{
		"task":      sc.Task(),
		"hintTotal": len(sc.Hints),
		"script":    "app.ts",
		"tracks":    h.scenarios.Tracks(),
		"trackName": sc.TrackName,
	}

	if pos, total := h.trackPosition(sc.ID); pos > 0 {
		data["trackPosition"], data["trackTotal"] = pos, total
	}

	if env.IsDevelopment() {
		data["levels"] = h.scenarios.Summaries()
		data["current"] = scenarioID
	}

	render(w, r, "pages/app/app.gohtml", data)
}

// Complete renders the end-of-track summary
func (h Handler) Complete(w http.ResponseWriter, r *http.Request) {
	id := h.currentScenarioID(r)
	if _, err := h.scenarios.Get(id); err != nil {
		http.Redirect(w, r, "/app", http.StatusSeeOther)
		return
	}
	// A URL anyone can type must not announce a finished track from the middle
	// of it; the check is the only real way here.
	if next := h.scenarios.NextInPath(id); next != nil {
		http.Redirect(w, r, "/app", http.StatusSeeOther)
		return
	}

	meta := h.trackLabel(id)
	nextName, nextHref := h.nextTrack(id)

	render(w, r, "pages/app/complete.gohtml", m{
		"trackName":  meta.Name,
		"trackDesc":  meta.Description,
		"trackDone":  meta.Done,
		"trackTotal": meta.Count,
		"nextName":   nextName,
		"nextHref":   nextHref,
	})
}

func (h Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(404)
	render(w, r, "pages/error.gohtml", m{
		"code":    404,
		"message": http.StatusText(404),
	})
}

func (h Handler) Assets(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, ui.Assets, "assets/dist/"+r.PathValue("..."))
}
