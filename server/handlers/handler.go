package handlers

import (
	"net/http"
	"path/filepath"

	"github.com/tjblackheart/tpg/logger"
	"github.com/tjblackheart/tpg/public"
	"github.com/tjblackheart/tpg/scenario"
	"github.com/tjblackheart/tpg/session"
)

type m map[string]any

type Handler struct {
	manager   *session.Manager
	scenarios scenario.Scenarios
}

var log = logger.New("handlers")

func New(dataRoot string) *Handler {
	s, err := scenario.Load(filepath.Join(dataRoot, "scenarios"))
	if err != nil {
		log.Fatalf("load scenarios: %s", err)
	}

	return &Handler{
		manager:   session.NewManager(20),
		scenarios: s,
	}
}

// Shutdown kills all containers owned by the session manager.
// Call on server shutdown.
func (h *Handler) Shutdown() {
	h.manager.KillAll()
}

func render(w http.ResponseWriter, name string, data m) {
	page, err := public.GetPage(name)
	if err != nil {
		log.Errorf("render: getpage: %s", err)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	if err := page.ExecuteTemplate(w, "base", data); err != nil {
		log.Errorf("render: execute: %s", err)
		http.Error(w, http.StatusText(500), 500)
	}
}
