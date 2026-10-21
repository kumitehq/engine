package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/pkg/env"
	"github.com/tjblackheart/tpg/public"
)

func (h Handler) Landing(w http.ResponseWriter, r *http.Request) {
	drills := h.scenarios.ByPath(freePath).Summaries()
	render(w, "pages/index.gohtml", m{
		"drills":   drills,
		"useVideo": useVideo,
	})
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
		// Dev jump menu sees every drill available
		data["levels"] = h.scenarios.Summaries()
		data["current"] = id
	}

	render(w, "pages/app.gohtml", data)
}

func (h Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(404)
	render(w, "pages/error.gohtml", m{
		"code":    404,
		"message": http.StatusText(404),
	})
}

func (h Handler) Assets(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, public.Assets, "assets/dist/"+r.PathValue("..."))
}

func (h Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
