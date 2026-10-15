package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/public"
)

func (h Handler) Landing(w http.ResponseWriter, r *http.Request) {
	render(w, "pages/index.gohtml", nil)
}

func (h Handler) App(w http.ResponseWriter, r *http.Request) {
	// Progress corridor: read sealed cookie, fallback to linux-1.
	// Drop ?task= query to prevent bypass.
	id := "linux-1"
	if cookie, err := r.Cookie("tpg-progress"); err == nil {
		if unsealed, ok := unsealCookie(cookie.Value); ok {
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
