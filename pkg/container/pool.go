package container

import (
	"errors"
	"sync"
)

// ErrPoolExhausted is returned when all live container slots are in use.
var ErrPoolExhausted = errors.New("container pool exhausted")

// newContainer is a seam for tests; production always calls NewContainer.
var newContainer = NewContainer

// Pool is a fixed-size FIFO pool. size caps live containers, idle and
// checked out.
type Pool struct {
	mu         sync.Mutex
	containers []*Container
	size       int
	live       int // created and not yet destroyed
}

// NewPool creates a pool that keeps at most `size` containers alive.
func NewPool(size int) *Pool {
	log.Debug("new pool created", "size", size)
	return &Pool{
		containers: make([]*Container, 0, size),
		size:       size,
	}
}

// Get returns an idle container with the requested spec, or creates one if
// the pool is under size. Idle containers for another spec are discarded:
// reusing the wrong image or limits is worse than starting a new sandbox.
func (p *Pool) Get(spec Spec) (*Container, error) {
	spec = spec.normalized()

	p.mu.Lock()
	defer p.mu.Unlock()

	for len(p.containers) > 0 {
		c := p.containers[0]
		p.containers[0] = nil
		p.containers = p.containers[1:]
		if c.Spec == spec {
			return c, nil
		}
		c.Kill()
		p.live--
	}

	if p.live >= p.size {
		return nil, ErrPoolExhausted
	}

	c, err := newContainer(spec)
	if err != nil {
		return nil, err
	}
	p.live++
	return c, nil
}

// Done returns a container to the pool. If the pool is full,
// the oldest idle container is killed to make room.
func (p *Pool) Done(c *Container) {
	c.Spec = c.Spec.normalized()

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.containers) >= p.size {
		p.containers[0].Kill()
		p.containers[0] = nil
		p.containers = p.containers[1:]
		p.live--
	}

	p.containers = append(p.containers, c)
}

// Discard kills a checked-out container without returning it to the pool.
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
