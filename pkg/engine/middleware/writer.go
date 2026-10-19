package middleware

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
)

type captureWriter struct {
	http.ResponseWriter
	code int
}

func (cw *captureWriter) WriteHeader(code int) {
	cw.code = code
	cw.ResponseWriter.WriteHeader(code)
}

func (cw *captureWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := cw.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("response writer does not support hijacker")
}
