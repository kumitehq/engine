package middleware

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/tjblackheart/kumite-engine/pkg/logger"
)

type Key string

var log = logger.New("mw")

// SetLogger replaces the package logger. Used by tests.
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

// RealIP trusts X-Real-IP, which the ingress must overwrite. X-Forwarded-For
// is deliberately ignored: its leftmost value is client-controlled unless the
// proxy rewrites the header, and a forged value would poison logs and limiter
// keys.
func RealIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := r.Header.Get("X-Real-IP"); ip != "" {
			r.RemoteAddr = ip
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

		// A verified client is already logged by its front end.
		if ClientFrom(r.Context()) != "" {
			return
		}

		log.Info(
			"request",
			"origin", r.RemoteAddr,
			"method", r.Method,
			"path", path,
			"status", cw.code,
			"elapsed", time.Since(start).String(),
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

// SessionID puts the request's session ID on the context. The wire field is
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

// SetSecure marks requests that arrived over HTTPS. It checks TLS and the
// first X-Forwarded-Proto value.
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
