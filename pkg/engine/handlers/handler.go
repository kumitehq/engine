package handlers

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kumitehq/engine/pkg/engine/middleware"
	"github.com/kumitehq/engine/pkg/env"
	"github.com/kumitehq/engine/pkg/logger"
	"github.com/kumitehq/engine/pkg/scenario"
	"github.com/kumitehq/engine/pkg/session"
	"github.com/kumitehq/engine/pkg/utils"
	"github.com/kumitehq/engine/ui"
)

type (
	Handler struct {
		manager         *session.Manager
		catalog         *scenario.Catalog
		sealer          *utils.ValueSealer
		entryScenarioID string
		draining        *drainState
	}

	result struct {
		solved    bool
		failed    []string
		missing   []string
		reference []string
	}

	m map[string]any

	// drainState is shared with the handler's copies.
	drainState struct{ on atomic.Bool }
)

var log = logger.New("handlers")

func New() (*Handler, error) {
	if err := ui.ParseTemplates(); err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	s, err := loadScenarios(env.ScenariosPaths()...)
	if err != nil {
		return nil, err
	}

	entryScenarioID, err := resolveEntryScenario(s, env.EntryScenario())
	if err != nil {
		return nil, err
	}

	catalog := scenario.NewCatalogFor(s, env.ScenariosPaths()...)
	catalog.Watch(5 * time.Second)

	return &Handler{
		manager:         session.NewManager(env.MaxPoolSize()),
		catalog:         catalog,
		sealer:          utils.NewSealer([]byte(env.ProgressSecret())),
		entryScenarioID: entryScenarioID,
		draining:        &drainState{},
	}, nil
}

// scenarios is the snapshot for this request.
func (h Handler) scenarios() scenario.Scenarios {
	if h.catalog == nil {
		return nil
	}
	return h.catalog.Current()
}

// resolveEntryScenario picks the entry scenario for this mount: the configured
// ID if set, otherwise the alphabetically lowest scenario ID. An invalid
// configured entry is a startup error, not a silent fallback.
func resolveEntryScenario(scenarios scenario.Scenarios, configured string) (string, error) {
	if configured != "" {
		s, err := scenarios.Get(configured)
		if err != nil {
			return "", fmt.Errorf("KE_ENTRY_SCENARIO=%q: %w", configured, err)
		}
		return s.ID, nil
	}

	first := scenarios.FirstByID()
	if first == nil {
		return "", errors.New("no scenarios available")
	}
	return first.ID, nil
}

// loadScenarios loads the scenario roots and fails if there are none.
func loadScenarios(roots ...string) (scenario.Scenarios, error) {
	s, err := scenario.Load(roots...)
	if err != nil {
		return nil, fmt.Errorf("load scenarios from %s: %w", strings.Join(roots, ", "), err)
	}

	if len(s) == 0 {
		return nil, noScenariosError(strings.Join(roots, ", "))
	}

	return s, nil
}

func noScenariosError(root string) error {
	return fmt.Errorf(
		"no scenarios under %s: add %s/<path>/<collection>/*.yaml (see docs/AUTHORING.md)",
		root, root,
	)
}

// Shutdown kills all containers this handler owns.
func (h *Handler) Shutdown() {
	h.manager.Teardown()
}

// Drain stops new sessions. Existing ones keep running.
func (h *Handler) Drain() {
	if h.draining != nil {
		h.draining.on.Store(true)
	}
}

// IsDraining reports whether new sessions are refused.
func (h Handler) IsDraining() bool {
	return h.draining != nil && h.draining.on.Load()
}

// SessionCount is the number of live sessions.
func (h Handler) SessionCount() int {
	if h.manager == nil {
		return 0
	}
	return h.manager.Len()
}

// WaitIdle blocks until no session remains or max elapses. It reports whether
// the engine went idle.
func (h Handler) WaitIdle(max time.Duration) bool {
	deadline := time.Now().Add(max)
	for h.SessionCount() > 0 {
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(time.Second)
	}
	return true
}

