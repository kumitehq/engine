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

// ValueSealer provides methods to sign and verify strings using HMAC-SHA256.
// This is used to create "sealed" cookies that can be verified by the server
// to prevent users from tampering with their progress (e.g., skipping tasks).
type ValueSealer struct{ secret []byte }

func NewSealer(secret []byte) *ValueSealer {
	return &ValueSealer{secret: secret}
}

func (vs *ValueSealer) Seal(val string) string {
	mac := hmac.New(sha256.New, vs.secret)
	mac.Write([]byte(val))
	return fmt.Sprintf("%s.%s", val, hex.EncodeToString(mac.Sum(nil)))
}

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

func Secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("utils: secret: %s", err)
	}
	return fmt.Sprintf("%x", b)
}
