package mux

import (
	"net/http"

	"github.com/alexedwards/flow"
	"github.com/tjblackheart/tpg/pkg/server/handlers"
	"github.com/tjblackheart/tpg/pkg/server/middleware"
	"github.com/tjblackheart/tpg/pkg/utils"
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

	h := handlers.New(utils.Env("TP_DATA_PATH", "var"))
	m.HandleFunc("/", h.Landing, "GET")
	m.HandleFunc("/app", h.App, "GET")
	m.HandleFunc("/assets/manifest.json", http.NotFound)
	m.HandleFunc("/assets/...", h.Assets, "GET")

	// partials
	// TODO: auth
	m.Group(func(mm *flow.Mux) {
		m.HandleFunc("/app/task/:id/hints/:n", h.GetHintPartial)
		m.HandleFunc("/app/task/:id/check", h.CheckTaskPartial, "POST")
		m.HandleFunc("/app/task/:id/next", h.AdvanceProgress, "POST")
	})

	// json
	// TODO: auth
	m.Group(func(mm *flow.Mux) {
		mm.Use(middleware.SetHeader("content-type", "application/json"))
		mm.HandleFunc("/api/v1/tasks", h.ListTasks)
		mm.HandleFunc("/api/v1/task/:id", h.GetTask)
		mm.HandleFunc("/api/v1/task/:id/hints/:n", h.GetHint)
		mm.HandleFunc("/api/v1/paths", h.ListPaths)
		mm.HandleFunc("/api/v1/path/:id", h.GetPath)
		mm.HandleFunc("/api/v1/task/:id/check", h.CheckTask, "POST")
		mm.HandleFunc("/api/v1/sessions/reset", h.ResetSession, "POST")
		mm.HandleFunc("/api/v1/progress/reset", h.ResetProgress, "POST")
	})

	m.HandleFunc("/ws", h.WS)
	m.NotFound = http.HandlerFunc(h.NotFound)

	return &Mux{Mux: m, Handlers: h}
}
