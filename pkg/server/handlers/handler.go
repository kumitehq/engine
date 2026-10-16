package handlers

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tjblackheart/tpg/pkg/logger"
	"github.com/tjblackheart/tpg/pkg/scenario"
	"github.com/tjblackheart/tpg/pkg/server/middleware"
	"github.com/tjblackheart/tpg/pkg/session"
	"github.com/tjblackheart/tpg/pkg/utils"
	"github.com/tjblackheart/tpg/public"
)

type m map[string]any

type Handler struct {
	manager   *session.Manager
	scenarios scenario.Scenarios
	secret    string
	sealer    *utils.ValueSealer
}

var (
	log    = logger.New("handlers")
	secret = utils.Env("TP_SECRET", utils.Secret())
)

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
		sealer:    utils.NewSealer([]byte(secret)),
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

// lookup fetches a scenario by the given taskid and hint number. shared between api and partial handlers.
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

// verdictResult is what a check produced: the end-state verdict, plus the
// required commands the user never ran. The commands are advisory: they
// feed the solve note, they never gate.
type verdictResult struct {
	solved  bool
	missing []string
}

// verdict checks a task. The end-state is the verdict (ValidateSolution);
// the missing required commands are advisory info for the solve note.
// Shared between the check and next handlers.
func (h Handler) verdict(r *http.Request) (verdictResult, int) {
	s, err := h.scenarios.Get(r.PathValue("id"))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		return verdictResult{}, http.StatusNotFound
	}

	token, _ := r.Context().Value(middleware.Key("token")).(string)

	if !utils.ValidToken(token) {
		log.Error("verdict: invalid session token")
		return verdictResult{}, http.StatusBadRequest
	}

	sess, ok := h.manager.Lookup(token)
	if !ok || sess.Container == nil {
		log.Errorf("verdict: no container for token %q", token)
		return verdictResult{}, http.StatusNotFound
	}

	// A failed end-state is the blocker: don't second-guess it with the
	// (advisory) command list: naming commands here would misdirect.
	if !s.ValidateSolution(sess.Container) {
		return verdictResult{}, http.StatusOK
	}

	return verdictResult{solved: true, missing: s.MissingCommands(sess.Lines())}, http.StatusOK
}

// resetLines clears the session's captured input. Called on advance so the
// next drill's solve note reflects only its own commands.
func (h Handler) resetLines(r *http.Request) {
	token, _ := r.Context().Value(middleware.Key("token")).(string)

	sess, ok := h.manager.Lookup(token)
	if !ok {
		return
	}

	sess.ResetLines()
}
