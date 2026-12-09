package engine

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kumitehq/engine/pkg/buildinfo"
	"github.com/kumitehq/engine/pkg/engine/mux"
	"github.com/kumitehq/engine/pkg/env"
	"github.com/kumitehq/engine/pkg/logger"
)

var log = logger.New("engine")

func Start() error {
	m, err := mux.New()
	if err != nil {
		return err
	}

	s := http.Server{
		Addr:         env.BindAddr(),
		Handler:      m,
		ReadTimeout:  5 * time.Minute,
		WriteTimeout: 5 * time.Minute,
	}

	log.Info("boot", "build", buildinfo.Long())

	log.Info("config",
		"env", env.Environment(),
		"scenarios", env.ScenariosPath(),
		"bind", env.BindAddr(),
		"drain", env.DrainGrace(),
	)

	go func() {
		sigC := make(chan os.Signal, 1)
		signal.Notify(sigC, syscall.SIGINT, syscall.SIGTERM)

		sig := <-sigC
		log.Infof("got %v, draining", sig)

		m.Handlers.Drain()
		log.Infof("draining: sessions=%d grace=%s", m.Handlers.SessionCount(), env.DrainGrace())

		if m.Handlers.WaitIdle(env.DrainGrace()) {
			log.Infof("drain complete")
		} else {
			log.Warnf("drain: grace expired with %d sessions", m.Handlers.SessionCount())
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		m.Handlers.Shutdown()
		if err := s.Shutdown(ctx); err != nil {
			log.Errorf("shutdown: %v", err)
		}
	}()

	log.Info("starting server", "addr", s.Addr)
	return s.ListenAndServe()
}
