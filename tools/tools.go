package tools

import (
	"crypto/rand"
	"fmt"
)

// ID returns an unguessable random hex token (16 bytes = 128 bits).
// Session IDs double as resume capabilities — whoever presents one
// reattaches to the shell — so 6-byte IDs are not enough.
func ID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}
