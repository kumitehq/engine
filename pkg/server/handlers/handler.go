package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tjblackheart/tpg/pkg/logger"
	"github.com/tjblackheart/tpg/pkg/scenario"
	"github.com/tjblackheart/tpg/pkg/server/middleware"
	"github.com/tjblackheart/tpg/pkg/session"
	"github.com/tjblackheart/tpg/pkg/tools"
	"github.com/tjblackheart/tpg/public"
)

type m map[string]any

// Progress sealed cookie: "id.mac" where mac is HMAC-SHA256(id, secret)
var progressSecret = []byte("tpg-progress-secret-2026")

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

// verdict validates a task. shared between handlers.
func (h Handler) verdict(r *http.Request) (bool, int) {
	s, err := h.scenarios.Get(r.PathValue("id"))
	if err != nil && errors.Is(err, scenario.ErrNotFound) {
		return false, http.StatusNotFound
	}

	token, _ := r.Context().Value(middleware.Key("token")).(string)

	if !tools.ValidToken(token) {
		log.Error("verdict: invalid session token")
		return false, http.StatusBadRequest
	}

	sess, ok := h.manager.Lookup(token)
	if !ok || sess.Container == nil {
		log.Errorf("verdict: no container for token %q", token)
		return false, http.StatusNotFound
	}

	return s.Validate(sess.Container), http.StatusOK
}

func sealCookie(id string) string {
	mac := hmac.New(sha256.New, progressSecret)
	mac.Write([]byte(id))
	return fmt.Sprintf("%s.%s", id, hex.EncodeToString(mac.Sum(nil)))
}

func unsealCookie(sealed string) (string, bool) {
	id, _, ok := strings.Cut(sealed, ".")
	if !ok {
		return "", false
	}

	expected := sealCookie(id)
	if sealed != expected {
		return "", false
	}

	return id, true
}
