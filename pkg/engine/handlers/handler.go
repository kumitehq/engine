package handlers

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tjblackheart/tpg/pkg/engine/middleware"
	"github.com/tjblackheart/tpg/pkg/env"
	"github.com/tjblackheart/tpg/pkg/logger"
	"github.com/tjblackheart/tpg/pkg/scenario"
	"github.com/tjblackheart/tpg/pkg/session"
	"github.com/tjblackheart/tpg/pkg/utils"
	"github.com/tjblackheart/tpg/ui"
)

const (
	freePath      = "linux"   // freePath is the track the landing page lists.
	defaultTaskID = "linux-1" // fallback/path start
	useVideo      = false     // if true, use a video bg in the landing header.
)

type (
	Handler struct {
		manager   *session.Manager
		scenarios scenario.Scenarios
		sealer    *utils.ValueSealer
	}

	result struct {
		solved  bool
		missing []string
	}

	m map[string]any
)

var log = logger.New("handlers")

func New() *Handler {
	if err := ui.ParseTemplates(); err != nil {
		log.Fatalf("parse templates: %v", err)
	}

	s, err := loadScenarios(filepath.Join(env.DataPath(), "scenarios"))
	if err != nil {
		log.Fatalf("%s", err)
	}

	return &Handler{
		manager:   session.NewManager(20),
		scenarios: s,
		sealer:    utils.NewSealer([]byte(env.Secret())),
	}
}

// loadScenarios loads the fixed scenarios subdirectory and rejects an empty
// root. A content-free engine is a misconfiguration, not a useful server.
func loadScenarios(root string) (scenario.Scenarios, error) {
	if _, err := os.Stat(root); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, noScenariosError(root)
		}
		return nil, fmt.Errorf("stat scenarios root %s: %w", root, err)
	}

	s, err := scenario.Load(root)
	if err != nil {
		return nil, fmt.Errorf("load scenarios from %s: %w", root, err)
	}
	if len(s) == 0 {
		return nil, noScenariosError(root)
	}

	return s, nil
}

func noScenariosError(root string) error {
	return fmt.Errorf(
		"no scenarios under %s: add %s/<path>/<collection>/*.yaml (see docs/AUTHORING.md) or use the hosted service",
		root, root,
	)
}

// Shutdown kills all containers this handler owns.
func (h *Handler) Shutdown() {
	h.manager.KillAll()
}

func render(w http.ResponseWriter, name string, data m) {
	data["debug"] = env.IsDevelopment()
	data["environment"] = env.Environment()

	page, err := ui.GetPage(name)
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
	p, err := ui.GetPartial(name)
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

// idFromRequest reads the session id from r.Context().
func idFromRequest(r *http.Request) session.ID {
	id, _ := r.Context().Value(middleware.Key("sessionID")).(string)
	return session.ID(id)
}

// verdict runs the current drill's end-state checks in the caller's container
func (h Handler) verdict(r *http.Request) (result, int) {
	s, err := h.scenarios.Get(h.currentTaskID(r))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		return result{}, http.StatusNotFound
	}

	id := idFromRequest(r)

	if !id.Valid() {
		log.Error("verdict: invalid session id")
		return result{}, http.StatusBadRequest
	}

	sess, ok := h.manager.Lookup(id)
	if !ok || sess.Container == nil {
		log.Errorf("verdict: no container for session %q", id)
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

// resetLines resets all captured commands of a session, so the next drill's
// solve note starts from its own typing.
func (h Handler) resetLines(r *http.Request) {
	sess, ok := h.manager.Lookup(idFromRequest(r))
	if !ok {
		return
	}

	sess.ResetLines()
}

// currentTaskID resolves the drill from the signed cookie, falling back
// to scenario entry if it is missing or forged.
func (h Handler) currentTaskID(r *http.Request) string {
	if cookie, err := r.Cookie("tpg-progress"); err == nil {
		if unsealed, ok := h.sealer.Unseal(cookie.Value); ok {
			return unsealed
		}
	}

	return defaultTaskID
}

// progressCookie returns a signed pointer to the current task.
func (h Handler) progressCookie(id string) *http.Cookie {
	return &http.Cookie{
		Name:     "tpg-progress",
		Path:     "/",
		Value:    h.sealer.Seal(id),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400 * 7, // 1 week
	}
}

// dim parses a dimension query param, clamped to a sane range.
func dim(r *http.Request, key string, fallback uint16) uint16 {
	n, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil || n <= 0 {
		return fallback
	}
	switch key {
	case "cols":
		return uint16(min(max(n, 20), 500))
	default: // rows
		return uint16(min(max(n, 5), 100))
	}
}
