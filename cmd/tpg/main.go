package main

import (
	"errors"
	"net/http"

	"github.com/tjblackheart/tpg/pkg/engine"
	"github.com/tjblackheart/tpg/pkg/env"
	"github.com/tjblackheart/tpg/pkg/logger"
)

var log = logger.New("main")

func main() {
	env.Setup()
	if err := engine.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("engine: %v", err)
	}
}
