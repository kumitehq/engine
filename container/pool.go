package container

import (
	"errors"
	"sync"
)

// ErrPoolExhausted is returned when all live container slots are in use.
// The pool refuses to create more rather than oversubscribing the host.
var ErrPoolExhausted = errors.New("container pool exhausted")

// Pool manages a fixed-size FIFO pool of containers.
// size caps TOTAL live containers (idle + checked out), not just idle
// ones — without this, N concurrent users means N containers and the
// host dies (1000 users = 1000 × memory/cpus).
type Pool struct {
	mu         sync.Mutex
	containers []*Container
	size       int
	live       int // created and not yet destroyed
}

// NewPool creates a pool that keeps at most `size` containers alive.
func NewPool(size int) *Pool {
	return &Pool{
		containers: make([]*Container, 0, size),
		size:       size,
	}
}

// Get returns an idle container from the pool, removing it.
// If no idle container exists and fewer than size containers are live,
// a new one is created. Otherwise ErrPoolExhausted — the caller turns
// the client away instead of oversubscribing the host.
//
// token is the session's resume token: it names new containers and renames
// reused ones, so `docker ps` stays a truthful session map. Get does not
// look anything up by id — session lookup lives in the session Manager
// (Reattach); the pool only manages container lifetimes.
func (p *Pool) Get(token string) (*Container, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	// pool has idle containers: pop the oldest one and rename it to the
	// current session so `docker ps` stays a truthful session map.
	// A rename failure is cosmetic (Exec/Kill use the struct ID),
	// so it never fails the checkout.
	if len(p.containers) > 0 {
		c := p.containers[0]
		p.containers[0] = nil
		p.containers = p.containers[1:]
		_ = c.Rename("tp-user-" + token)
		return c, nil // live unchanged: idle-1, checked-out+1
	}

	// no idle container and at capacity: refuse, don't create
	if p.live >= p.size {
		return nil, ErrPoolExhausted
	}

	c, err := NewContainer(token)
	if err != nil {
		return nil, err
	}
	p.live++
	return c, nil
}

// Done returns a container to the pool. If the pool is full,
// the oldest idle container is killed to make room.
func (p *Pool) Done(c *Container) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.containers) >= p.size {
		p.containers[0].Kill()
		p.containers[0] = nil
		p.containers = p.containers[1:]
		p.live-- // one live container destroyed...
	}

	p.containers = append(p.containers, c) // ...and c stays live, just idle
}

// Discard kills a checked-out container without returning it to the pool
// (used on shutdown, when no session survives anyway).
func (p *Pool) Discard(c *Container) {
	p.mu.Lock()
	defer p.mu.Unlock()

	c.Kill()
	p.live--
}

// Drain kills all pooled (idle) containers and empties the pool.
// In-use containers handed out via Get are unaffected.
func (p *Pool) Drain() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, c := range p.containers {
		c.Kill()
	}
	p.live -= len(p.containers)
	p.containers = p.containers[:0]
}
