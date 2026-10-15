package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tjblackheart/tpg/pkg/logger"
	"github.com/tjblackheart/tpg/pkg/server/mux"
	"github.com/tjblackheart/tpg/pkg/utils"
)

type Server struct {
	mux *mux.Mux
}

var log = logger.New("server")

func Start() {
	m := mux.New()

	s := http.Server{
		Addr:         utils.Env("TP_BIND_ADDR", "0.0.0.0:8000"),
		Handler:      m,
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

	m.Handlers.Shutdown()
}
