package session

import (
	"sync"

	"github.com/tjblackheart/tpg/container"
)

// Session represents an active terminal session.
type Session struct {
	ID        string
	Container *container.Container
}

// Manager tracks active sessions and manages the container pool.
type Manager struct {
	pool     *container.Pool
	sessions map[string]*Session
	mu       sync.Mutex
}

// New creates a session manager with a pool of `size` pre-warmed containers.
func New(size int) *Manager {
	return &Manager{
		pool:     container.NewPool(size),
		sessions: make(map[string]*Session),
	}
}

// Create starts a new session with a bash shell.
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

// Done returns a container to the pool and removes the session.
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

// Close kills all containers the manager knows about: idle ones in the
// pool plus containers still checked out by active sessions.
// Call on shutdown; the process is exiting, so no session survives anyway.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, s := range m.sessions {
		if s.Container != nil {
			s.Container.Kill()
		}
	}
	m.sessions = make(map[string]*Session)
	m.pool.Drain()
}
