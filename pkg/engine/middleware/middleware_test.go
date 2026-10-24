package middleware_test

import (
	"bytes"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tjblackheart/kumite-engine/pkg/engine/middleware"
	"github.com/tjblackheart/kumite-engine/pkg/logger"
)

func TestHeartbeat(t *testing.T) {
	t.Run("matches path", func(t *testing.T) {
		h := middleware.Heartbeat("/_/healthz")

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called")
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/_/healthz", nil)
		h(next).ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Errorf("want status 200, got %d", w.Code)
		}
		if w.Body.String() != "." {
			t.Errorf("want body '.', got %q", w.Body.String())
		}
	})

	t.Run("passes through non-matching path", func(t *testing.T) {
		h := middleware.Heartbeat("/_/healthz")

		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/something", nil)
		h(next).ServeHTTP(w, r)

		if !called {
			t.Error("next handler should have been called")
		}
	})

	t.Run("passes through non-GET method", func(t *testing.T) {
		h := middleware.Heartbeat("/_/healthz")

		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/_/healthz", nil)
		h(next).ServeHTTP(w, r)

		if !called {
			t.Error("next handler should have been called for non-GET")
		}
	})
}

func TestRealIP(t *testing.T) {
	t.Run("from X-Real-IP", func(t *testing.T) {
		var remote string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			remote = r.RemoteAddr
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Real-IP", "10.0.0.1")

		middleware.RealIP(next).ServeHTTP(w, r)

		if remote != "10.0.0.1" {
			t.Errorf("want 10.0.0.1, got %q", remote)
		}
	})

	t.Run("from X-Forwarded-For single", func(t *testing.T) {
		var remote string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			remote = r.RemoteAddr
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Forwarded-For", "10.0.0.2")
		middleware.RealIP(next).ServeHTTP(w, r)

		if remote != "10.0.0.2" {
			t.Errorf("want 10.0.0.2, got %q", remote)
		}
	})

	t.Run("from X-Forwarded-For multiple", func(t *testing.T) {
		var remote string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			remote = r.RemoteAddr
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Forwarded-For", "10.0.0.3, 10.0.0.4, 10.0.0.5")
		middleware.RealIP(next).ServeHTTP(w, r)

		if remote != "10.0.0.3" {
			t.Errorf("want first IP 10.0.0.3, got %q", remote)
		}
	})
}

func TestRequestLog(t *testing.T) {
	var buf bytes.Buffer
	l := logger.New("test")
	l.SetOutput(&buf)
	middleware.SetLogger(l)

	t.Run("logs status code", func(t *testing.T) {
		buf.Reset()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/test", nil)
		middleware.RequestLog(next).ServeHTTP(w, r)

		output := buf.String()
		if !strings.Contains(output, "404") {
			t.Errorf("want log to contain 404, got: %s", output)
		}
		if !strings.Contains(output, "GET") {
			t.Errorf("want log to contain GET, got: %s", output)
		}
		if !strings.Contains(output, "/test") {
			t.Errorf("want log to contain /test, got: %s", output)
		}
	})

	t.Run("defaults to 200", func(t *testing.T) {
		buf.Reset()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("ok"))
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/ok", nil)
		middleware.RequestLog(next).ServeHTTP(w, r)

		output := buf.String()
		if !strings.Contains(output, "200") {
			t.Errorf("want log to contain 200, got: %s", output)
		}
	})

	t.Run("logs duration", func(t *testing.T) {
		buf.Reset()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Millisecond)
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/slow", nil)
		middleware.RequestLog(next).ServeHTTP(w, r)

		output := buf.String()
		if !strings.Contains(output, "ms") && !strings.Contains(output, "µs") {
			t.Errorf("want log to contain duration, got: %s", output)
		}
	})
}

func TestRecoverer(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("test panic")
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)

	middleware.Recoverer(next).ServeHTTP(w, r)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("want status 500, got %d", w.Code)
	}
}

func TestRequestSize(t *testing.T) {
	t.Run("allows within limit", func(t *testing.T) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			buf := new(bytes.Buffer)
			n, _ := buf.ReadFrom(r.Body)
			if n != 5 {
				t.Errorf("want 5 bytes, got %d", n)
			}
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader("hello"))
		middleware.RequestSize(100)(next).ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Errorf("want status 200, got %d", w.Code)
		}
	})

	t.Run("rejects oversized body", func(t *testing.T) {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			buf := new(bytes.Buffer)
			_, err := buf.ReadFrom(r.Body)
			if err == nil {
				t.Error("expected error reading oversized body")
			}
		})

		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader("hello"))
		middleware.RequestSize(3)(next).ServeHTTP(w, r)
	})
}

func TestSetHeader(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	middleware.SetHeader("x-custom", "test-value")(next).ServeHTTP(w, r)

	if v := w.Header().Get("x-custom"); v != "test-value" {
		t.Errorf("want x-custom: test-value, got %q", v)
	}
}

func TestSetSecure(t *testing.T) {
	tests := []struct {
		name string
		tls  bool
		xfp  string
		want bool
	}{
		{"direct tls", true, "", true},
		{"forwarded https", false, "https", true},
		{"forwarded uppercase", false, "HTTPS", true},
		{"forwarded list", false, "https, http", true},
		{"forwarded http", false, "http", false},
		{"tls wins over header", true, "http", true},
		{"missing", false, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got bool
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, _ = r.Context().Value(middleware.Key("secure")).(bool)
			})

			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.tls {
				r.TLS = &tls.ConnectionState{}
			}
			if tt.xfp != "" {
				r.Header.Set("X-Forwarded-Proto", tt.xfp)
			}

			middleware.SetSecure(next).ServeHTTP(httptest.NewRecorder(), r)

			if got != tt.want {
				t.Errorf("secure = %t, want %t", got, tt.want)
			}
		})
	}
}
