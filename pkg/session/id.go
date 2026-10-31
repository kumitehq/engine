package session

import (
	"crypto/rand"
	"fmt"
)

// ID is an unguessable 128-bit session id.
type ID string

// NewID returns a new random session id.
func NewID() ID {
	b := make([]byte, 16)
	rand.Read(b)
	return ID(fmt.Sprintf("%x", b))
}

func (id ID) IsValid() bool  { return idRx.MatchString(string(id)) }
func (id ID) String() string { return string(id) }
