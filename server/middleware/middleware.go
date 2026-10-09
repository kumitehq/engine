package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/tjblackheart/tpg/logger"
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

// func RequireAuth(a *auth.Auth) func(http.Handler) http.Handler {
// 	return func(next http.Handler) http.Handler {
// 		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 			token, err := a.Authenticate(r)
// 			if err != nil {
// 				w.Header().Set("content-type", "application/json")
// 				w.WriteHeader(http.StatusUnauthorized)
// 				w.Write([]byte(`{"error": "Unauthorized"}`))
// 				return
// 			}

// 			ctx := context.WithValue(r.Context(), Key("token"), token)

// 			next.ServeHTTP(w, r.WithContext(ctx))
// 		})
// 	}
// }

// func NoCache(next http.Handler) http.Handler {
// 	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 		w.Header().Set("cache-control", "no-cache, no-store, must-revalidate")
// 		w.Header().Set("pragma", "no-cache")
// 		w.Header().Set("expires", "0")
// 		next.ServeHTTP(w, r)
// 	})
// }

// func RequireAuth(a *auth.Auth) func(http.Handler) http.Handler {
// 	return func(next http.Handler) http.Handler {
// 		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 			token, err := a.Authenticate(r)
// 			if err != nil {
// 				w.Header().Set("content-type", "application/json")
// 				w.WriteHeader(http.StatusUnauthorized)
// 				w.Write([]byte(`{"error": "Unauthorized"}`))
// 				return
// 			}

// 			ctx := context.WithValue(r.Context(), Key("token"), token)

// 			next.ServeHTTP(w, r.WithContext(ctx))
// 		})
// 	}
// }

// func CORS(next http.Handler) http.Handler {
// 	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 		if o := r.Header.Get("Origin"); strings.Contains(o, "localhost") {
// 			w.Header().Set("Access-Control-Allow-Origin", o)
// 			w.Header().Set("Vary", "Origin")
// 		}
// 		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
// 		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
// 		w.Header().Set("Access-Control-Max-Age", "86400")
// 		if r.Method == http.MethodOptions {
// 			w.WriteHeader(http.StatusNoContent)
// 			return
// 		}
// 		next.ServeHTTP(w, r)
// 	})
// }
