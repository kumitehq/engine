package session

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/tjblackheart/tpg/pkg/container"
)

// GracePeriod is how long a disconnected session's shell is held for
// resume before its container returns to the pool.
const GracePeriod = 5 * time.Minute

// SweepInterval controls how often expired grace holds are reaped.
const SweepInterval = 30 * time.Second

// Session represents a terminal session. The shell (Cmd + Master) lives
// for the session's lifetime, across any number of WebSocket attachments:
// disconnect detaches (grace hold), reconnect reattaches to the same shell.
type Session struct {
	ID        string
	Container *container.Container
	Cmd       *exec.Cmd
	Master    *os.File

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

// Manager tracks sessions by resume token and manages the container pool.
// The token is the session's identity end to end: map key here, container
// name in the pool, resume capability for the client.
type Manager struct {
	pool     *container.Pool
	sessions map[string]*Session
	mu       sync.Mutex
}

// NewManager creates a session manager with a pool of `size` containers
// and starts the grace sweeper.
func NewManager(size int) *Manager {
	m := &Manager{
		pool:     container.NewPool(size),
		sessions: make(map[string]*Session),
	}

	go m.sweepLoop()

	return m
}

// Create starts a new session record keyed by resume token, with a fresh
// container from the pool.
// The shell itself is started by the caller (needs dims) and registered
// via AttachShell. On any error after Create, call Done to recycle.
func (m *Manager) Create(id string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, err := m.pool.Get(id)
	if err != nil {
		return nil, err
	}

	s := &Session{
		ID:        id,
		Container: c,
	}

	m.sessions[id] = s

	return s, nil
}

// Reattach binds a new connection to an existing live session (sticky
// resume) and makes it the current sink: all shell output from here on
// goes to the new connection only. It steals any previous attachment:
// the old detach func is returned for the caller to invoke outside the
// lock. The epoch guards stale Detach calls from the displaced handler.
func (m *Manager) Reattach(id string, conn *websocket.Conn) (s *Session, epoch int, prev func(), ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok = m.sessions[id]
	if !ok || s.Cmd == nil {
		return nil, 0, nil, false
	}
	prev = s.detach
	s.detach = func() {
		conn.Close(websocket.StatusGoingAway, "replaced")
	}
	s.setSink(conn)
	s.epoch++
	s.detached = false
	s.detachedAt = time.Time{}

	return s, s.epoch, prev, true
}

// AttachShell registers a freshly started shell on a session record
// created by Create, with conn as its first sink. Returns false if the
// record vanished mid-start (shutdown raced us) — caller must tear the
// shell down itself.
func (m *Manager) AttachShell(id string, cmd *exec.Cmd, master *os.File, conn *websocket.Conn) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[id]
	if !ok {
		return 0, false
	}
	s.Cmd = cmd
	s.Master = master
	s.detach = func() {
		conn.Close(websocket.StatusGoingAway, "replaced")
	}
	s.setSink(conn)
	s.epoch = 1
	s.detached = false

	return 1, true
}

// Lookup returns the session record for id, attached or detached —
// files persist in the container either way, so checks don't care.
// Use it for read-only operations (validation); never for piping.
func (m *Manager) Lookup(id string) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[id]
	return s, ok
}

// Detach marks a session detached (grace hold starts) — but only if epoch
// matches the caller's attachment. Stale handlers (displaced by steal,
// or racing a teardown) no-op instead of corrupting state.
func (m *Manager) Detach(id string, epoch int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[id]
	if !ok || s.epoch != epoch || s.detached {
		return
	}

	s.detached = true
	s.detachedAt = time.Now()
	s.detach = nil
	s.setSink(nil) // pump drops output until someone reattaches
}

// ShellDied tears down a session whose shell exited. The cmd pointer
// comparison guards against a stale Wait from a previous shell generation:
// only the record's current shell can trigger teardown.
func (m *Manager) ShellDied(id string, cmd *exec.Cmd) {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok || s.Cmd != cmd {
		m.mu.Unlock()
		return
	}

	master, c := s.Master, s.Container
	delete(m.sessions, id)
	m.mu.Unlock()

	if master != nil {
		master.Close()
	}

	if c != nil {
		m.pool.Done(c) // shell dead, container idle and reusable
	}
}

// Done aborts a session that never attached a shell (e.g. Start failed):
// deletes the record and returns the untouched container to the pool.
func (m *Manager) Done(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[id]
	if !ok {
		return
	}

	delete(m.sessions, id)

	if s.Container != nil {
		m.pool.Done(s.Container)
	}
}

