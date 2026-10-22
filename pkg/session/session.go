package session

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/tjblackheart/tpg/pkg/container"
	"github.com/tjblackheart/tpg/pkg/logger"
)

var (
	log  = logger.New("session")
	idRx = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// ID is an unguessable 128-bit session id.
type ID string

// NewID returns a new random session id.
func NewID() ID {
	b := make([]byte, 16)
	rand.Read(b)
	return ID(fmt.Sprintf("%x", b))
}

func (id ID) Valid() bool    { return idRx.MatchString(string(id)) }
func (id ID) String() string { return string(id) }

// GracePeriod is how long a disconnected session's shell is held for
// resume before its container returns to the pool.
const GracePeriod = 5 * time.Minute

// SweepInterval controls how often expired grace holds are reaped.
const SweepInterval = 30 * time.Second

// Session represents a terminal session. The shell (Cmd + Master) lives
// for the session's lifetime, across any number of WebSocket attachments:
// disconnect detaches (grace hold), reconnect reattaches to the same shell.
type Session struct {
	ID        ID // identity end to end: map key, container name, resume
	Container *container.Container
	Cmd       *exec.Cmd
	Master    *os.File

	lines   []string // Lines holds all input lines captured in this session.
	linesMu sync.Mutex

	lastActive atomic.Int64 // unix nanos; touched on traffic (reaping chunk)
	detached   bool
	detachedAt time.Time
	epoch      int
	detach     func() // closes the current WS conn; set on attach

	// sink is the current attachment: the one and only destination the
	// pump writes shell output to. Exactly one reader (the pump) and one
	// sink exist per shell, so resumed attachments can never split
	// output with stale readers.
	sinkMu sync.Mutex
	sink   *websocket.Conn
}

// Lines returns a snapshot of the input lines captured for this session.
func (s *Session) Lines() []string {
	s.linesMu.Lock()
	defer s.linesMu.Unlock()
	return append([]string(nil), s.lines...)
}

// AppendLine records one input line. Called by the WebSocket write loop.
func (s *Session) AppendLine(line string) {
	log.Debugf("%s: line %q", s.ID, line)

	s.linesMu.Lock()
	defer s.linesMu.Unlock()
	s.lines = append(s.lines, line)
}

// ResetLines drops the captured lines, so the next scenario starts clean.
func (s *Session) ResetLines() {
	s.linesMu.Lock()
	n := len(s.lines)
	s.lines = nil
	s.linesMu.Unlock()

	log.Debugf("%s: reset %d lines", s.ID, n)
}

func (s *Session) setSink(w *websocket.Conn) {
	s.sinkMu.Lock()
	defer s.sinkMu.Unlock()
	s.sink = w
}
