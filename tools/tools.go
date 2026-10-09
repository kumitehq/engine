package tools

import (
	"crypto/rand"
	"fmt"
)

func ID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}
