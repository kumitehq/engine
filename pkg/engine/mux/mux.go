package mux

import (
	"net/http"

	"github.com/alexedwards/flow"
	"github.com/kumitehq/engine/pkg/engine/handlers"
	"github.com/kumitehq/engine/pkg/engine/middleware"
	"github.com/kumitehq/engine/pkg/env"
)

type Mux struct {
	*flow.Mux
	Handlers *handlers.Handler
}

func New() (*Mux, error) {
	h, err := handlers.New()
	if err != nil {
		return nil, err
	}
	return newMux(h), nil
}

func newMux(h *handlers.Handler) *Mux {
	m := flow.New()

	m.Use(
		middleware.Heartbeat("/_/healthz"),
		middleware.Recoverer,
		middleware.Client(env.SharedSecret()),
		middleware.RequestLog,
		middleware.SessionID,
		middleware.SetSecure,
		http.NewCrossOriginProtection().Handler,
	)

	m.HandleFunc("/_/readyz", h.Readyz, "GET")
	m.HandleFunc("/_/status", h.Status, "GET")

	m.HandleFunc("/", h.Root, "GET")
	m.HandleFunc("/app", h.App, "GET")
	m.HandleFunc("/app/random", h.EnterRandom, "GET")
	m.HandleFunc("/app/complete", h.Complete, "GET")
	m.HandleFunc("/app/assets/manifest.json", http.NotFound)
	m.HandleFunc("/app/assets/...", h.Assets, "GET")

	// partials
	m.Group(func(mm *flow.Mux) {
		mm.Use(middleware.SetHeader("content-type", "text/html"))
		mm.HandleFunc("/app/hints/:n", h.GetHintPartial, "GET")
		mm.HandleFunc("/app/check", h.CheckTaskPartial, "POST")
		mm.HandleFunc("/app/next", h.AdvancePartial, "POST")
	})

	// JSON resets
	m.Group(func(mm *flow.Mux) {
		mm.Use(middleware.SetHeader("content-type", "application/json"))
		mm.HandleFunc("/app/session/reset", h.ResetSession, "POST")
		mm.HandleFunc("/app/progress/reset", h.ResetProgress, "POST")
		mm.HandleFunc("/app/report", h.Report, "POST")
	})

	// dev routes
	if env.IsDevelopment() {
		m.HandleFunc("/app/jump", h.Jump, "POST")
	}

	// catch all else and try to jump to it
	m.HandleFunc("/app/:path", h.EnterTrack, "GET")
	m.HandleFunc("/app/:path/:collection", h.EnterTrack, "GET")
	m.HandleFunc("/ws", h.WS)
	m.NotFound = http.HandlerFunc(h.NotFound)

	return &Mux{Mux: m, Handlers: h}
}
