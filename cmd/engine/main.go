package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"

	"github.com/kumitehq/engine/pkg/buildinfo"
	"github.com/kumitehq/engine/pkg/engine"
	"github.com/kumitehq/engine/pkg/logger"
)

var log = logger.New("main")

func main() {
	v := flag.Bool("v", false, "print version and exit")
	flag.BoolVar(v, "version", false, "print version and exit")
	flag.Parse()

	if *v {
		fmt.Println(buildinfo.String())
		return
	}

	if err := engine.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("engine: %v", err)
	}
}
