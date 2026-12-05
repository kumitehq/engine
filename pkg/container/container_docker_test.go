//go:build docker

package container

import (
	"strings"
	"testing"
)

// Reset must clear /tmp: HOME points there and the tmpfs survives pooling.
func TestResetClearsTmp(t *testing.T) {
	c, err := NewContainer(DefaultSpec())
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}
	t.Cleanup(func() { _ = c.Kill() })

	if out, err := c.ExecNoninteractive("sh", "-c",
		"mkdir -p /tmp/dir && echo secret > /tmp/dir/file && echo own > /tmp/.gitconfig").CombinedOutput(); err != nil {
		t.Fatalf("seed /tmp: %v: %s", err, out)
	}

	if err := c.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}

	out, err := c.ExecNoninteractive("sh", "-c", "ls -A /tmp").Output()
	if err != nil {
		t.Fatalf("ls /tmp: %v: %s", err, out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("/tmp survived reset: %q", out)
	}

	if out, err := c.ExecNoninteractive("sh", "-c", "touch /tmp/ok && test -w /tmp").CombinedOutput(); err != nil {
		t.Errorf("/tmp unusable after reset: %v: %s", err, out)
	}
}
