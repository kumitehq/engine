package container

import (
	"errors"
	"testing"
)

func TestPoolDonePopFIFO(t *testing.T) {
	p := NewPool(3)

	a, b := &Container{ID: "aaa"}, &Container{ID: "bbb"}
	p.Done(a)
	p.Done(b)

	got, err := p.Get(DefaultSpec())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != a {
		t.Errorf("Get returned %p, want oldest %p", got, a)
	}

	got, err = p.Get(DefaultSpec())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != b {
		t.Errorf("Get returned %p, want %p", got, b)
	}
}

func TestPoolDoneRespectsSize(t *testing.T) {
	p := NewPool(2)

	p.Done(&Container{ID: "aaa"})
	p.Done(&Container{ID: "bbb"})
	// Full: oldest (aaa) is killed to make room. Kill shells out to docker
	// but ignores errors, so this passes with or without a daemon.
	p.Done(&Container{ID: "ccc"})

	if len(p.containers) != 2 {
		t.Fatalf("pool holds %d containers, want 2", len(p.containers))
	}
	if p.containers[0].ID != "bbb" || p.containers[1].ID != "ccc" {
		t.Errorf("pool holds [%s %s], want [bbb ccc]",
			p.containers[0].ID, p.containers[1].ID)
	}
}

func TestPoolDrainEmpties(t *testing.T) {
	p := NewPool(3)

	p.Done(&Container{ID: "aaa"})
	p.Done(&Container{ID: "bbb"})
	p.live = 2 // Done doesn't count (test fakes never went through Get)
	p.Drain()

	if len(p.containers) != 0 {
		t.Errorf("pool holds %d containers after Drain, want 0", len(p.containers))
	}
	if p.live != 0 {
		t.Errorf("pool live = %d after Drain, want 0", p.live)
	}
}

func TestPoolExhausted(t *testing.T) {
	p := NewPool(1)
	p.live = 1 // simulate a live container checked out (avoids docker)

	if _, err := p.Get(DefaultSpec()); !errors.Is(err, ErrPoolExhausted) {
		t.Errorf("Get = %v, want ErrPoolExhausted", err)
	}
}

func TestPoolDiscardDecrementsLive(t *testing.T) {
	p := NewPool(2)
	p.live = 2

	// Kill shells out to docker but ignores errors,
	// so this passes with or without a daemon.
	p.Discard(&Container{ID: "aaa"})

	if p.live != 1 {
		t.Errorf("pool live = %d after Discard, want 1", p.live)
	}
}

func TestPoolDoneOverflowKillsAndDecrements(t *testing.T) {
	p := NewPool(1)
	p.live = 1 // the idle fake below stands in for a live one

	p.Done(&Container{ID: "aaa"})
	p.live = 1
	p.Done(&Container{ID: "bbb"}) // full: kills aaa

	if p.live != 0 {
		t.Errorf("pool live = %d after overflow kill, want 0", p.live)
	}
	if len(p.containers) != 1 || p.containers[0].ID != "bbb" {
		t.Errorf("pool holds %v, want [bbb]", p.containers)
	}
}

func TestPoolGetReplacesAnotherSpec(t *testing.T) {
	p := NewPool(1)
	p.Done(&Container{ID: "old", Spec: Spec{Image: "kumite/base:latest"}})
	p.live = 1 // the idle fake stands in for a live container

	old := newContainer
	t.Cleanup(func() { newContainer = old })
	called := false
	newContainer = func(spec Spec) (*Container, error) {
		called = true
		return &Container{ID: "new", Spec: spec}, nil
	}

	got, err := p.Get(Spec{Image: "kumite/devops:1"})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !called || got.ID != "new" {
		t.Fatalf("Get = %+v, called %t, want a new container", got, called)
	}
	if got.Spec.Image != "kumite/devops:1" {
		t.Errorf("image = %q, want kumite/devops:1", got.Spec.Image)
	}
	if len(p.containers) != 0 {
		t.Errorf("pool kept %d containers, want 0", len(p.containers))
	}
}
