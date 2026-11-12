package session

import (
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

const (
	// GracePeriod is how long a disconnected shell is held for resume before
	// its container returns to the pool.
	GracePeriod = 5 * time.Minute

	// IdleTimeout is how long a live session may go without input.
	IdleTimeout = 15 * time.Minute

	// MaxLifetime is the longest a live session may stay open.
	MaxLifetime = 2 * time.Hour

	// SweepInterval controls how often sessions are checked.
	SweepInterval = 30 * time.Second
)

var (
	log  = logger.New("session")
	idRx = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// Session is a terminal session. The shell lives across attachments:
// disconnect detaches, reconnect reattaches to the same shell.
type Session struct {
	ID        ID // map key, container name, and resume token
	Container *container.Container
	Cmd       *exec.Cmd
	Master    *os.File

	// Scenario is the id the container was last seeded with. Guarded by the
	// manager: use Manager.Scenario and Manager.SetScenario.
	Scenario string

	lines   []string
	linesMu sync.Mutex

	createdAt  time.Time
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

// Touch records input activity without capturing a line.
func (s *Session) Touch() {
	s.lastActive.Store(time.Now().UnixNano())
}

// AppendLine records one input line. Called by the WebSocket write loop.
func (s *Session) AppendLine(line string) {
	log.Debug("line", "id", s.ID, "text", line)
	s.Touch()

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

// expired reports whether a live session is past its idle or total limit.
func (s *Session) expired(now time.Time) bool {
	return s.expiredReason(now) != ""
}

// expiredReason names the limit a live session is past, or "" while it is
// within both. A session with no creation time is treated as current.
func (s *Session) expiredReason(now time.Time) string {
	if s.createdAt.IsZero() {
		return ""
	}
	if now.Sub(s.createdAt) >= MaxLifetime {
		return "lifetime"
	}
	last := s.lastActive.Load()
	if last == 0 {
		if now.Sub(s.createdAt) >= IdleTimeout {
			return "idle"
		}
		return ""
	}
	if now.Sub(time.Unix(0, last)) >= IdleTimeout {
		return "idle"
	}
	return ""
}

// closeSink closes the current attachment, if any. The pump drops a dead
// socket on its own; this is for manager-initiated teardown.
func (s *Session) closeSink(code websocket.StatusCode, reason string) {
	s.sinkMu.Lock()
	w := s.sink
	s.sink = nil
	s.sinkMu.Unlock()

	if w != nil {
		_ = w.Close(code, reason)
	}
}
