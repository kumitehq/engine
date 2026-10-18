package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/public"
)

// freePath is the track the landing page advertises, same default the
// workstation falls back to (see App).
const freePath = "linux"

// USE_VIDEO gates the hero background clip. Off is the shipped state: the
// backdrop reads calmer as a still, and the clip is parked rather than removed,
// CSS and JS included, so turning it back on is this one line. See
// docs/FRONTEND.md 9 for what the clip looks like when it is on.
const USE_VIDEO = false

func (h Handler) Landing(w http.ResponseWriter, r *http.Request) {
	// The landing lists the real drills, not a curated sample, so the page
	// cannot drift from what /app actually serves. An empty track renders
	// no list at all rather than a heading over nothing.
	drills := h.scenarios.ByPath(freePath).Summaries()
	render(w, "pages/index.gohtml", m{"drills": drills, "useVideo": USE_VIDEO})
}

func (h Handler) App(w http.ResponseWriter, r *http.Request) {
	id := "linux-1"
	if cookie, err := r.Cookie("tpg-progress"); err == nil {
		if unsealed, ok := h.sealer.Unseal(cookie.Value); ok {
			id = unsealed
		}
	}

	s, err := h.scenarios.Get(id)
	if err != nil {
		h.NotFound(w, r)
		return
	}

	render(w, "pages/app.gohtml", m{"task": s.Task(), "hintTotal": len(s.Hints)})
}

func (h Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(404)
	render(w, "pages/error.gohtml", m{"code": 404, "message": http.StatusText(404)})
}

func (h Handler) Assets(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, public.Assets, "assets/dist/"+r.PathValue("..."))
}

func (h Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
