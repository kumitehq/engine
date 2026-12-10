package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const (
	ClientHeader    = "X-Kumite-Client"
	TimestampHeader = "X-Kumite-Timestamp"
	SignatureHeader = "X-Kumite-Signature"

	clientSkew = time.Minute
)

var clientRx = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Client verifies the signed identity a front end puts on forwarded requests.
// Without a secret the headers are ignored.
func Client(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// health probes are unsigned
			if r.URL.Path == "/_/healthz" || r.URL.Path == "/_/readyz" {
				next.ServeHTTP(w, r)
				return
			}

			// no secret: nothing to verify. assume a standalone build.
			if secret == "" {
				next.ServeHTTP(w, r)
				return
			}

			// with secret: validate and fail if invalid
			name := r.Header.Get(ClientHeader)
			th, sh := r.Header.Get(TimestampHeader), r.Header.Get(SignatureHeader)

			if name == "" ||
				!clientRx.MatchString(name) ||
				!isValidSignature(secret, r.Method, r.URL.Path, th, sh) {
				log.Warn("client: rejected", "name", name, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), Key("client"), name)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ClientFromCtx returns the verified client name, or "" for a direct request.
func ClientFromCtx(ctx context.Context) string {
	name, _ := ctx.Value(Key("client")).(string)
	return name
}

func isValidSignature(secret, method, path, ts, sig string) bool {
	if ts == "" || len(ts) > 20 || len(sig) > 128 {
		return false
	}

	at, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}

	now := time.Now().Unix()
	if at < now-int64(clientSkew/time.Second) || at > now+int64(clientSkew/time.Second) {
		return false
	}

	got, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}

	return hmac.Equal(got, sign(secret, method, path, ts))
}

func sign(secret, method, path, ts string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(method))
	mac.Write([]byte("\n"))
	mac.Write([]byte(path))
	mac.Write([]byte("\n"))
	mac.Write([]byte(ts))
	return mac.Sum(nil)
}
