package utils

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
)

// ValueSealer signs and verifies strings with HMAC-SHA256. Progress cookies
// use it so the client cannot tamper with the scenario pointer.
type ValueSealer struct{ secret []byte }

// NewSealer creates a new ValueSealer with the given secret key.
func NewSealer(secret []byte) *ValueSealer {
	return &ValueSealer{secret: secret}
}

// Seal creates a sealed value by appending an HMAC-SHA256 signature.
func (vs *ValueSealer) Seal(val string) string {
	mac := hmac.New(sha256.New, vs.secret)
	mac.Write([]byte(val))
	return fmt.Sprintf("%s.%s", val, hex.EncodeToString(mac.Sum(nil)))
}

// Unseal verifies the signature of a sealed value and returns the original value.
func (vs *ValueSealer) Unseal(val string) (string, bool) {
	id, _, ok := strings.Cut(val, ".")
	if !ok {
		return "", false
	}

	want := vs.Seal(id)
	if val != want {
		return "", false
	}

	return id, true
}

// Secret generates a random 256-bit secret for use as a signing key.
func Secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("utils: secret: %s", err)
	}
	return fmt.Sprintf("%x", b)
}
