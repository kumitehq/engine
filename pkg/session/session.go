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
	"github.com/tjblackheart/kumite-engine/pkg/container"
	"github.com/tjblackheart/kumite-engine/pkg/logger"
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

func (id ID) IsValid() bool  { return idRx.MatchString(string(id)) }
func (id ID) String() string { return string(id) }

// GracePeriod is how long a disconnected shell is held for resume before
// its container returns to the pool.
const GracePeriod = 5 * time.Minute

// SweepInterval controls how often expired grace holds are reaped.
const SweepInterval = 30 * time.Second

// Session is a terminal session. The shell lives across attachments:
// disconnect detaches, reconnect reattaches to the same shell.
type Session struct {
	ID        ID // map key, container name, and resume token
	Container *container.Container
	Cmd       *exec.Cmd
	Master    *os.File

	lines   []string
	linesMu sync.Mutex

	lastActive atomic.Int64 // unix nanos
	detached   bool
	detachedAt time.Time
	epoch      int
	detach     func() // closes the current WebSocket

	// sink is the current attachment and the only destination the pump writes
	// to. One reader and one sink per shell keep resumed attachments from
	// splitting output with stale readers.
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
	log.Debug("line", "id", s.ID, "text", line)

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

	log.Debug("reset", "id", s.ID, "lines", n)
}

func (s *Session) setSink(w *websocket.Conn) {
	s.sinkMu.Lock()
	defer s.sinkMu.Unlock()
	s.sink = w
}
