package handlers

import (
	"net/http"

	"github.com/tjblackheart/tpg/pkg/env"
	"github.com/tjblackheart/tpg/ui"
)

// Root sends self-hosted traffic to the app. The hosted service intercepts
// / with its own landing page.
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

	data := m{"task": sc.Task(), "hintTotal": len(sc.Hints), "script": "app.ts"}
	if env.IsDevelopment() {
		// Dev jump menu sees every scenario available
		data["levels"] = h.scenarios.Summaries()
		data["current"] = scenarioID
	}

	render(w, "pages/app/app.gohtml", data)
}

func (h Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(404)
	render(w, "pages/error.gohtml", m{
		"code":    404,
		"message": http.StatusText(404),
	})
}

func (h Handler) Assets(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, ui.Assets, "assets/dist/"+r.PathValue("..."))
}

func (h Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
