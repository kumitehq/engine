//go:build docker

package session

import (
	"strings"
	"testing"

	"github.com/tjblackheart/kumite-engine/pkg/container"
)

// A new session on a recycled container must not see the previous one's /tmp.
func TestCreateResetsRecycledTmp(t *testing.T) {
	m := NewManager(1)

	firstID := NewID()
	first, err := m.Create(firstID, container.DefaultSpec())
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}

	if out, err := first.Container.ExecNoninteractive("sh", "-c",
		"mkdir -p /tmp/dir && echo secret > /tmp/dir/file && echo own > /tmp/.gitconfig").CombinedOutput(); err != nil {
		t.Fatalf("seed /tmp: %v: %s", err, out)
	}

	m.Done(firstID)

	secondID := NewID()
	second, err := m.Create(secondID, container.DefaultSpec())
	if err != nil {
		t.Fatalf("second Create: %v", err)
	}
	t.Cleanup(func() {
		m.Abandon(secondID)
		m.pool.Drain()
	})

	if second.Container.ID != first.Container.ID {
		t.Fatalf("expected the recycled container %s, got %s", first.Container.ID, second.Container.ID)
	}

	out, err := second.Container.ExecNoninteractive("sh", "-c", "ls -A /tmp").Output()
	if err != nil {
		t.Fatalf("ls /tmp: %v: %s", err, out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("/tmp survived reuse: %q", out)
	}
}
