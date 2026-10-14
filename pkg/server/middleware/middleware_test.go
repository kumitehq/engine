package middleware_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tjblackheart/tpg/pkg/logger"
	"github.com/tjblackheart/tpg/pkg/server/middleware"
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

// func TestNoCache(t *testing.T) {
// 	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 		w.WriteHeader(http.StatusOK)
// 	})

// 	w := httptest.NewRecorder()
// 	r := httptest.NewRequest("GET", "/", nil)
// 	middleware.NoCache(next).ServeHTTP(w, r)

// 	if v := w.Header().Get("cache-control"); v != "no-cache, no-store, must-revalidate" {
// 		t.Errorf("want cache-control header, got %q", v)
// 	}
// 	if v := w.Header().Get("pragma"); v != "no-cache" {
// 		t.Errorf("want pragma header, got %q", v)
// 	}
// 	if v := w.Header().Get("expires"); v != "0" {
// 		t.Errorf("want expires header, got %q", v)
// 	}
// }

// func TestRequireLocale(t *testing.T) {
// 	tests := []struct {
// 		name   string
// 		locale string
// 		code   int
// 	}{
// 		{"valid de", "de", 200},
// 		{"valid en", "en", 200},
// 		{"invalid tr", "tr", 302},
// 	}

// 	for _, tt := range tests {
// 		t.Run(tt.name, func(t *testing.T) {
// 			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 				fmt.Fprint(w, "ok")
// 			})

// 			locales := []language.Tag{language.German, language.English}

// 			w := httptest.NewRecorder()
// 			r := httptest.NewRequest("GET", fmt.Sprintf("/%s", tt.locale), nil)
// 			r.SetPathValue("locale", tt.locale)
// 			middleware.RequireLocale(locales)(next).ServeHTTP(w, r)

// 			if w.Code != tt.code {
// 				t.Errorf("want status %d, got %d", tt.code, w.Code)
// 			}
// 		})
// 	}
// }

// func TestCanonicalizedRealIP(t *testing.T) {
// 	tests := []struct {
// 		name   string
// 		remote string
// 		want   string
// 	}{
// 		{"ipv4", "10.0.0.1", "10.0.0.1"},
// 		{"ipv6 full", "2001:db8::1", "2001:db8::"},
// 		{"ipv6 /64 prefix", "2001:db8::", "2001:db8::"},
// 		{"empty", "", ""},
// 	}

// 	for _, tt := range tests {
// 		t.Run(tt.name, func(t *testing.T) {
// 			r := httptest.NewRequest("GET", "/", nil)
// 			r.RemoteAddr = tt.remote
// 			got, err := middleware.CanonicalizedRealIP(r)
// 			if err != nil {
// 				t.Fatalf("unexpected error: %v", err)
// 			}
// 			if got != tt.want {
// 				t.Errorf("want %q, got %q", tt.want, got)
// 			}
// 		})
// 	}
// }

// func TestRequireAuth(t *testing.T) {
// 	auth := auth.New("test-secret", "test")

// 	t.Run("missing token", func(t *testing.T) {
// 		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 			t.Error("next handler should not be called")
// 		})

// 		w := httptest.NewRecorder()
// 		r := httptest.NewRequest("GET", "/", nil)
// 		middleware.RequireAuth(auth)(next).ServeHTTP(w, r)

// 		if w.Code != http.StatusUnauthorized {
// 			t.Errorf("want status 401, got %d", w.Code)
// 		}
// 	})

// 	t.Run("valid token", func(t *testing.T) {
// 		u := &models.User{Username: "test"}
// 		token, err := auth.GenerateToken(u)
// 		if err != nil {
// 			t.Fatal(err)
// 		}

// 		called := false
// 		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 			called = true
// 		})

// 		w := httptest.NewRecorder()
// 		r := httptest.NewRequest("GET", "/", nil)
// 		r.Header.Set("Authorization", "Bearer "+string(token))

// 		middleware.RequireAuth(auth)(next).ServeHTTP(w, r)

// 		if !called {
// 			t.Error("next handler should have been called")
// 		}
// 	})
// }
