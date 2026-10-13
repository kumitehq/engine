package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alexedwards/flow"
	"github.com/tjblackheart/tpg/logger"
	"github.com/tjblackheart/tpg/server/handlers"
	"github.com/tjblackheart/tpg/server/middleware"
)

var log = logger.New("main")

func main() {
	mux := flow.New()
	mux.Use(
		middleware.Heartbeat("/_/healthz"),
		middleware.Recoverer,
		middleware.RealIP,
		middleware.RequestLog,
	)

	h := handlers.New(env("TP_DATA_PATH", "var"))
	mux.HandleFunc("/", h.Landing, "GET")
	mux.HandleFunc("/app", h.App, "GET")
	mux.HandleFunc("/app/task/:id/hints/:n", h.GetHintHTML)
	mux.HandleFunc("/assets/manifest.json", http.NotFound)
	mux.HandleFunc("/assets/...", h.Assets, "GET")
	mux.NotFound = http.HandlerFunc(h.NotFound)

	// TODO: auth
	mux.Group(func(m *flow.Mux) {
		m.Use(middleware.SetHeader("content-type", "application/json"))
		m.HandleFunc("/api/v1/tasks", h.ListTasks)
		m.HandleFunc("/api/v1/task/:id", h.GetTask)
		m.HandleFunc("/api/v1/task/:id/hints/:n", h.GetHint)
		m.HandleFunc("/api/v1/paths", h.ListPaths)
		m.HandleFunc("/api/v1/path/:id", h.GetPath)
		m.HandleFunc("/api/v1/task/:id/check", h.CheckTask, "POST")
		m.HandleFunc("/api/v1/sessions/reset", h.ResetSession, "POST")
	})

	mux.HandleFunc("/ws", h.WS)

	s := http.Server{
		Addr:         env("TP_BIND_ADDR", "0.0.0.0:8000"),
		Handler:      mux,
		ReadTimeout:  5 * time.Minute,
		WriteTimeout: 5 * time.Minute,
	}

	log.Infof("Starting server on %s", s.Addr)

	go func() {
		if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	v := <-sig
	log.Infof("got %v, shutting down", v)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Shutdown(ctx); err != nil {
		log.Errorf("shutdown: %v", err)
	}
	h.Shutdown()
}

func env(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}
