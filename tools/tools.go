package tools

import (
	"crypto/rand"
	"fmt"
	"regexp"
)

// validResumeToken bounds session tokens: long hex only, so the id is
// unguessable (it doubles as the resume capability) and safe for
// docker --name. Anything else gets a fresh server-side id (no resume).
var tokenRx = regexp.MustCompile(`^[0-9a-fA-F]{8,64}$`)

// NewToken returns an unguessable random hex token (16 bytes = 128 bits).
// Session IDs double as resume capabilities — whoever presents one
// reattaches to the shell — so 6-byte IDs are not enough.
func NewToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func ValidToken(token string) bool {
	return tokenRx.MatchString(token)
}
