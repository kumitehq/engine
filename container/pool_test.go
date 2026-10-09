package container

import "testing"

func TestPoolDonePopFIFO(t *testing.T) {
	p := NewPool(3)

	a, b := &Container{ID: "aaa"}, &Container{ID: "bbb"}
	p.Done(a)
	p.Done(b)

	got, err := p.Get("x")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != a {
		t.Errorf("Get returned %p, want oldest %p", got, a)
	}

	got, err = p.Get("y")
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
	p.Drain()

	if len(p.containers) != 0 {
		t.Errorf("pool holds %d containers after Drain, want 0", len(p.containers))
	}
}
