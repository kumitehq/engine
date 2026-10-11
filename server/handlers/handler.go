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
	sm        *session.Manager
	scenarios []scenario.Scenario
}

var log = logger.New("handlers")

func New(dataRoot string) *Handler {
	s, err := scenario.Load(filepath.Join(dataRoot, "scenarios"))
	if err != nil {
		log.Fatalf("load scenarios: %s", err)
	}

	return &Handler{
		sm:        session.New(20),
		scenarios: s,
	}
}

// Close kills all containers owned by the session manager.
// Call on server shutdown.
func (h *Handler) Close() {
	h.sm.Close()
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
