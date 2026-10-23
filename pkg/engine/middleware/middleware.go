package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/tjblackheart/tpg/pkg/logger"
)

type Key string

var log = logger.New("mw")

// SetLogger sets the logger for the middleware package if necessary. Used in tests.
func SetLogger(l *logger.Logger) { log = l }

func Heartbeat(pattern string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "GET" && r.URL.Path == pattern {
				w.Header().Set("content-type", "text/plain")
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("."))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RealIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rip := r.Header.Get("X-Real-IP"); rip != "" {
			r.RemoteAddr = rip
		} else if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if before, _, ok := strings.Cut(xff, ","); ok {
				r.RemoteAddr = strings.TrimSpace(before)
			} else {
				r.RemoteAddr = strings.TrimSpace(xff)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func RequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		path := r.URL.String()
		cw := &captureWriter{ResponseWriter: w, code: http.StatusOK}

		next.ServeHTTP(cw, r)

		log.Info(
			"request",
			"rip", r.RemoteAddr,
			"method", r.Method,
			"path", path,
			"code", cw.code,
			"time", time.Since(start).String(),
		)
	})
}

func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Error("panic", "err", err)
				http.Error(
					w,
					http.StatusText(http.StatusInternalServerError),
					http.StatusInternalServerError,
				)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func RequestSize(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}

func SetHeader(key, value string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(key, value)
			next.ServeHTTP(w, r)
		})
	}
}

// SessionID puts the request's session id on the context. The wire field is
// still named token.
func SessionID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sessionID := r.FormValue("token")
		if sessionID == "" {
			sessionID = r.URL.Query().Get("token")
		}
		ctx := context.WithValue(r.Context(), Key("sessionID"), sessionID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// SetSecure sets a context flag if the request was made via a secure protocol.
// It checks both the TLS connection state and the X-Forwarded-Proto header.
func SetSecure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secure := r.TLS != nil
		if !secure {
			proto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
			secure = strings.EqualFold(strings.TrimSpace(proto), "https")
		}
		ctx := context.WithValue(r.Context(), Key("secure"), secure)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
