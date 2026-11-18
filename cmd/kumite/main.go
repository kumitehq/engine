package main

import (
	"errors"
	"net/http"

	"github.com/tjblackheart/kumite-engine/pkg/engine"
	"github.com/tjblackheart/kumite-engine/pkg/env"
	"github.com/tjblackheart/kumite-engine/pkg/logger"
)

var log = logger.New("main")

func main() {
	if err := env.Validate(); err != nil {
		log.Fatalf("config: %v", err)
	}

	if err := engine.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("engine: %v", err)
	}
}
