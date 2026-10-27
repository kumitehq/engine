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

var clientNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Client verifies the signed identity a front end puts on forwarded requests.
// Without a secret the headers are ignored: a public engine must not trust a
// value any visitor can set.
func Client(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := r.Header.Get(ClientHeader)
			if name == "" || secret == "" {
				next.ServeHTTP(w, r)
				return
			}

			if !clientNameRE.MatchString(name) ||
				!validSignature(secret, r.Method, r.URL.Path,
					r.Header.Get(TimestampHeader), r.Header.Get(SignatureHeader)) {
				log.Warn("client: rejected", "name", name, "path", r.URL.Path)
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), Key("client"), name)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ClientFrom reports the verified client name, or "" for a direct request.
func ClientFrom(ctx context.Context) string {
	name, _ := ctx.Value(Key("client")).(string)
	return name
}

func validSignature(secret, method, path, ts, sig string) bool {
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
