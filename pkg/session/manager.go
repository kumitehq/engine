package session

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/kumitehq/engine/pkg/container"
	"github.com/kumitehq/engine/pkg/env"
)

// Manager owns live sessions and the container pool. The session ID is the
// key everywhere: map entry, container name, and client resume token.
type Manager struct {
	pool     *container.Pool
	sessions map[ID]*Session
	mu       sync.Mutex
	grace    time.Duration
	sweep    time.Duration
}

// SessionLimits is the runtime session timing configuration.
type SessionLimits struct {
	GraceSeconds       int `json:"grace_seconds"`
	SweepSeconds       int `json:"sweep_seconds"`
	IdleTimeoutSeconds int `json:"idle_timeout_seconds"`
	MaxLifetimeSeconds int `json:"max_lifetime_seconds"`
}

// Status describes the broad overview of currently managed sessions.
type Status struct {
	Live     int            `json:"live"`
	Attached int            `json:"attached"`
	Detached int            `json:"detached"`
	Sessions []SessionState `json:"sessions"`
	Limits   SessionLimits  `json:"limits"`
}

// SessionState holds detailed info for each session the manager handles.
type SessionState struct {
	ID          string `json:"id"`
	Scenario    string `json:"scenario"`
	Attached    bool   `json:"attached"`
	IdleSeconds int    `json:"idle_seconds"`
	AgeSeconds  int    `json:"age_seconds"`
}

// NewManager creates a session manager with a pool of `size` containers
// and starts the grace sweeper.
func NewManager(size int) *Manager {
	m := &Manager{
		pool:     container.NewPool(size),
		sessions: make(map[ID]*Session),
		grace:    env.SessionGrace(),
		sweep:    env.SessionSweep(),
	}

	go m.sweepLoop()

	return m
}

// Len is the number of live sessions.
func (m *Manager) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// Create reserves a container and records a session. The caller starts the
// shell and registers it with AttachShell; on error, call Done.
func (m *Manager) Create(id ID, spec container.Spec) (*Session, error) {
	log.Debug("create", "id", id, "image", spec.Image)

	m.mu.Lock()
	defer m.mu.Unlock()

	c, err := m.pool.Get(spec)
	if err != nil {
		return nil, err
	}

	// Remove any leftovers that might be still around around before recycling,
	// as HOME=/tmp.
	if err := c.Reset(); err != nil {
		log.Warnf("create: reset container %s: %v", c.ID, err)
		m.pool.Discard(c)
		if c, err = m.pool.Get(spec); err != nil {
			return nil, err
		}

		if err := c.Reset(); err != nil {
			m.pool.Discard(c)
			return nil, fmt.Errorf("reset container: %w", err)
		}
	}

	// Name is cosmetic: it keeps docker ps mapped to the session.
	if err := c.Rename("kumite-user-" + id.String()); err != nil {
		log.Debug("rename", "id", id, "err", err)
	}

	s := &Session{
		ID:        id,
		Container: c,
		createdAt: time.Now(),
	}

	m.sessions[id] = s

	return s, nil
}

// Reattach points a new connection at a live shell and returns the old detach
// func. The caller invokes it after unlocking to close the stale connection.
// The epoch rejects late Detach calls from the displaced handler.
func (m *Manager) Reattach(id ID, conn *websocket.Conn) (s *Session, epoch int, prev func(), ok bool) {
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
	s.Touch() // reattaching counts as activity

	return s, s.epoch, prev, true
}

// AttachShell registers a freshly started shell on a session from Create,
// with conn as its first sink. It returns false if the record vanished
// mid-start. The caller must tear the shell down itself.
func (m *Manager) AttachShell(id ID, cmd *exec.Cmd, master *os.File, conn *websocket.Conn) (int, bool) {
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
	s.Touch()

	return 1, true
}

// Scenario returns the scenario a session was seeded with.
func (m *Manager) Scenario(id ID) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[id]
	if !ok {
		return "", false
	}
	return s.Scenario, true
}

// SetScenario records the scenario a session was just seeded with.
func (m *Manager) SetScenario(id ID, scenario string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.sessions[id]; ok {
		s.Scenario = scenario
	}
}

// Lookup returns the session for id, attached or detached. Use it for
// validation, never for piping.
func (m *Manager) Lookup(id ID) (*Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.sessions[id]
	return s, ok
}

// Detach starts the grace hold, but only if epoch matches the caller's
// attachment. Stale handlers no-op instead of corrupting state.
func (m *Manager) Detach(id ID, epoch int) {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok || s.epoch != epoch || s.detached {
		m.mu.Unlock()
		return
	}

	s.detached = true
	s.detachedAt = time.Now()
	s.detach = nil
	s.setSink(nil) // drop output until someone reattaches
	m.mu.Unlock()

	log.Debug("detached", "id", id, "epoch", epoch)
}

// ShellDied tears down a session whose shell exited. The cmd check rejects a
// stale Wait from a previous shell generation.
func (m *Manager) ShellDied(id ID, cmd *exec.Cmd) {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok || s.Cmd != cmd {
		m.mu.Unlock()
		return
	}

	master, c := s.Master, s.Container
	delete(m.sessions, id)
	m.mu.Unlock()

	log.Debug("shell died", "id", id)

	if master != nil {
		master.Close()
	}

	if c != nil {
		m.pool.Done(c) // shell dead, container idle and reusable
	}
}

