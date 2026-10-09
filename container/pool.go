package container

import (
	"sync"
)

// Pool manages a fixed-size FIFO pool of containers.
type Pool struct {
	mu         sync.Mutex
	containers []*Container
	size       int
}

// NewPool creates a pool that keeps at most `size` containers alive.
func NewPool(size int) *Pool {
	return &Pool{
		containers: make([]*Container, 0, size),
		size:       size,
	}
}

// Get returns an idle container from the pool, removing it.
// If the pool is empty, a new container is created (not yet pooled).
func (p *Pool) Get(id string) (*Container, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	// empty pool: new container
	if len(p.containers) == 0 {
		return NewContainer(id)
	}

	// pool has idle containers: pop the oldest one and rename it to the
	// current session so `docker ps` stays a truthful session map.
	// A rename failure is cosmetic (Exec/Kill use the struct ID),
	// so it never fails the checkout.
	c := p.containers[0]
	p.containers[0] = nil
	p.containers = p.containers[1:]
	_ = c.Rename("tp-user-" + id)

	return c, nil
}

// Done returns a container to the pool. If the pool is full,
// the oldest idle container is killed to make room.
func (p *Pool) Done(c *Container) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.containers) >= p.size {
		// Kill the oldest to make room
		p.containers[0].Kill()
		p.containers[0] = nil
		p.containers = p.containers[1:]
	}

	p.containers = append(p.containers, c)
}

// Drain kills all pooled (idle) containers and empties the pool.
// In-use containers handed out via Get are unaffected.
func (p *Pool) Drain() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, c := range p.containers {
		c.Kill()
	}
	p.containers = p.containers[:0]
}
