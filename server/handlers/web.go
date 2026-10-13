package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/public"
)

func (h Handler) Landing(w http.ResponseWriter, r *http.Request) {
	render(w, "pages/index.gohtml", nil)
}

func (h Handler) App(w http.ResponseWriter, r *http.Request) {
	s, err := h.scenarios.Get("linux-1") // TODO: automate path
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

func (h Handler) GetHintHTML(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s, n, ok := h.lookupHint(id, r.PathValue("n"))
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.Header().Set("content-type", "text/html")
	renderPartial(w, "partials/hint.gohtml", m{
		"hint":    s.Hints[n-1],
		"taskID":  r.PathValue("id"),
		"next":    n + 1,
		"hasNext": n < len(s.Hints),
		"shown":   n,
		"total":   len(s.Hints),
	})
}

func (h Handler) Assets(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, public.Assets, "assets/dist/"+r.PathValue("..."))
}

func (h Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