// Done aborts a session that never attached a shell (e.g. Start failed):
// deletes the record and returns the untouched container to the pool.
func (m *Manager) Done(id ID) {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok {
		m.mu.Unlock()
		return
	}

	delete(m.sessions, id)
	m.mu.Unlock()

	if s.Container != nil {
		m.pool.Done(s.Container)
	}

	log.Debug("done", "id", id)
}

// StartOutput starts the session's only reader. It owns master reads, so a
// resumed attachment cannot compete with a stale reader. Output with no
// attachment is dropped; the shell keeps running.
func (m *Manager) StartOutput(s *Session) {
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

// Abandon destroys a session and discards its container. A wedged shell can
// leave processes behind, so recycling could hand the next user a broken box.
// It reports whether a session existed.
//
// It never calls cmd.Wait: the serveFresh goroutine owns reaping, and a
// second Wait would panic.
func (m *Manager) Abandon(id ID) bool {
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

	log.Debug("abandon", "id", id)

	return true
}

// Teardown removes all containers the manager knows about: idle ones in the
// pool plus containers still checked out by sessions.
// Called on shutdown - the process is exiting, so no session survives anyway.
func (m *Manager) Teardown() {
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
	m.sessions = make(map[ID]*Session)
	m.mu.Unlock()

	log.Debug("removing stale containers", "count", len(tds))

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

// Status returns the current snapshot info of all managed sessions.
func (m *Manager) Status() *Status {
	m.mu.Lock()
	defer m.mu.Unlock()

	status := &Status{
		Live:     len(m.sessions),
		Sessions: make([]SessionState, 0, len(m.sessions)),
		Limits: SessionLimits{
			GraceSeconds:       int(m.grace / time.Second),
			SweepSeconds:       int(m.sweep / time.Second),
			IdleTimeoutSeconds: int(env.SessionIdleTimeout() / time.Second),
			MaxLifetimeSeconds: int(env.SessionMaxLifetime() / time.Second),
		},
	}

	now := time.Now()
	for id, s := range m.sessions {
		if s.detached {
			status.Detached++
		} else {
			status.Attached++
		}

		cur := SessionState{ID: string(id), Scenario: s.Scenario, Attached: !s.detached}

		if !s.createdAt.IsZero() {
			cur.AgeSeconds = int(now.Sub(s.createdAt).Seconds())
		}

		if last := s.lastActive.Load(); last != 0 {
			cur.IdleSeconds = int(now.Sub(time.Unix(0, last)).Seconds())
		} else {
			cur.IdleSeconds = cur.AgeSeconds
		}

		if cur.AgeSeconds < 0 {
			cur.AgeSeconds = 0
		}

		if cur.IdleSeconds < 0 {
			cur.IdleSeconds = 0
		}

		status.Sessions = append(status.Sessions, cur)
	}

	sort.Slice(status.Sessions, func(i, j int) bool {
		return status.Sessions[i].ID < status.Sessions[j].ID
	})

	return status
}

// sweepLoop clears detached sessions whose resume window has passed.
func (m *Manager) sweepLoop() {
	t := time.NewTicker(m.sweep)
	defer t.Stop()
	for range t.C {
		m.sweepOnce(time.Now())
	}
}

func (m *Manager) sweepOnce(now time.Time) {
	type teardown struct {
		id     ID
		cmd    *exec.Cmd
		master *os.File
		c      *container.Container
		sess   *Session
		reason string
	}
	var tds []teardown

	m.mu.Lock()
	for id, s := range m.sessions {
		if s.detached {
			if now.Sub(s.detachedAt) >= m.grace {
				tds = append(tds, teardown{id, s.Cmd, s.Master, s.Container, s, "grace"})
				delete(m.sessions, id)
			}
			continue
		}
		if reason := s.expiredReason(now); reason != "" {
			tds = append(tds, teardown{id, s.Cmd, s.Master, s.Container, s, reason})
			delete(m.sessions, id)
		}
	}
	m.mu.Unlock()

	for _, t := range tds {
		log.Debug("sweep", "id", t.id, "reason", t.reason)

		if t.sess != nil {
			t.sess.closeSink(websocket.StatusGoingAway, closeReason(t.reason))
		}
		if t.cmd != nil && t.cmd.Process != nil {
			t.cmd.Process.Kill()
		}
		if t.master != nil {
			t.master.Close()
		}
		// A pending Wait observes the exit; ShellDied then no-ops
		// on the deleted record.
		if t.c != nil {
			m.pool.Done(t.c)
		}
	}
}

// closeReason is the user-facing close reason when a session reaches a limit.
func closeReason(reason string) string {
	switch reason {
	case "idle":
		return fmt.Sprintf("Session closed after %s of inactivity. Reload to start again.", humanDuration(env.SessionIdleTimeout()))
	case "lifetime":
		return fmt.Sprintf("Session reached its maximum lifetime of %s. Reload to start again.", humanDuration(env.SessionMaxLifetime()))
	default:
		return "Session ended. Reload to start again."
	}
}

// humanDuration formats a configured limit as words for close messages.
func humanDuration(d time.Duration) string {
	total := int64(d / time.Second)
	if total <= 0 {
		return d.String()
	}
	var parts []string
	if h := total / 3600; h > 0 {
		parts = append(parts, pluralUnit(h, "hour"))
	}
	if m := (total % 3600) / 60; m > 0 {
		parts = append(parts, pluralUnit(m, "minute"))
	}
	if s := total % 60; s > 0 {
		parts = append(parts, pluralUnit(s, "second"))
	}
	return strings.Join(parts, " ")
}

func pluralUnit(n int64, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
