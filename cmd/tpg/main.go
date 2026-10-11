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
	mux.HandleFunc("/assets/manifest.json", http.NotFound)
	mux.HandleFunc("/assets/...", h.Assets, "GET")

	// TODO: auth
	mux.Group(func(m *flow.Mux) {
		m.Use(middleware.SetHeader("content-type", "application/json"))
		m.HandleFunc("/api/v1/scenarios", h.LoadScenarios)
		m.HandleFunc("/api/v1/sessions/reset", h.ResetSession, "POST")
	})

	mux.HandleFunc("/scenarios", h.LoadScenarios, "GET")
	mux.HandleFunc("/ws", h.WS)

	s := http.Server{
		Addr:    ":" + env("PG_PORT", "8000"),
		Handler: mux,
	}

	log.Infof("Starting server on %s", s.Addr)

	go func() {
		if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	// SIGINT (Ctrl+C) and SIGTERM (air reloads, docker stop) trigger
	// graceful shutdown. SIGKILL cannot be caught — containers orphaned
	// that way must be cleaned with:
	//   docker ps -q --filter name=tp-user- | xargs docker rm -f
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	v := <-sig
	log.Infof("got %v, shutting down", v)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Shutdown(ctx); err != nil {
		log.Errorf("shutdown: %v", err)
	}
	h.Close()
}

func env(name, fallback string) string {
	if val, ok := os.LookupEnv(name); ok {
		return val
	}
	return fallback
}
