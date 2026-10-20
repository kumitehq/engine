package session

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/tjblackheart/tpg/pkg/container"
)

// Manager tracks sessions by session id and manages the container pool.
// The id is the identity end to end: map key here, container name in the
// pool, resume capability for the client.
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

// Create starts a new session keyed by sessionID, with a fresh container
// from the pool. The shell itself is started by the caller (needs dims) and
// registered via AttachShell. On any error after Create, call Done to recycle.
func (m *Manager) Create(sessionID string) (*Session, error) {
	log.Debugf("session: create %s", sessionID)

	m.mu.Lock()
	defer m.mu.Unlock()

	c, err := m.pool.Get(sessionID)
	if err != nil {
		return nil, err
	}

	s := &Session{
		ID:        sessionID,
		Container: c,
	}

	m.sessions[sessionID] = s

	return s, nil
}

// Reattach binds a new connection to an existing live session (sticky
// resume) and makes it the current sink: all shell output from here on
// goes to the new connection only. It steals any previous attachment:
// the old detach func is returned for the caller to invoke outside the
// lock. The epoch guards stale Detach calls from the displaced handler.
func (m *Manager) Reattach(sessionID string, conn *websocket.Conn) (s *Session, epoch int, prev func(), ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok = m.sessions[sessionID]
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
// record vanished mid-start (shutdown raced us).
// Caller must tear the shell down itself.
func (m *Manager) AttachShell(sessionID string, cmd *exec.Cmd, master *os.File, conn *websocket.Conn) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[sessionID]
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

// Lookup returns the session record for sessionID, attached or detached.
// Files persist in the container either way, so checks don't care.
//
// Note: Use it for read-only operations (validation), never for piping.
func (m *Manager) Lookup(sessionID string) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[sessionID]
	return s, ok
}

// Detach marks a session detached (grace hold starts), but only if epoch
// matches the caller's attachment. Stale handlers (displaced by steal,
// or racing a teardown) no-op instead of corrupting state.
func (m *Manager) Detach(sessionID string, epoch int) {
	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	if !ok || s.epoch != epoch || s.detached {
		m.mu.Unlock()
		return
	}

	s.detached = true
	s.detachedAt = time.Now()
	s.detach = nil
	s.setSink(nil) // pump drops output until someone reattaches
	m.mu.Unlock()

	log.Debugf("session: detached %s epoch=%d", sessionID, epoch)
}

// ShellDied tears down a session whose shell exited. The cmd pointer
// comparison guards against a stale Wait from a previous shell generation:
// only the record's current shell can trigger teardown.
func (m *Manager) ShellDied(sessionID string, cmd *exec.Cmd) {
	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	if !ok || s.Cmd != cmd {
		m.mu.Unlock()
		return
	}

	master, c := s.Master, s.Container
	delete(m.sessions, sessionID)
	m.mu.Unlock()

	log.Debugf("session: shell died %s", sessionID)

	if master != nil {
		master.Close()
	}

	if c != nil {
		m.pool.Done(c) // shell dead, container idle and reusable
	}
}

// Done aborts a session that never attached a shell (e.g. Start failed):
// deletes the record and returns the untouched container to the pool.
func (m *Manager) Done(sessionID string) {
	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	if !ok {
		m.mu.Unlock()
		return
	}

	delete(m.sessions, sessionID)
	m.mu.Unlock()

	if s.Container != nil {
		m.pool.Done(s.Container)
	}

	log.Debugf("session: done %s", sessionID)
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
// rather than returning it to the pool. A wedged shell's processes (fork
// bombs and friends) survive shell death, so recycling would hand the next
// user a pre-bricked box. Reports whether a session existed; unknown ids
// are not an error (already gone == same outcome for the caller).
//
// Never calls cmd.Wait: the serveFresh-spawned Wait goroutine owns reaping
// and its ShellDied safely no-ops on the deleted record (a second Wait
// would panic).
func (m *Manager) Abandon(sessionID string) bool {
	type teardown struct {
		detach func()
		cmd    *exec.Cmd
		master *os.File
		c      *container.Container
	}
	var td teardown

	m.mu.Lock()
	s, ok := m.sessions[sessionID]
	if !ok {
		m.mu.Unlock()
		return false
	}

	td = teardown{s.detach, s.Cmd, s.Master, s.Container}
	delete(m.sessions, sessionID)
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

	log.Debugf("session: abandon %s", sessionID)

	return true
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

	log.Debugf("session: kill all (%d sessions)", len(tds))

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
		sessionID string
		cmd       *exec.Cmd
		master    *os.File
		c         *container.Container
	}
	var tds []teardown

	m.mu.Lock()
	for sessionID, s := range m.sessions {
		if s.detached && now.Sub(s.detachedAt) >= GracePeriod {
			tds = append(tds, teardown{sessionID, s.Cmd, s.Master, s.Container})
			delete(m.sessions, sessionID)
		}
	}
	m.mu.Unlock()

	for _, t := range tds {
		log.Debugf("session: reaped %s after grace", t.sessionID)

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
