package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/pkg/env"
	"github.com/tjblackheart/tpg/public"
)

// freePath is the track the landing page lists.
const freePath = "linux"

// defaultTaskID is the drill /app and /ws fall back to when the cookie is
// missing or forged.
const defaultTaskID = "linux-1"

// useVideo gates the hero background clip. Off ships the still; the clip is
// parked, not removed, so this one line turns it back on. See FRONTEND 9.
const useVideo = false

func (h Handler) Landing(w http.ResponseWriter, r *http.Request) {
	// Lists the real drills, so the landing cannot drift from /app. An empty
	// track renders no list rather than a heading over nothing.
	drills := h.scenarios.ByPath(freePath).Summaries()
	render(w, "pages/index.gohtml", m{"drills": drills, "useVideo": useVideo})
}

// currentTaskID resolves the drill from the signed cookie, falling back when
// it is missing or forged. App renders it and WS seeds it, so page and
// terminal cannot disagree. The client never names a task.
func (h Handler) currentTaskID(r *http.Request) string {
	if cookie, err := r.Cookie("tpg-progress"); err == nil {
		if unsealed, ok := h.sealer.Unseal(cookie.Value); ok {
			return unsealed
		}
	}

	return defaultTaskID
}

func (h Handler) App(w http.ResponseWriter, r *http.Request) {
	id := h.currentTaskID(r)
	s, err := h.scenarios.Get(id)
	if err != nil {
		h.NotFound(w, r)
		return
	}

	data := m{"task": s.Task(), "hintTotal": len(s.Hints)}
	if env.IsDevelopment() {
		// Dev jump menu: every mounted drill, not just the free track.
		data["levels"] = h.scenarios.Summaries()
		data["current"] = id
	}

	render(w, "pages/app.gohtml", data)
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
