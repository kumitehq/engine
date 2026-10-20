package handlers

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tjblackheart/tpg/pkg/engine/middleware"
	"github.com/tjblackheart/tpg/pkg/env"
	"github.com/tjblackheart/tpg/pkg/logger"
	"github.com/tjblackheart/tpg/pkg/scenario"
	"github.com/tjblackheart/tpg/pkg/session"
	"github.com/tjblackheart/tpg/pkg/utils"
	"github.com/tjblackheart/tpg/public"
)

type m map[string]any

type Handler struct {
	manager   *session.Manager
	scenarios scenario.Scenarios
	sealer    *utils.ValueSealer
}

type result struct {
	solved  bool
	missing []string
}

var log = logger.New("handlers")

func New() *Handler {
	if err := public.ParseTemplates(); err != nil {
		log.Fatalf("public: %v", err)
	}

	s, err := scenario.Load(filepath.Join(env.DataPath(), "scenarios"))
	if err != nil {
		log.Fatalf("load scenarios: %s", err)
	}

	return &Handler{
		manager:   session.NewManager(20),
		scenarios: s,
		sealer:    utils.NewSealer([]byte(env.Secret())),
	}
}

// Shutdown kills all containers this handler owns.
func (h *Handler) Shutdown() {
	h.manager.KillAll()
}

func render(w http.ResponseWriter, name string, data m) {
	// Every page carries the dev chrome switch. Unknown values behave as
	// prod, so this never leaks into a deployed build.
	data["debug"] = env.IsDevelopment()
	data["environment"] = env.Environment()

	page, err := public.GetPage(name)
	if err != nil {
		log.Errorf("render: getpage: %s", err)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	if err := page.ExecuteTemplate(w, "base", data); err != nil {
		log.Errorf("render: page: execute: %s", err)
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

	block := strings.TrimSuffix(filepath.Base(name), ".gohtml")
	if err := p.ExecuteTemplate(w, block, data); err != nil {
		log.Errorf("render: partial: execute: %s", err)
		http.Error(w, http.StatusText(500), 500)
	}
}

// lookup resolves a scenario and validates the 1-based hint number.
func (h Handler) lookup(id, hintN string) (s *scenario.Scenario, n int, ok bool) {
	s, err := h.scenarios.Get(id)
	if err != nil {
		return nil, 0, false
	}

	n, err = strconv.Atoi(hintN)
	if err != nil || n < 1 || n > len(s.Hints) {
		return nil, 0, false
	}

	return s, n, true
}

// getSessionID reads the session id from r.Context().
func getSessionID(r *http.Request) string {
	sessionID, _ := r.Context().Value(middleware.Key("sessionID")).(string)
	return sessionID
}

// verdict runs the current drill's end-state checks in the caller's live
// container. Missing required commands are advisory (the solve note), never
// a gate. Shared by check and advance.
func (h Handler) verdict(r *http.Request) (result, int) {
	s, err := h.scenarios.Get(h.currentTaskID(r))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		return result{}, http.StatusNotFound
	}

	sessionID := getSessionID(r)

	if !utils.ValidSessionID(sessionID) {
		log.Error("verdict: invalid session id")
		return result{}, http.StatusBadRequest
	}

	sess, ok := h.manager.Lookup(sessionID)
	if !ok || sess.Container == nil {
		log.Errorf("verdict: no container for session %q", sessionID)
		return result{}, http.StatusNotFound
	}

	if !s.ValidateSolution(sess.Container) {
		return result{}, http.StatusOK
	}

	res := result{solved: true, missing: s.MissingCommands(sess.Lines())}
	if len(res.missing) > 0 {
		log.Debugf("verdict: %s missing=%v", s.ID, res.missing)
	}

	return res, http.StatusOK
}

// resetLines drops the session's captured commands, so the next drill's
// solve note starts from its own typing.
func (h Handler) resetLines(r *http.Request) {
	sess, ok := h.manager.Lookup(getSessionID(r))
	if !ok {
		return
	}

	sess.ResetLines()
}
