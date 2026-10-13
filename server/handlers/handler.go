package handlers

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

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
	if err := public.ParseTemplates(); err != nil {
		log.Fatalf("public: %v", err)
	}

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

func renderPartial(w http.ResponseWriter, name string, data m) {
	p, err := public.GetPartial(name)
	if err != nil {
		log.Errorf("render: getpartial: %s", err)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	define := strings.TrimSuffix(filepath.Base(name), ".gohtml")
	if err := p.ExecuteTemplate(w, define, data); err != nil {
		log.Errorf("render: execute: %s", err)
		http.Error(w, http.StatusText(500), 500)
	}
}

func (h Handler) lookupHint(id, raw string) (s *scenario.Scenario, n int, ok bool) {
	s, err := h.scenarios.Get(id)
	if err != nil {
		return nil, 0, false
	}

	n, err = strconv.Atoi(raw)
	if err != nil || n < 1 || n > len(s.Hints) {
		return nil, 0, false
	}

	return s, n, true
}
