package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/public"
)

func (h Handler) Landing(w http.ResponseWriter, r *http.Request) {
	render(w, "index", nil)
}

func (h Handler) Assets(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, public.Assets, "assets/dist/"+r.PathValue("..."))
}

func (h Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
