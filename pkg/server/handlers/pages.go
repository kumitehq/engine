package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/public"
)

func (h Handler) Landing(w http.ResponseWriter, r *http.Request) {
	render(w, "pages/index.gohtml", nil)
}

func (h Handler) App(w http.ResponseWriter, r *http.Request) {
	// ?task= selects the rendered drill (runbook + buttons); the live
	// terminal reattaches to the same container, so switching drills is
	// just a page load. Default stays linux-1. Fixtures per drill
	// (pre-loaded broken state) come later with the WS-side ?task=.
	id := r.URL.Query().Get("task")
	if id == "" {
		id = "linux-1"
	}
	s, err := h.scenarios.Get(id)
	if err != nil {
		h.NotFound(w, r) // TODO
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
