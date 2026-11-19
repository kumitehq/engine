package middleware_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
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
		r.RemoteAddr = "192.0.2.10:1234"
		r.Header.Set("X-Real-IP", "10.0.0.1")
		middleware.RequestLog(next).ServeHTTP(w, r)

		output := buf.String()
		if !strings.Contains(output, "404") {
			t.Errorf("want log to contain 404, got: %s", output)
		}
		if !strings.Contains(output, "192.0.2.10") || strings.Contains(output, "192.0.2.10:1234") {
			t.Errorf("want a bare origin address, got: %s", output)
		}
		if strings.Contains(output, "10.0.0.1") {
			t.Errorf("X-Real-IP was trusted: %s", output)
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

func signRequest(secret, method, path string, at time.Time) (string, string) {
	ts := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(method + "\n" + path + "\n" + ts))
	return ts, hex.EncodeToString(mac.Sum(nil))
}

func TestClient(t *testing.T) {
	const secret = "shared-secret"

	t.Run("ignored without a secret", func(t *testing.T) {
		var got string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = middleware.ClientFromCtx(r.Context())
		})

		r := httptest.NewRequest("GET", "/app", nil)
		r.Header.Set(middleware.ClientHeader, "web")
		middleware.Client("")(next).ServeHTTP(httptest.NewRecorder(), r)

		if got != "" {
			t.Errorf("client = %q, want empty", got)
		}
	})

	t.Run("rejects a request with no client header", func(t *testing.T) {
		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		})

		r := httptest.NewRequest("GET", "/app", nil)
		w := httptest.NewRecorder()
		middleware.Client(secret)(next).ServeHTTP(w, r)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
		if called {
			t.Error("next handler should not be called")
		}
	})

	t.Run("allows health probes without a signature", func(t *testing.T) {
		for _, path := range []string{"/_/healthz", "/_/readyz"} {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
			})

			w := httptest.NewRecorder()
			middleware.Client(secret)(next).ServeHTTP(w, httptest.NewRequest("GET", path, nil))

			if w.Code != http.StatusOK || !called {
				t.Errorf("%s = %d, called=%v; want 200 and next", path, w.Code, called)
			}
		}
	})

	t.Run("accepts a signed request", func(t *testing.T) {
		var got string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = middleware.ClientFromCtx(r.Context())
		})

		r := httptest.NewRequest("GET", "/app", nil)
		ts, sig := signRequest(secret, "GET", "/app", time.Now())
		r.Header.Set(middleware.ClientHeader, "web")
		r.Header.Set(middleware.TimestampHeader, ts)
		r.Header.Set(middleware.SignatureHeader, sig)

		w := httptest.NewRecorder()
		middleware.Client(secret)(next).ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
		if got != "web" {
			t.Errorf("client = %q, want web", got)
		}
	})

	t.Run("rejects a bad signature", func(t *testing.T) {
		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		})

		r := httptest.NewRequest("GET", "/app", nil)
		ts, _ := signRequest(secret, "GET", "/app", time.Now())
		r.Header.Set(middleware.ClientHeader, "web")
		r.Header.Set(middleware.TimestampHeader, ts)
		r.Header.Set(middleware.SignatureHeader, strings.Repeat("0", 64))

		w := httptest.NewRecorder()
		middleware.Client(secret)(next).ServeHTTP(w, r)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
		if called {
			t.Error("next handler should not be called")
		}
	})

	t.Run("rejects a stale timestamp", func(t *testing.T) {
		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		})

		r := httptest.NewRequest("GET", "/app", nil)
		ts, sig := signRequest(secret, "GET", "/app", time.Now().Add(-2*time.Minute))
		r.Header.Set(middleware.ClientHeader, "web")
		r.Header.Set(middleware.TimestampHeader, ts)
		r.Header.Set(middleware.SignatureHeader, sig)

		w := httptest.NewRecorder()
		middleware.Client(secret)(next).ServeHTTP(w, r)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
		if called {
			t.Error("next handler should not be called")
		}
	})

	t.Run("rejects a signature for another path", func(t *testing.T) {
		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		})

		r := httptest.NewRequest("GET", "/app/other", nil)
		ts, sig := signRequest(secret, "GET", "/app", time.Now())
		r.Header.Set(middleware.ClientHeader, "web")
		r.Header.Set(middleware.TimestampHeader, ts)
		r.Header.Set(middleware.SignatureHeader, sig)

		w := httptest.NewRecorder()
		middleware.Client(secret)(next).ServeHTTP(w, r)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
		if called {
			t.Error("next handler should not be called")
		}
	})

	t.Run("rejects a malformed name", func(t *testing.T) {
		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		})

		r := httptest.NewRequest("GET", "/app", nil)
		ts, sig := signRequest(secret, "GET", "/app", time.Now())
		r.Header.Set(middleware.ClientHeader, "Web Shell")
		r.Header.Set(middleware.TimestampHeader, ts)
		r.Header.Set(middleware.SignatureHeader, sig)

		w := httptest.NewRecorder()
		middleware.Client(secret)(next).ServeHTTP(w, r)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
		if called {
			t.Error("next handler should not be called")
		}
	})
}

func TestRequestLogSuppressedForClient(t *testing.T) {
	var buf bytes.Buffer
	l := logger.New("test")
	l.SetOutput(&buf)
	middleware.SetLogger(l)
	defer middleware.SetLogger(logger.New("mw"))

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	// A direct request must still log.
	middleware.RequestLog(next).ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequest("GET", "/app", nil))

	if !strings.Contains(buf.String(), "request") {
		t.Errorf("plain request should be logged, got %q", buf.String())
	}

	buf.Reset()
	ts, sig := signRequest("s", "GET", "/app", time.Now())
	r := httptest.NewRequest("GET", "/app", nil)
	r.Header.Set(middleware.ClientHeader, "web")
	r.Header.Set(middleware.TimestampHeader, ts)
	r.Header.Set(middleware.SignatureHeader, sig)

	var called bool
	next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	middleware.Client("s")(middleware.RequestLog(next)).ServeHTTP(httptest.NewRecorder(), r)

	if !called {
		t.Fatal("next handler should be called")
	}
	if buf.String() != "" {
		t.Errorf("verified client should not be access-logged, got %q", buf.String())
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
