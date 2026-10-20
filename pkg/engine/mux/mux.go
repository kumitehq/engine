package mux

import (
	"net/http"

	"github.com/alexedwards/flow"
	"github.com/tjblackheart/tpg/pkg/engine/handlers"
	"github.com/tjblackheart/tpg/pkg/engine/middleware"
	"github.com/tjblackheart/tpg/pkg/env"
)

type Mux struct {
	*flow.Mux
	Handlers *handlers.Handler
}

func New() *Mux {
	m := flow.New()

	m.Use(
		middleware.Heartbeat("/_/healthz"),
		middleware.Recoverer,
		middleware.RealIP,
		middleware.RequestLog,
		middleware.SessionToken,
		http.NewCrossOriginProtection().Handler,
	)

	h := handlers.New()
	m.HandleFunc("/", h.Landing, "GET")
	m.HandleFunc("/app", h.App, "GET")
	m.HandleFunc("/assets/manifest.json", http.NotFound)
	m.HandleFunc("/assets/...", h.Assets, "GET")

	// partials
	m.Group(func(mm *flow.Mux) {
		mm.Use(middleware.SetHeader("content-type", "text/html"))
		mm.HandleFunc("/app/hints/:n", h.GetHintPartial)
		mm.HandleFunc("/app/check", h.CheckTaskPartial, "POST")
		mm.HandleFunc("/app/next", h.AdvanceProgress, "POST")
	})

	// json/api
	m.Group(func(mm *flow.Mux) {
		mm.Use(middleware.SetHeader("content-type", "application/json"))
		mm.HandleFunc("/api/v1/sessions/reset", h.ResetSession, "POST")
		mm.HandleFunc("/api/v1/progress/reset", h.ResetProgress, "POST")
	})

	// dev routes
	if env.IsDevelopment() {
		m.HandleFunc("/app/jump", h.Jump, "POST")
	}

	m.HandleFunc("/ws", h.WS)
	m.NotFound = http.HandlerFunc(h.NotFound)

	return &Mux{Mux: m, Handlers: h}
}