func (s *Session) setSink(w *websocket.Conn) {
	s.sinkMu.Lock()
	defer s.sinkMu.Unlock()
	s.sink = w
}

// PumpShell starts the session's single reader pump. Exactly one pump runs
// per shell for its whole lifetime: it owns master reads, so a resumed
// attachment can never compete with a stale reader for output (which
// used to eat the first burst after every reload). Output with no
// attachment is dropped; the shell keeps running for resume.
func (m *Manager) PumpShell(s *Session) {
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := s.Master.Read(buf)
			if err != nil {
				// EIO: shell dead. Drop attachment, tear down session.
				s.setSink(nil)
				m.ShellDied(s.ID, s.Cmd)
				return
			}

			s.sinkMu.Lock()
			w := s.sink
			s.sinkMu.Unlock()

			if w == nil {
				continue
			}

			if err := w.Write(context.Background(), websocket.MessageBinary, buf[:n]); err != nil {
				// Sink dead: clear it if still current so a later
				// attach starts clean. (Detach usually beat us here.)
				s.sinkMu.Lock()
				if s.sink == w {
					s.sink = nil
				}
				s.sinkMu.Unlock()
			}
		}
	}()
}

// Abandon destroys a session immediately: drops the attachment, kills the
// shell, closes the master, and DISCARDS the container (docker kill+rm)
// rather than returning it to the pool — a wedged shell's processes (fork
// bombs and friends) survive shell death, so recycling would hand the next
// user a pre-bricked box. Reports whether a session existed; unknown tokens
// are not an error (already gone == same outcome for the caller).
// Never calls cmd.Wait: the serveFresh-spawned Wait goroutine owns reaping
// and its ShellDied safely no-ops on the deleted record (a second Wait
// would panic).
func (m *Manager) Abandon(id string) bool {
	type teardown struct {
		detach func()
		cmd    *exec.Cmd
		master *os.File
		c      *container.Container
	}
	var td teardown

	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok {
		m.mu.Unlock()
		return false
	}
	td = teardown{s.detach, s.Cmd, s.Master, s.Container}
	delete(m.sessions, id)
	m.mu.Unlock()

	if td.detach != nil {
		td.detach()
	}

	if td.master != nil {
		td.master.Close()
	}

	if td.cmd != nil && td.cmd.Process != nil {
		td.cmd.Process.Kill()
	}

	if td.c != nil {
		m.pool.Discard(td.c)
	}

	return true
}

// sweepLoop reaps grace holds that nobody resumed in time.
func (m *Manager) sweepLoop() {
	t := time.NewTicker(SweepInterval)
	defer t.Stop()
	for range t.C {
		m.sweepOnce(time.Now())
	}
}

func (m *Manager) sweepOnce(now time.Time) {
	type teardown struct {
		cmd    *exec.Cmd
		master *os.File
		c      *container.Container
	}
	var tds []teardown

	m.mu.Lock()
	for id, s := range m.sessions {
		if s.detached && now.Sub(s.detachedAt) >= GracePeriod {
			tds = append(tds, teardown{s.Cmd, s.Master, s.Container})
			delete(m.sessions, id)
		}
	}
	m.mu.Unlock()

	for _, t := range tds {
		if t.cmd != nil && t.cmd.Process != nil {
			t.cmd.Process.Kill()
		}
		if t.master != nil {
			t.master.Close()
		}
		// A pending Wait reaps the process; ShellDied then no-ops
		// on the deleted record.
		if t.c != nil {
			m.pool.Done(t.c)
		}
	}
}

// KillAll kills all containers the manager knows about: idle ones in the
// pool plus containers still checked out by sessions.
// Call on shutdown; the process is exiting, so no session survives anyway.
func (m *Manager) KillAll() {
	type teardown struct {
		detach func()
		cmd    *exec.Cmd
		master *os.File
		c      *container.Container
	}
	var tds []teardown

	m.mu.Lock()
	for _, s := range m.sessions {
		tds = append(tds, teardown{s.detach, s.Cmd, s.Master, s.Container})
	}
	m.sessions = make(map[string]*Session)
	m.mu.Unlock()

	for _, t := range tds {
		if t.detach != nil {
			t.detach()
		}
		if t.master != nil {
			t.master.Close()
		}
		if t.cmd != nil && t.cmd.Process != nil {
			t.cmd.Process.Kill()
		}
		if t.c != nil {
			m.pool.Discard(t.c)
		}
	}
	m.pool.Drain()
}
