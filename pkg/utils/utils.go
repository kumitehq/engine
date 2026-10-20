package utils

import (
	"crypto/rand"
	"fmt"
	"log"
	"regexp"
)

var sessionIDRx = regexp.MustCompile(`^[0-9a-fA-F]{8,64}$`)

// NewSessionID returns an unguessable 128-bit session id. It doubles as the
// resume capability, so 6 bytes is not enough.
func NewSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func ValidSessionID(sessionID string) bool {
	return sessionIDRx.MatchString(sessionID)
}

func Secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatalf("utils: secret: %s", err)
	}
	return fmt.Sprintf("%x", b)
}