// Readyz reports whether new sessions are accepted. Health stays on /_/healthz.
func (h Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	if h.IsDraining() {
		http.Error(w, "draining", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("content-type", "text/plain")
	w.Write([]byte("."))
}

// Status returns the current managed sessions as JSON.
func (h Handler) Status(w http.ResponseWriter, r *http.Request) {
	b, err := json.Marshal(h.manager.Status())
	if err != nil {
		http.Error(w, "", http.StatusInternalServerError)
		return
	}

	w.Header().Set("content-type", "application/json")
	w.Write(b)
}

func render(w http.ResponseWriter, r *http.Request, name string, data m) {
	data["debug"] = env.IsDevelopment()
	data["environment"] = env.Environment()

	page, err := ui.GetPage(name)
	if err != nil {
		log.Errorf("render: getpage: %s", err)
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// A verified client supplies its own document and styles.
	block := "base"
	if middleware.ClientFromCtx(r.Context()) != "" {
		block = "fragment"
	}

	if err := page.ExecuteTemplate(w, block, data); err != nil {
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

// lookupScenario resolves a scenario by ID and validates the given hint number.
func (h Handler) lookupScenario(scenarioID, hintParam string) (s *scenario.Scenario, hintNumber int, ok bool) {
	s, err := h.scenarios().Get(scenarioID)
	if err != nil {
		return nil, 0, false
	}

	hintNumber, err = strconv.Atoi(hintParam)
	if err != nil || hintNumber < 1 || hintNumber > len(s.Hints) {
		return nil, 0, false
	}

	return s, hintNumber, true
}

// sessionIDFromCtx reads the session ID from r.Context().
func sessionIDFromCtx(c context.Context) session.ID {
	raw, _ := c.Value(middleware.Key("sessionID")).(string)
	return session.ID(raw)
}

// verdict runs the current scenario's end-state checks in the caller's container.
func (h Handler) verdict(r *http.Request) (result, int) {
	s, err := h.scenarios().Get(h.currentScenarioID(r))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		return result{}, http.StatusNotFound
	}

	sessionID := sessionIDFromCtx(r.Context())

	if !sessionID.IsValid() {
		log.Error("verdict: invalid session id")
		return result{}, http.StatusBadRequest
	}

	sess, ok := h.manager.Lookup(sessionID)
	if !ok || sess.Container == nil {
		log.Errorf("verdict: no container for session %q", sessionID)
		return result{}, http.StatusNotFound
	}

	// Run every check so a failed verdict can name what is still wrong.
	// Only authored names are shown: "Check 3" tells a learner nothing.
	var failed []string
	solved := true
	for _, check := range s.Report(sess.Container) {
		if check.Passed {
			continue
		}
		solved = false
		if check.Authored {
			failed = append(failed, check.Name)
		}
	}
	if !solved {
		return result{failed: failed}, http.StatusOK
	}

	res := result{solved: true, missing: s.MissingCommands(sess.Lines())}
	if s.ShouldShowReference() {
		res.reference = s.Reference
	}
	if len(res.missing) > 0 {
		log.Debug("verdict", "id", s.ID, "missing", res.missing)
	}

	return res, http.StatusOK
}

// resetLines resets all captured commands of a session, so the next
// scenario's solve note starts from its own typing.
func (h Handler) resetLines(r *http.Request) {
	sess, ok := h.manager.Lookup(sessionIDFromCtx(r.Context()))
	if !ok {
		return
	}

	sess.ResetLines()
	if sess.Container != nil {
		_ = sess.Container.ExecNoninteractive("sh", "-c", ": > /tmp/.kumite-history").Run()
	}
}

// currentScenarioID resolves the scenario from the signed cookie, falling
// back to the configured entry scenario if it is missing or forged.
func (h Handler) currentScenarioID(r *http.Request) string {
	if cookie, err := r.Cookie("kumite-progress"); err == nil {
		if unsealed, ok := h.sealer.Unseal(cookie.Value); ok {
			return unsealed
		}
	}

	return h.entryScenarioID
}

// progressCookie returns a signed pointer to the current scenario.
func (h Handler) progressCookie(r *http.Request, scenarioID string) *http.Cookie {
	return &http.Cookie{
		Name:     "kumite-progress",
		Path:     "/",
		Value:    h.sealer.Seal(scenarioID),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400 * 7, // 1 week
		Secure:   isSecure(r),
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

func isSecure(r *http.Request) bool {
	v, _ := r.Context().Value(middleware.Key("secure")).(bool)
	return v
}
